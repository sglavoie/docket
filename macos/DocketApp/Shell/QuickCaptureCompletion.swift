import Foundation

/// What quick capture can complete a sigil to, as `docket --capture-vocabulary`
/// prints it. Go decides what each sigil takes and which word files a row in
/// each place; the panel only narrows what it was given.
struct DocketVocabulary: Decodable, Equatable {
    struct Value: Decodable, Equatable {
        let name: String
        /// How many rows carry a tag or context; nil for a fixed value.
        let count: Int?
    }

    struct Place: Decodable, Equatable {
        let label: String
        /// The label as a `%name` is matched against it.
        let key: String
        /// The word that files a row in exactly this place; nil when none does.
        let word: String?
    }

    /// The values each mark takes, by `#`, `##`, `$`, `@`, `@@` and `~`.
    let marks: [String: [Value]]
    /// Every place a `%name` can mean, in the order a tie is settled.
    let places: [Place]

    static let empty = DocketVocabulary(marks: [:], places: [])
}

/// What the sigil before the caret could become.
struct DocketCompletion: Equatable {
    struct Item: Equatable {
        /// What the list shows, as `#home` or `Alpha › TUI`.
        let label: String
        /// Said after it, dimmed: how many rows carry a tag or context.
        let detail: String
        /// What replaces the token: the finished sigil.
        let insert: String
    }

    /// The word being completed, the text just before the caret.
    let token: String
    let items: [Item]
    /// Whether the token already stands as typed, so Enter sends the line
    /// rather than taking the first item.
    let exact: Bool
}

/// Narrows the vocabulary to what the sigil being typed could become.
enum DocketSigilCompleter {
    /// `before` is the line up to the caret; nil when nothing completes there.
    static func complete(_ before: String, vocabulary: DocketVocabulary) -> DocketCompletion? {
        guard let last = before.last, !last.isWhitespace else { return nil }
        let token = String(before.split(separator: " ", omittingEmptySubsequences: false).last ?? "")
        if token.hasPrefix("%") { return place(token, vocabulary: vocabulary) }
        // The longest mark first, so `##` is not read as `#`.
        guard let (mark, values) = vocabulary.marks.sorted(by: { $0.key.count > $1.key.count })
            .first(where: { token.hasPrefix($0.key) }) else { return nil }
        let typed = token.dropFirst(mark.count).lowercased()
        let items = values.filter { $0.name.lowercased().hasPrefix(typed) }.map {
            DocketCompletion.Item(label: mark + $0.name, detail: $0.count.map(String.init) ?? "", insert: mark + $0.name)
        }
        let exact = items.contains { $0.insert.lowercased() == token.lowercased() }
        guard !items.isEmpty, !(exact && items.count == 1) else { return nil }
        return DocketCompletion(token: token, items: items, exact: exact)
    }

    /// The projects and headings a `%name` could mean, best first: those it
    /// starts, then those with a word it starts, then those holding it.
    private static func place(_ token: String, vocabulary: DocketVocabulary) -> DocketCompletion? {
        let typed = token.dropFirst().lowercased()
        let hits = vocabulary.places.enumerated()
            .compactMap { index, place in rank(place.key, typed).map { (place: place, rank: $0, index: index) } }
            .sorted { ($0.rank, $0.index) < ($1.rank, $1.index) }
            .map(\.place)
        let offered = hits.compactMap { place in
            place.word.map { DocketCompletion.Item(label: place.label, detail: "", insert: "%" + $0) }
        }
        guard let first = offered.first else { return nil }
        let exact = !typed.isEmpty && hits.first?.label == first.label
        if offered.count == 1, exact, first.insert == "%" + typed { return nil }
        return DocketCompletion(token: token, items: offered, exact: exact)
    }

    private static func rank(_ key: String, _ typed: String) -> Int? {
        if typed.isEmpty || key.hasPrefix(typed) { return 0 }
        guard let found = key.range(of: typed, options: .literal) else { return nil }
        let before = key[..<found.lowerBound].last
        return before.map { $0.isLetter || $0.isNumber } == true ? 2 : 1
    }
}
