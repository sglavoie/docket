# Docket workflows and opportunities

## What can already be used?

### Takeaway

Docket already addresses capture, deciding where to start, task breakdown, planning, feedback and recovery. Much of this is discoverable in the spec and working tutorial, while the short README only sketches it.

### Cited Findings

- Capture can be a plain line. The native shortcut saves to Inbox over the foreground app, preserves an unfinished draft and briefly shows a receipt. TUI capture from Today additionally picks the item for today. [Native quick capture](../../macos/README.md#quick-capture) · [TUI capture](../../SPEC.md#capture-and-pickers)
- A task already supports an optional resumption note written with `R`. The work and note are read back on return after ten minutes in terminals reporting focus. A launch into Today selects the sole doing task when Today contains it. Multiple doing rows give a count and a filter. [Left off](../../SPEC.md#left-off) · [Coming back](../../SPEC.md#coming-back) · [Current return logic](../../internal/tui/lift.go#L320)
- `/now` shows doing tasks and open steps, `/small` uses an estimate under 15 minutes or the quick tag, and `:context` narrows ready suggestions. Existing first-step cues teach `Enter`, then `o`; written event cues already render `after lunch:: call Ana`. [Built-ins, SPEC.md line 1792](../../SPEC.md#L1792) · [First-step cue](../../internal/tui/deliver.go#L75) · [Triggers](../../SPEC.md#triggers)
- Today separates carried commitments, offers a Next marker after completion, warns of overload and adjusts estimates using historical data. The two daily macOS notices open Today. `PLAN.md` deliberately deferred per-row timed reminders, timers, caps and streaks in milestone 30. [Today, SPEC.md line 705](../../SPEC.md#L705) · [Your pace](../../SPEC.md#your-pace) · [Notices](../../macos/README.md#notices) · [Milestone 30 deferred work](../../PLAN.md#consciously-deferred)

### Inferences

- Avoid treating new timers, generic focus views, generic daily reminders, or new trigger syntax as a first step. There are smaller improvements to workflows already present.

### Gaps

- Repository review establishes intended and implemented workflows. No observed user behavior was available.

## Where does useful guidance still require memory or decisions?

### Takeaway

The top opportunity is to make the recommended task directly reachable. Two additional candidates are separating an intrusive thought from a commitment in Today and moving the resumption workflow earlier in the tutorial.

### Cited Findings

- `startHere` selects an exact, ready, in-context row but returns formatted text. The message lasts until the next key. A near-deadline candidate can live outside Today. A normal jump can already find a row by name. Existing Next feedback has a stable row marker in Today and leaves the cursor where the user put it. [Suggestion logic](../../internal/tui/lift.go#L256) · [Coming back](../../SPEC.md#coming-back) · [Finishing a row](../../SPEC.md#finishing-a-row) · [Jump help](../../internal/tui/help.txt#L240)
- A stray thought captured with `a` while in Today becomes a commitment for today. The native capture shortcut already offers an Inbox-only route when no destination is specified. [SPEC.md line 774](../../SPEC.md#L774) · [Quick capture](../../macos/README.md#quick-capture)
- The tutorial opens as a real project. Its Essentials already covers creating, picking and completing a task. Starting work, writing a left-off note and opening `/now` are exercises further down under Today and doing. [Essentials](../../internal/tui/tutor.txt#L2) · [Today and doing](../../internal/tui/tutor.txt#L74) · [Tutorial contract](../../SPEC.md#L1431)

### Inferences

- Priority prototype: let a user jump to the exact named Start here row in one action, preserving ordinary back navigation, manual row order and state. Show the route alongside the suggestion or make it retrievable after it disappears. Keep current eligibility rules. Example: Docket names “Send landlord the signed page” on return. One jump goes to it with context and any `R` note. Compare time and keystrokes to reach the row, wrong-row visits and unnecessary switches.
- Test using the global capture with existing users first. Only if inflating Today is a real problem, offer a discoverable, explicit parking path inside Today, preserving intentional capture-and-pick and the current task under the cursor. Measure accidental additions and time to resume.
- Smallest experiment: move a worked “capture one real task → pick → start → leave a note → reopen” example to Essentials or the README. This requires no new key or data field. Measure successful first return without help.
- A lower-cost copy experiment: “picked on three days” is observable; the reason may be unclear work, a dependency, changed priorities or lack of time. Substitute factual language for “dodged” where visible and surface an existing appropriate alternative alongside splitting only if users need it. The underlying criterion explicitly checks a limited set of state changes. [Criterion](../../internal/tui/dodged.go#L116)

### Gaps

- Usability testing would establish whether direct navigation, parking distractions or tutorial discovery is actually the largest friction point. All are design hypotheses.

## Where might the time and reminder features give a misleading cue?

### Takeaway

Estimates use elapsed wall-clock intervals and a fixed eight-hour overload threshold. These can differ from effort and available time on a specific day. Daily Check in reports quantities.

### Cited Findings

- Pace needs eight qualifying pairs and estimates the median elapsed/estimated ratio from the newest twenty. The eight-hour threshold is independent of the hours left today. Counts address unestimated picks once enough personal history exists. [Your pace](../../SPEC.md#your-pace)
- Long-work suggestions use the clock hours traversed by same-day doing-to-done runs lasting at least thirty minutes, after ten runs. A same-day meeting while the task stays doing can therefore affect the evidence. [Your hours](../../SPEC.md#your-hours) · [Implementation](../../internal/tui/hours.go#L34)
- Check in says how many picks are open. Choosing it opens Today. The body can currently show only counts, which also avoids displaying task titles on the lock screen. [Notices](../../macos/README.md#notices)

### Inferences

- If overcommitment is an observed issue, test a single optional time budget for today and compare the existing estimates against that. Label estimates as deriving from logged elapsed time and show unestimated items so a short day or missing estimates do not silently look achievable. Preserve free picking. Compare warning relevance and whether the user reports a more realistic plan.
- A small alternative for daily Check in: keep its current notification volume and counts, and make opening it foreground an actual usable next step when appropriate. Preserve title privacy outside the app. No additional schedule or reminder system is required.

### Gaps

- No estimate accuracy, overload, missed-notice or personal capacity data was inspected. Only a user can validate which behavioral target deserves investment.
