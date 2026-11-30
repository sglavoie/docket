import Foundation

/// What quick capture can complete a sigil to, read from the whole outline as
/// `docket ls` prints it with no filter (`:export`'s form, tab-indented): the
/// tags and contexts in use, most used first, and the places a `%name`
/// completes to, each with the word that files a row there.
struct DocketVocabulary: Equatable {
    struct Destination: Equatable {
        let index: Int
        let word: String
    }

    /// Tag names in use, most used first, then by name; a tag with values
    /// (`#p=1`) counts as its name.
    let tags: [(name: String, count: Int)]
    let contexts: [(name: String, count: Int)]
    /// The Inbox, the projects, then every heading as `Project › Heading`:
    /// the order the capture line matches a `%name` against.
    let places: [String]
    /// Places offered after `%`, with an index into the routing order and a
    /// word that routes to that exact place. Worked out once per outline.
    let destinations: [Destination]

    static let empty = DocketVocabulary(tags: [], contexts: [], projects: [], headings: [])

    private init(
        tags: [(name: String, count: Int)], contexts: [(name: String, count: Int)],
        projects: [String], headings: [String]
    ) {
        self.tags = tags
        self.contexts = contexts
        let places = ["Inbox"] + projects + headings
        self.places = places
        var matches: [String: DocketSigilCompleter.PlaceMatch] = [:]
        destinations = places.indices.dropFirst().compactMap { index in
            // Try the heading's own words first, then the rest of its path.
            let parts = places[index].components(separatedBy: " › ")
            let words = parts.reversed().flatMap {
                DocketSigilCompleter.routingCase($0).split(whereSeparator: \.isWhitespace)
            }
            let heading = index > projects.count
            for word in words.map(String.init) {
                guard let match = matches[word] ?? DocketSigilCompleter.bestPlace(word, in: places) else { continue }
                matches[word] = match
                if match.index == index && (!heading || match.unique) {
                    return Destination(index: index, word: word)
                }
            }
            return nil
        }
    }

    static func == (a: DocketVocabulary, b: DocketVocabulary) -> Bool {
        a.tags.map(\.name) == b.tags.map(\.name) && a.tags.map(\.count) == b.tags.map(\.count)
            && a.contexts.map(\.name) == b.contexts.map(\.name) && a.contexts.map(\.count) == b.contexts.map(\.count)
            && a.places == b.places && a.destinations == b.destinations
    }

    /// Reads `docket ls` output with no filter.
    init(export: String) {
        var tagUse: [String: Int] = [:]
        var contextUse: [String: Int] = [:]
        var sawInbox = false
        var projects: [String] = []
        var headings: [String] = []
        var path: [String] = []
        for raw in export.split(whereSeparator: \.isNewline) {
            let depth = raw.prefix { $0 == "\t" }.count
            var line = raw.dropFirst(depth)
            // A body line follows its row after `>`; a row that would read as
            // one is written after a backslash.
            if line.hasPrefix(">") { continue }
            if line.hasPrefix("\\") { line = line.dropFirst() }
            var words = line.split(separator: " ").map(String.init)
            if words.first == "//" { words.removeFirst() }
            // The fields follow the text, and a sigil in the text is escaped,
            // so they are read from the end until the text begins.
            while let word = words.last, Self.isField(word) {
                if word.hasPrefix("##") {
                    contextUse[String(word.dropFirst(2)), default: 0] += 1
                } else if word.hasPrefix("#"), word.dropFirst().first?.isLetter == true {
                    let name = word.dropFirst().split(separator: "=", maxSplits: 1).first.map(String.init) ?? ""
                    tagUse[name, default: 0] += 1
                }
                words.removeLast()
            }
            let text = words.map(DocketRow.unescaped).joined(separator: " ")
            let label = text.hasSuffix(":") ? String(text.dropLast()) : text
            path = Array(path.prefix(depth))
            if depth == 0 {
                if !sawInbox, text == "Inbox" {
                    sawInbox = true
                } else {
                    projects.append(text)
                }
            } else if text.hasSuffix(":"), depth <= path.count {
                headings.append((path + [label]).joined(separator: " › "))
            }
            if depth <= path.count { path.append(label) }
        }
        self.init(
            tags: Self.byUse(tagUse), contexts: Self.byUse(contextUse),
            projects: projects, headings: headings
        )
    }

    private static func isField(_ word: String) -> Bool {
        if DocketRow.Field(word) != nil { return true }
        // A deadline or start with a time, which DocketRow does not read.
        return word.hasPrefix("@") && word.drop { $0 == "@" }.first?.isNumber == true
    }

