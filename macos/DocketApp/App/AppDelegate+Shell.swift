import AppKit
import GhosttyKit
import UserNotifications

extension AppDelegate: StatusItemDelegate {
    // MARK: Shell: status item, global shortcuts, preferences, badge

    /// The pieces that work even when Docket itself could not start.
    func setUpShell() {
        let model = preferencesModel
        model.onActivationPolicyChange = { [weak self] in self?.applyActivationPolicy($0) }
        model.onHotKeyChange = { [weak self] in self?.registerHotKey($0) }
        model.onCaptureHotKeyChange = { [weak self] in self?.registerCaptureHotKey($0) }
        model.onRecordingChange = { [weak self] recording in
            guard let self else { return }
            if recording {
                self.hotKeys?.unregister()
                self.captureHotKeys?.unregister()
                self.refreshMenuShortcuts()
            } else {
                self.registerHotKeys()
            }
        }
        model.onOpenGhosttyConfig = { Ghostty.App.openConfig() }
        model.onReloadGhosttyConfig = { [weak self, weak model] in
            let applied = self?.ghostty?.reloadConfig() ?? false
            self?.refreshConfigFontSize()
            model?.ghosttyConfigReport = GhosttyConfigReport(
                applied: applied, diagnostics: applied ? self?.ghostty?.config.diagnostics ?? [] : []
            )
        }
        model.onDockBadgeChange = { [weak self] _ in self?.overdue.refresh() }

        quickCapture.submit = { [weak self] line, done in self?.capture(line, done: done) }
        quickCapture.unavailableReason = { [weak self] in
            guard let self, self.sessionBinaries.current == nil, self.terminal?.hasSession != true else { return nil }
            return "Docket could not be found. Check Settings › Advanced."
        }
        quickCapture.onCaptured = { [weak self] in self?.refreshReadings() }
        quickCapture.readPreview = { [weak self] line, done in
            guard let target = self?.commandTarget else { return done(nil) }
            DocketCommand.run(target, arguments: ["--capture-preview", line], timeout: 3) { result in
                let preview = result.succeeded
                    ? try? JSONDecoder().decode(DocketCapturePreview.self, from: Data(result.stdout.utf8))
                    : nil
                done(preview)
            }
        }
        quickCapture.readVocabulary = { [weak self] done in
            guard let target = self?.commandTarget else { return done(nil) }
            DocketCommand.run(target, arguments: ["--capture-vocabulary"], timeout: 20) { result in
                done(result.succeeded
                    ? try? JSONDecoder().decode(DocketVocabulary.self, from: Data(result.stdout.utf8))
                    : nil)
            }
        }
        overdue.isEnabled = { [weak model] in model?.dockBadge ?? false }
        overdue.target = { [weak self] in self?.commandTarget }
        overdue.onChange = { [weak self] _ in self?.showBadge() }
        overdue.start()

        UNUserNotificationCenter.current().delegate = self
        notices.target = { [weak self] in self?.commandTarget }
        notices.preference = { [weak model] notice in
            model?.notice(notice) ?? DocketNoticePreference(enabled: false, time: notice.defaultTime)
        }
        notices.onPermission = { [weak model] in model?.noticePermission = $0 }
        notices.start()
        model.onNoticeChange = { [weak self] in self?.notices.refresh() }

        syncStatusItem(to: model.activationPolicy)
        let hotKeys = HotKeyCenter()
        hotKeys.onPress = { [weak self] in self?.toggleTerminal() }
        self.hotKeys = hotKeys

        let captureHotKeys = HotKeyCenter()
        captureHotKeys.onPress = { [weak self] in self?.quickCapture.toggle() }
        self.captureHotKeys = captureHotKeys
        registerHotKeys()
    }

    /// The overdue count on the Dock icon, or beside the menu-bar icon when
    /// there is no Dock icon.
    func showBadge() {
        let placement = DocketBadgePlacement(
            policy: preferencesModel.activationPolicy, enabled: preferencesModel.dockBadge, count: overdue.count
        )
        NSApp.dockTile.badgeLabel = placement.dock
        statusItem?.showCount(placement.statusItem)
        statusItem?.refreshSummary()
    }

