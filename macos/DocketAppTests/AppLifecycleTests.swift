import AppKit
import GhosttyKit
import XCTest
@testable import Docket

final class ExitPolicyTests: XCTestCase {
    func testShellStatusSplitsExitCodesFromSignals() {
        XCTAssertEqual(DocketExitStatus(shellStatus: 0), .exited(0))
        XCTAssertEqual(DocketExitStatus(shellStatus: 2), .exited(2))
        XCTAssertEqual(DocketExitStatus(shellStatus: 128), .exited(128))
        XCTAssertEqual(DocketExitStatus(shellStatus: 137), .signaled(9))
        XCTAssertEqual(DocketExitStatus(shellStatus: 129), .signaled(1))
        XCTAssertEqual(DocketExitStatus(shellStatus: nil), .unknown)
        XCTAssertEqual(DocketExitStatus(shellStatus: 300), .unknown)
        XCTAssertEqual(DocketExitStatus(shellStatus: -1), .unknown)
    }

    func testStatusFileIsReadTrimmedAndMissingIsUnknown() throws {
        let url = FileManager.default.temporaryDirectory.appendingPathComponent("tt-status-\(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: url) }
        XCTAssertEqual(DocketExitStatus(contentsOf: url), .unknown)
        try "3\n".write(to: url, atomically: true, encoding: .utf8)
        XCTAssertEqual(DocketExitStatus(contentsOf: url), .exited(3))
        try "garbage".write(to: url, atomically: true, encoding: .utf8)
        XCTAssertEqual(DocketExitStatus(contentsOf: url), .unknown)
    }

    func testCleanExitHidesAndEveryFailureStaysOnScreen() {
        XCTAssertEqual(DocketExitAction.action(for: .exited(0)), .hideAndRelaunchOnShow)
        XCTAssertEqual(DocketExitAction.action(for: .exited(1)), .showFailure("Docket exited with status 1."))
        XCTAssertEqual(DocketExitAction.action(for: .unknown), .showFailure(DocketExitStatus.unknown.summary))
        guard case .showFailure(let summary) = DocketExitAction.action(for: .signaled(9)) else {
            return XCTFail("a signal is a failure")
        }
        XCTAssertTrue(summary.hasPrefix("Docket was terminated by signal 9 (Killed"), summary)
    }
}

final class MainMenuTests: XCTestCase {
    private func titles(_ menu: NSMenu?) -> [String] {
        (menu?.items ?? []).filter { !$0.isSeparatorItem && !$0.isHidden }.map(\.title)
    }

    private func submenu(_ main: NSMenu, _ title: String) -> NSMenu? {
        main.items.first { $0.submenu?.title == title }?.submenu
    }

    func testAppMenuAndTheStandardEditMenu() {
        let main = MainMenu.make()
        let app = titles(main.items.first?.submenu)
        for title in ["About Docket", "Settings…", "Relaunch Docket", "Hide Docket", "Quit Docket"] {
            XCTAssertTrue(app.contains(title), "\(title) missing from \(app)")
        }
        XCTAssertEqual(titles(submenu(main, "Edit")), ["Undo", "Redo", "Cut", "Copy", "Paste", "Select All"])
        XCTAssertEqual(main.items.compactMap { $0.submenu?.title }, ["", "Edit", "View", "Window", "Help"])
    }

    /// The zoom keys Ghostty already answers are named, so they can be found.
    func testViewMenuNamesTheZoomKeys() throws {
        let view = try XCTUnwrap(submenu(MainMenu.make(), "View"))
        XCTAssertEqual(titles(view), ["Actual Size", "Zoom In", "Zoom Out", "Enter Full Screen"])
        let items = view.items.filter { !$0.isSeparatorItem }
        XCTAssertEqual(items.map(\.keyEquivalent), ["0", "=", "-", "f"])
        XCTAssertEqual(items.map(\.action), [
            #selector(Ghostty.SurfaceView.resetZoom(_:)),
            #selector(Ghostty.SurfaceView.zoomIn(_:)),
            #selector(Ghostty.SurfaceView.zoomOut(_:)),
            #selector(NSWindow.toggleFullScreen(_:)),
        ])
        XCTAssertEqual(items.last?.keyEquivalentModifierMask, [.control, .command])
    }

