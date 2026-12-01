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
- Golden tests that reproduce the in-game-verified repairs byte for byte from private real saves.
- MIT license, build script producing Windows binaries with `SHA256SUMS`.

## [0.1.0] - 2026-11-30

Experimental prototype (not publicly released): byte-pattern repair of the artifact pool and achievement definitions
using a fresh full-game reference save, with native Windows dialogs.
