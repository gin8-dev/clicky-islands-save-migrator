# Releasing

1. Make sure CI is green on `main`.
2. Check that the built-in reference still matches the current game (run `clicky-migrator inspect` on a fresh
   full-game save; every artifact must be known). After a game update that changes artifacts or achievements,
   regenerate it:
   `go run ./internal/tools/genref --fresh FRESH.bin --demo DEMO.bin --game-version X.Y.Z > internal/reference/data/clicky-islands-X.Y.Z.json`
   and update `reference.EmbeddedFile`, the tests and the README's supported versions.
3. In `CHANGELOG.md`, rename `## [Unreleased]` to `## [0.2.0] - YYYY-MM-DD` and add a new empty
   `## [Unreleased]` above it. Commit.
4. Tag and push:
   ```sh
   git tag -a v0.2.0 -m "v0.2.0"
   git push origin main v0.2.0
   ```
5. The `Release` workflow tests on Windows, builds both executables with the version stamped in, runs the GUI
   self-tests, attests build provenance and creates a **draft** release (marked pre-release for `v0.x` and `-rc`
   tags) with the executables and `SHA256SUMS`.
6. Download the draft's `ClickyIslandsSaveMigrator.exe`, start it once on Windows, and check the version in its file
   properties. Then publish the draft.

Local builds: `scripts/build.sh v0.2.0` stamps the version into the binaries and their Windows resources, then
restores the development resources.
