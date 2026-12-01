// Package buildinfo exposes the application name and version.
package buildinfo

// Version is set at build time with -ldflags "-X .../internal/buildinfo.Version=v0.2.0".
var Version = "dev"

// AppName is the user-facing application name.
const AppName = "Clicky Islands Save Migrator"
