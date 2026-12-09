import AppKit
import Carbon
import XCTest
@testable import Docket

final class HotKeyComboTests: XCTestCase {
    func testEveryKeyAndModifierSetRoundTripsThroughItsString() {
        let modifierBits = [controlKey, optionKey, shiftKey, cmdKey].map(UInt32.init)
        for keyCode in HotKeyCombo.keys.keys {
            for mask in 0..<(1 << modifierBits.count) {
                let modifiers = modifierBits.enumerated()
                    .filter { mask & (1 << $0.offset) != 0 }
                    .reduce(UInt32(0)) { $0 | $1.element }
                guard let combo = HotKeyCombo(keyCode: keyCode, modifiers: modifiers) else { continue }
                XCTAssertEqual(HotKeyCombo(string: combo.string), combo, combo.string)
                XCTAssertEqual(combo.keyCode, keyCode)
                XCTAssertEqual(combo.modifiers, modifiers)
            }
        }
    }

    func testStringsParseToCarbonKeyCodesAndModifiers() throws {
        let combo = try XCTUnwrap(HotKeyCombo(string: "ctrl+opt+cmd+t"))
        XCTAssertEqual(combo.keyCode, UInt32(kVK_ANSI_T))
        XCTAssertEqual(combo.modifiers, UInt32(controlKey | optionKey | cmdKey))
        XCTAssertEqual(combo.displayString, "⌃⌥⌘T")

        // Aliases, case, spacing, and order all land on the canonical form.
        XCTAssertEqual(HotKeyCombo(string: "Command + Shift + Space")?.string, "shift+cmd+space")
        XCTAssertEqual(HotKeyCombo(string: "cmd+alt+control+f5")?.string, "ctrl+opt+cmd+f5")
        XCTAssertEqual(HotKeyCombo(string: "cmd+minus")?.displayString, "⌘-")
        XCTAssertEqual(HotKeyCombo(string: "f13")?.keyCode, UInt32(kVK_F13))
    }

    func testCombosThatWouldSwallowTypingOrDoNotParseAreRefused() {
        for bad in ["", "t", "shift+t", "cmd+", "+t", "cmd+cmd+t", "hyper+t", "cmd+t+x", "cmd+nosuchkey", "cmd++"] {
            XCTAssertNil(HotKeyCombo(string: bad), bad)
        }
        XCTAssertNil(HotKeyCombo(keyCode: 0xFF, modifiers: UInt32(cmdKey)))
        XCTAssertNotNil(HotKeyCombo(string: "shift+f1"))
    }

    func testRecordedEventsCarryTheirModifiers() throws {
        let event = try XCTUnwrap(NSEvent.keyEvent(
            with: .keyDown, location: .zero, modifierFlags: [.command, .option, .capsLock],
            timestamp: 0, windowNumber: 0, context: nil, characters: "k",
            charactersIgnoringModifiers: "k", isARepeat: false, keyCode: UInt16(kVK_ANSI_K)
        ))
        XCTAssertEqual(HotKeyCombo(event: event)?.string, "opt+cmd+k")
    }
}


final class TerminalToggleTests: XCTestCase {
    func testHidesOnlyWhenTheWindowIsAlreadyInFront() {
        XCTAssertEqual(TerminalToggle.action(appIsActive: true, windowIsVisible: true, windowIsKey: true), .hide)
        XCTAssertEqual(TerminalToggle.action(appIsActive: false, windowIsVisible: true, windowIsKey: true), .show)
        XCTAssertEqual(TerminalToggle.action(appIsActive: true, windowIsVisible: false, windowIsKey: false), .show)
        // Preferences in front: the shortcut brings Docket forward rather than hiding.
        XCTAssertEqual(TerminalToggle.action(appIsActive: true, windowIsVisible: true, windowIsKey: false), .show)
    }
}

final class HotKeyCenterTests: XCTestCase {
    func testRegistersReplacesAndTurnsOff() throws {
        let center = HotKeyCenter()
        let first = try XCTUnwrap(HotKeyCombo(string: "ctrl+opt+shift+cmd+f19"))
        let second = try XCTUnwrap(HotKeyCombo(string: "ctrl+opt+shift+cmd+f18"))
        XCTAssertEqual(center.register(first), .registered(first))
        XCTAssertNil(center.registration.problem)
        XCTAssertEqual(center.register(second), .registered(second))
        XCTAssertEqual(center.register(nil), .none)
        center.unregister()
        XCTAssertEqual(center.registration, .none)
    }

    /// A press arrives as a Carbon event naming the registration; only the
    /// center that owns that ID answers it.
    func testAPressReachesOnlyItsOwnCenter() throws {
        let center = HotKeyCenter()
        let other = HotKeyCenter()
        var presses: [String] = []
        center.onPress = { presses.append("center") }
        other.onPress = { presses.append("other") }

        var eventRef: EventRef?
        XCTAssertEqual(CreateEvent(nil, OSType(kEventClassKeyboard), UInt32(kEventHotKeyPressed), 0, 0, &eventRef), noErr)
        let event = try XCTUnwrap(eventRef)
        defer { ReleaseEvent(event) }
        var id = center.hotKeyID
        XCTAssertEqual(SetEventParameter(event, EventParamName(kEventParamDirectObject), EventParamType(typeEventHotKeyID),
                                         MemoryLayout<EventHotKeyID>.size, &id), noErr)
        XCTAssertEqual(SendEventToEventTarget(event, GetApplicationEventTarget()), noErr)
        XCTAssertEqual(presses, ["center"])
    }

