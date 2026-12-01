# Clicky Islands Save Migrator

An unofficial, open-source Windows tool that moves **Clicky Islands** demo progress into the full game without losing
content.

> **Status: in development.** The wizard and the command-line tool are feature-complete for the first release but
> not yet released or tested by players. Don't use them on your saves yet; the first public release will be v0.2.0.

## The problem

A demo save copied into the full game keeps working, except for one thing: the **artifact pool** still holds only the
demo's 10 artifacts. Once you have found those, every fossil gives a duplicate and the other 35 artifacts can never be
discovered. The tool adds the missing full-game artifacts to the pool. It keeps everything you already own and every
entry already in your pool.

Achievements are not affected: the game adds missing achievement entries by itself, and this tool never awards anything.

See [docs/research-notes.md](docs/research-notes.md) for how the save format and the game's behaviour were established,
and [docs/decisions.md](docs/decisions.md) for the design.

## Building from source

Requires Go 1.24 or newer. Works from Linux/WSL or Windows; no CGO.

```sh
go test ./...
scripts/build.sh          # Windows x64 binaries and SHA256SUMS in dist/
```

The command-line tool can inspect saves and preview the repair without changing anything:

```sh
clicky-migrator scan                    # all saves under %APPDATA%\Karrot Games, most progressed first
clicky-migrator inspect --fields FILE
clicky-migrator repair FILE             # dry run; add --out NEW.bin to write a verified copy
clicky-migrator import-demo DEMO.bin    # same for an untouched demo save
```

Installing works like this (the GUI will do the same steps):

```sh
clicky-migrator repair --install LIVE_SAVE.bin        # shows the plan and the Steam Cloud instructions
clicky-migrator repair --install --yes LIVE_SAVE.bin  # snapshot, re-check, install, verify
clicky-migrator verify SNAPSHOT                       # after playing: did the repair persist?
clicky-migrator rollback --yes SNAPSHOT               # undo (the current state is snapshotted first)
```

Snapshots are kept in `Documents\Clicky Islands Save Migrator\Backups` and are never deleted by the tool.

The built-in reference data (`internal/reference/data/`) holds only game IDs, the number of copies of each artifact in
a new game's pool, and default achievement statuses. Maintainers regenerate it from a fresh full-game save and a demo
save with `go run ./internal/tools/genref`.

Maintainers can run the golden tests against a private collection of real saves (never committed) with
`CLICKY_PRIVATE_DATA=/path/to/temp-data go test ./...`.

## Disclaimer

This is an unofficial fan-made utility. It is not affiliated with or endorsed by Karrot Games, the developer of
Clicky Islands, or by Valve/Steam. Use at your own risk. Always keep backups.

## License

[MIT](LICENSE)