    private static func byUse(_ use: [String: Int]) -> [(name: String, count: Int)] {
        use.filter { !$0.key.isEmpty }
            .sorted { $0.value != $1.value ? $0.value > $1.value : $0.key < $1.key }
            .map { (name: $0.key, count: $0.value) }
    }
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

/// Completes the sigil being typed as Docket's capture line does: a `#tag` or
/// `##context` in use, most used first; a `$state`; a date word after `@` or
/// `@@`; a `~colour`; and a `%name` for a project or heading, with a word
/// Docket files the row there by.
enum DocketSigilCompleter {
    // internal/sigil StateNames and ColorNames, and internal/tui dateWords.
    static let states = ["open", "doing", "waiting", "done", "canceled", "parked", "note"]
    static let colours = [
        "red", "orange", "yellow", "lime", "green", "teal", "cyan",
        "blue", "indigo", "purple", "magenta", "pink", "brown", "gray",
    ]
    static let dateWords = ["today", "tomorrow", "mon", "tue", "wed", "thu", "fri", "sat", "sun", "eow", "eom"]

    /// `before` is the line up to the caret; nil when nothing completes there.
    static func complete(_ before: String, vocabulary: DocketVocabulary) -> DocketCompletion? {
        guard let last = before.last, !last.isWhitespace else { return nil }
        let token = String(before.split(separator: " ", omittingEmptySubsequences: false).last ?? "")
        guard let mark = token.first else { return nil }
        if mark == "%" {
            return place(token, vocabulary: vocabulary)
        }
        let prefix: String
        let offers: [(String, String)]
        if token.hasPrefix("@@") {
            prefix = "@@"
            offers = dateWords.map { ($0, "") }
        } else if token.hasPrefix("##") {
            prefix = "##"
            offers = vocabulary.contexts.map { ($0.name, String($0.count)) }
        } else {
            prefix = String(mark)
            switch mark {
            case "#": offers = vocabulary.tags.map { ($0.name, String($0.count)) }
            case "$": offers = states.map { ($0, "") }
            case "@": offers = dateWords.map { ($0, "") }
            case "~": offers = colours.map { ($0, "") }
            default: return nil
            }
        }
        let typed = token.dropFirst(prefix.count).lowercased()
        let items = offers.filter { $0.0.lowercased().hasPrefix(typed) }
            .map { DocketCompletion.Item(label: prefix + $0.0, detail: $0.1, insert: prefix + $0.0) }
        let exact = items.contains { $0.insert.lowercased() == token.lowercased() }
        guard !items.isEmpty, !(exact && items.count == 1) else { return nil }
        return DocketCompletion(token: token, items: items, exact: exact)
    }

    /// The projects and headings a `%name` could mean, best first.
    private static func place(_ token: String, vocabulary: DocketVocabulary) -> DocketCompletion? {
        let typed = String(token.dropFirst())
        var hits: [(item: DocketCompletion.Item, rank: Int, index: Int)] = []
        for destination in vocabulary.destinations {
            let name = vocabulary.places[destination.index]
            if let score = rank(name, typed), score <= 2 {
                hits.append((.init(label: name, detail: "", insert: "%" + destination.word), score, destination.index))
            }
        }
        hits.sort { $0.rank != $1.rank ? $0.rank < $1.rank : $0.index < $1.index }
        guard let first = hits.first else { return nil }
        let items = hits.map(\.item)
        let exact = !typed.isEmpty && bestPlace(typed, in: vocabulary.places)?.index == first.index
        if items.count == 1, exact, routingCase(first.item.insert) == routingCase(token) { return nil }
        return DocketCompletion(token: token, items: items, exact: exact)
    }

    struct PlaceMatch {
        let index: Int
        var unique: Bool
    }

    /// internal/tui `match(query, 2, targets)` takes the best rank and breaks
    /// ties in list order. Headings with a tied best rank are left out of the
    /// suggestions for that word.
    static func bestPlace(_ query: String, in places: [String]) -> PlaceMatch? {
        var best: PlaceMatch?
        var bestRank = 3
        for (index, place) in places.enumerated() {
            guard let score = rank(place, query), score <= 2 else { continue }
            if score < bestRank {
                best = PlaceMatch(index: index, unique: true)
                bestRank = score
            } else if score == bestRank {
                best?.unique = false
            }
        }
        return best
    }

    /// internal/tui `rank`: 0 for a start, 1 for the start of a word, 2 for
    /// anywhere inside, 3 for its letters in order; nil for no match.
    static func rank(_ name: String, _ query: String) -> Int? {
        let n = routingCase(name), q = routingCase(query)
        if q.isEmpty { return 0 }
        if let found = n.range(of: q, options: .literal) {
            if found.lowerBound == n.startIndex { return 0 }
            switch n.unicodeScalars[..<found.lowerBound].last?.properties.generalCategory {
            case .uppercaseLetter, .lowercaseLetter, .titlecaseLetter, .modifierLetter, .otherLetter, .decimalNumber:
                return 2
            default:
                return 1
            }
        }
        var rest = q.unicodeScalars[...]
        for scalar in n.unicodeScalars where rest.first == scalar {
            rest = rest.dropFirst()
        }
        return rest.isEmpty ? 3 : nil
    }

    /// Go's strings.ToLower maps one rune at a time. In particular, it maps
    /// capital dotted I to one rune, and capital sigma always to ordinary σ.
    static func routingCase(_ text: String) -> String {
        if text.utf8.allSatisfy({ $0 < 128 }) { return text.lowercased() }
        return text.unicodeScalars.map { $0 == "İ" ? "i" : String($0).lowercased() }.joined()
    }
}
