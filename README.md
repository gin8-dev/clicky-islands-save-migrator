<p align="center"><img src="assets/icon/icon-256.png" width="96" alt=""></p>

# Clicky Islands Save Migrator

Bring your **Clicky Islands** demo progress into the full game, and get all 45 artifacts back.

> **Unofficial fan-made tool.** Not affiliated with or endorsed by Karrot Games (the developer of Clicky Islands) or
> Valve/Steam. It changes save files, so it makes a complete backup first, but use it at your own risk.

## The problem it solves

You can continue your demo progress in the full game by copying the demo save. Almost everything keeps working, with
one exception: the **artifact pool** still only contains the demo's 10 artifacts. Once you have found those, every
fossil gives you a duplicate, and the other 35 artifacts can never be discovered.

This tool adds the missing artifacts to your save, with the same chances as in a new full game. Everything you already
have stays exactly as it is: playtime, islands, perks, owned artifacts, reputation and achievements.

It can:

- **repair** a full-game save that started in the demo,
- **import** an untouched demo save directly into the full game, without manual copying (*experimental*: it does
  the same as copying the save by hand and repairing it, but has had less testing in the game),
- **check** your save after playing, and
- **undo** any change by restoring a snapshot.

It never awards achievements and never connects to the internet.

## How to use it

