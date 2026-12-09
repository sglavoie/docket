import AppKit
import GhosttyKit
import XCTest
@testable import Docket

extension TerminalWindowControllerTests {
    /// A relaunch asked for while a start is still waiting replaces it: one
    /// session begins, not two.
    func testASupersededStartBeginsNothing() throws {
        try start()
        var waiting: [() -> Void] = []
        controller.onWillStartSession = { waiting.append($0) }
        controller.relaunch()
        controller.relaunch()
        XCTAssertEqual(waiting.count, 2)
        waiting[0]()
        XCTAssertNil(controller.surfaceView)
        waiting[1]()
        let surface = try XCTUnwrap(controller.surfaceView)
        waiting[1]()
        XCTAssertTrue(controller.surfaceView === surface)
        try waitForScreen { $0.contains("READY:") }
    }

    /// Closing the window while a relaunch is still being prepared stands:
    /// the session begins hidden, and the next show brings it forward.
    func testHideWhileSessionPreparationIsPendingDoesNotPresentOnReady() throws {
        try start()
        var waiting: [() -> Void] = []
        controller.onWillStartSession = { waiting.append($0) }
        controller.relaunch()
        XCTAssertEqual(waiting.count, 1)
        XCTAssertFalse(controller.windowShouldClose(controller.window))
        XCTAssertFalse(controller.window.isVisible)

        waiting[0]()
        let surface = try XCTUnwrap(controller.surfaceView)
        XCTAssertFalse(controller.window.isVisible)
        try waitForScreen { $0.contains("READY:") }
        XCTAssertFalse(controller.window.isVisible)

        controller.show()
        XCTAssertTrue(controller.window.isVisible)
        XCTAssertTrue(controller.surfaceView === surface)
        XCTAssertEqual(waiting.count, 1)
        type("after the hide")
        try waitForScreen { $0.contains("GOT:after the hide:") }

        // A show asked for again while the next start waits wins over the hide.
        controller.relaunch()
        controller.hide()
        controller.show()
        XCTAssertFalse(controller.window.isVisible)
        waiting[1]()
        XCTAssertTrue(controller.window.isVisible)
    }

    /// A crash while the window is hidden leaves it hidden: the app is told
    /// once, and the banner is waiting at the next show.
    func testAFailureWhileHiddenStaysHiddenUntilTheNextShow() throws {
        try start()
        var announced: [String] = []
        controller.onHiddenFailure = { announced.append($0) }
        XCTAssertFalse(controller.windowShouldClose(controller.window))
        XCTAssertFalse(controller.window.isVisible)

        type("exit 3")
        try wait("the failure banner") { controller.isShowingFailure }
        XCTAssertFalse(controller.window.isVisible)
        XCTAssertEqual(announced, ["Docket exited with status 3."])
        let banner = try XCTUnwrap(controller.failureBanner)
        XCTAssertEqual(banner.accessibilityLabel(), "Docket stopped")
        XCTAssertEqual(banner.accessibilityHelp(), "Docket exited with status 3.")

        controller.show()
        XCTAssertTrue(controller.window.isVisible)
        XCTAssertTrue(controller.isShowingFailure)
        XCTAssertEqual(announced.count, 1)
    }

    /// A failure with the window on screen shows the banner and says nothing else.
    func testAFailureWhileShownAnnouncesNothing() throws {
        try start()
        var announced: [String] = []
        controller.onHiddenFailure = { announced.append($0) }
        type("exit 3")
        try wait("the failure banner") { controller.isShowingFailure }
        XCTAssertTrue(controller.window.isVisible)
        XCTAssertEqual(announced, [])
    }

    /// Hiding the terminal with Settings open leaves the app shown, so the
    /// Settings window stays where it was.
    func testHidingWithAnotherDocketWindowOpenKeepsTheAppShown() throws {
        try start(hidesApp: true)
        var hides = 0
        controller.hideApp = { hides += 1 }

        let settings = NSWindow(
            contentRect: NSRect(x: -10_000, y: -10_000, width: 200, height: 100),
            styleMask: [.titled, .closable], backing: .buffered, defer: false
        )
        settings.isReleasedWhenClosed = false
        settings.orderFront(nil)
        defer { settings.orderOut(nil) }

        controller.hide()
        XCTAssertFalse(controller.window.isVisible)
        XCTAssertEqual(hides, 0)

        settings.orderOut(nil)
        controller.show()
        controller.hide()
        XCTAssertFalse(controller.window.isVisible)
        XCTAssertEqual(hides, 1)
    }

