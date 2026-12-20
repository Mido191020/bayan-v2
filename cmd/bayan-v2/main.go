package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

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
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	var a11y bool
	var dir string

	for len(args) > 0 {
		arg := args[0]
		switch {
		case arg == "--version":
			fmt.Printf("bayan-v2 %s (%s)\n", version, commit)
			return 0
		case arg == "--help" || arg == "-h":
			printHelp()
			return 0
		case arg == "--a11y":
			a11y = true
			args = args[1:]
		case strings.HasPrefix(arg, "--dir="):
			dir = strings.TrimPrefix(arg, "--dir=")
			if dir != "auto" && dir != "ltr" && dir != "rtl" {
				fmt.Fprintf(os.Stderr, "invalid --dir value %q (expected auto, ltr, or rtl)\n", dir)
				return 1
			}
			args = args[1:]
		case arg == "--dir":
			if len(args) < 2 {
				fmt.Fprintln(os.Stderr, "missing value for --dir (expected auto, ltr, or rtl)")
				return 1
			}
			dir = args[1]
			if dir != "auto" && dir != "ltr" && dir != "rtl" {
				fmt.Fprintf(os.Stderr, "invalid --dir value %q (expected auto, ltr, or rtl)\n", dir)
				return 1
			}
			args = args[2:]
		case arg == "--":
			args = args[1:]
			goto run
		case arg == "doctor":
			b, err := engine.MarshalDoctorJSON(version)
			if err != nil {
				fmt.Fprintf(os.Stderr, "doctor error: %v\n", err)
				return 1
			}
			fmt.Println(string(b))
			return 0
		default:
			goto run
		}
	}

run:
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	cols, rows := engine.GetTerminalSize()
	restore := engine.EnableRawMode()
	defer restore()

	eng := engine.New()
	code, err := eng.Run(ctx, engine.RunConfig{
		Args:   args,
		Cols:   cols,
		Rows:   rows,
		A11y:   a11y,
		Dir:    dir,
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "bayan-v2: %v\n", err)
	}
	return code
}
