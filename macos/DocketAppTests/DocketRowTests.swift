@testable import Docket
import XCTest

final class DocketRowTests: XCTestCase {
    func testALineIsTheRowsTextFieldsAndPlace() {
        let row = DocketRow(line: "Call Ann ! @2026-11-19 @@2026-11-18 *2w #home #est=2h ##phone ~red ^ $open\tInbox › Work")
        XCTAssertEqual(row, DocketRow(text: "Call Ann", place: "Inbox › Work", state: "open"))
    }

    func testAnEscapedSigilStaysTextAndProseIsNotAField() {
        XCTAssertEqual(DocketRow(line: "Price is \\$5 and \\#notag $open\tInbox")?.text, "Price is $5 and #notag")
        // A word the grammar cannot read is written bare; read from the end,
        // the fields stop at the first word that is not one.
        XCTAssertEqual(DocketRow(line: "Refactor *args $waiting\tCode")?.text, "Refactor *args")
        XCTAssertEqual(DocketRow(line: "Refactor *args $waiting\tCode")?.state, "waiting")
        XCTAssertEqual(DocketRow(line: "Ship $foo $open\tCode")?.text, "Ship $foo")
        XCTAssertEqual(DocketRow(line: "Work:\t")?.state, "")
        XCTAssertNil(DocketRow(line: "  "))
        XCTAssertEqual(DocketRow.rows(in: "A $open\tP\n\nB $done\tP\n").map(\.text), ["A", "B"])
    }

    func testGoToTypesWhatAPersonWould() {
        XCTAssertEqual(DocketGoTo.steps(for: " Call\nAnn "), [.escape, .key("f"), .text("Call Ann"), .enter])
        XCTAssertEqual(DocketGoTo.steps(for: " "), [])
    }
}