    static let toggleHotKeyUse = "shows and hides Docket"
    static let captureHotKeyUse = "opens quick capture"

    /// Both shortcuts, the show/hide one first, so at launch it keeps a combo
    /// they share.
    func registerHotKeys() {
        applyHotKey(preferencesModel.hotKey)
        applyCaptureHotKey(preferencesModel.captureHotKey)
    }

    /// A changed shortcut registers first and then the other again, so a
    /// warning the old combo caused clears.
    func registerHotKey(_ combo: HotKeyCombo?) {
        applyHotKey(combo)
        applyCaptureHotKey(preferencesModel.captureHotKey)
    }

    func registerCaptureHotKey(_ combo: HotKeyCombo?) {
        applyCaptureHotKey(combo)
        applyHotKey(preferencesModel.hotKey)
    }

    func applyHotKey(_ combo: HotKeyCombo?) {
        guard let hotKeys else { return }
        preferencesModel.hotKeyProblem = Self.register(
            combo, on: hotKeys, beside: captureHotKeys, otherUse: Self.captureHotKeyUse, menu: NSApp.mainMenu
        )
    }

    func applyCaptureHotKey(_ combo: HotKeyCombo?) {
        guard let captureHotKeys else { return }
        preferencesModel.captureHotKeyProblem = Self.register(
            combo, on: captureHotKeys, beside: hotKeys, otherUse: Self.toggleHotKeyUse, menu: NSApp.mainMenu
        )
        refreshMenuShortcuts()
    }

    /// The status menu reads its shortcuts as it opens; the main menu is told.
    func refreshMenuShortcuts() {
        MainMenu.showCaptureHotKey(captureHotKey, in: NSApp.mainMenu)
    }

    /// `register(_:on:beside:menu:)` beside one other shortcut.
    static func register(
        _ combo: HotKeyCombo?, on center: HotKeyCenter,
        beside other: HotKeyCenter?, otherUse: String, menu: NSMenu?
    ) -> String? {
        register(combo, on: center, beside: [(other, otherUse)], menu: menu)
    }

    /// Registers `combo` on `center` and returns what Settings should say
    /// about it. A combo another of Docket's shortcuts holds live, whose use
    /// names it, or one Docket's `menu` or every app needs, is refused and left
    /// unregistered.
    static func register(
        _ combo: HotKeyCombo?, on center: HotKeyCenter,
        beside others: [(center: HotKeyCenter?, use: String)], menu: NSMenu?
    ) -> String? {
        var problem: String?
        if let combo, let holder = others.first(where: { $0.center?.registeredCombo == combo }) {
            problem = "\(combo.displayString) already \(holder.use). Choose another shortcut."
        } else if let combo, let reserved = ReservedHotKeys.problem(for: combo, menu: menu) {
            problem = reserved
        }
        if problem != nil {
            center.unregister()
        } else {
            problem = center.register(combo).problem
        }
        if problem == nil, let combo, SystemHotKeys.conflicts(with: combo) {
            problem = "macOS also uses \(combo.displayString) (System Settings › Keyboard › Keyboard Shortcuts); "
                + "turn it off there, or choose another shortcut."
        }
        if let problem {
            NSLog("Docket: hotkey: %@", problem)
        }
        return problem
    }

    /// Creates or removes the menu-bar icon.
    func syncStatusItem(to policy: DocketActivationPolicy) {
        guard policy.showsStatusItem != (statusItem != nil) else { return }
        statusItem = policy.showsStatusItem ? StatusItemController(delegate: self) : nil
        let title = terminal?.surfaceView?.title ?? ""
        statusItem?.showDoing(
            StatusItemController.doing(inTitle: title),
            pastEstimate: StatusItemController.pastEstimate(inTitle: title))
        showBadge()
    }

    /// Switched live. Changing the policy can drop the app's activation, so
    /// the window the change was made from is brought back.
    func applyActivationPolicy(_ policy: DocketActivationPolicy) {
        NSApp.setActivationPolicy(policy.appKitPolicy)
        syncStatusItem(to: policy)
        // The count moves between the Dock icon and the menu-bar icon.
        showBadge()
        let front = [preferences, terminal?.window, launchErrorWindow].compactMap { $0 }.first { $0.isVisible }
        DispatchQueue.main.async {
            NSApp.activate(ignoringOtherApps: true)
            front?.makeKeyAndOrderFront(nil)
        }
    }

