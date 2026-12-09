import AppKit

extension QuickCapturePanel {
    // MARK: Layout

    func say(_ text: String, warning: Bool) {
        _ = panel
        status.stringValue = text
        status.textColor = warning ? .systemOrange : .secondaryLabelColor
    }

    func position(_ window: NSWindow) {
        let screen = NSScreen.main ?? NSScreen.screens.first
        guard let frame = screen?.visibleFrame else {
            window.center()
            return
        }
        let size = window.frame.size
        window.setFrameOrigin(NSPoint(
            x: frame.midX - size.width / 2,
            y: frame.minY + frame.height * 0.68 - Self.baseHeight / 2 - (size.height - Self.baseHeight)
        ))
    }

    /// A rounded rectangle that stretches to any size, for the panel's outline.
    private static func roundedMask(radius: CGFloat) -> NSImage {
        let side = radius * 2 + 1
        let image = NSImage(size: NSSize(width: side, height: side), flipped: false) { rect in
            NSColor.black.setFill()
            NSBezierPath(roundedRect: rect, xRadius: radius, yRadius: radius).fill()
            return true
        }
        image.capInsets = NSEdgeInsets(top: radius, left: radius, bottom: radius, right: radius)
        image.resizingMode = .stretch
        return image
    }

    func makePanel() -> NSPanel {
        let panel = KeyablePanel(
            contentRect: NSRect(x: 0, y: 0, width: 640, height: 86),
            // Borderless: a titled window's hidden title bar goes black once
            // the panel grows to show the list.
            styleMask: [.nonactivatingPanel, .borderless],
            backing: .buffered, defer: false
        )
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = true
        panel.isMovableByWindowBackground = true
        panel.level = .floating
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
        panel.hidesOnDeactivate = false
        panel.isReleasedWhenClosed = false
        panel.delegate = self
        panel.title = "Quick Capture"

        let background = NSVisualEffectView()
        background.material = .popover
        background.state = .active
        background.blendingMode = .behindWindow
        background.maskImage = Self.roundedMask(radius: 12)

        field.placeholderString = Self.placeholder
        field.font = .systemFont(ofSize: 20)
        field.isBordered = false
        field.drawsBackground = false
        field.focusRingType = .none
        field.usesSingleLineMode = true
        field.cell?.isScrollable = true
        field.cell?.wraps = false
        field.delegate = self
        field.setAccessibilityLabel("Quick capture")

        let titleLine = NSView()
        titleLine.addSubview(field)
        titleLine.addSubview(receiptTitle)
        field.translatesAutoresizingMaskIntoConstraints = false
        receiptTitle.translatesAutoresizingMaskIntoConstraints = false
        receiptTitle.font = field.font
        receiptTitle.lineBreakMode = .byTruncatingTail
        receiptTitle.isHidden = true

        preview.font = .systemFont(ofSize: NSFont.smallSystemFontSize)
        preview.lineBreakMode = .byTruncatingMiddle
        preview.isHidden = true

        status.font = .systemFont(ofSize: NSFont.smallSystemFontSize)
        status.lineBreakMode = .byTruncatingTail
        status.textColor = .secondaryLabelColor

        let column = NSTableColumn(identifier: NSUserInterfaceItemIdentifier("suggestion"))
        column.resizingMask = .autoresizingMask
        suggestionTable.addTableColumn(column)
        suggestionTable.headerView = nil
        suggestionTable.rowHeight = Self.rowHeight
        suggestionTable.intercellSpacing = NSSize(width: 0, height: 0)
        suggestionTable.backgroundColor = .clear
        suggestionTable.style = .plain
        suggestionTable.refusesFirstResponder = true
        suggestionTable.columnAutoresizingStyle = .uniformColumnAutoresizingStyle
        suggestionTable.dataSource = self
        suggestionTable.delegate = self
        suggestionTable.target = self
        suggestionTable.action = #selector(clickSuggestion(_:))
        suggestionTable.setAccessibilityLabel("Suggestions")
        suggestionScroll.documentView = suggestionTable
        suggestionScroll.drawsBackground = false
        suggestionScroll.hasVerticalScroller = true
        suggestionScroll.autohidesScrollers = true
        suggestionScroll.borderType = .noBorder
        suggestionScroll.isHidden = true
        let suggestionHeight = suggestionScroll.heightAnchor.constraint(equalToConstant: 0)
        self.suggestionHeight = suggestionHeight

        let stack = NSStackView(views: [titleLine, preview, suggestionScroll, status])
        stack.orientation = .vertical
        stack.alignment = .leading
        stack.spacing = 8
        stack.translatesAutoresizingMaskIntoConstraints = false
        background.addSubview(stack)
        NSLayoutConstraint.activate([
            stack.leadingAnchor.constraint(equalTo: background.leadingAnchor, constant: 20),
            stack.trailingAnchor.constraint(equalTo: background.trailingAnchor, constant: -20),
            stack.centerYAnchor.constraint(equalTo: background.centerYAnchor),
            titleLine.widthAnchor.constraint(equalTo: stack.widthAnchor),
            field.leadingAnchor.constraint(equalTo: titleLine.leadingAnchor),
            field.trailingAnchor.constraint(equalTo: titleLine.trailingAnchor),
            field.topAnchor.constraint(equalTo: titleLine.topAnchor),
            field.bottomAnchor.constraint(equalTo: titleLine.bottomAnchor),
            receiptTitle.leadingAnchor.constraint(equalTo: titleLine.leadingAnchor, constant: 2),
            receiptTitle.trailingAnchor.constraint(equalTo: titleLine.trailingAnchor),
            receiptTitle.centerYAnchor.constraint(equalTo: titleLine.centerYAnchor),
            preview.widthAnchor.constraint(equalTo: stack.widthAnchor),
            status.widthAnchor.constraint(equalTo: stack.widthAnchor),
            suggestionScroll.widthAnchor.constraint(equalTo: stack.widthAnchor),
            suggestionHeight,
        ])
        panel.contentView = background
        return panel
    }
}

/// A suggestion row drawn selected as if the list had the keyboard.
final class EmphasizedRowView: NSTableRowView {
    override var isEmphasized: Bool {
        get { true }
        set {}
    }
}

/// A non-activating panel still takes the keyboard, so the field can be typed in
/// without bringing Docket.app forward.
final class KeyablePanel: NSPanel {
    override var canBecomeKey: Bool { true }
}
