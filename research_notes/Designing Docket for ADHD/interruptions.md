# Interruptions and remembering intentions

## Where could Docket make a work switch easier?

### Takeaway

The app already saves a useful one-line restart note. Its prompt can direct attention to a different row from the one its suggested key actually edits.

### Cited Findings

- Starting a second task can say “First has no left-off note: R writes one.” The test starts Second while First is still doing. Pressing R then edits Second, since R always edits the cursor's row. The same test documents that a note written on Second leaves First without a note. [Switch scenario](../../internal/tui/doing_test.go) · [Cue construction](../../internal/tui/change.go) · [R handling](../../internal/tui/keys.go)
- Leroy and Glomb found across four studies that a brief plan for returning to interrupted work could reduce attention residue and preserve performance on the interrupting task when people anticipated time pressure on return. This was general workplace research. [Leroy and Glomb, 2018](https://doi.org/10.1287/orsc.2017.1184)
- In a general-population lab task, having the interrupted display available just before a switch supported faster resumption afterwards. The result concerns display availability during the switch and resumption lag on a laboratory task. [Altmann and Trafton](https://www.interruptions.net/literature/Altmann-CogSci04.pdf)

### Inferences

- Keep R predictable. Tell the user where to go before pressing it, e.g. “Invoice has no left-off note · find Invoice with f, then R.” This uses the existing picker as needed. Plain wording such as “R on Invoice writes a note” is smaller if space is scarce. A note such as “Open March’s invoice and check line 4” gives the returning user a concrete starting point.
- For an unexpected interruption where no note was written, prototype a small fallback for one doing parent with an actionable child. In the existing return line, show e.g. “Doing: Submit expenses · first ready step: Open the March receipt.” Preserve a user's own note whenever present, maintain outline order and apply current readiness and context. This is an inference to test.

### Gaps

- Neither study establishes that a particular shortcut, a restart cue after ten minutes, or the suggested fallback improves adult ADHD symptoms. The target mismatch can be verified from the code independent of those clinical questions.

## Which cues already exist and what does the science suggest?

### Takeaway

External reminders can support delayed intentions. Docket already implements several relevant tools. Improving the action available when the user sees a cue merits testing ahead of introducing new reminder schedules.

### Cited Findings

- The existing R note is shown at launch, on taking work up, and after a qualifying focus change. Multiple doing rows can reduce the return message to a count and a filter. Docket already supports a trigger phrase, e.g. `after lunch:: call Ana`, quick capture, a doing row in the menu bar and two adjustable daily notifications. Its check-in currently gives open-pick counts and opens Today. [Return implementation](../../internal/tui/lift.go) · [Triggers and return rules](../../SPEC.md) · [macOS contract](../../macos/README.md)
- In four online experiments with 1,196 participants, externalizing a delayed intention improved performance on a brief laboratory task. Participants chose reminders more often with higher memory load or expected distraction. The related task weakly predicted a naturalistic intention. The participants were not recruited for ADHD. [Gilbert, 2015](https://samgilbert.net/pubs/Gilbert2015QJEP.pdf)
- A small adult ADHD study (29 adults with ADHD, 24 controls) found group differences in remembering everyday intentions despite similar performances on the laboratory tasks used. A separate study (45 adults with ADHD without stimulant treatment and 45 controls) found the largest difference in planning within its complex laboratory task. These studies clarify what can be difficult and how measurement context matters. [Altgassen et al.](https://doi.org/10.1007/s12402-018-0273-x) · [Fuermaier et al.](https://pubmed.ncbi.nlm.nih.gov/23484020/)
- An everyday diary experiment with 196 adults including 98 with ADHD assigned participants to three ways to encode an intention. Imagining the desired outcome showed the strongest benefit. Imagining the process showed a moderate benefit only among the ADHD participants. An earlier study from the group found a general imagery benefit that became nonsignificant after adjusting for verbal ability. [Stelz et al., 2026](https://pubmed.ncbi.nlm.nih.gov/42475007/) · [Altgassen et al., 2026](https://pubmed.ncbi.nlm.nih.gov/41684048/)

### Inferences

- In a trial of check-in, leave the macOS alert and its current frequency intact. Once the user chooses it, have Today point at a previously chosen, currently actionable pick or an active task's restart note. This moves the actionable content inside the user's workspace and preserves notification privacy. Respect waiting-only days and current context. This design is an extrapolation from cognitive offloading.
- A zero-code experiment for a task that keeps slipping is to spend a few seconds imagining its personally meaningful outcome when picking it. That specific mental strategy has some direct ADHD-population evidence. The exact software feature to deliver it remains an open question, and a mandatory capture field would burden every task.

### Gaps

- No evidence identified here sets an optimal number of notices, daily picks, or break length, or shows that itemizing task titles in an alert beats an equivalent in-app cue.

## How could one person test the recommendations?

### Takeaway

Measure the real task the cue is meant to improve, including whether it is worth the effort. Keep the test manual and small.

### Cited Findings

- The interruption literature uses time from the interruption ending until the next action in the original task as an observable measure. Adult ADHD data show that performance can differ across laboratory and everyday settings. [Altmann and Trafton](https://www.interruptions.net/literature/Altmann-CogSci04.pdf) · [Altgassen et al.](https://doi.org/10.1007/s12402-018-0273-x)

### Inferences

- For roughly ten genuine returns, alternate ordinary Docket use with a concrete left-off note or fallback. Keep one short tally at day's end: “Did I restart directly, or reconstruct where I was?” If taking a note repeatedly costs more than it saves, drop the change. For the misplaced R hint a direct check is even cheaper: switch from A to B, follow the instructions literally, reopen A, and verify that A contains the intended note.

### Gaps

- This is a personal usability trial, and any result depends on the tasks and interruption types sampled.
