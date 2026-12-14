import AppKit
import GhosttyKit
import UserNotifications

final class AppDelegate: NSObject, NSApplicationDelegate, UNUserNotificationCenterDelegate {
    /// The launch-error window, when Docket could not start.
    var launchErrorWindow: NSWindow?
    /// The terminal whose first session found no Docket, kept for Try Again; nil
    /// once one has started.
    var stalledTerminal: TerminalWindowController?
    var ghostty: Ghostty.App?
    var terminal: TerminalWindowController?
    /// A link that launched Docket.app, which macOS hands over before launching
    /// has finished; the first show types it.
    private var launchLink: String?
    private var launched = false
    let preferencesModel = PreferencesModel()
    var preferencesController: PreferencesWindowController?
    var preferences: NSWindow? { preferencesController?.window }
    var statusItem: StatusItemController?
    var hotKeys: HotKeyCenter?
    var captureHotKeys: HotKeyCenter?
    let quickCapture = QuickCapturePanel()
    /// Reads `docket ls '@overdue'` for the badge.
    let overdue = DocketOverdueMonitor()
    /// Plan the day and Check in, each once a day.
    let notices = DocketNoticeMonitor()
    /// Which Docket the next session runs, asked again before each one.
    let sessionBinaries = DocketSessionBinaryStore()
    /// The running Docket's `--version` line, for About.
    var docketVersionLine: String?
    /// Watches macOS's appearance for the terminal's colors.
    var appearanceObserver: NSKeyValueObservation?
    var appliedAppearance: DocketAppearanceScheme?
    /// The appearance whose theme of a pair stays while following is off: the
    /// one at launch, or when following was turned off.
    var pinnedAppearance: DocketAppearanceScheme?
    /// The pending debounced reload of the environment overrides.
    var pendingEnvironmentReload: DispatchWorkItem?

