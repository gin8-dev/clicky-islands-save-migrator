package gui

// rsrc_windows_amd64.syso embeds app.manifest (common controls v6 for TaskDialog, asInvoker,
// per-monitor DPI awareness, UTF-8), the application icon and version information. It lives in
// this package so that every binary using the GUI, including its tests, gets it. scripts/build.sh
// regenerates it with the release version; regenerate the development version after changes:
//
//go:generate go run ../tools/mksyso -manifest app.manifest -icon ../../assets/icon/app.ico -version 0.0.0 -name ClickyIslandsSaveMigrator.exe -description "Clicky Islands Save Migrator" -o rsrc_windows_amd64.syso