    /// The window resizes freely, so zoomed it fills the screen, but never below
    /// 80×24 cells, a floor that follows the cell size when the font zooms.
    func testTheWindowHasAnEightyByTwentyFourFloor() throws {
        try start()
        let surfaceView = try XCTUnwrap(controller.surfaceView)
        let cell = surfaceView.cellSize
        XCTAssertGreaterThan(cell.width, 0)
        XCTAssertEqual(controller.window.contentResizeIncrements, NSSize(width: 1, height: 1))
        XCTAssertEqual(controller.window.contentMinSize, NSSize(width: cell.width * 80, height: cell.height * 24))
        // Summoned onto the Space in use, and still able to go full screen.
        XCTAssertTrue(controller.window.collectionBehavior.contains(.moveToActiveSpace))
        XCTAssertTrue(controller.window.collectionBehavior.contains(.fullScreenPrimary))
        XCTAssertFalse(controller.restoresFullScreen)

        let action = "increase_font_size:4"
        XCTAssertTrue(ghostty_surface_binding_action(surfaceView.surface, action, UInt(action.utf8.count)))
        try wait("the cell size to grow") { controller.window.contentMinSize.width > cell.width * 80 }
        let bigger = surfaceView.cellSize
        XCTAssertEqual(controller.window.contentMinSize, TerminalWindowController.minimumContentSize(cell: bigger))
    }

    func testFullScreenIntentSurvivesRepeatedHideAndRapidShow() throws {
        try start()
        var fullScreen = true
        var toggles = 0
        controller.isFullScreen = { fullScreen }
        controller.toggleFullScreen = { toggles += 1 }
        let exited = Notification(name: NSWindow.didExitFullScreenNotification)
        controller.hide()
        controller.hide()
        XCTAssertEqual(toggles, 1, "hiding twice must not reverse the transition")
        fullScreen = false
        controller.windowDidExitFullScreen(exited)
        XCTAssertFalse(controller.window.isVisible)
        controller.hide()
        XCTAssertTrue(controller.restoresFullScreen)
        controller.show()
        XCTAssertEqual(toggles, 2)
        fullScreen = true
        controller.windowDidEnterFullScreen(Notification(name: NSWindow.didEnterFullScreenNotification))
        controller.hide()
        controller.show()
        fullScreen = false
        controller.windowDidExitFullScreen(exited)
        XCTAssertTrue(controller.window.isVisible)
        XCTAssertEqual(toggles, 4, "show during exit returns to full screen after exit")
    }

    func testHiddenDuringFullScreenEntryWaitsForBothTransitions() throws {
        try start()
        var fullScreen = false
        var toggles = 0
        controller.isFullScreen = { fullScreen }
        controller.toggleFullScreen = { toggles += 1 }
        controller.windowWillEnterFullScreen(Notification(name: NSWindow.willEnterFullScreenNotification))
        controller.hide()
        XCTAssertEqual(toggles, 0)
        fullScreen = true
        controller.windowDidEnterFullScreen(Notification(name: NSWindow.didEnterFullScreenNotification))
        XCTAssertEqual(toggles, 1)
        fullScreen = false
        controller.windowDidExitFullScreen(Notification(name: NSWindow.didExitFullScreenNotification))
        XCTAssertFalse(controller.window.isVisible)
        XCTAssertTrue(controller.restoresFullScreen)
    }

    func testMissingDisplayFrameFitsTheRemainingScreen() {
        let visible = NSRect(x: -1440, y: 24, width: 1440, height: 876)
        let fitted = TerminalWindowController.frame(NSRect(x: 3000, y: -500, width: 1800, height: 1100), fitting: visible)
        XCTAssertEqual(fitted, visible)
        let small = TerminalWindowController.frame(NSRect(x: 3000, y: -500, width: 800, height: 600), fitting: visible)
        XCTAssertTrue(visible.contains(small))
        XCTAssertEqual(small.size, NSSize(width: 800, height: 600))
    }

    func testNavigationNoticeKeepsTheSessionAndFocus() throws {
        try start()
        let surface = controller.surfaceView
        let responder = controller.window.firstResponder
        controller.showNotice("Close search in Docket, then try opening Today again.")
        XCTAssertEqual(controller.notice?.stringValue, "Close search in Docket, then try opening Today again.")
        XCTAssertTrue(controller.surfaceView === surface)
        XCTAssertTrue(controller.window.firstResponder === responder)
    }

    func testOnlyAPlainReturnOrEnterRelaunches() {
        XCTAssertTrue(TerminalWindowController.isRelaunchKey("\r", []))
        XCTAssertTrue(TerminalWindowController.isRelaunchKey("\u{3}", [.numericPad, .function]))
        XCTAssertFalse(TerminalWindowController.isRelaunchKey("\r", [.command]))
        XCTAssertFalse(TerminalWindowController.isRelaunchKey("q", []))
    }

    func testKillingDocketShowsTheRelaunchAffordance() throws {
        try start()
        kill(try fakePID(), SIGKILL)
        try wait("the failure banner") { controller.isShowingFailure }
        guard case .showFailure(let summary) = controller.exitAction else {
            return XCTFail("expected a failure, got \(String(describing: controller.exitAction))")
        }
        XCTAssertTrue(summary.contains("signal 9"), summary)
    }
}
