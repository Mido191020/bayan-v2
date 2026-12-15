package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/Mido191020/bayan-v2/internal/engine"
)

var (
	version = "dev"
	commit  = "none"
)

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "doctor" {
		b, err := engine.MarshalDoctorJSON(version)
		if err != nil {
			fmt.Fprintf(os.Stderr, "doctor error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(string(b))
		os.Exit(0)
	}

	fs := flag.NewFlagSet("bayan-v2", flag.ContinueOnError)
	a11yFlag := fs.Bool("a11y", false, "enable accessibility / screen-reader mode")
	dirFlag := fs.String("dir", "", "base paragraph direction (auto, ltr, rtl)")
	verFlag := fs.Bool("version", false, "print version and exit")
	helpFlag := fs.Bool("help", false, "print usage and exit")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: bayan-v2 [flags] [--] <command> [args...]\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if *helpFlag {
		fs.Usage()
		os.Exit(0)
	}
	if *verFlag {
		fmt.Printf("bayan-v2 %s (%s)\n", version, commit)
		os.Exit(0)
	}
	if *dirFlag != "" {
		_ = os.Setenv("BAYAN_DIR", *dirFlag)
	}

	cols, rows := getTermSize()
	restore, err := makeRaw()
	if err == nil {
		defer restore()
	}

	eng := engine.New()
	code, err := eng.Run(context.Background(), engine.RunConfig{
		Args:   fs.Args(),
		Cols:   cols,
		Rows:   rows,
		A11y:   *a11yFlag,
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "bayan-v2: %v\n", err)
	}
	os.Exit(code)
}
