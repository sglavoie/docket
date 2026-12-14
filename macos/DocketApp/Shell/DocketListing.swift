import Foundation

/// Reads one `docket ls` filter after another, off the main thread, and hands
/// back each run's rows; nil when any run failed, so nothing stale is shown.
enum DocketListing {
    static func read(
        _ target: DocketCommandTarget, filters: [String], timeout: TimeInterval = 20,
        completion: @escaping ([[DocketRow]]?) -> Void
    ) {
        DispatchQueue.global(qos: .utility).async {
            var answers: [[DocketRow]] = []
            for filter in filters {
                let result = DocketCommand.runNow(target, arguments: ["ls", filter], timeout: timeout)
                guard result.succeeded else {
                    NSLog("Docket: ls %@: %@", filter, result.failure)
                    DispatchQueue.main.async { completion(nil) }
                    return
                }
                answers.append(DocketRow.rows(in: result.stdout))
            }
            DispatchQueue.main.async { completion(answers) }
        }
    }
}

/// Shows a row in Docket by typing what a person would: `Esc`, which ends
/// whatever is open and keeps what was typed in it, then `f`, the row's text
/// into Go to, and `Enter`. Go to opens the row among its siblings, as a jump,
/// so `Ctrl+O` comes back. Nothing in the outline changes: Go to only moves.
/// While no Docket is running, showing it starts one and the keys after `Esc`
/// wait for its first title. A `docket://row/<id>` link is typed the same way:
/// Go to reads it and opens the row it names.
enum DocketGoTo {
    /// The keys, in order: each a key press or text, as the surface takes it.
    enum Step: Equatable {
        case escape, enter
        case key(String)
        case text(String)
    }

    static func steps(for text: String) -> [Step] {
        let line = text.split(whereSeparator: \.isWhitespace).joined(separator: " ")
        guard !line.isEmpty else { return [] }
        return [.escape, .key("f"), .text(line), .enter]
    }
}
