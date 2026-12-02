import Foundation

// Docket.app reads the outline only through `docket ls`, which prints one row
// a line: the row in the row grammar, its text and then its fields as sigils,
// a tab, and where the row lives (`Alpha › TUI`).

/// One row as `docket ls` prints it.
struct DocketRow: Equatable {
    /// The row's text, without its fields and with the backslash that keeps a
    /// literal sigil in it taken off.
    let text: String
    /// Where it lives, as `Alpha › TUI`; empty for a project.
    let place: String
    /// Its state word, as `open` or `waiting`; empty for a note.
    let state: String

    var closed: Bool { state == "done" || state == "canceled" }

    /// Reads one line of `docket ls` output; nil for a blank line.
    init?(line: String) {
        let parts = line.split(separator: "\t", maxSplits: 1, omittingEmptySubsequences: false)
        guard let grammar = parts.first, !grammar.allSatisfy(\.isWhitespace) else { return nil }
        let place = parts.count > 1 ? String(parts[1]).trimmingCharacters(in: .whitespaces) : ""
        var words = grammar.split(separator: " ").map(String.init)
        var state = ""
        // The fields follow the text, and a sigil-looking word in the text is
        // escaped, so they are read from the end until the text begins.
        while let word = words.last, let field = Field(word) {
            if case .state(let value) = field { state = value }
            words.removeLast()
        }
        self.init(
            text: words.map(Self.unescaped).joined(separator: " "),
            place: place, state: state
        )
    }

    init(text: String, place: String, state: String = "open") {
        self.text = text
        self.place = place
        self.state = state
    }

    /// Every row in `docket ls` output, in its order.
    static func rows(in output: String) -> [DocketRow] {
        output.split(whereSeparator: \.isNewline).compactMap { DocketRow(line: String($0)) }
    }

    /// A word in the text loses one backslash before a sigil character, as
    /// Docket's own reader takes it off.
    static func unescaped(_ word: String) -> String {
        guard word.hasPrefix("\\"), let next = word.dropFirst().first,
              next == "\\" || "#@$*~!^%&".contains(next) else { return word }
        return String(word.dropFirst())
    }

    /// What a word after the text is, read as `docket ls` writes it.
    enum Field: Equatable {
        case state(String)
        /// A deadline, a flag, a tag, a start day, a repeat, a context, a
        /// colour or a pin.
        case other

        init?(_ word: String) {
            switch word {
            case "!", "^": self = .other
            default:
                if word.hasPrefix("$"), Self.states.contains(String(word.dropFirst())) {
                    self = .state(String(word.dropFirst()))
                } else if word.hasPrefix("@@"), Self.isDay(word.dropFirst(2)) {
                    self = .other
                } else if word.hasPrefix("@"), Self.isDay(word.dropFirst()) {
                    self = .other
                } else if word.hasPrefix("##"), word.count > 2, word.dropFirst(2).first?.isLetter == true {
                    self = .other
                } else if word.hasPrefix("#"), word.count > 1, word.dropFirst().first?.isLetter == true {
                    self = .other
                } else if word.hasPrefix("*"), Self.isInterval(word.dropFirst()) {
                    self = .other
                } else if word.hasPrefix("~"), Self.isColour(word.dropFirst()) {
                    self = .other
                } else {
                    return nil
                }
            }
        }

        /// The states `docket ls` spells; a note has none, or `$note`.
        static let states: Set<String> = ["open", "doing", "waiting", "done", "canceled", "parked", "note"]

        /// A count and `d`, `w`, `m` or `y`, as `docket ls` writes a repeat.
        static func isInterval(_ s: Substring) -> Bool {
            guard let unit = s.last, "dwmy".contains(unit) else { return false }
            let count = s.dropLast()
            return !count.isEmpty && count.allSatisfy(\.isNumber)
        }

        /// A colour name or `#rrggbb`, as `docket ls` writes a colour.
        static func isColour(_ s: Substring) -> Bool {
            if s.hasPrefix("#") {
                return s.count == 7 && s.dropFirst().allSatisfy(\.isHexDigit)
            }
            return !s.isEmpty && s.allSatisfy { $0.isLetter && $0.isLowercase }
        }

        /// `YYYY-MM-DD`, as `docket ls` writes every day.
        static func isDay(_ s: Substring) -> Bool {
            let parts = s.split(separator: "-", omittingEmptySubsequences: false)
            return parts.count == 3 && parts[0].count == 4 && parts[1].count == 2 && parts[2].count == 2
                && parts.allSatisfy { $0.allSatisfy(\.isNumber) }
        }
    }
}
