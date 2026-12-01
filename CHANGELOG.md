# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Changed
- Reorganised the v0.1 prototype into the project layout: `cmd/clicky-migrator` (CLI), `cmd/clicky-migrator-gui`
  (Windows GUI), and `internal/` packages for migration, file I/O, GUI and build info.
- The CLI now runs on every platform, uses a `repair` subcommand and reports errors instead of panicking.
- The achievement repair is now opt-in in the CLI (`--add-missing-achievements`), because it has no in-game effect.

### Added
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
