# CLAUDE.md

Docket v2 is a from-scratch rewrite on an unrelated history, now on `main`.
v1 lives on the frozen `v1` branch: nothing here shares code or rules with it,
and no release is ever tagged from it, since its workflow would rewrite the cask.

[`SPEC.md`](SPEC.md) is the contract: the six rules, the model and the keys. Read
it before changing behaviour, and change it in the same commit as any behaviour
it describes.

```bash
just build   # bin/docket
just test
just check   # fmt, vet, test, README animation is current
just run     # against ./dev.db, never the real database; seeds it if absent
just seed    # replace ./dev.db with ~6,000 tasks in 48 projects
just mac-install  # build Docket.app and put it in /Applications
```

## Layers

- `internal/outline`: the tree and its three operations. No SQL, no terminal.
- `internal/sigil`: the typed line and the fields it stands for, both ways.
- `internal/store`: SQLite. Appends to the log and updates state in one
  transaction.
- `internal/tui`: view state and keys. It changes the tree only through
  operations, so everything it does is undoable and logged.
- `macos/`: Docket.app, which runs `docket` in an embedded Ghostty terminal.
  It reaches the outline only through `docket`, `docket add` and `docket ls`;
  [`macos/README.md`](macos/README.md) is its contract.

## Rules for changes

- A new stored value is a new field name, not a schema change.
- A new key must be a motion, an operator or an act on rows, as rule 4 in
  `SPEC.md` defines them.
- Never add a confirmation, a dialog, or a second route to an existing act.
- Keep this file short. Detail belongs in `SPEC.md` or in a test.
