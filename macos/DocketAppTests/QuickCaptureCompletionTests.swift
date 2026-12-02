import AppKit
import XCTest
@testable import Docket

/// As `docket --capture-vocabulary` prints it. Both TUI headings answer to the
/// same word, so neither has one.
private let vocabularyJSON = """
{"marks": {
  "#": [{"name": "home", "count": 4}, {"name": "money", "count": 1}, {"name": "p=1", "count": 1}],
  "##": [{"name": "office", "count": 1}, {"name": "phone", "count": 1}],
  "$": [{"name": "open"}, {"name": "doing"}, {"name": "waiting"}, {"name": "done"}],
  "@": [{"name": "today"}, {"name": "tomorrow"}, {"name": "tue"}, {"name": "thu"}, {"name": "fri"}],
  "@@": [{"name": "today"}, {"name": "fri"}],
  "~": [{"name": "teal"}, {"name": "red"}]
}, "places": [
  {"label": "Inbox", "key": "inbox"},
  {"label": "Alpha", "key": "alpha", "word": "alpha"},
  {"label": "Client Work", "key": "client work", "word": "client"},
  {"label": "Alpha › TUI", "key": "alpha › tui"},
  {"label": "Alpha › Docs", "key": "alpha › docs", "word": "docs"},
  {"label": "Client Work › TUI", "key": "client work › tui"}
]}
"""

private func decodedVocabulary() throws -> DocketVocabulary {
    try JSONDecoder().decode(DocketVocabulary.self, from: Data(vocabularyJSON.utf8))
}

final class DocketSigilCompleterTests: XCTestCase {
    private var vocabulary = DocketVocabulary.empty

    override func setUpWithError() throws {
        vocabulary = try decodedVocabulary()
    }

    private func complete(_ before: String) -> DocketCompletion? {
        DocketSigilCompleter.complete(before, vocabulary: vocabulary)
    }

    func testATagListsTheTagsInUseMostUsedFirst() {
        XCTAssertEqual(complete("Call Sam #")?.items.map(\.insert), ["#home", "#money", "#p=1"])
        let ho = complete("Call Sam #HO")
        XCTAssertEqual(ho?.token, "#HO")
        XCTAssertEqual(ho?.items, [.init(label: "#home", detail: "4", insert: "#home")])
        XCTAssertEqual(ho?.exact, false)
    }

    func testAContextStateDateAndColourComplete() {
        XCTAssertEqual(complete("x ##o")?.items.map(\.insert), ["##office"])
        XCTAssertEqual(complete("x $wa")?.items.map(\.insert), ["$waiting"])
        XCTAssertEqual(complete("x @t")?.items.map(\.insert), ["@today", "@tomorrow", "@tue", "@thu"])
        XCTAssertEqual(complete("x @@fr")?.items.map(\.insert), ["@@fri"])
        XCTAssertEqual(complete("x ~te")?.items.map(\.insert), ["~teal"])
    }

    func testNothingCompletesAfterASpaceOrAPlainWordOrAFinishedSigil() {
        XCTAssertNil(complete("Call Sam #home "))
        XCTAssertNil(complete("Call Sam"))
        XCTAssertNil(complete("Call Sam #home"))
        XCTAssertNil(complete("Call Sam #nothing"))
        XCTAssertNil(complete(""))
    }

    func testAWordThatStandsAsTypedIsExact() {
        let d = complete("x $do")
        XCTAssertEqual(d?.items.map(\.insert), ["$doing", "$done"])
        XCTAssertEqual(d?.exact, false)
        XCTAssertEqual(complete("x @t")?.exact, false)
    }

    func testANameOffersProjectsAndReachableHeadings() {
        XCTAssertEqual(complete("Call Sam %")?.items, [
            .init(label: "Alpha", detail: "", insert: "%alpha"),
            .init(label: "Client Work", detail: "", insert: "%client"),
            .init(label: "Alpha › Docs", detail: "", insert: "%docs"),
        ])
        let cl = complete("Call Sam %cl")
        XCTAssertEqual(cl?.items.map(\.label), ["Client Work"])
        XCTAssertEqual(cl?.exact, true)
        let docs = complete("Call Sam %do")
        XCTAssertEqual(docs?.items, [.init(label: "Alpha › Docs", detail: "", insert: "%docs")])
        XCTAssertEqual(docs?.exact, true)
        XCTAssertNil(complete("Call Sam %docs"))
        // Both TUI headings answer to the same token. Inbox is the default.
        XCTAssertNil(complete("Call Sam %tu"))
        XCTAssertNil(complete("Call Sam %inb"))
    }
}