    /// Applies a changed default zoom now: the reload makes it the size Cmd+0
    /// returns to, and resetting moves the running terminal there even when
    /// it was zoomed, which a reload alone would preserve.
    func applyDefaultFontSize() {
        guard let ghostty, ghostty.reloadConfig() else { return }
        terminal?.surfaceView?.performBindingAction("reset_font_size")
        refreshConfigFontSize()
    }

    /// Each keystroke in an environment field changes the overrides; the
    /// config is reloaded once typing pauses rather than per key.
    func scheduleEnvironmentReload() {
        pendingEnvironmentReload?.cancel()
        let work = DispatchWorkItem { [weak self] in self?.flushEnvironmentReload() }
        pendingEnvironmentReload = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.5, execute: work)
    }

    func flushEnvironmentReload() {
        guard let pending = pendingEnvironmentReload else { return }
        pending.cancel()
        pendingEnvironmentReload = nil
        ghostty?.reloadConfig()
        refreshReadings()
    }

    /// What Preferences shows while no default zoom is set. With one set the
    /// loaded config carries it, so the last config-only value is kept.
    func refreshConfigFontSize() {
        guard preferencesModel.defaultFontSize == nil,
              let size = ghostty?.config.get("font-size", as: Float.self, initial: 0), size > 0 else { return }
        preferencesModel.configFontSize = size
    }

    // MARK: StatusItemDelegate

    var isTerminalFrontmost: Bool {
        guard let terminal else { return false }
        return TerminalToggle.action(
            appIsActive: NSApp.isActive,
            windowIsVisible: terminal.window.isVisible,
            windowIsKey: terminal.window.isKeyWindow
        ) == .hide
    }

    var canRelaunchTerminal: Bool { terminal != nil }

    var isLaunchAtLoginEnabled: Bool { LoginItem.isEnabled }

    var overdueSummary: String? {
        preferencesModel.dockBadge ? DocketOverdue.summary(overdue.count) : nil
    }

    var toggleHotKey: HotKeyCombo? { hotKeys?.registeredCombo }

    var captureHotKey: HotKeyCombo? { captureHotKeys?.registeredCombo }

    /// The global shortcut and a left click on the status item: show and
    /// focus Docket, or hide it when it is already in front.
    func toggleTerminal() {
        guard let terminal else {
            // Docket could not start; its launch error is what there is to show.
            showLaunchErrorAgain()
            return
        }
        if isTerminalFrontmost {
            terminal.hide()
        } else {
            terminal.show()
        }
    }

    func relaunchTerminal() {
        terminal?.relaunch()
    }

    func toggleLaunchAtLogin() {
        guard let failure = preferencesModel.setLaunchAtLogin(!LoginItem.isEnabled) else { return }
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.messageText = "Couldn't change Launch at Login"
        alert.informativeText = failure
        alert.runModal()
    }

    /// Replaces any launch error showing. Open Settings… is always offered,
    /// since a binary override or the environment may be what is wrong; Try
    /// Again only when `tryAgain` can start what failed.
    func showLaunchError(title: String, message: String, tryAgain: (() -> Void)? = nil) {
        closeLaunchError()
        let window = LaunchErrorWindow.make(
            title: title,
            message: message,
            openSettings: { [weak self] in self?.showPreferences(nil) },
            tryAgain: tryAgain
        )
        window.makeKeyAndOrderFront(nil)
        launchErrorWindow = window
        NSApp.activate(ignoringOtherApps: true)
    }

    /// With no terminal, the launch error is what there is to show.
    func showLaunchErrorAgain() {
        NSApp.activate(ignoringOtherApps: true)
        launchErrorWindow?.makeKeyAndOrderFront(nil)
    }

    func closeLaunchError() {
        launchErrorWindow?.orderOut(nil)
        launchErrorWindow = nil
    }
}
