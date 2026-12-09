import AppKit

/// The strip under a failed session's last output.
final class FailureBanner: NSView {
    init(summary: String, target: AnyObject, action: Selector) {
        super.init(frame: .zero)
        wantsLayer = true
        layer?.backgroundColor = NSColor.windowBackgroundColor.cgColor

        let label = NSTextField(wrappingLabelWithString: summary + " Its last output is shown above.")
        label.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)

        let relaunch = NSButton(title: "Relaunch", target: target, action: action)
        relaunch.bezelStyle = .rounded
        relaunch.keyEquivalent = "\r"
        relaunch.setContentHuggingPriority(.required, for: .horizontal)

        let stack = NSStackView(views: [label, relaunch])
        stack.orientation = .horizontal
        stack.alignment = .centerY
        stack.spacing = 12
        stack.edgeInsets = NSEdgeInsets(top: 10, left: 16, bottom: 10, right: 16)
        stack.translatesAutoresizingMaskIntoConstraints = false
        addSubview(stack)

        setAccessibilityElement(true)
        setAccessibilityRole(.group)
        setAccessibilityLabel("Docket stopped")
        setAccessibilityHelp(summary)
        relaunch.setAccessibilityLabel("Relaunch Docket")
        NSLayoutConstraint.activate([
            stack.leadingAnchor.constraint(equalTo: leadingAnchor),
            stack.trailingAnchor.constraint(equalTo: trailingAnchor),
            stack.topAnchor.constraint(equalTo: topAnchor),
            stack.bottomAnchor.constraint(equalTo: bottomAnchor),
        ])
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) is not supported for this view")
    }

    override func updateLayer() {
        layer?.backgroundColor = NSColor.windowBackgroundColor.cgColor
    }
}
