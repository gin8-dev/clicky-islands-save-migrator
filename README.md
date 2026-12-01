# Clicky Islands Save Migrator — experimental v0.1

Unofficial, offline Windows x64 utility for repairing two known discrepancies in a demo-derived save already imported into the full game. It uses native Windows dialogs and needs no Python, Go installation, or administrator access. It never writes to the selected source or reference save. It creates a separate `.bin` file and refuses to overwrite an existing file.

## Before you start

1. Close Clicky Islands and disable its Steam Cloud synchronization in Steam Properties > General. Keep it disabled until the repair is verified.
2. Back up the entire `%APPDATA%\Karrot Games\Clicky Islands` folder outside AppData. Keep the backup permanently.
3. You need two files: your latest demo-derived **full-game** save and a fresh full-game reference. The full-game save filename typically ends `_full_save_game_1_0_0.bin` inside `saves`.
4. To create a reference, with the game closed, temporarily move the active save and `saves_backup` folder to a separate safe location outside AppData (do not delete them). Launch the full game, start a new game only far enough to create a save, then quit without earning any achievement or opening any artifact. Copy the new save to a separate location as `fresh.bin`. Preserve the fresh backup folder separately if needed and restore your original save and original backup folder before proceeding. Check the original save is back in place. Do not play again until migration is complete.

## Migration

1. Run `ClickyIslandsSaveMigrator.exe`.
2. Select your latest demo-derived full-game save, then select `fresh.bin`.
3. Choose whether to also repair missing achievement definitions. This is optional: some achievements may be added automatically by the game. The tool does not award achievements.
4. Review the counts and save the migrated copy to a location outside the live save directory. A new filename is suggested; do not choose an existing file.
5. With the game still closed, confirm you have not played since selecting the source. Keep a separate backup of your live file and replace it with the migrated copy using the original full-game filename. Do not change the account prefix. Do not install an older output over newer progress.
6. Launch the game and check playtime/progression, artifacts, and perks. Test artifact discovery. If something is wrong, close the game and restore your original backed-up save. Once verified, close the game, back up the verified save, and re-enable Steam Cloud; if asked which save to use, select the verified local save.

## Scope and limits

- Repairs the missing `artifacts_pool` entries using the reference's actual serialized artifact IDs and repeated entries. Preserves existing pool entries, excludes already-owned IDs from newly added entries, and does not unlock artifacts. The exact in-game meaning of repeated entries is not confirmed.
- Optionally merges missing `achievements_status` entries using the reference's zero statuses, preserving all existing entries and values.
- Leaves other serialized bytes unchanged except for the outer payload length. Validates the targeted fields and expected boundaries before and after the edit. Does not fully deserialize or validate every save field.
- The reference must match the observed November 2026 save schema: 0 owned artifacts, 210 pool entries, 45 distinct artifact IDs, 45 achievement definitions, all initial statuses zero. Unexpected layouts or newer content are rejected rather than guessed. A reference with any progress in these fields is rejected.
- Direct raw demo-save conversion, account-ID migration, and other save versions are not validated. This is a repair utility for already-imported saves, not a complete demo import wizard.
- The earlier Python repairs worked in one player's actual game. This executable was cross-compiled for Windows and its core was tested against synthetic binary fixtures; the Windows GUI and actual game compatibility have not yet been tested. Use backups. No warranty. Not affiliated with the game developer or Steam.
- Unsigned executable; Windows SmartScreen may show a reputation warning. Inspect source and build locally if desired. No network calls, telemetry, or external dependencies.

## Build and test

With Go 1.23 or newer installed, from this source directory:

```powershell
go test ./...
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go build -trimpath -ldflags '-s -w -H=windowsgui' -o ClickyIslandsSaveMigrator.exe .
```

Linux/WSL cross-build:

```sh
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w -H=windowsgui' -o ClickyIslandsSaveMigrator.exe .
```

The non-Windows build offers a CLI for testing: `go run . SOURCE FRESH OUTPUT` (includes the optional achievement merge). The Windows GUI has no command-line requirements.
