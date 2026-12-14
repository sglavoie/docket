import AppKit
import GhosttyKit
import XCTest
@testable import Docket

/// A real surface running a stand-in for Docket through the bundled launcher.
final class TerminalWindowControllerTests: XCTestCase {
    var dir: URL!
    var ghostty: Ghostty.App!
    var controller: TerminalWindowController!

    override func setUpWithError() throws {
        dir = FileManager.default.temporaryDirectory.appendingPathComponent("tt-lifecycle-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
    }

    override func tearDownWithError() throws {
        controller?.teardown()
        controller?.window.orderOut(nil)
        controller = nil
        ghostty = nil
        try? FileManager.default.removeItem(at: dir)
    }

    /// The stand-in prints READY and its pid, then waits for a line on the
    /// pty: `exit N` exits with N, anything else is echoed back.
    func writeFake(named name: String = "fake-docket", banner: String = "READY") throws -> URL {
        let script = dir.appendingPathComponent(name)
        try """
        #!/bin/sh
        printf '\(banner):%s:\\n' "$$"
        while read -r line; do
          case "$line" in
            exit*) exit "${line#exit }" ;;
            bg*) printf '\\033]11;%s\\033\\\\' "${line#bg }" ;;
            *) printf 'GOT:%s:\\n' "$line" ;;
          esac
        done
        """.write(to: script, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: script.path)
        return script
    }

    func start(
        hidesApp: Bool = false, theme: String? = nil, background: @escaping () -> String? = { nil },
        fake: URL? = nil, show: (TerminalWindowController) -> Void = { $0.show() }
    ) throws {
        let script = try fake ?? writeFake()

        let launcher = try XCTUnwrap(DocketLauncher.script())
        let statusFile = dir.appendingPathComponent("status")
        let overrides = Ghostty.ConfigOverrides(
            command: DocketLauncher.shell,
            arguments: DocketLauncher.arguments(script: launcher, statusFile: statusFile) + [script.path],
            waitAfterCommand: true
        )
        ghostty = Ghostty.App {
            var current = overrides
            current.background = background()
            current.theme = theme
            return Ghostty.Config(userConfig: nil, overrides: current)
        }
        let delegate = Delegate()
        ghostty.delegate = delegate
        self.delegate = delegate
        controller = TerminalWindowController(
            ghostty: ghostty, statusFile: statusFile,
            frameAutosaveName: nil, hidesApp: hidesApp
        )
        delegate.controller = controller
        controller.window.setFrameOrigin(NSPoint(x: -10_000, y: -10_000))
        show(controller)
        try waitForScreen { $0.contains("READY:") }
    }

    var delegate: Delegate?

    /// Stands in for AppDelegate's routing of the two exit signals.
    final class Delegate: GhosttyAppDelegate {
        weak var controller: TerminalWindowController?

        func ghosttyApp(_ app: Ghostty.App, perform action: ghostty_action_s, target: ghostty_target_s) -> Bool {
            switch action.tag {
            case GHOSTTY_ACTION_SHOW_CHILD_EXITED:
                controller?.childExited(surface: target.target.surface)
            case GHOSTTY_ACTION_SET_TITLE:
                guard let ptr = action.action.set_title.title else { return false }
                let title = String(cString: ptr)
                DispatchQueue.main.async { [weak self] in self?.controller?.surfaceView?.setTitle(title) }
            case GHOSTTY_ACTION_COLOR_CHANGE:
                let change = action.action.color_change
                DispatchQueue.main.async { [weak self] in self?.controller?.colorChanged(change) }
            case GHOSTTY_ACTION_CONFIG_CHANGE:
                guard let background = TerminalWindowController.background(of: action.action.config_change) else { return true }
                DispatchQueue.main.async { [weak self] in self?.controller?.setTerminalBackground(background) }
            case GHOSTTY_ACTION_CELL_SIZE:
                DispatchQueue.main.async { [weak self] in self?.controller?.cellSizeChanged() }
            default:
                return false
            }
            return true
        }

        func ghosttyApp(_ app: Ghostty.App, closeSurface host: GhosttySurfaceHost?, needsConfirm: Bool) {
            controller?.closeRequested(host: host)
        }
    }

    func screenText() -> String {
        guard let surface = controller.surfaceView?.surface else { return "" }
        var text = ghostty_text_s()
        let selection = ghostty_selection_s(
            top_left: ghostty_point_s(tag: GHOSTTY_POINT_SCREEN, coord: GHOSTTY_POINT_COORD_TOP_LEFT, x: 0, y: 0),
            bottom_right: ghostty_point_s(tag: GHOSTTY_POINT_SCREEN, coord: GHOSTTY_POINT_COORD_BOTTOM_RIGHT, x: 0, y: 0),
            rectangle: false
        )
        guard ghostty_surface_read_text(surface, selection, &text) else { return "" }
        defer { ghostty_surface_free_text(surface, &text) }
        return String(cString: text.text)
    }

    struct Timeout: Error {}

    func wait(timeout: TimeInterval = 10, _ what: String, until done: () -> Bool) throws {
        let deadline = Date().addingTimeInterval(timeout)
        while !done() {
            if Date() > deadline {
                XCTFail("timed out waiting for \(what); the screen reads: \(screenText())")
                throw Timeout()
            }
            ghostty.appTick()
            RunLoop.current.run(until: Date().addingTimeInterval(0.02))
        }
    }

    func waitForScreen(_ done: (String) -> Bool) throws {
        try wait("the screen to match") { done(screenText()) }
    }

    func type(_ line: String) {
        guard let surface = controller.surfaceView?.surface else { return }
        let text = line + "\r"
        ghostty_surface_text(surface, text, UInt(text.utf8.count))
    }

    func fakePID(after banner: String = "READY:") throws -> pid_t {
        let screen = screenText()
        let parts = try XCTUnwrap(screen.components(separatedBy: banner).last?.split(separator: ":").first)
        return try XCTUnwrap(pid_t(parts))
    }

    /// Docket announces its theme background with OSC 11; the title bar follows,
    /// with title text that reads on it.
    func testTheWindowTakesTheBackgroundTheProgramSets() throws {
        try start()
        XCTAssertTrue(controller.window.titlebarAppearsTransparent)

        type("bg #f6f6f0")
        try wait("a light background") { controller.window.backgroundColor.usingColorSpace(.sRGB)?.redComponent ?? 0 > 0.9 }
        XCTAssertEqual(controller.window.appearance?.name, .aqua)

        type("bg #1a1b26")
        try wait("a dark background") { controller.window.backgroundColor.usingColorSpace(.sRGB)?.redComponent ?? 1 < 0.2 }
        XCTAssertEqual(controller.window.appearance?.name, .darkAqua)
    }

    /// macOS turning light or dark reloads the terminal's colors; the title bar
    /// follows the reloaded background, as no program announces it.
    func testTheWindowTakesTheBackgroundAReloadApplies() throws {
        var background = "#1a1b26"
        try start(background: { background })
        try wait("a dark background") { controller.window.backgroundColor.usingColorSpace(.sRGB)?.redComponent ?? 1 < 0.2 }

        background = "#f6f6f0"
        ghostty.reloadConfig()
        try wait("a light background") { controller.window.backgroundColor.usingColorSpace(.sRGB)?.redComponent ?? 0 > 0.9 }
        XCTAssertEqual(controller.window.appearance?.name, .aqua)
    }

    /// A light and dark theme pair opens on the theme for the appearance in
    /// use, title bar included.
    func testAThemePairOpensOnTheAppearanceInUse() throws {
        let before = NSApp.appearance
        defer { NSApp.appearance = before }
        NSApp.appearance = NSAppearance(named: .darkAqua)
        try start(theme: "light:Catppuccin Latte,dark:Catppuccin Mocha")
        try wait("a dark background") { controller.window.backgroundColor.usingColorSpace(.sRGB)?.redComponent ?? 1 < 0.3 }
        XCTAssertEqual(controller.window.appearance?.name, .darkAqua)

        NSApp.appearance = NSAppearance(named: .aqua)
        controller.surfaceView?.syncColorScheme()
        try wait("a light background") { controller.window.backgroundColor.usingColorSpace(.sRGB)?.redComponent ?? 0 > 0.8 }
        XCTAssertEqual(controller.window.appearance?.name, .aqua)
    }

    func testHideAndShowKeepTheSameSession() throws {
        try start()
        let surface = controller.surfaceView
        XCTAssertFalse(controller.windowShouldClose(controller.window))
        XCTAssertFalse(controller.window.isVisible)
        type("still here")
        controller.show()
        XCTAssertTrue(controller.window.isVisible)
        XCTAssertTrue(controller.surfaceView === surface)
        try waitForScreen { $0.contains("GOT:still here:") }
    }

    /// Cmd+W is Ghostty's close_surface binding; its callback must hide, not
    /// read as an exit.
    func testCloseBindingHidesWithoutEndingTheSession() throws {
        try start()
        let surfaceView = try XCTUnwrap(controller.surfaceView)
        let action = "close_surface"
        XCTAssertTrue(ghostty_surface_binding_action(surfaceView.surface, action, UInt(action.utf8.count)))
        try wait("the close binding to hide the window") { !controller.window.isVisible }
        XCTAssertTrue(controller.surfaceView === surfaceView)
        XCTAssertNil(controller.exitAction)
        controller.show()
        type("after close")
        try waitForScreen { $0.contains("GOT:after close:") }
    }

    /// A row link opened with no Docket running starts one and types Go to
    /// once it has set its first title, without the Esc a running one gets.
    func testALinkOnAColdStartIsTypedOnceDocketIsDrawn() throws {
        let fake = dir.appendingPathComponent("slow-docket")
        try """
        #!/bin/sh
        printf 'READY:\\n'
        sleep 1
        printf '\\033]2;Docket · today 0\\007TITLED:\\n'
        read -r line
        printf 'GOT:%s:\\n' "$line"
        """.write(to: fake, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: fake.path)
        try start(fake: fake) { $0.show(row: "docket://row/abc123") }
        XCTAssertEqual(controller.stepsOnceDrawn, [.key("f"), .text("docket://row/abc123"), .enter])
        try waitForScreen { $0.contains("GOT:fdocket://row/abc123:") }
        let screen = screenText()
        let titled = try XCTUnwrap(screen.range(of: "TITLED:"))
        let typed = try XCTUnwrap(screen.range(of: "fdocket://"))
        XCTAssertLessThan(titled.lowerBound, typed.lowerBound, "keys went in before the title")
        XCTAssertEqual(controller.stepsOnceDrawn, [])
    }

    func testCleanExitHidesAndTheNextShowStartsFresh() throws {
        try start()
        let firstPID = try fakePID()
        type("exit 0")
        try wait("the clean exit to hide the window") { controller.surfaceView == nil }
        XCTAssertFalse(controller.window.isVisible)
        controller.show()
        XCTAssertNotNil(controller.surfaceView)
        try waitForScreen { $0.contains("READY:") }
        XCTAssertNotEqual(try fakePID(), firstPID)
    }

    func testNonZeroExitKeepsTheOutputUnderARelaunchBanner() throws {
        try start()
        type("before the crash")
        try waitForScreen { $0.contains("GOT:before the crash:") }
        type("exit 3")
        try wait("the failure banner") { controller.isShowingFailure }
        XCTAssertEqual(controller.exitAction, .showFailure("Docket exited with status 3."))
        XCTAssertTrue(controller.window.isVisible)
        XCTAssertTrue(screenText().contains("GOT:before the crash:"))

        // A key on the dead surface asks Ghostty to close it; the banner stays.
        controller.closeRequested(host: controller.surfaceView)
        XCTAssertTrue(controller.isShowingFailure)

        let surfaceBefore = controller.surfaceView
        let returnKey = try XCTUnwrap(NSEvent.keyEvent(
            with: .keyDown, location: .zero, modifierFlags: [], timestamp: ProcessInfo.processInfo.systemUptime,
            windowNumber: controller.window.windowNumber, context: nil,
            characters: "\r", charactersIgnoringModifiers: "\r", isARepeat: false, keyCode: 36
        ))
        NSApp.sendEvent(returnKey)
        XCTAssertFalse(controller.isShowingFailure)
        XCTAssertFalse(controller.surfaceView === surfaceBefore)
        XCTAssertNil(controller.exitAction)
        try waitForScreen { $0.contains("READY:") && !$0.contains("before the crash") }
    }

    /// Each session asks again which Docket runs, off the main thread, so a
    /// relaunch runs one installed since; a Docket that can no longer be found
    /// leaves the last one running.
    func testRelaunchRunsTheBinaryResolvedForThatSession() throws {
        let old = try writeFake(named: "old-docket", banner: "OLD")
        let new = try writeFake(named: "new-docket", banner: "NEW")
        let launcher = try XCTUnwrap(DocketLauncher.script())
        let statusFile = dir.appendingPathComponent("status")

        var installed: URL? = old
        var askedOnMain = false
        let binaries = DocketSessionBinaryStore()
        binaries.resolve = { _ in
            askedOnMain = askedOnMain || Thread.isMainThread
            guard let installed else { return .failure(.init(invalidOverride: nil, tried: [])) }
            return .success(.init(url: installed, source: .localBin))
        }
        binaries.readVersion = { path in
            askedOnMain = askedOnMain || Thread.isMainThread
            return DocketVersion.parse(path == new.path ? "docket version new" : "docket version old")
        }

        ghostty = Ghostty.App {
            var overrides = Ghostty.ConfigOverrides(
                command: DocketLauncher.shell,
                arguments: DocketLauncher.arguments(script: launcher, statusFile: statusFile),
                waitAfterCommand: true
            )
            if let binary = binaries.current {
                overrides.arguments.append(binary.path)
            }
            return Ghostty.Config(userConfig: nil, overrides: overrides)
        }
        let delegate = Delegate()
        ghostty.delegate = delegate
        self.delegate = delegate
        controller = TerminalWindowController(
            ghostty: ghostty, statusFile: statusFile,
            frameAutosaveName: nil, hidesApp: false
        )
        delegate.controller = controller
        controller.window.setFrameOrigin(NSPoint(x: -10_000, y: -10_000))
        var failures = 0
        controller.onWillStartSession = { [weak self] ready in
            binaries.refresh(searchPath: "") { notFound in
                XCTAssertTrue(Thread.isMainThread)
                failures += notFound == nil ? 0 : 1
                self?.ghostty.reloadConfig()
                ready()
            }
        }

        controller.show()
        XCTAssertNil(controller.surfaceView, "the session waits for the answer")
        XCTAssertFalse(controller.window.isVisible)
        try waitForScreen { $0.contains("OLD:") }
        XCTAssertTrue(controller.window.isVisible)
        XCTAssertEqual(binaries.current?.version?.line, "docket version old")

        installed = new
        controller.relaunch()
        try waitForScreen { $0.contains("NEW:") }
        XCTAssertEqual(binaries.current?.path, new.path)
        XCTAssertEqual(binaries.current?.version?.line, "docket version new")
        let newPID = try fakePID(after: "NEW:")

        installed = nil
        controller.relaunch()
        try waitForScreen { $0.contains("NEW:") }
        XCTAssertNotEqual(try fakePID(after: "NEW:"), newPID)
        XCTAssertEqual(binaries.current?.path, new.path)
        XCTAssertEqual(failures, 1)
        XCTAssertFalse(askedOnMain)
    }
}
