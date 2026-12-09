# Make Docket easier to restart

**I’d start by making “Start here” take you straight to the task it names.** Docket already picks a ready task, captures stray thoughts, and remembers where you left off. The friction is in the handoff. A suggestion disappears, a capture quietly becomes another commitment for today, or a restart note lands on the wrong task. Adult ADHD research gives a reason to prioritize planning support and writing down distractions. Whether a particular Docket interaction helps is a usability question we can test. [Adult ADHD skills trial](https://pubmed.ncbi.nlm.nih.gov/20231319/) · [Adult ADHD cognitive behavioral therapy trial](https://jamanetwork.com/journals/jama/fullarticle/186469)

## Let “Start here” open the suggested task

When nothing is underway, Docket can name a specific ready task, even one outside Today. The next key clears that message. Give the suggestion one explicit action that takes the user to the named row and lets them go back. Imagine reopening Docket, seeing “Send Ana the signed page,” and jumping straight to it. Leave the decision to start with the user. If the task is broad, the outline already supports writing one concrete first step beneath it, such as “Open the signature request.” [Suggestion logic](../internal/tui/lift.go#L256) · [Return behavior](../SPEC.md#coming-back)

In one controlled study of 45 adults with ADHD and 45 matched controls, the largest group difference on a complex task occurred while forming a plan. Participants with ADHD could recall their plans about as well as controls in that experiment. This makes reducing the planning required *after seeing a cue* a promising design target. The study did not evaluate task-manager interfaces. [Fuermaier et al.](https://journals.plos.org/plosone/article?id=10.1371/journal.pone.0058338)

## Put the restart note on the task being interrupted

Start a second task while “Draft proposal” is still underway and Docket may suggest pressing `R` to leave a note on the proposal. **`R` edits the selected row**, which can now be the second task. The smallest fix is to say “Select Draft proposal, then press R to leave a note.” Teach the same move in the tutorial’s first exercise with a note someone could act on tomorrow, such as “Check the quote in paragraph three.” In general workplace experiments, briefly planning a return helped people attend to an interrupting task when they anticipated time pressure on returning. That is indirect evidence for the practice. The shortcut mismatch is visible in Docket’s own tests. [Switch scenario](../internal/tui/doing_test.go#L125) · [Shortcut behavior](../internal/tui/keys.go#L710) · [Leroy and Glomb](https://doi.org/10.1287/orsc.2017.1184)

## Park a distracting thought without adding it to Today

Suppose “renew my passport” comes to mind while writing. Capturing it with `a` from Today also picks it for today. On macOS, global Quick Capture already sends a plain line to Inbox. **Try teaching that route first.** If terminal users still encounter the problem, give Today an explicit Inbox-only capture that returns them to the same row. Preserve the existing shortcut for intentional daily commitments. Writing down distractions to handle later was part of a successful randomized trial in adults with ADHD. The trial evaluated an entire therapist-led program, so the benefit of this one technique remains uncertain. [Capture behavior](../SPEC.md#capture-and-pickers) · [Quick Capture](../macos/README.md#quick-capture) · [Safren et al.](https://jamanetwork.com/journals/jama/fullarticle/186469)

## Decide with ten real returns

Alternate the current and proposed “Start here” behavior across roughly ten comparable returns. After each one, answer two questions. **Did I begin the intended task without searching again? Did I actually want the suggestion?** Those answers distinguish navigation friction from an unhelpful recommendation. For the note fix, check the whole interaction. Switch from task A to B, follow the hint literally, then reopen A and read the note.

These are recommendations from a repository and literature review. Their relative value for the person using Docket still needs a real-work trial.
