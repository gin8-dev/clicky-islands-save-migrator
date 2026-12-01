# Design decisions

Agreed 2026-11-30 to 2026-12-01. Evidence for each decision is in [research-notes.md](research-notes.md).

## Scope

| # | Decision |
|---|----------|
| 1, 17 | v1 supports two flows: **Repair a demo-derived full save** and **Import from demo** (experimental until validated once in the game). Import never modifies the demo save. If a full save already exists, import shows both saves side by side, requires explicit confirmation and takes a snapshot first. |
| 4, 18 | No achievement repair in the GUI: missing entries have no effect in the game. The report shows an informational note instead. A hidden CLI flag keeps the historical repair reproducible for tests. Achievements are never awarded. |
| 5 | Pool rule: append reference entries, in reference order and with their repeats, only for artifact IDs that are neither owned nor in the pool. Existing entries are never removed, reordered or topped up. The rule is idempotent. |
| 19 | Draft a bug report for Karrot Games (root cause and suggested fix), which the maintainer posts. |

## Core and safety

| # | Decision |
|---|----------|
| 2 | Strict structural Godot Variant reader: parse the whole file, reject unknown types or trailing bytes, look keys up by name (order varies). Write by splicing only the target value's bytes, then re-parse and assert that every other root value is byte-identical. |
| 3 | The app installs the file itself: temp file in the same folder, fsync, re-hash the live source (SHA-256), re-check that the game isn't running, atomic replace, then verify the installed bytes. |
| 7 | Permanent snapshots of the entire `saves\` and `saves_backup\` folders in `Documents\Clicky Islands Save Migrator\Backups\<timestamp>\`, with a manifest (hashes, progress stats). Never deleted by the tool. |
| 12 | The embedded, versioned reference holds only IDs and counts: the 210 pool entries in order, the 45 achievement IDs with default 0, the 10 demo artifact IDs, the 15 demo achievement IDs and the expected types of the root fields. It applies only to `_1_0_0` saves. |
| 13 | Unknown artifact IDs, field types or save versions mean inspection is read-only and nothing is changed. Unknown achievement IDs do not block the pool repair. |
| 14 | The live save is selected automatically. Backups (ring and `backup_reset_*`) are listed read-only, sorted by `time_played_in_secs`. Migration is blocked if any backup or snapshot shows more playtime than the live save. Picking a backup as the source is only possible under "Advanced". |
| 15 | An external fresh-save reference is available in the CLI only. |
| 16 | Installing is blocked while `Clicky Islands.exe` runs, and this is re-checked right before writing. Steam Cloud is handled by instructions plus a confirmation checkbox; no automatic changes. |
| 24 | Rollback restores a whole snapshot (both folders), after first snapshotting the current state. The same safety checks apply. |
| 25 | "Verify after playing" re-inspects the live save to confirm the repair persisted and progress didn't go backwards. |

## Product

| # | Decision |
|---|----------|
| 6 | GUI: native Win32 TaskDialog wizard reached directly from Go, with no extra libraries. Switch to lxn/walk only if a page truly needs a table. |
| 9 | Go (user-local toolchain at `~/.local/go`), pure Go, no CGO. |
| 22 | Wizard pages: Welcome → Detected saves and action → Report → Before installing → Working → Confirm → Done. |
| 23 | Two programs: `ClickyIslandsSaveMigrator.exe` (GUI only) and `clicky-migrator.exe` (CLI: `scan`, `inspect`, `repair`, `import-demo`, `snapshots`, `rollback`, `--json`). |
| 26 | English only, with all user-facing text kept in one place for later translation. |
| 8, 21 | MIT license. Repo `gin8-dev/clicky-islands-save-migrator`, Go module `github.com/gin8-dev/clicky-islands-save-migrator`. |
| 20 | The README states that the behaviour was confirmed by examining how the game loads saves. No game code is quoted or distributed. |
| 27 | First public release v0.2.0 (GitHub pre-release), v1.0.0 after community feedback. Releases include `SHA256SUMS` and build provenance, plus a README section on SmartScreen. Code signing (e.g. SignPath) comes later. |
| 28 | Original icon (island and transfer arrow) drawn as SVG and converted to `.ico`. No game art. |

## Roadmap

- **M0**: commit the v0.1 prototype as the baseline, then set up the module layout (`variant`, `save`, `reference`, `migrate`, `backup`, `install`, `discover`, `gui`, `cmd/...`).
- **M1**: structural reader and splice writer; fuzz tests and malformed-input tests; golden tests against private saves (via an environment variable, skipped in CI); generated fake fixtures; `inspect` and `scan` CLI commands.
- **M2**: embedded reference plus compatibility checks; `repair` and `import-demo` that write only to an output path.
- **M3**: discovery, fingerprints, process check, snapshots, atomic install, rollback, verify-after-playing.
- **M4**: TaskDialog wizard.
- **M5**: README, CI (tests on Linux and Windows, tag-triggered release), license, icon, changelog, Windows test pass, bug report draft.
