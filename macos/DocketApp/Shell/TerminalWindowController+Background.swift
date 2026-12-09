import AppKit
import GhosttyKit

extension TerminalWindowController {
    // MARK: Background

    /// The terminal's default background changed: Docket set its theme's (OSC 11),
    /// or reset it on exit. The foreground and cursor colors matter to nothing
    /// outside the terminal.
    func colorChanged(_ change: ghostty_action_color_change_s) {
        let color = Ghostty.color(ghostty_config_color_s(r: change.r, g: change.g, b: change.b))
        if change.kind.rawValue == Self.tintIndex {
            tint = color
            paintTitleBar()
            return
        }
        guard change.kind == GHOSTTY_ACTION_COLOR_KIND_BACKGROUND else { return }
        setTerminalBackground(color)
    }

    /// The palette entry Docket sets, under `DOCKET_TINT=1`, to the colour of
    /// the project its pane is in, or to its own background outside one.
    static let tintIndex: Int32 = 255

    /// How much of the project's colour the title bar takes, so its title
    /// still reads on it.
    static let tintShare: CGFloat = 0.18

    /// The default background of the surface's applied config, after a reload
    /// or a light/dark theme swap. Read during the action: the config is
    /// Ghostty's, lent only for the call.
    static func background(of change: ghostty_action_config_change_s) -> NSColor? {
        change.config.flatMap(Ghostty.backgroundColor(of:))
    }

    /// The title bar takes the background, with the appearance whose title
    /// text reads on it.
    func setTerminalBackground(_ color: NSColor) {
        terminalBackground = color
        paintTitleBar()
    }

    /// The title bar on the terminal's background, tinted toward the colour
    /// of the project Docket shows, with the appearance whose title reads.
    private func paintTitleBar() {
        guard let background = terminalBackground else { return }
        let color = Self.tinted(background, toward: tint)
        window.backgroundColor = color
        window.appearance = NSAppearance(named: Self.isDark(color) ? .darkAqua : .aqua)
    }

    /// The background moved toward a tint by `tintShare`; the background
    /// itself with none.
    static func tinted(_ background: NSColor, toward tint: NSColor?) -> NSColor {
        guard let tint, let from = background.usingColorSpace(.sRGB), let to = tint.usingColorSpace(.sRGB) else {
            return background
        }
        func mix(_ a: CGFloat, _ b: CGFloat) -> CGFloat { a + (b - a) * tintShare }
        return NSColor(srgbRed: mix(from.redComponent, to.redComponent),
                       green: mix(from.greenComponent, to.greenComponent),
                       blue: mix(from.blueComponent, to.blueComponent),
                       alpha: from.alphaComponent)
    }

    static func isDark(_ color: NSColor) -> Bool {
        guard let rgb = color.usingColorSpace(.sRGB) else { return true }
        let luminance = 0.2126 * rgb.redComponent + 0.7152 * rgb.greenComponent + 0.0722 * rgb.blueComponent
        return luminance < 0.5
    }
}
