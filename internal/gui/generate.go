package gui

// rsrc_windows_amd64.syso embeds app.manifest (common controls v6 for TaskDialog, asInvoker,
// per-monitor DPI awareness, UTF-8). It lives in this package so that every binary using the GUI,
// including its tests, gets it. Regenerate after changing the manifest:
//
//go:generate go run ../tools/mksyso -manifest app.manifest -o rsrc_windows_amd64.syso
