// Command mksyso writes the Windows resource object for the GUI (go generate). Maintainer tool.
//
//	go run ./internal/tools/mksyso -manifest app.manifest -o rsrc_windows_amd64.syso
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/winres"
)

func main() {
	manifest := flag.String("manifest", "", "application manifest (XML)")
	out := flag.String("o", "", "output .syso file")
	flag.Parse()
	if err := run(*manifest, *out); err != nil {
		fmt.Fprintln(os.Stderr, "mksyso:", err)
		os.Exit(1)
	}
}

func run(manifest, out string) error {
	if manifest == "" || out == "" {
		return fmt.Errorf("-manifest and -o are required")
	}
	m, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	obj, err := winres.BuildCOFF([]winres.Resource{{Type: winres.TypeManifest, ID: 1, Lang: winres.LangNeutral, Data: m}})
	if err != nil {
		return err
	}
	return os.WriteFile(out, obj, 0o644)
}