    func testWindowMenuHasTheStandardItems() throws {
        let window = try XCTUnwrap(submenu(MainMenu.make(), "Window"))
        XCTAssertEqual(titles(window), ["Minimize", "Zoom", "Close", "Bring All to Front"])
        XCTAssertEqual(window.item(withTitle: "Zoom")?.action, #selector(NSWindow.performZoom(_:)))
        XCTAssertEqual(window.item(withTitle: "Bring All to Front")?.action,
                       #selector(NSApplication.arrangeInFront(_:)))
    }

    /// Quick Capture shows the live global shortcut, and none once it is off.
    func testQuickCaptureShowsItsGlobalShortcut() throws {
        let combo = try XCTUnwrap(HotKeyCombo(string: "ctrl+opt+cmd+a"))
        let main = MainMenu.make(captureHotKey: combo)
        let capture = try XCTUnwrap(main.items.first?.submenu?.item(withTitle: "Quick Capture…"))
        XCTAssertEqual(capture.keyEquivalent, "a")
        XCTAssertEqual(capture.keyEquivalentModifierMask, [.control, .option, .command])

        MainMenu.showCaptureHotKey(try XCTUnwrap(HotKeyCombo(string: "shift+cmd+f5")), in: main)
        XCTAssertEqual(capture.keyEquivalent, String(UnicodeScalar(UInt32(NSF5FunctionKey))!))
        XCTAssertEqual(capture.keyEquivalentModifierMask, [.shift, .command])

        MainMenu.showCaptureHotKey(nil, in: main)
        XCTAssertEqual(capture.keyEquivalent, "")
        XCTAssertEqual(MainMenu.make().items.first?.submenu?.item(withTitle: "Quick Capture…")?.keyEquivalent, "")
    }

    func testHelpMenuOpensTheSpecificationAndTheIssues() throws {
        let help = try XCTUnwrap(submenu(MainMenu.make(), "Help"))
        XCTAssertEqual(titles(help), ["Docket Specification", "Report an Issue…"])
        XCTAssertEqual(help.item(withTitle: "Docket Specification")?.action, MainMenu.showGuide)
        XCTAssertEqual(help.item(withTitle: "Report an Issue…")?.action, MainMenu.reportIssue)
        XCTAssertEqual(MainMenu.guideURL.absoluteString, "https://github.com/sglavoie/docket/blob/main/SPEC.md")
        XCTAssertEqual(MainMenu.issuesURL.absoluteString, "https://github.com/sglavoie/docket/issues")
    }

    /// Undo, Redo, and Cut are text-field edits: the terminal keeps their
    /// keys for Docket's own, while Copy, Paste, and Select All stay the menu's.
    func testTextOnlyEditsLeaveTheirKeysToTheTerminal() throws {
        let edit = try XCTUnwrap(submenu(MainMenu.make(), "Edit"))
        let undo = try XCTUnwrap(edit.item(withTitle: "Undo"))
        let redo = try XCTUnwrap(edit.item(withTitle: "Redo"))
        let cut = try XCTUnwrap(edit.item(withTitle: "Cut"))
        XCTAssertNil(undo.target)
        XCTAssertEqual([undo.action, redo.action, cut.action], [MainMenu.undo, MainMenu.redo, MainMenu.cut])
        XCTAssertEqual(MainMenu.textOnlyEditActions, [MainMenu.undo, MainMenu.redo, MainMenu.cut])
        XCTAssertTrue(MainMenu.terminalEditActions.isEmpty)

        let main = MainMenu.make()
        XCTAssertTrue(MainMenu.isTextOnlyEdit(MainMenu.item(in: main, key: "z", modifiers: .command)))
        XCTAssertTrue(MainMenu.isTextOnlyEdit(MainMenu.item(in: main, key: "z", modifiers: [.shift, .command])))
        XCTAssertTrue(MainMenu.isTextOnlyEdit(MainMenu.item(in: main, key: "x", modifiers: .command)))
        for key in ["c", "v", "a", "q"] {
            let item = MainMenu.item(in: main, key: key, modifiers: .command)
            XCTAssertNotNil(item, key)
            XCTAssertFalse(MainMenu.isTextOnlyEdit(item), key)
        }
        XCTAssertFalse(MainMenu.isTextOnlyEdit(nil))

        // Fields answer them natively; the terminal surface never does.
        XCTAssertTrue(NSTextView.instancesRespond(to: MainMenu.cut))
        XCTAssertTrue(NSWindow.instancesRespond(to: MainMenu.undo))
        XCTAssertTrue(NSWindow.instancesRespond(to: MainMenu.redo))
        for action in MainMenu.textOnlyEditActions {
            XCTAssertFalse(Ghostty.SurfaceView.instancesRespond(to: action), NSStringFromSelector(action))
        }
    }

    func testAboutCreditsNameTheGhosttyVersionAndNotice() {
        XCTAssertFalse(Ghostty.versionDescription.hasPrefix("unknown"), Ghostty.versionDescription)
        let credits = MainMenu.aboutCredits(
            docketVersion: nil, ghosttyVersion: Ghostty.versionDescription, notice: "MIT License"
        ).string
        XCTAssertTrue(credits.contains("Ghostty \(Ghostty.versionDescription)"))
        XCTAssertTrue(credits.contains("MIT License"))
        XCTAssertTrue(credits.hasPrefix("Docket: version unknown\n"), credits)
    }

    func testAboutCreditsLeadWithTheRunningDocketVersion() {
        let line = "docket version 1.2.3 (commit: abc, built: 2026-10-14T00:00:00Z)"
        let credits = MainMenu.aboutCredits(docketVersion: line, ghosttyVersion: "1.0", notice: nil).string
        XCTAssertTrue(credits.hasPrefix("Docket: \(line)\nTerminal engine: Ghostty 1.0"), credits)
    }

    func testTheBundleShipsTheLauncherAndNotice() throws {
        let launcher = try XCTUnwrap(Bundle.main.url(forResource: "docket-launch", withExtension: nil))
        XCTAssertTrue(FileManager.default.isExecutableFile(atPath: launcher.path))
        let notice = try XCTUnwrap(Bundle.main.url(forResource: "NOTICE-ghostty", withExtension: nil))
        XCTAssertTrue(try String(contentsOf: notice, encoding: .utf8).contains("MIT License"))
    }
}

final class LaunchErrorTests: XCTestCase {
    private func buttons(in view: NSView) -> [NSButton] {
        (view as? NSButton).map { [$0] } ?? view.subviews.flatMap(buttons(in:))
    }

    func testTheWindowOffersSettingsTryAgainAndQuit() throws {
        var calls: [String] = []
        let window = LaunchErrorWindow.make(
            title: "Docket could not be found.",
            message: "Looked in: …",
            openSettings: { calls.append("settings") },
            tryAgain: { calls.append("retry") }
        )
        let all = buttons(in: try XCTUnwrap(window.contentView))
        XCTAssertEqual(all.map(\.title), ["Open Settings…", "Try Again", "Quit"])
        XCTAssertEqual(all.first { $0.keyEquivalent == "\r" }?.title, "Try Again")
        all[0].performClick(nil)
        all[1].performClick(nil)
        XCTAssertEqual(calls, ["settings", "retry"])
        XCTAssertEqual(all[2].action, #selector(NSApplication.terminate(_:)))
    }

    /// A failure a retry cannot fix offers none, and Return opens Settings:
    /// it never quits.
    func testWithoutARetryReturnOpensSettings() throws {
        let window = LaunchErrorWindow.make(title: "The terminal could not start.", message: "", openSettings: {})
        let all = buttons(in: try XCTUnwrap(window.contentView))
        XCTAssertEqual(all.map(\.title), ["Open Settings…", "Quit"])
        XCTAssertEqual(all.filter { $0.keyEquivalent == "\r" }.map(\.title), ["Open Settings…"])
    }

    /// The launch errors speak to the user: the config file is named, and
    /// what Ghostty said about it listed, rather than "see the log".
    func testTerminalFailuresNameTheConfigAndItsProblems() {
        let none = AppDelegate.terminalStartFailureMessage(configPath: "~/.config/docket-app/ghostty.conf", diagnostics: [])
        XCTAssertTrue(none.contains("~/.config/docket-app/ghostty.conf"), none)
        XCTAssertFalse(none.lowercased().contains("log"), none)
        let one = AppDelegate.terminalStartFailureMessage(
            configPath: "~/c.conf", diagnostics: ["unknown field: fnot-size"]
        )
        XCTAssertTrue(one.contains("has 1 problem; fix it"), one)
        XCTAssertTrue(one.hasSuffix("\n\n• unknown field: fnot-size"), one)
        let two = AppDelegate.terminalStartFailureMessage(configPath: "~/c.conf", diagnostics: ["a", "b"])
        XCTAssertTrue(two.contains("has 2 problems; fix them"), two)
        XCTAssertTrue(two.hasSuffix("• a\n• b"), two)
        XCTAssertFalse(AppDelegate.engineInitFailureMessage.contains("ghostty_init"))
    }

    /// With no terminal, a Dock click or switching to Docket.app brings the
    /// launch error back rather than nothing.
    func testReopeningWithoutATerminalShowsTheLaunchError() throws {
        let delegate = AppDelegate()
        XCTAssertNil(delegate.terminal)
        delegate.showLaunchError(title: "Docket could not be found.", message: "", tryAgain: {})
        let window = try XCTUnwrap(delegate.launchErrorWindow)
        defer { window.orderOut(nil) }
        XCTAssertTrue(window.isVisible)

        window.orderOut(nil)
        XCTAssertFalse(delegate.applicationShouldHandleReopen(NSApp, hasVisibleWindows: false))
        XCTAssertTrue(window.isVisible)

        window.orderOut(nil)
        delegate.applicationDidBecomeActive(Notification(name: NSApplication.didBecomeActiveNotification))
        XCTAssertTrue(window.isVisible)

        delegate.showLaunchError(title: "Docket could not be found.", message: "again")
        XCTAssertFalse(window.isVisible, "a second error replaces the first")
        delegate.launchErrorWindow?.orderOut(nil)
    }
}