    /// A hosted test bundle launches this app too; it must not spawn Docket.
    static var isRunningTests: Bool {
        ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] != nil
    }

    func applicationWillFinishLaunching(_ notification: Notification) {
        // A regular app with its own Dock icon, unless set to live in the
        // menu bar alone; the status item follows the same setting later.
        NSApp.setActivationPolicy(preferencesModel.activationPolicy.appKitPolicy)
        NSApp.mainMenu = MainMenu.make()
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        defer { launched = true }
        // Ghostty's global state must be initialized once per process before any
        // app or surface exists.
        if ghostty_init(UInt(CommandLine.argc), CommandLine.unsafeArgv) != GHOSTTY_SUCCESS {
            NSLog("Docket: ghostty_init failed")
            showLaunchError(title: "The terminal could not start.", message: Self.engineInitFailureMessage)
            return
        }
        guard !Self.isRunningTests else { return }
        setUpShell()

        let detected = LaunchEnvironment.current()
        preferencesModel.detectedEnvironment = detected

        guard let launcher = DocketLauncher.script() else {
            showLaunchError(title: "Docket.app is incomplete.", message: "Its docket-launch helper is missing from Resources.")
            return
        }
        let statusFile = FileManager.default.temporaryDirectory
            .appendingPathComponent("docket-app-\(ProcessInfo.processInfo.processIdentifier).status")
        let overrides = Ghostty.ConfigOverrides(
            command: DocketLauncher.shell,
            arguments: DocketLauncher.arguments(script: launcher, statusFile: statusFile),
            environment: detected.applying(preferencesModel.environmentOverrides).commandEnvironment,
            waitAfterCommand: true
        )
        // Read on every load, so a reload applies the current default zoom,
        // theme, appearance, the environment Preferences sets, and the Docket
        // the next session runs. None is resolved until the first session asks,
        // and no surface exists before it has.
        let model = preferencesModel
        let binaries = sessionBinaries
        let ghostty = Ghostty.App { [weak self] in
            var current = overrides
            current.fontSize = model.defaultFontSize
            let appearance = DocketAppearanceScheme(NSApp.effectiveAppearance)
            if self?.pinnedAppearance == nil { self?.pinnedAppearance = appearance }
            current.theme = DocketThemeLaunch.configValue(
                terminalTheme: model.terminalTheme, followAppearance: model.followAppearance,
                pinned: self?.pinnedAppearance ?? appearance
            )
            current.font = model.terminalFont
            let scheme = DocketAppearanceLaunch.scheme(
                terminalTheme: model.terminalTheme, followAppearance: model.followAppearance,
                appearance: appearance
            )
            self?.appliedAppearance = scheme
            current.background = scheme?.background
            current.foreground = scheme?.foreground
            if let binary = binaries.current {
                current.arguments += [binary.path]
            }
            current.environment = detected.applying(model.environmentOverrides).commandEnvironment
            return Ghostty.Config(overrides: current)
        }
        guard ghostty.readiness == .ready else {
            showLaunchError(
                title: "The terminal could not start.",
                message: Self.terminalStartFailureMessage(
                    configPath: PreferencesModel.abbreviated(Ghostty.Config.userConfigURL().path),
                    diagnostics: ghostty.config.diagnostics
                )
            )
            return
        }
        ghostty.delegate = self
        self.ghostty = ghostty
        model.onDefaultFontSizeChange = { [weak self] _ in self?.applyDefaultFontSize() }
        // A reload keeps the session's zoom.
        model.onTerminalThemeChange = { [weak self] in self?.applyColors() }
        model.onFollowAppearanceChange = { [weak self] following in
            if !following { self?.pinnedAppearance = DocketAppearanceScheme(NSApp.effectiveAppearance) }
            self?.applyColors()
        }
        model.onTerminalFontChange = { [weak self] in self?.ghostty?.reloadConfig() }
        model.onEnvironmentChange = { [weak self] in self?.scheduleEnvironmentReload() }
        model.onRelaunch = { [weak self] in self?.relaunchTerminal() }
        appearanceObserver = NSApp.observe(\.effectiveAppearance, options: [.new]) { [weak self] _, _ in
            DispatchQueue.main.async { self?.appearanceChanged() }
        }
        refreshConfigFontSize()

        let controller = TerminalWindowController(ghostty: ghostty, statusFile: statusFile)
        controller.onWillStartSession = { [weak self] ready in self?.prepareSession(then: ready) }
        controller.onSessionEnd = { [weak self, weak model] in
            model?.sessionEnvironment = nil
            self?.refreshReadings()
        }
        controller.onHiddenFailure = { [weak self] summary in self?.announceHiddenFailure(summary) }
        controller.onTitleChange = { [weak self] title in
            self?.statusItem?.showDoing(
                StatusItemController.doing(inTitle: title),
                pastEstimate: StatusItemController.pastEstimate(inTitle: title))
        }
        terminal = controller
        if let launchLink {
            self.launchLink = nil
            controller.show(row: launchLink)
        } else {
            controller.show()
        }
    }

    /// Docket.app's embedded terminal engine could not set itself up at all;
    /// nothing in Settings or the config is at fault.
    static let engineInitFailureMessage = "Docket.app's built-in terminal (Ghostty) could not initialize. "
        + "Quit and open Docket.app again; if this keeps happening, reinstall it (just mac-install)."

    /// The terminal engine refused to start, most often over its config: the
    /// file is named, and what Ghostty said about it listed.
    static func terminalStartFailureMessage(configPath: String, diagnostics: [String]) -> String {
        guard !diagnostics.isEmpty else {
            return "Docket.app's built-in terminal could not be created. Check its config, \(configPath), "
                + "or move it aside, then quit and open Docket.app again."
        }
        let (noun, pronoun) = diagnostics.count == 1 ? ("problem", "it") : ("problems", "them")
        return "Docket.app's built-in terminal could not be created. Its config, \(configPath), "
            + "has \(diagnostics.count) \(noun); fix \(pronoun), then quit and open Docket.app again:\n\n"
            + diagnostics.map { "• " + $0 }.joined(separator: "\n")
    }

    /// A `docket://row/<id>` link opened in any app shows Docket on that row, by
    /// Go to (see `DocketGoTo`), which reads the link and says when it is not
    /// one or names no row here; nothing in the outline changes.
    func application(_ application: NSApplication, open urls: [URL]) {
        guard let link = urls.last(where: { $0.scheme?.lowercased() == "docket" }) else { return }
        guard let terminal else {
            if launched {
                showLaunchErrorAgain()
            } else {
                launchLink = link.absoluteString
            }
            return
        }
        terminal.show(row: link.absoluteString)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        // Closing the window hides it; only Quit ends Docket.app.
        false
    }

    /// A Dock click shows the window, starting a fresh Docket if the last one
    /// exited; with no terminal it brings back the launch error.
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        guard let terminal else {
            showLaunchErrorAgain()
            return false
        }
        terminal.show()
        return false
    }

    /// Switching to Docket.app (Cmd+Tab, the Dock) brings its window back: the
    /// terminal, or the launch error when there is none.
    func applicationDidBecomeActive(_ notification: Notification) {
        guard !(preferences?.isVisible ?? false) else { return }
        guard let terminal else {
            if !(launchErrorWindow?.isVisible ?? true) {
                showLaunchErrorAgain()
            }
            return
        }
        guard !terminal.window.isVisible else { return }
        terminal.show()
    }

    /// Leaving Docket is when its changes are likeliest to have moved the count.
    func applicationDidResignActive(_ notification: Notification) {
        refreshReadings()
    }

    func applicationWillTerminate(_ notification: Notification) {
        // Docket gets SIGHUP from the freed surface, like a closed terminal; it
        // has saved every change as it was made.
        overdue.stop()
        notices.stop()
        terminal?.teardown()
    }

    /// Right-clicking the Dock icon: the status menu's commands, for a Dock
    /// with no menu-bar icon beside it.
    func applicationDockMenu(_ sender: NSApplication) -> NSMenu? {
        Self.dockMenu(
            overdue: overdueSummary, terminalFrontmost: isTerminalFrontmost, canRelaunch: canRelaunchTerminal, target: self
        )
    }

    /// The overdue line, then Show/Hide, Quick Capture…, and Relaunch Docket.
    static func dockMenu(overdue: String?, terminalFrontmost: Bool, canRelaunch: Bool, target: AnyObject) -> NSMenu {
        let menu = NSMenu()
        menu.autoenablesItems = false
        if let overdue {
            menu.addItem(withTitle: overdue, action: nil, keyEquivalent: "").isEnabled = false
            menu.addItem(.separator())
        }
        let toggle = menu.addItem(
            withTitle: terminalFrontmost ? "Hide Docket" : "Show Docket", action: #selector(AppDelegate.toggleFromMenu(_:)), keyEquivalent: ""
        )
        toggle.target = target
        let capture = menu.addItem(withTitle: "Quick Capture…", action: #selector(AppDelegate.showQuickCapture(_:)), keyEquivalent: "")
        capture.target = target
        let relaunch = menu.addItem(withTitle: "Relaunch Docket", action: #selector(AppDelegate.relaunchFromMenu(_:)), keyEquivalent: "")
        relaunch.target = target
        relaunch.isEnabled = canRelaunch
        return menu
    }

    @objc func toggleFromMenu(_ sender: Any?) {
        toggleTerminal()
    }

    @objc func showPreferences(_ sender: Any?) {
        let controller = preferencesController ?? PreferencesWindowController(model: preferencesModel)
        preferencesController = controller
        controller.show()
        DocketNoticeCenter.permission { [weak self] in self?.preferencesModel.noticePermission = $0 }
    }

    @objc func showGuide(_ sender: Any?) {
        NSWorkspace.shared.open(MainMenu.guideURL)
    }

    @objc func reportIssue(_ sender: Any?) {
        NSWorkspace.shared.open(MainMenu.issuesURL)
    }

    @objc func relaunchFromMenu(_ sender: Any?) {
        relaunchTerminal()
    }

    @objc func showQuickCapture(_ sender: Any?) {
        quickCapture.toggle()
    }

    @objc func showAbout(_ sender: Any?) {
        let notice = Bundle.main.url(forResource: "NOTICE-ghostty", withExtension: nil)
            .flatMap { try? String(contentsOf: $0, encoding: .utf8) }
        NSApp.activate(ignoringOtherApps: true)
        NSApp.orderFrontStandardAboutPanel(options: [
            .credits: MainMenu.aboutCredits(
                docketVersion: docketVersionLine, ghosttyVersion: Ghostty.versionDescription, notice: notice
            ),
        ])
    }

    /// Docket failed while its window was hidden: the window stays hidden with the
    /// banner waiting, and the Dock icon bounces once when there is one.
    func announceHiddenFailure(_ summary: String) {
        NSLog("Docket: %@", summary)
        if NSApp.activationPolicy() == .regular {
            NSApp.requestUserAttention(.informationalRequest)
        }
    }

    // MARK: Session binary

    /// Before each Docket: asks again which binary runs, so Relaunch Docket picks
    /// up one installed since the last session started. A Docket that can no
    /// longer be found leaves the last one running; only a launch that never
    /// found one has nothing to show but the error, whose Try Again runs this
    /// again for the same start.
    func prepareSession(then ready: @escaping () -> Void) {
        let searchPath = preferencesModel.effectiveEnvironment?.path ?? ""
        sessionBinaries.refresh(searchPath: searchPath) { [weak self] notFound in
            guard let self else { return }
            if let notFound {
                NSLog("Docket: %@", notFound.message)
            }
            guard let binary = self.sessionBinaries.current else {
                // The controller keeps waiting on `ready`; Try Again asks again
                // for the same start.
                if let terminal = self.terminal {
                    self.stalledTerminal = terminal
                }
                self.terminal = nil
                self.showLaunchError(title: "Docket could not be found.", message: notFound?.message ?? "") { [weak self] in
                    self?.prepareSession(then: ready)
                }
                return
            }
            if let stalled = self.stalledTerminal {
                self.stalledTerminal = nil
                self.terminal = stalled
                self.closeLaunchError()
            }
            self.adopt(binary)
            // A new Docket takes the config's command and environment, so the
            // reload goes first, and with it one still waiting on the typing
            // pause.
            self.pendingEnvironmentReload?.cancel()
            self.pendingEnvironmentReload = nil
            self.ghostty?.reloadConfig()
            let model = self.preferencesModel
            model.sessionEnvironment = model.effectiveEnvironment?.commandEnvironment
            ready()
            self.refreshReadings()
        }
    }

    /// Takes the Docket the next session runs: Preferences and About name it.
    func adopt(_ binary: DocketSessionBinary) {
        docketVersionLine = binary.version?.line
        preferencesModel.runningVersion = binary.version
        preferencesModel.runningFingerprint = binary.fingerprint
        if preferencesModel.runningBinary != binary.resolution {
            NSLog("Docket: running %@ (%@)", binary.path, String(describing: binary.resolution.source))
            preferencesModel.runningBinary = binary.resolution
        }
        if preferences?.isVisible ?? false {
            preferencesModel.refreshBinaryStatus()
        }
    }

    /// Reads again what Docket.app shows of the outline: the badge and the
    /// notices. Each reads only when it is on.
    func refreshReadings() {
        overdue.refresh()
        notices.refresh()
    }

    /// What `docket add` and `docket ls` run with: the session's Docket and the
    /// environment the next session would get. Nil before any Docket resolved.
    var commandTarget: DocketCommandTarget? {
        guard let binary = sessionBinaries.current else { return nil }
        let environment = preferencesModel.effectiveEnvironment?.commandEnvironment ?? [:]
        return DocketCommandTarget(binary: binary.path, environment: environment)
    }

    // MARK: Notices

    /// A notice is shown even while Docket.app is in front.
    func userNotificationCenter(
        _ center: UNUserNotificationCenter, willPresent notification: UNNotification,
        withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void
    ) {
        completionHandler([.banner, .list, .sound])
    }

    /// Choosing a notice shows Docket on Today, by Go to (see `DocketGoTo`);
    /// nothing in the outline changes.
    func userNotificationCenter(
        _ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
        withCompletionHandler completionHandler: @escaping () -> Void
    ) {
        let chosen = DocketNotice(identifier: response.notification.request.identifier) != nil
            && response.actionIdentifier == UNNotificationDefaultActionIdentifier
        DispatchQueue.main.async { [weak self] in
            if chosen, let self {
                if let terminal = self.terminal {
                    terminal.show(row: DocketNotice.place)
                } else {
                    self.showLaunchErrorAgain()
                }
            }
            completionHandler()
        }
    }

    // MARK: Quick capture

    func capture(_ line: String, done: @escaping (DocketCaptureOutcome) -> Void) {
        guard let target = commandTarget else {
            done(.failed("Docket could not be found. Check Settings › Advanced."))
            return
        }
        var environment = target.environment
        environment["DOCKET_CAPTURE_RECEIPT"] = "1"
        let captureTarget = DocketCommandTarget(binary: target.binary, environment: environment)
        DocketCommand.run(captureTarget, arguments: ["add", line], timeout: 30) { result in
            if result.succeeded {
                done(.saved(DocketCaptureReceipt.read(result.stdout, submitted: line)))
            } else {
                done(.failed(result.failure))
            }
        }
    }

    // MARK: Appearance

    /// Applies a changed theme or appearance setting: a reload recolors the open
    /// terminal without changing its zoom, and Docket is told to look again.
    func applyColors() {
        ghostty?.reloadConfig()
        DispatchQueue.main.async { [weak self] in self?.terminal?.surfaceView?.reportFocusAgain() }
    }

    /// macOS turned light or dark. A theme pair follows on its own through the
    /// surface's color scheme; the colors Docket.app names are reloaded.
    func appearanceChanged() {
        // The surface's scheme first: it swaps a theme pair and tells Docket.
        terminal?.surfaceView?.syncColorScheme()
        let now = DocketAppearanceLaunch.scheme(
            terminalTheme: preferencesModel.terminalTheme, followAppearance: preferencesModel.followAppearance,
            appearance: DocketAppearanceScheme(NSApp.effectiveAppearance)
        )
        if now != appliedAppearance {
            ghostty?.reloadConfig()
        }
        DispatchQueue.main.async { [weak self] in self?.terminal?.surfaceView?.reportFocusAgain() }
    }
}
