// Ported and trimmed from Ghostty's macOS app (MIT); see macos/NOTICE-ghostty.
import AppKit
import GhosttyKit

// The Edit and View menu actions and their validation.
extension Ghostty.SurfaceView {
    // MARK: Edit menu

    @IBAction func copy(_ sender: Any?) {
        performBindingAction("copy_to_clipboard")
    }

    @IBAction func paste(_ sender: Any?) {
        performBindingAction("paste_from_clipboard")
    }

    @IBAction override func selectAll(_ sender: Any?) {
        performBindingAction("select_all")
    }

    // MARK: View menu

    /// Zooms the running session only; the default zoom is Preferences'.
    @IBAction func zoomIn(_ sender: Any?) {
        performBindingAction("increase_font_size:1")
    }

    @IBAction func zoomOut(_ sender: Any?) {
        performBindingAction("decrease_font_size:1")
    }

    /// Back to the default zoom.
    @IBAction func resetZoom(_ sender: Any?) {
        performBindingAction("reset_font_size")
    }

    /// Runs a Ghostty keybind action by name, as the menu's items do.
    @discardableResult
    func performBindingAction(_ action: String) -> Bool {
        guard let surface else { return false }
        let performed = ghostty_surface_binding_action(surface, action, UInt(action.utf8.count))
        if !performed {
            Ghostty.logger.warning("binding action failed: \(action, privacy: .public)")
        }
        return performed
    }
}

extension Ghostty.SurfaceView: NSMenuItemValidation {
    func validateMenuItem(_ item: NSMenuItem) -> Bool {
        switch item.action {
        case #selector(copy(_:)):
            guard let surface else { return false }
            return ghostty_surface_has_selection(surface)
        default:
            return true
        }
    }
}

// MARK: - NSTextInputClient