1. **Download** `ClickyIslandsSaveMigrator.exe` from the [latest release](https://github.com/gin8-dev/clicky-islands-save-migrator/releases).
   No installation, no administrator rights, no other software needed. Windows 10 or 11 (64-bit).
2. **Quit Clicky Islands** and **turn off Steam Cloud** for it: in Steam, right-click Clicky Islands >
   Properties > General > turn off "Keep game saves in the Steam Cloud".
3. **Run the tool** and follow the steps. It finds your saves automatically and explains what it will change before
   it changes anything.

| | |
|---|---|
| ![Your saves and what the tool can do](docs/images/2-saves.png) | ![The report explains the repair](docs/images/3-report.png) |
| ![Install is only possible with the game closed and after confirming](docs/images/4-before-installing.png) | ![Installed and verified](docs/images/5-done.png) |

4. **Play a little**: check that your progress is as before and open some fossils. New artifacts should appear over
   time (repeated finds are still possible, just as in a normal full game).
5. **Quit the game and click "Check after playing"**. When the check passes, turn Steam Cloud back on. If Steam asks
   which save to keep, choose the **local** one (the one on this computer).

### If something goes wrong

Before every change, the tool stores a complete snapshot of your save folders in
`Documents\Clicky Islands Save Migrator\Backups`. Choose **"Restore a snapshot"** in the tool to go back. The tool never
deletes snapshots, and it snapshots your current state again before restoring, so a restore can be undone too.

## Safety

Save files hold many hours of progress, so the tool is deliberately careful:

- **Nothing changes until you confirm.** Install is only enabled after you confirm that the game is closed and Steam
  Cloud is off. The tool also checks itself that the game isn't running, and checks again right before writing.
- **It never replaces a newer save with an older one.** Your save is fingerprinted (SHA-256) when it is checked. If it
  changes before the install (for example because you played in between), the tool stops. It also refuses to repair
  if a backup has more playtime than your current save, which would mean the save has been rolled back.
- **It makes a complete snapshot first**: the full game's save and backup folders and the demo's save folder, each
  file checked after copying.
- **It changes as little as possible.** Only the artifact pool is changed. Every other byte of the save stays
  identical, and the tool checks this before writing. The new save is written atomically, read back and verified. If
  that fails, your previous save is put back automatically.
- **It stops when in doubt.** If your save contains anything unexpected (for example after a game update), it explains
  what it found and changes nothing.

## Windows SmartScreen warning

The executable is not code-signed, because certificates cost money and this is a free hobby project. Windows may
therefore show **"Windows protected your PC"** when you first start it. Click **More info**, then **Run anyway**. Your
antivirus may also ask about it.

You can check that your download is the one built by GitHub from this source code:

- Compare its SHA-256 with `SHA256SUMS` from the release:
  `Get-FileHash .\ClickyIslandsSaveMigrator.exe` in PowerShell.
- Or verify the build provenance with the [GitHub CLI](https://cli.github.com/):
  `gh attestation verify ClickyIslandsSaveMigrator.exe --repo gin8-dev/clicky-islands-save-migrator`.

## Supported versions and limitations

- Tested with **Clicky Islands 1.2.0** (full game) and the demo, save format `1_0_0`. If a game update changes the
  save format or adds artifacts, the tool refuses to change saves until it has been updated.
- Windows 10/11, 64-bit. Saves are found in `%APPDATA%\Karrot Games`. Steam Deck/Proton is not supported by the
  wizard.
- Steam Cloud has to be turned off by hand; the tool never changes Steam settings.
- Repeated artifact entries in the pool reflect artifact rarity (10, 5, 2 or 1 copies). The repair adds the
  full-game artifacts you could not get. It doesn't add extra copies of the demo artifacts, so you get slightly fewer
  duplicates than in a game started in the full version.
- Missing achievement entries are **not** a problem: the game adds them by itself when an achievement starts.
- The tool doesn't use or change backups as a source; it always works on your current save.

## How it works

The game stores its save as a Godot 4 binary `Variant`. The tool reads and checks every byte, finds the artifact pool,
and appends the full-game artifacts that you neither own nor can still find. That rule is idempotent: running it again
changes nothing. The reference data (artifact IDs and their number of copies in a new game) is built into the tool and
contains no data from anyone's save.

The behaviour was established by comparing real demo and full-game saves and by examining how the game loads its
saves. No game code or assets are included or distributed. See [docs/research-notes.md](docs/research-notes.md) for
the findings and [docs/decisions.md](docs/decisions.md) for the design.

## Reporting problems

Please [open an issue](https://github.com/gin8-dev/clicky-islands-save-migrator/issues) describing what happened.
**Don't attach save files or full paths**: they contain your Steam ID and Windows user name. If asked for details, run
`clicky-migrator inspect YOUR_SAVE.bin` and remove the file path before sharing the output.

## Command-line tool

`clicky-migrator.exe` offers the same functions for diagnostics and automation. It never changes anything without
`--install --yes`:

```sh
clicky-migrator scan                                  # all saves, most progressed first
clicky-migrator inspect --fields SAVE.bin             # details of one save
clicky-migrator repair SAVE.bin                       # preview; --out NEW.bin writes a copy
clicky-migrator repair --install SAVE.bin             # shows the plan and the Steam Cloud instructions
clicky-migrator repair --install --yes SAVE.bin       # snapshot, re-check, install, verify
clicky-migrator import-demo --install --yes DEMO.bin  # the same for an untouched demo save
clicky-migrator verify SNAPSHOT                       # after playing
clicky-migrator rollback --yes SNAPSHOT               # undo
```

Run `clicky-migrator help` for all options.

## Building from source

Requires Go 1.24 or newer; no other tools, no CGO, no third-party Go modules. Works on Linux/WSL and Windows.

```sh
go test ./...
scripts/build.sh v0.2.0     # Windows x64 binaries and SHA256SUMS in dist/
```

The Windows resources (manifest, icon, version) are generated by `go generate ./...` from `assets/icon/app.ico` and
the manifests. The icon itself is drawn by `go run ./internal/tools/mkicon -o assets/icon`. Maintainers can run
golden tests against a private collection of real saves (never committed) with
`CLICKY_PRIVATE_DATA=/path/to/saves go test ./...`. Release steps are in [docs/releasing.md](docs/releasing.md).

## License

[MIT](LICENSE). Clicky Islands is a trademark of its respective owner and is used here only to describe what this tool
is for.