final class QuickCaptureCompletionPanelTests: XCTestCase {
    private var panel: QuickCapturePanel!

    override func setUpWithError() throws {
        panel = QuickCapturePanel()
        // Losing key hides the panel and drops a pending preview, so another app
        // taking focus during a wait would time it out.
        panel.panel.delegate = nil
        let vocabulary = try decodedVocabulary()
        panel.readVocabulary = { done in done(vocabulary) }
    }

    override func tearDown() {
        panel.hide()
        panel = nil
    }

    private func type(_ text: String) {
        guard let editor = panel.panel.firstResponder as? NSTextView else {
            return XCTFail("the field is not being edited")
        }
        editor.insertText(text, replacementRange: editor.selectedRange)
    }

    private func press(_ selector: Selector) -> Bool {
        guard let editor = panel.panel.firstResponder as? NSTextView else { return false }
        return panel.control(NSTextField(), textView: editor, doCommandBy: selector)
    }

    func testTypingASigilListsItsValuesAndTabTakesOne() {
        panel.show()
        type("Call Sam #")
        XCTAssertEqual(panel.statusText, QuickCapturePanel.listHint)
        // A key typed while the list stays open keeps saying how to use it.
        type("h")
        XCTAssertEqual(panel.completion?.items.map(\.insert), ["#home"])
        XCTAssertEqual(panel.statusText, QuickCapturePanel.listHint)
        XCTAssertTrue(press(#selector(NSResponder.insertTab(_:))))
        XCTAssertEqual(panel.text, "Call Sam #home ")
        XCTAssertNil(panel.completion)
        XCTAssertEqual(panel.statusText, QuickCapturePanel.hint)
    }

    func testTypingDuringAReceiptStartsAFreshDraftAndCancelsTheClose() {
        var sent: [String] = []
        panel.submit = { line, done in
            sent.append(line)
            done(.saved(DocketCaptureReceipt(title: "Call Sam", destination: "Inbox")))
        }
        panel.show()
        type("Call Sam #home")
        XCTAssertTrue(press(#selector(NSResponder.insertNewline(_:))))
        XCTAssertEqual(sent, ["Call Sam #home"])
        XCTAssertEqual(panel.savedTitle, "Call Sam")
        XCTAssertEqual(panel.statusText, "✓ Saved to Inbox")

        type("Write release notes")
        XCTAssertNil(panel.savedTitle)
        XCTAssertEqual(panel.statusText, QuickCapturePanel.hint)
        XCTAssertTrue(panel.isVisible)
        XCTAssertEqual(panel.text, "Write release notes")
    }

    func testArrowsChooseAndEnterTakesTheChoice() {
        var sent: [String] = []
        panel.submit = { line, done in
            sent.append(line)
            done(.saved(DocketCaptureReceipt(title: line, destination: "Inbox")))
        }
        panel.show()
        type("x $do")
        XCTAssertTrue(press(#selector(NSResponder.moveDown(_:))))
        XCTAssertTrue(press(#selector(NSResponder.insertNewline(_:))))
        XCTAssertEqual(panel.text, "x $done ")
        XCTAssertEqual(sent, [])
    }

    func testEnterSendsAPlaceTheNameAlreadyReaches() {
        var sent: [String] = []
        panel.submit = { line, done in
            sent.append(line)
            done(.saved(DocketCaptureReceipt(title: line, destination: "Inbox")))
        }
        panel.show()
        type("Call Sam %cl")
        XCTAssertNotNil(panel.completion)
        XCTAssertTrue(press(#selector(NSResponder.insertNewline(_:))))
        XCTAssertEqual(sent, ["Call Sam %cl"])
    }

    func testChoosingAHeadingFromThePanelInsertsItsRoutingWord() {
        var sent: [String] = []
        panel.submit = { line, done in
            sent.append(line)
            done(.saved(DocketCaptureReceipt(title: line, destination: "Inbox")))
        }
        panel.show()
        type("Call Sam %al")
        XCTAssertEqual(panel.completion?.items.map(\.label), ["Alpha", "Alpha › Docs"])
        XCTAssertTrue(press(#selector(NSResponder.moveDown(_:))))
        XCTAssertTrue(press(#selector(NSResponder.insertNewline(_:))))
        XCTAssertEqual(panel.text, "Call Sam %docs ")
        XCTAssertTrue(press(#selector(NSResponder.insertNewline(_:))))
        XCTAssertEqual(sent, ["Call Sam %docs"])
    }

    func testHeadingSuggestionsAppearWhenTheOutlineArrivesAfterTyping() throws {
        var respond: ((DocketVocabulary?) -> Void)?
        panel.readVocabulary = { respond = $0 }
        panel.show()
        type("Call Sam %do")
        XCTAssertNil(panel.completion)
        respond?(try decodedVocabulary())
        XCTAssertEqual(panel.completion?.items.map(\.label), ["Alpha › Docs"])
    }

    func testEscClosesTheListBeforeThePanel() {
        panel.show()
        type("x ~te")
        XCTAssertNotNil(panel.completion)
        XCTAssertTrue(press(#selector(NSResponder.cancelOperation(_:))))
        XCTAssertNil(panel.completion)
        XCTAssertTrue(panel.isVisible)
        XCTAssertEqual(panel.text, "x ~te")
        XCTAssertTrue(press(#selector(NSResponder.cancelOperation(_:))))
        XCTAssertFalse(panel.isVisible)
    }

    func testTakingOneMidLineKeepsWhatFollows() {
        panel.show()
        type("Call #m Sam")
        guard let editor = panel.panel.firstResponder as? NSTextView else { return XCTFail() }
        editor.selectedRange = NSRange(location: 7, length: 0)
        panel.refreshCompletion()
        XCTAssertEqual(panel.completion?.items.map(\.insert), ["#money"])
        XCTAssertTrue(press(#selector(NSResponder.insertTab(_:))))
        XCTAssertEqual(panel.text, "Call #money Sam")
        XCTAssertEqual(editor.selectedRange.location, 12)
    }

    func testDraftPreviewKeepsCompletionHelpAndSurvivesTypingTheTitle() {
        let asked = expectation(description: "Preview the draft")
        panel.readPreview = { line, done in
            XCTAssertEqual(line, "Call Sam @fri %cl")
            done(DocketCapturePreview(destination: "Client Work", unmatched: nil, due: "Fri, Dec 4", start: nil))
            asked.fulfill()
        }
        panel.show()
        type("Call Sam @fri %cl")
        wait(for: [asked], timeout: 2)
        XCTAssertEqual(panel.previewText, "Files in Client Work · Due Fri, Dec 4")
        XCTAssertEqual(panel.statusText, QuickCapturePanel.listHint)
        type(" again")
        XCTAssertEqual(panel.previewText, "Files in Client Work · Due Fri, Dec 4")
    }

    func testDraftPreviewDiscardsAnOldAnswerAndWarnsAboutFallback() {
        let first = expectation(description: "First draft")
        let second = expectation(description: "Edited draft")
        var stale: ((DocketCapturePreview?) -> Void)?
        panel.readPreview = { line, done in
            if line == "Call Sam %cl" {
                stale = done
                first.fulfill()
            } else {
                XCTAssertEqual(line, "Call Sam %clzz")
                done(DocketCapturePreview(destination: "Inbox", unmatched: "%clzz", due: nil, start: nil))
                second.fulfill()
            }
        }
        panel.show()
        type("Call Sam %cl")
        wait(for: [first], timeout: 2)
        type("zz")
        stale?(DocketCapturePreview(destination: "Client Work", unmatched: nil, due: nil, start: nil))
        XCTAssertEqual(panel.previewText, "")
        wait(for: [second], timeout: 2)
        XCTAssertEqual(panel.previewText, "No match for %clzz · Inbox")
        panel.hide()
        XCTAssertEqual(panel.previewText, "")
    }
}
