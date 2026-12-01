//go:build !windows

package main

import (
	"fmt"
	"os"
)

func run() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "Usage: migrator SOURCE FRESH OUTPUT")
		os.Exit(2)
	}
	a, e := readFile(os.Args[1])
	if e != nil {
		panic(e)
	}
	b, e := readFile(os.Args[2])
	if e != nil {
		panic(e)
	}
	out, r, e := migrate(a, b, true)
	if e != nil {
		panic(e)
	}
	fmt.Println(summary(r))
	if out != nil {
		if e = writeNew(os.Args[3], out); e != nil {
			panic(e)
		}
	}
}
