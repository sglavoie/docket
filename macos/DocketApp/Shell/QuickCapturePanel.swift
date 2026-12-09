import AppKit

/// A one-line field over any app that sends its line to `docket add`, which
/// reads it as the capture line does: `#tag`, `@date`, `%project`, `$state`, `!`.
/// It never activates Docket.app, so the app in front keeps its place.
///
/// Enter sends the line and briefly shows its saved title and destination; Esc puts the panel away
/// and keeps the line for next time. A refused line stays, with Docket's reason.
///
/// A sigil being typed lists what it could become under the field, as the
/// capture line completes it: `#tag` and `##context` in use, `$state`, a date
/// word, `~colour`, and `%name` for a project or heading. ↑/↓ choose, Tab
/// takes one, Enter takes one unless the word already stands as typed, and
/// Esc closes the list before the panel. What it offers is read from
/// `docket --capture-vocabulary` as the panel opens.
final class QuickCapturePanel: NSObject, NSTextFieldDelegate, NSWindowDelegate,
    NSTableViewDataSource, NSTableViewDelegate {
    /// Sends one line and reports the outcome on the main thread.
    var submit: (_ line: String, _ done: @escaping (DocketCaptureOutcome) -> Void) -> Void = { _, done in
        done(.failed("Docket is not available."))
    }
    /// Why nothing can be sent now, said as the panel opens; nil when it can.
    var unavailableReason: () -> String? = { nil }
    /// Called after a row was added, so counts can be read again.
    var onCaptured: () -> Void = {}
    /// Reads the draft with the same parser and routing as submission.
    var readPreview: ((_ line: String, _ done: @escaping (DocketCapturePreview?) -> Void) -> Void)?

    /// Reads the outline's tags, contexts and places off the main thread and
    /// calls back on the main thread; nil when it could not.
    var readVocabulary: (@escaping (DocketVocabulary?) -> Void) -> Void = { done in done(nil) }
    /// What a sigil can be completed to, as last read.
    var vocabulary = DocketVocabulary.empty
    private var vocabularyRequest = 0
    private var completionDismissed = false

    static let placeholder = "Capture a row: #tag @date %project $state !"
    static let hint = "Enter adds it · Esc keeps it for later"
    static let listHint = "↑↓ choose · Tab completes · Esc closes the list"
    /// The most suggestions shown at once; the rest scroll.
    static let visibleSuggestions = 7
    static let rowHeight: CGFloat = 24
    static let baseHeight: CGFloat = 86

    private(set) lazy var panel: NSPanel = makePanel()
    let field = NSTextField()
    let receiptTitle = NSTextField(labelWithString: "")
    let preview = NSTextField(labelWithString: "")
    let status = NSTextField(labelWithString: "")
    let suggestionTable = NSTableView()
    let suggestionScroll = NSScrollView()
    var suggestionHeight: NSLayoutConstraint?
    /// The list under the field, and the caret it was made for.
    private(set) var completion: DocketCompletion?
    private var completionCaret = 0
    private(set) var isSending = false
    private var closeAfterSuccess: DispatchWorkItem?
    private var previewWords: [String]?
    private var previewGeneration = 0
    private var previewWork: DispatchWorkItem?
    private var previewQueued: (line: String, generation: Int)?
    private var previewInFlight = false

    var isVisible: Bool { panel.isVisible }
    var text: String {
        get { field.stringValue }
        set { field.stringValue = newValue }
    }
    var statusText: String { status.stringValue }
    var previewText: String { preview.stringValue }
    var savedTitle: String? { closeAfterSuccess == nil ? nil : receiptTitle.stringValue }

    func toggle() {
        isVisible ? hide() : show()
    }

    func show() {
        clearReceipt()
        let window = panel
        if !window.isVisible {
            completionDismissed = false
            loadVocabulary()
        }
        if let reason = unavailableReason() {
            say(reason, warning: true)
        } else if !isSending {
            say(Self.hint, warning: false)
        }
        position(window)
        window.orderFrontRegardless()
        window.makeKey()
        window.makeFirstResponder(field)
        field.currentEditor()?.selectedRange = NSRange(location: field.stringValue.utf16.count, length: 0)
        updatePreview()
    }

    func hide() {
        clearReceipt()
        clearCompletion()
        panel.orderOut(nil)
        clearPreview()
    }

    /// Sends the field's line, as Enter does.
    func send() {
        let line = field.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !isSending else { return }
        guard !line.isEmpty else {
            hide()
            return
        }
        clearReceipt()
        isSending = true
        clearCompletion()
        clearPreview()
        field.isEditable = false
        say("Adding…", warning: false)
        submit(line) { [weak self] outcome in
            guard let self else { return }
            self.isSending = false
            self.field.isEditable = true
            switch outcome {
            case .saved(let receipt):
                self.field.stringValue = ""
                self.onCaptured()
                self.loadVocabulary()
                if self.isVisible { self.showReceipt(receipt) }
            case .failed(let message):
                self.say(message, warning: true)
                self.panel.makeFirstResponder(self.field)
            }
        }
    }

    // MARK: NSTextFieldDelegate

    func control(_ control: NSControl, textView: NSTextView, doCommandBy selector: Selector) -> Bool {
        if let completion, !isCurrent(completion, caret: completionCaret) {
            clearCompletion()
        }
        if let completion {
            switch selector {
            case #selector(NSResponder.moveDown(_:)):
                moveSuggestion(by: 1)
                return true
            case #selector(NSResponder.moveUp(_:)):
                moveSuggestion(by: -1)
                return true
            case #selector(NSResponder.insertTab(_:)):
                acceptSuggestion()
                return true
            case #selector(NSResponder.insertNewline(_:)) where !completion.exact || suggestionTable.selectedRow > 0:
                acceptSuggestion()
                return true
            case #selector(NSResponder.cancelOperation(_:)):
                // The list goes first; the line stays.
                completionDismissed = true
                clearCompletion()
                return true
            default:
                break
            }
        }
        switch selector {
        case #selector(NSResponder.insertNewline(_:)):
            send()
            return true
        case #selector(NSResponder.cancelOperation(_:)):
            hide()
            return true
        default:
            // A caret moved by an arrow, Home or End may leave the word.
            DispatchQueue.main.async { [weak self] in
                guard let self, let completion = self.completion,
                      !self.isCurrent(completion, caret: self.completionCaret) else { return }
                self.clearCompletion()
            }
            return false
        }
    }

    func controlTextDidChange(_ notification: Notification) {
        clearReceipt()
        completionDismissed = false
        refreshCompletion()
        updatePreview()
        if !isSending, unavailableReason() == nil {
            say(completion == nil ? Self.hint : Self.listHint, warning: false)
        }
    }

    private func showReceipt(_ receipt: DocketCaptureReceipt) {
        field.placeholderString = nil
        receiptTitle.stringValue = receipt.title
        receiptTitle.toolTip = receipt.title
        receiptTitle.isHidden = false
        say(receipt.message, warning: false)
        status.textColor = .labelColor
        status.toolTip = receipt.message
        let close = DispatchWorkItem { [weak self] in self?.hide() }
        closeAfterSuccess = close
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.2, execute: close)
    }

    private func clearReceipt() {
        closeAfterSuccess?.cancel()
        closeAfterSuccess = nil
        receiptTitle.isHidden = true
        receiptTitle.stringValue = ""
        receiptTitle.toolTip = nil
        status.toolTip = nil
        field.placeholderString = Self.placeholder
    }

    // MARK: Draft preview

    private func clearPreview() {
        previewGeneration += 1
        previewWork?.cancel()
        previewQueued = nil
        previewWords = nil
        preview.stringValue = ""
        preview.toolTip = nil
        preview.isHidden = true
        fitToContent()
    }

    private func updatePreview() {
        guard readPreview != nil, isVisible, !isSending, unavailableReason() == nil else { return }
        let line = field.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !line.isEmpty else {
            if previewWords != nil { clearPreview() }
            return
        }
        // Plain words do not affect the destination or dates. Keep the
        // preview settled while typing them and let Go interpret the sigils.
        let words = line.split(whereSeparator: \.isWhitespace)
            .filter { $0.hasPrefix("%") || $0.hasPrefix("@") }.map(String.init)
        guard words != previewWords else { return }
        previewWords = words
        previewGeneration += 1
        previewWork?.cancel()
        previewQueued = nil
        preview.stringValue = ""
        preview.toolTip = nil
        preview.isHidden = false
        fitToContent()
        let generation = previewGeneration
        let work = DispatchWorkItem { [weak self] in
            guard let self, self.previewGeneration == generation else { return }
            self.previewQueued = (line, generation)
            self.loadPreview()
        }
        previewWork = work
        DispatchQueue.main.asyncAfter(deadline: .now() + .milliseconds(150), execute: work)
    }

    private func loadPreview() {
        guard !previewInFlight, let queued = previewQueued, let readPreview else { return }
        previewQueued = nil
        previewInFlight = true
        readPreview(queued.line) { [weak self] answer in
            guard let self else { return }
            self.previewInFlight = false
            if self.previewGeneration == queued.generation {
                self.preview.stringValue = answer?.message ?? ""
                self.preview.toolTip = answer?.message
                self.preview.textColor = answer?.unmatched == nil ? .secondaryLabelColor : .systemOrange
                self.preview.isHidden = answer == nil
                self.fitToContent()
            }
            self.loadPreview()
        }
    }

    // MARK: Completion

    private func loadVocabulary() {
        vocabularyRequest += 1
        let request = vocabularyRequest
        readVocabulary { [weak self] vocabulary in
            guard let self, request == self.vocabularyRequest,
                  let vocabulary, self.vocabulary != vocabulary else { return }
            self.vocabulary = vocabulary
            if self.isVisible, !self.completionDismissed {
                self.refreshCompletion()
            }
        }
    }

    /// Lists what the word before the caret could become.
    func refreshCompletion() {
        guard !isSending, let editor = field.currentEditor(), editor.selectedRange.length == 0 else {
            clearCompletion()
            return
        }
        let value = editor.string as NSString
        let caret = min(editor.selectedRange.location, value.length)
        let before = value.substring(to: caret)
        // Only at the end of a word: one being edited in the middle is left be.
        let after = value.substring(from: caret)
        guard after.first.map({ $0.isWhitespace }) ?? true else {
            clearCompletion()
            return
        }
        showCompletion(DocketSigilCompleter.complete(before, vocabulary: vocabulary), caret: caret)
    }

    private func showCompletion(_ shown: DocketCompletion?, caret: Int) {
        let wasShown = completion != nil
        completion = shown
        completionCaret = shown == nil ? 0 : caret
        suggestionTable.reloadData()
        if shown != nil {
            suggestionTable.selectRowIndexes(IndexSet(integer: 0), byExtendingSelection: false)
            suggestionTable.scrollRowToVisible(0)
        }
        if !isSending, unavailableReason() == nil, wasShown != (shown != nil) {
            say(shown == nil ? Self.hint : Self.listHint, warning: false)
        }
        fitToContent()
    }

    private func clearCompletion() {
        guard completion != nil else { return }
        showCompletion(nil, caret: 0)
    }

    /// Whether the caret still sits right after the word the list was made for.
    private func isCurrent(_ candidate: DocketCompletion, caret: Int) -> Bool {
        guard let editor = field.currentEditor(),
              editor.selectedRange == NSRange(location: caret, length: 0) else { return false }
        let token = candidate.token as NSString
        let draft = editor.string as NSString
        let start = caret - token.length
        return start >= 0 && caret <= draft.length
            && draft.substring(with: NSRange(location: start, length: token.length)) == candidate.token
    }

    private func moveSuggestion(by delta: Int) {
        guard let count = completion?.items.count, count > 0 else { return }
        let row = max(0, min(count - 1, suggestionTable.selectedRow + delta))
        suggestionTable.selectRowIndexes(IndexSet(integer: row), byExtendingSelection: false)
        suggestionTable.scrollRowToVisible(row)
    }

    /// Replaces the word with the chosen suggestion and a space, keeping what
    /// follows the caret.
    func acceptSuggestion() {
        guard let completion, let editor = field.currentEditor() as? NSTextView else { return }
        guard isCurrent(completion, caret: completionCaret) else {
            clearCompletion()
            return
        }
        let row = max(0, suggestionTable.selectedRow)
        guard completion.items.indices.contains(row) else { return }
        let length = (completion.token as NSString).length
        let range = NSRange(location: completionCaret - length, length: length)
        let following = (editor.string as NSString).substring(from: completionCaret)
        let insert = completion.items[row].insert + (following.first == " " ? "" : " ")
        clearCompletion()
        editor.insertText(insert, replacementRange: range)
        if following.first == " " {
            // Step over the space already there, so the next word starts.
            let caret = editor.selectedRange.location + 1
            editor.selectedRange = NSRange(location: min(caret, (editor.string as NSString).length), length: 0)
            clearCompletion()
        }
    }

    @objc func clickSuggestion(_ sender: Any?) {
        guard suggestionTable.clickedRow >= 0 else { return }
        suggestionTable.selectRowIndexes(IndexSet(integer: suggestionTable.clickedRow), byExtendingSelection: false)
        acceptSuggestion()
    }

    /// Fits the panel to its preview and suggestions, keeping its top edge.
    private func fitToContent() {
        let rows = min(completion?.items.count ?? 0, Self.visibleSuggestions)
        let listHeight = CGFloat(rows) * Self.rowHeight
        suggestionScroll.isHidden = rows == 0
        suggestionHeight?.constant = listHeight
        var frame = panel.frame
        let height = Self.baseHeight + (preview.isHidden ? 0 : 23) + (rows == 0 ? 0 : listHeight + 8)
        guard frame.height != height else { return }
        frame.origin.y += frame.height - height
        frame.size.height = height
        panel.setFrame(frame, display: panel.isVisible)
        // The shadow follows the rounded outline at its new size.
        panel.invalidateShadow()
    }

    // MARK: NSTableViewDataSource, NSTableViewDelegate

    func numberOfRows(in tableView: NSTableView) -> Int {
        completion?.items.count ?? 0
    }

    /// The list never takes the keyboard, so its selection is drawn as if it
    /// had it: the field's arrows are what move it.
    func tableView(_ tableView: NSTableView, rowViewForRow row: Int) -> NSTableRowView? {
        EmphasizedRowView()
    }

    func tableView(_ tableView: NSTableView, viewFor tableColumn: NSTableColumn?, row: Int) -> NSView? {
        let identifier = NSUserInterfaceItemIdentifier("suggestionCell")
        let label = (tableView.makeView(withIdentifier: identifier, owner: nil) as? NSTextField) ?? {
            let label = NSTextField(labelWithString: "")
            label.identifier = identifier
            label.font = .systemFont(ofSize: NSFont.systemFontSize)
            label.lineBreakMode = .byTruncatingTail
            return label
        }()
        guard let item = completion?.items[row] else { return label }
        let text = NSMutableAttributedString(string: item.label)
        if !item.detail.isEmpty {
            text.append(NSAttributedString(string: "  " + item.detail, attributes: [.foregroundColor: NSColor.secondaryLabelColor]))
        }
        label.attributedStringValue = text
        return label
    }

    // MARK: NSWindowDelegate

    /// Clicking elsewhere puts it away, as Esc does, unless a line is on its way.
    func windowDidResignKey(_ notification: Notification) {
        guard !isSending else { return }
        hide()
    }
}
