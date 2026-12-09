import AppKit
import SwiftUI

/// The SwiftUI Settings window, where it was last left.
final class PreferencesWindowController: NSObject, NSWindowDelegate {
    static let frameAutosaveName = "Settings"

    let model: PreferencesModel
    let recorder = HotKeyRecorder()
    let captureRecorder = HotKeyRecorder()
    private let frameAutosaveName: String?
    private(set) lazy var window: NSWindow = makeWindow()

    /// Tests pass no autosave name, so they leave the saved frame alone.
    init(model: PreferencesModel, frameAutosaveName: String? = PreferencesWindowController.frameAutosaveName) {
        self.model = model
        self.frameAutosaveName = frameAutosaveName
        super.init()
    }

    func show() {
        model.refresh()
        NSApp.activate(ignoringOtherApps: true)
        window.makeKeyAndOrderFront(nil)
    }

    private func makeWindow() -> NSWindow {
        let host = NSHostingController(
            rootView: PreferencesView(
                model: model, recorder: recorder, captureRecorder: captureRecorder
            )
        )
        // Each tab is its own height; the window follows the one chosen.
        host.sizingOptions = .preferredContentSize
        let window = NSWindow(contentViewController: host)
        window.title = "Settings"
        window.styleMask = [.titled, .closable]
        window.isReleasedWhenClosed = false
        window.delegate = self
        if let frameAutosaveName {
            if !window.setFrameUsingName(frameAutosaveName) {
                window.center()
            }
            window.setFrameAutosaveName(frameAutosaveName)
        } else {
            window.center()
        }
        return window
    }

    /// A closed window records nothing.
    func windowWillClose(_ notification: Notification) {
        recorder.stop()
        captureRecorder.stop()
    }
}

/// The four Settings tabs, in order.
enum SettingsTab: String, CaseIterable {
    case general, shortcuts, terminal, advanced

    var title: String { rawValue.capitalized }

    var systemImage: String {
        switch self {
        case .general: return "gearshape"
        case .shortcuts: return "keyboard"
        case .terminal: return "terminal"
        case .advanced: return "gearshape.2"
        }
    }
}
