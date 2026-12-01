// Command mksyso writes a Windows resource object (.syso) with an application manifest, the
// application icon and version information. Maintainer tool, run by go generate and by
// scripts/build.sh (which stamps the release version):
//
//	go run ./internal/tools/mksyso -manifest app.manifest -icon app.ico -version 0.2.0 \
//	    -name ClickyIslandsSaveMigrator.exe -description "..." -o rsrc_windows_amd64.syso
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/winres"
)

func main() {
	manifest := flag.String("manifest", "", "application manifest (XML)")
	icon := flag.String("icon", "", "application icon (.ico)")
	version := flag.String("version", "0.0.0", "version, e.g. v0.2.0")
	name := flag.String("name", "", "original file name, e.g. ClickyIslandsSaveMigrator.exe")
	description := flag.String("description", "", "file description")
	out := flag.String("o", "", "output .syso file")
	flag.Parse()
	if err := run(*manifest, *icon, *version, *name, *description, *out); err != nil {
		fmt.Fprintln(os.Stderr, "mksyso:", err)
		os.Exit(1)
	}
}

func run(manifest, icon, version, name, description, out string) error {
	if manifest == "" || icon == "" || name == "" || description == "" || out == "" {
		return fmt.Errorf("-manifest, -icon, -name, -description and -o are required")
	}
	m, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	ico, err := os.ReadFile(icon)
	if err != nil {
		return err
	}
	res, err := winres.IconResources(ico, 1, 1)
	if err != nil {
		return err
	}
	v := winres.ParseVersion(version)
	vs := fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
	info, err := winres.VersionInfo{Version: v, Strings: map[string]string{
		"CompanyName":      "gin8-dev (unofficial, not affiliated with Karrot Games)",
		"FileDescription":  description,
		"FileVersion":      vs,
		"InternalName":     name,
		"LegalCopyright":   "Copyright (c) 2026 gin8-dev and contributors. MIT License.",
		"OriginalFilename": name,
		"ProductName":      "Clicky Islands Save Migrator",
		"ProductVersion":   vs,
		"Comments":         "https://github.com/gin8-dev/clicky-islands-save-migrator",
	}}.Encode()
	if err != nil {
		return err
	}
	res = append(res,
		winres.Resource{Type: winres.TypeManifest, ID: 1, Lang: winres.LangNeutral, Data: m},
		winres.Resource{Type: winres.TypeVersion, ID: 1, Lang: winres.LangNeutral, Data: info},
	)
	obj, err := winres.BuildCOFF(res)
	if err != nil {
		return err
	}
	return os.WriteFile(out, obj, 0o644)
}
