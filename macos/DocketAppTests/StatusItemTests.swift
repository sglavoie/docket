import AppKit
import Carbon
import XCTest
@testable import Docket

private final class FakeStatusDelegate: StatusItemDelegate {
    var isTerminalFrontmost = false
    var canRelaunchTerminal = true
    var isLaunchAtLoginEnabled = false
    var overdueSummary: String?
    var toggleHotKey: HotKeyCombo?
    var captureHotKey: HotKeyCombo?
    var calls: [String] = []
    func toggleTerminal() { calls.append("toggle") }
    func relaunchTerminal() { calls.append("relaunch") }
    func showQuickCapture(_ sender: Any?) { calls.append("capture") }
    func showPreferences(_ sender: Any?) { calls.append("preferences") }
    func showAbout(_ sender: Any?) { calls.append("about") }
    func showGuide(_ sender: Any?) { calls.append("guide") }
    func toggleLaunchAtLogin() { calls.append("login") }
}

final class StatusItemTests: XCTestCase {
    func testMenuOffersTheShellActionsAndTracksState() throws {
        let delegate = FakeStatusDelegate()
        let controller = StatusItemController(delegate: delegate)
        XCTAssertTrue(try XCTUnwrap(controller.statusItem.button?.image).isTemplate)

        controller.refreshMenu()
        let titles = controller.menu.items.filter { !$0.isSeparatorItem && !$0.isHidden }.map(\.title)
        XCTAssertEqual(titles, [
            "Show Docket", "Quick Capture…", "Relaunch Docket", "Settings…", "Launch at Login", "About Docket",
            "Docket Specification", "Quit Docket",
        ])
        XCTAssertEqual(controller.menu.items.last?.action, #selector(NSApplication.terminate(_:)))
        XCTAssertEqual(controller.menu.items.last?.keyEquivalent, "q")
        XCTAssertEqual(controller.menu.items.last?.keyEquivalentModifierMask, .command)
        XCTAssertEqual(controller.menu.item(withTitle: "Settings…")?.keyEquivalent, ",")

        delegate.isTerminalFrontmost = true
        delegate.isLaunchAtLoginEnabled = true
        delegate.canRelaunchTerminal = false
        controller.refreshMenu()
        XCTAssertNotNil(controller.menu.item(withTitle: "Hide Docket"))
        // Always offered: the panel itself says when Docket cannot take a capture.
        XCTAssertTrue(controller.menu.item(withTitle: "Quick Capture…")?.isEnabled ?? false)
        XCTAssertFalse(controller.menu.item(withTitle: "Relaunch Docket")?.isEnabled ?? true)
        XCTAssertEqual(controller.menu.item(withTitle: "Launch at Login")?.state, .on)

        for title in ["Hide Docket", "Quick Capture…", "Relaunch Docket", "Settings…", "Launch at Login", "About Docket", "Docket Specification"] {
            let item = try XCTUnwrap(controller.menu.item(withTitle: title))
            _ = (item.target as? NSObject)?.perform(item.action, with: item)
        }
        XCTAssertEqual(delegate.calls, ["toggle", "capture", "relaunch", "preferences", "login", "about", "guide"])
    }

    /// The icon is named Docket, carries the overdue count as its value, and
    /// says what its clicks do.
    func testStatusButtonIsLabeledForVoiceOver() throws {
        let delegate = FakeStatusDelegate()
        let controller = StatusItemController(delegate: delegate)
        let button = try XCTUnwrap(controller.statusItem.button)
        XCTAssertEqual(button.accessibilityLabel(), "Docket")
        XCTAssertEqual(button.accessibilityHelp(), "Click to show or hide Docket; Control-click for the menu")
        XCTAssertNil(button.accessibilityValue())

        delegate.overdueSummary = "2 overdue"
        controller.refreshMenu()
        XCTAssertEqual(button.accessibilityLabel(), "Docket")
        XCTAssertEqual(button.accessibilityValue() as? String, "2 overdue")

        delegate.overdueSummary = nil
        controller.refreshSummary()
        XCTAssertNil(button.accessibilityValue())
    }

    func testMenuShowsTheLiveShortcuts() throws {
        let delegate = FakeStatusDelegate()
        let controller = StatusItemController(delegate: delegate)
        controller.refreshMenu()
        let toggle = try XCTUnwrap(controller.menu.item(withTitle: "Show Docket"))
        let capture = try XCTUnwrap(controller.menu.item(withTitle: "Quick Capture…"))
        XCTAssertEqual([toggle.keyEquivalent, capture.keyEquivalent], ["", ""])

        delegate.toggleHotKey = HotKeyPreference.docket.default
        delegate.captureHotKey = HotKeyCombo(string: "opt+space")
        controller.refreshMenu()
        XCTAssertEqual(toggle.keyEquivalent, "t")
        XCTAssertEqual(toggle.keyEquivalentModifierMask, [.control, .option, .command])
        XCTAssertEqual(capture.keyEquivalent, " ")
        XCTAssertEqual(capture.keyEquivalentModifierMask, [.option])

        delegate.toggleHotKey = nil
        controller.refreshMenu()
        XCTAssertEqual(toggle.keyEquivalent, "")
    }

    /// With no Dock icon the overdue count sits beside the menu-bar icon,
    /// and goes when it reaches zero.
    func testTheCountShowsBesideTheIcon() throws {
        let controller = StatusItemController(delegate: FakeStatusDelegate())
        XCTAssertNil(controller.shownCount)
        controller.showCount("3")
        XCTAssertEqual(controller.shownCount, "3")
        XCTAssertEqual(controller.statusItem.length, NSStatusItem.variableLength)
        XCTAssertEqual(controller.statusItem.button?.imagePosition, .imageLeading)
        XCTAssertNotNil(controller.statusItem.button?.image)
        controller.showCount(nil)
        XCTAssertNil(controller.shownCount)
        XCTAssertEqual(controller.statusItem.length, NSStatusItem.squareLength)
    }

    /// The row in hand, as Docket names it in the terminal's title, sits
    /// beside the menu-bar icon, before any count.
    func testTheRowInHandShowsBesideTheIcon() throws {
        XCTAssertEqual(StatusItemController.doing(inTitle: "Docket · doing Draft report 25m · today 3"), "Draft report 25m")
        XCTAssertEqual(StatusItemController.doing(inTitle: "Docket · 2 doing · inbox 1"), "2 doing")
        XCTAssertNil(StatusItemController.doing(inTitle: "Docket · today 3"))
        XCTAssertNil(StatusItemController.doing(inTitle: "Docket"))
        let long = StatusItemController.doing(inTitle: "Docket · doing " + String(repeating: "a", count: 40))
        XCTAssertEqual(long?.count, StatusItemController.doingWidth)
        XCTAssertEqual(long?.last, "…")

        let controller = StatusItemController(delegate: FakeStatusDelegate())
        controller.showDoing("Draft report 25m")
        controller.showCount("3")
        XCTAssertEqual(controller.statusItem.button?.title, "Draft report 25m · 3")
        XCTAssertEqual(controller.shownCount, "3")
        controller.showDoing(nil)
        XCTAssertEqual(controller.statusItem.button?.title, "3")
        controller.showCount(nil)
        XCTAssertEqual(controller.statusItem.length, NSStatusItem.squareLength)
    }

    /// Past its estimate, as the title says in a part of its own, the row in
    /// hand is drawn in orange and the count beside it is not.
    func testTheRowInHandPastItsEstimateIsOrange() throws {
        let past = "Docket · doing Draft report 45m · past est 30m · today 3"
        XCTAssertTrue(StatusItemController.pastEstimate(inTitle: past))
        XCTAssertEqual(StatusItemController.doing(inTitle: past), "Draft report 45m")
        XCTAssertFalse(StatusItemController.pastEstimate(inTitle: "Docket · doing Draft report 25m · today 3"))
        XCTAssertFalse(StatusItemController.pastEstimate(inTitle: "Docket · doing Go past est 30m"))

        let controller = StatusItemController(delegate: FakeStatusDelegate())
        controller.showDoing("Draft report 45m", pastEstimate: true)
        controller.showCount("3")
        let title = try XCTUnwrap(controller.statusItem.button?.attributedTitle)
        XCTAssertEqual(title.string, "Draft report 45m · 3")
        XCTAssertEqual(title.attribute(.foregroundColor, at: 0, effectiveRange: nil) as? NSColor, .systemOrange)
        XCTAssertEqual(title.attribute(.foregroundColor, at: title.length - 1, effectiveRange: nil) as? NSColor, .labelColor)
        controller.showDoing("Draft report 5m")
        XCTAssertFalse(controller.shownPastEstimate)
        XCTAssertNotEqual(
            controller.statusItem.button?.attributedTitle.attribute(.foregroundColor, at: 0, effectiveRange: nil) as? NSColor,
            .systemOrange)
        controller.showDoing(nil, pastEstimate: true)
        XCTAssertFalse(controller.shownPastEstimate)
    }

    /// The title bar takes a share of the project's colour, and none
    /// without one.
    func testTheTitleBarTakesTheProjectsTint() throws {
        let ground = NSColor(srgbRed: 0, green: 0, blue: 0, alpha: 1)
        XCTAssertEqual(TerminalWindowController.tinted(ground, toward: nil), ground)
        let red = NSColor(srgbRed: 1, green: 0, blue: 0, alpha: 1)
        let tinted = try XCTUnwrap(TerminalWindowController.tinted(ground, toward: red).usingColorSpace(.sRGB))
        XCTAssertEqual(tinted.redComponent, TerminalWindowController.tintShare, accuracy: 0.01)
        XCTAssertEqual(tinted.greenComponent, 0, accuracy: 0.01)
    }

    func testTheBadgeGoesWhereThereIsAnIconForIt() {
        XCTAssertEqual(DocketBadgePlacement(policy: .dockAndMenuBar, enabled: true, count: 2),
                       DocketBadgePlacement(dock: "2", statusItem: nil))
        XCTAssertEqual(DocketBadgePlacement(policy: .dockOnly, enabled: true, count: 2),
                       DocketBadgePlacement(dock: "2", statusItem: nil))
        XCTAssertEqual(DocketBadgePlacement(policy: .menuBarOnly, enabled: true, count: 2),
                       DocketBadgePlacement(dock: nil, statusItem: "2"))
        for policy in DocketActivationPolicy.allCases {
            XCTAssertEqual(DocketBadgePlacement(policy: policy, enabled: false, count: 2),
                           DocketBadgePlacement(dock: nil, statusItem: nil), "turned off")
            XCTAssertEqual(DocketBadgePlacement(policy: policy, enabled: true, count: 0),
                           DocketBadgePlacement(dock: nil, statusItem: nil), "nothing overdue")
            XCTAssertEqual(DocketBadgePlacement(policy: policy, enabled: true, count: nil),
                           DocketBadgePlacement(dock: nil, statusItem: nil), "count unknown")
        }
    }

    /// The Dock menu carries the status menu's commands: the overdue line,
    /// Show/Hide, Quick Capture…, and Relaunch Docket.
    func testTheDockMenuOffersTheOverdueLineAndTheShellActions() throws {
        let target = NSObject()
        func titles(_ menu: NSMenu) -> [String] { menu.items.map { $0.isSeparatorItem ? "-" : $0.title } }

        let empty = AppDelegate.dockMenu(overdue: nil, terminalFrontmost: false, canRelaunch: true, target: target)
        XCTAssertEqual(titles(empty), ["Show Docket", "Quick Capture…", "Relaunch Docket"])
        XCTAssertTrue(empty.item(withTitle: "Relaunch Docket")?.isEnabled ?? false)

        let menu = AppDelegate.dockMenu(overdue: "3 overdue", terminalFrontmost: true, canRelaunch: false, target: target)
        XCTAssertEqual(titles(menu), ["3 overdue", "-", "Hide Docket", "Quick Capture…", "Relaunch Docket"])
        XCTAssertFalse(menu.items[0].isEnabled, "the overdue line is a label")
        XCTAssertTrue(menu.items.dropFirst(2).allSatisfy { $0.target === target })
        XCTAssertFalse(menu.item(withTitle: "Relaunch Docket")?.isEnabled ?? true)
        XCTAssertEqual(menu.item(withTitle: "Hide Docket")?.action, #selector(AppDelegate.toggleFromMenu(_:)))
        XCTAssertEqual(menu.item(withTitle: "Quick Capture…")?.action, #selector(AppDelegate.showQuickCapture(_:)))
    }

    func testRightAndControlClicksOpenTheMenu() throws {
        func mouse(_ type: NSEvent.EventType, _ flags: NSEvent.ModifierFlags = []) -> NSEvent? {
            NSEvent.mouseEvent(with: type, location: .zero, modifierFlags: flags, timestamp: 0,
                               windowNumber: 0, context: nil, eventNumber: 0, clickCount: 1, pressure: 0)
        }
        XCTAssertFalse(StatusItemController.opensMenu(mouse(.leftMouseUp)))
        XCTAssertTrue(StatusItemController.opensMenu(mouse(.rightMouseUp)))
        XCTAssertTrue(StatusItemController.opensMenu(mouse(.leftMouseUp, .control)))
    }
}
