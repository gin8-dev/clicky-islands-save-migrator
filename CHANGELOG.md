# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Changed
- Repairs now use a built-in reference (`internal/reference/data/clicky-islands-1.2.0.json`, 9.8 KB, game IDs and
  counts only) instead of a fresh full-game save. An external fresh save can still be used with `repair --reference`.
- New structural migration engine (`internal/migrate`) replaces the byte-pattern prototype. On 300 random saves it
  produces byte-identical output to the prototype, and it reproduces both in-game-verified repairs from the built-in
  reference alone.
- Reorganised the v0.1 prototype into the project layout: `cmd/clicky-migrator` (CLI), `cmd/clicky-migrator-gui`
  (Windows GUI), and `internal/` packages for migration, file I/O, GUI and build info.
- The CLI now runs on every platform, uses a `repair` subcommand and reports errors instead of panicking.
- The achievement repair is now opt-in in the CLI (`--add-missing-achievements`), because it has no in-game effect.

### Added
- Windows wizard (`ClickyIslandsSaveMigrator.exe`) built on the native TaskDialog: welcome, detected saves and
  actions (repair, demo import, check after playing, restore a snapshot), a plain-language report with expandable
  details, a "before installing" page that shows live whether the game is running and only enables Install after
  confirmation, a progress page, and result pages. It uses the same engine and safety checks as the CLI, runs one
  instance at a time, needs no runtime, and opens the browser or Explorer only on explicit clicks.
- The wizard flow (`internal/wizard`) is platform-independent and fully tested on Linux. The Windows renderer
  (`internal/gui`) is tested end-to-end on Windows on an invisible desktop, driving the real dialog through a repair.
- `--selftest` and `--selftest-ui-hidden` for CI: check that common controls v6 are active and that every kind of
  page renders.
- Windows resource writer (`internal/winres`, standard library only) and application manifest: common controls v6,
  `asInvoker` (never asks for administrator rights), per-monitor DPI awareness, UTF-8.
- Safe installation into the game's save folder (`internal/install`, CLI `repair --install` / `import-demo --install`):
  refuses while Clicky Islands runs (checked again right before writing), fingerprints source and target with SHA-256
  and re-checks them before the snapshot and before writing, takes a verified snapshot first, writes atomically,
  reads the result back, and restores the previous save automatically if verification fails. A repair is refused if
  a backup has more playtime than the live save (override: `--allow-older-live`). Importing over an existing full
  save needs `--replace-existing`. Nothing is written without `--yes`.
- Permanent snapshots (`internal/backup`) of the full game's `saves` and `saves_backup` folders and the demo's `saves`
  folder in `Documents\Clicky Islands Save Migrator\Backups`, with a manifest of sizes, SHA-256 and playtimes. They
  are assembled in a hidden folder and only become visible once complete and verified. CLI `snapshot`, `snapshots`.
- `rollback`: restores the full game's folders from a snapshot (never the demo's), after snapshotting the current
  state so the rollback can be undone.
- `verify`: after playing, checks that the repair persisted, playtime moved forward and no artifact was lost
  (detects Steam Cloud overwrites).
- Game-process detection (`internal/procs`) via Toolhelp32 on Windows and `/proc` on Linux (Proton).
- Shared user-facing instructions (`internal/texts`) for Steam Cloud and in-game checks.
- Compatibility checks before any change: unknown artifacts (owned, in the pool or equipped), more pool copies than
  the game creates, schema problems. Unknown achievements only disable the optional achievement repair.
- Every result is verified before it is returned: re-parsed, untouched fields byte-identical, owned artifacts and
  existing pool entries unchanged, additions exactly as planned, and a second run finds nothing to do.
- CLI `repair` and `import-demo` (dry run unless `--out` is given) and `reference`. `inspect` and `scan` show whether a
  save needs the repair and whether it started in the demo.
- Strict structural Godot 4 Variant reader and writer (`internal/variant`). It validates every byte, rejects
  unsupported types, class/script-typed containers, bad padding, forged counts and excessive nesting, and never panics.
  Every value it decodes re-encodes byte-identically. All 55 real save files in the private collection round-trip exactly.
- Verified field splicing: only the replaced values and the length prefix change, and the result is re-parsed and checked.
- Save schema check and progression statistics (`internal/save`). Root fields are looked up by name (their order differs
  between saves). Unknown fields or unexpected types block modification but still allow inspection.
- Save discovery (`internal/discover`) for the full game's saves, rotating and reset backups, and the demo's save folder.
- CLI commands `scan` and `inspect` (text or `--json`). `scan` sorts each account's files by playtime and warns when
  a backup is ahead of the live save.
- Synthetic save builder for tests (`internal/savetest`) and fuzz tests for the decoder, file parser and schema check.
- Golden tests that reproduce the in-game-verified repairs byte for byte from private real saves.
- MIT license, build script producing Windows binaries with `SHA256SUMS`.

## [0.1.0] - 2026-11-30

Experimental prototype (not publicly released): byte-pattern repair of the artifact pool and achievement definitions
using a fresh full-game reference save, with native Windows dialogs.
