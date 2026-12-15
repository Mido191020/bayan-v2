package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/Mido191020/bayan-v2/internal/engine"
)

var (
	version = "dev"
	commit  = "none"
)

func printHelp() {
	fmt.Printf("bayan-v2 %s (%s)\n", version, commit)
	fmt.Println("Usage: bayan-v2 [flags] <command> [args...]")
	fmt.Println("       bayan-v2 doctor")
	fmt.Println("Flags:")
	fmt.Println("  --version         Print version and exit")
	fmt.Println("  --help, -h        Print this help and exit")
	fmt.Println("  --a11y            Enable accessibility mode")
	fmt.Println("  --dir=auto|ltr|rtl Base paragraph direction (default: auto)")
}

func main() {
	var a11y bool
	var dir string
	args := os.Args[1:]

	for len(args) > 0 {
		arg := args[0]
		switch {
		case arg == "--version":
			fmt.Printf("bayan-v2 %s (%s)\n", version, commit)
			os.Exit(0)
		case arg == "--help" || arg == "-h":
			printHelp()
			os.Exit(0)
		case arg == "--a11y":
			a11y = true
			args = args[1:]
		case strings.HasPrefix(arg, "--dir="):
			dir = strings.TrimPrefix(arg, "--dir=")
			args = args[1:]
		case arg == "--dir" && len(args) > 1:
			dir = args[1]
			args = args[2:]
		case arg == "doctor":
			b, err := engine.MarshalDoctorJSON(version)
			if err != nil {
				fmt.Fprintf(os.Stderr, "doctor error: %v\n", err)
				os.Exit(1)
			}
			fmt.Println(string(b))
			os.Exit(0)
		default:
			goto run
		}
	}

run:
	_ = dir // reserved for RuntimeConfig direction override
	cols, rows := engine.GetTerminalSize()
	restore := engine.EnableRawMode()
	defer restore()

	eng := engine.New()
	code, err := eng.Run(context.Background(), engine.RunConfig{
		Args:   args,
		Cols:   cols,
		Rows:   rows,
		A11y:   a11y,
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "bayan-v2: %v\n", err)
	}
	os.Exit(code)
}
