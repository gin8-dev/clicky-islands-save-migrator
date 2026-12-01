package main

// rsrc_windows_amd64.syso embeds app.manifest (asInvoker, UTF-8), the application icon and
// version information. scripts/build.sh regenerates it with the release version.
//
//go:generate go run ../../internal/tools/mksyso -manifest app.manifest -icon ../../assets/icon/app.ico -version 0.0.0 -name clicky-migrator.exe -description "Clicky Islands Save Migrator (command line)" -o rsrc_windows_amd64.syso
