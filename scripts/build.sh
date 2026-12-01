#!/usr/bin/env sh
# Cross-compiles the Windows x64 release binaries into dist/, stamping the version into the
# binaries and their Windows version information.
# Usage: scripts/build.sh [VERSION]      (default: git describe)
set -eu
cd "$(dirname "$0")/.."
version="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
ldflags="-s -w -buildid= -X github.com/gin8-dev/clicky-islands-save-migrator/internal/buildinfo.Version=${version}"

# Stamp the version into the Windows resources; restore the development resources afterwards.
restore() { go generate ./internal/gui ./cmd/clicky-migrator; }
trap restore EXIT
go run ./internal/tools/mksyso -manifest internal/gui/app.manifest -icon assets/icon/app.ico \
  -version "$version" -name ClickyIslandsSaveMigrator.exe -description "Clicky Islands Save Migrator" \
  -o internal/gui/rsrc_windows_amd64.syso
go run ./internal/tools/mksyso -manifest cmd/clicky-migrator/app.manifest -icon assets/icon/app.ico \
  -version "$version" -name clicky-migrator.exe -description "Clicky Islands Save Migrator (command line)" \
  -o cmd/clicky-migrator/rsrc_windows_amd64.syso

rm -rf dist && mkdir -p dist
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
go build -trimpath -ldflags "${ldflags} -H=windowsgui" -o dist/ClickyIslandsSaveMigrator.exe ./cmd/clicky-migrator-gui
go build -trimpath -ldflags "${ldflags}" -o dist/clicky-migrator.exe ./cmd/clicky-migrator
(cd dist && sha256sum ClickyIslandsSaveMigrator.exe clicky-migrator.exe > SHA256SUMS)
echo "Built ${version}:" && ls -l dist
