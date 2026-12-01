#!/usr/bin/env sh
# Cross-compiles the Windows x64 release binaries into dist/.
# Usage: scripts/build.sh [VERSION]
set -eu
cd "$(dirname "$0")/.."
version="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
ldflags="-s -w -X github.com/gin8-dev/clicky-islands-save-migrator/internal/buildinfo.Version=${version}"
mkdir -p dist
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
go build -trimpath -ldflags "${ldflags} -H=windowsgui" -o dist/ClickyIslandsSaveMigrator.exe ./cmd/clicky-migrator-gui
go build -trimpath -ldflags "${ldflags}" -o dist/clicky-migrator.exe ./cmd/clicky-migrator
(cd dist && sha256sum ClickyIslandsSaveMigrator.exe clicky-migrator.exe > SHA256SUMS)
echo "Built ${version}:" && ls -l dist