    func testFailuresNameTheShortcut() throws {
        let combo = try XCTUnwrap(HotKeyCombo(string: "ctrl+opt+cmd+t"))
        let taken = HotKeyCenter.Registration.failed(combo, OSStatus(eventHotKeyExistsErr)).problem
        XCTAssertEqual(taken, "⌃⌥⌘T is already taken by another app. Choose another shortcut.")
        XCTAssertEqual(HotKeyCenter.Registration.failed(combo, -1).problem,
                       "macOS would not register ⌃⌥⌘T as a global shortcut. Choose another shortcut.")
    }

    func testSystemShortcutsAreReadable() {
        // Whatever the machine's settings, reading them must not fail or
        // yield combos the recorder itself would refuse.
        for combo in SystemHotKeys.enabledCombos() {
            XCTAssertEqual(HotKeyCombo(string: combo.string), combo)
        }
    }
}

final class HotKeyConflictTests: XCTestCase {
    private func combo(_ string: String) throws -> HotKeyCombo {
        try XCTUnwrap(HotKeyCombo(string: string))
    }

    /// Each shortcut refuses the combo the other holds live, naming what that
    /// one does, and a refused one registers once the other moves away.
    func testTheTwoShortcutsRefuseEachOther() throws {
        let toggle = HotKeyCenter()
        let capture = HotKeyCenter()
        let first = try combo("ctrl+opt+shift+cmd+f19")
        let second = try combo("ctrl+opt+shift+cmd+f18")
        func registerToggle(_ combo: HotKeyCombo?) -> String? {
            AppDelegate.register(combo, on: toggle, beside: capture, otherUse: AppDelegate.captureHotKeyUse, menu: nil)
        }
        func registerCapture(_ combo: HotKeyCombo?) -> String? {
            AppDelegate.register(combo, on: capture, beside: toggle, otherUse: AppDelegate.toggleHotKeyUse, menu: nil)
        }

        XCTAssertNil(registerToggle(first))
        XCTAssertEqual(registerCapture(first), "⌃⌥⇧⌘F19 already shows and hides Docket. Choose another shortcut.")
        XCTAssertNil(capture.registeredCombo)

        XCTAssertNil(registerToggle(second))
        XCTAssertNil(registerCapture(first), "the re-registration clears the stale warning")
        XCTAssertEqual(capture.registeredCombo, first)

        XCTAssertEqual(registerToggle(first), "⌃⌥⇧⌘F19 already opens quick capture. Choose another shortcut.")
        XCTAssertNil(toggle.registeredCombo)
        XCTAssertNil(registerCapture(second))
        XCTAssertNil(registerToggle(first))
        XCTAssertEqual(toggle.registeredCombo, first)
    }

    func testTheMenusCommandShortcutsAreRefused() throws {
        let menu = MainMenu.make(captureHotKey: try combo("shift+cmd+k"))
        XCTAssertEqual(ReservedHotKeys.problem(for: try combo("cmd+q"), menu: menu),
                       "⌘Q is Docket's Quit Docket shortcut. Choose another shortcut.")
        XCTAssertEqual(ReservedHotKeys.problem(for: try combo("cmd+comma"), menu: menu),
                       "⌘, is Docket's Settings shortcut. Choose another shortcut.")
        XCTAssertEqual(ReservedHotKeys.problem(for: try combo("cmd+h"), menu: menu),
                       "⌘H is Docket's Hide Docket shortcut. Choose another shortcut.")
        XCTAssertNil(ReservedHotKeys.problem(for: try combo("shift+cmd+k"), menu: menu),
                     "Quick Capture's item shows the capture shortcut and reserves nothing")
        XCTAssertNil(ReservedHotKeys.problem(for: try combo("opt+cmd+h"), menu: menu),
                     "only a Command-only combo is checked against the menu")
        XCTAssertNil(ReservedHotKeys.problem(for: try combo("shift+cmd+q"), menu: menu))
    }

    func testTheStandardShortcutsAreRefusedWithoutAMenu() throws {
        for string in ["cmd+q", "cmd+w", "cmd+c", "cmd+v", "cmd+x", "cmd+z", "cmd+a", "cmd+tab", "cmd+space", "cmd+comma"] {
            let combo = try combo(string)
            XCTAssertEqual(ReservedHotKeys.problem(for: combo, menu: nil),
                           "\(combo.displayString) is a standard macOS shortcut other apps rely on. Choose another shortcut.",
                           string)
        }
        XCTAssertNil(ReservedHotKeys.problem(for: try combo("cmd+t"), menu: nil))
        XCTAssertNil(ReservedHotKeys.problem(for: try combo("ctrl+cmd+q"), menu: nil))
    }

    func testARefusedShortcutIsNotRegistered() throws {
        let center = HotKeyCenter()
        let problem = AppDelegate.register(try combo("cmd+w"), on: center, beside: nil,
                                           otherUse: AppDelegate.captureHotKeyUse, menu: MainMenu.make())
        XCTAssertEqual(problem, "⌘W is Docket's Close shortcut. Choose another shortcut.")
        XCTAssertEqual(center.registration, .none)
    }
}
