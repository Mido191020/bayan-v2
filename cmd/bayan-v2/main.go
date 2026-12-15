package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Mido191020/bayan-v2/internal/engine"
)

var version = "dev"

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

	eng := engine.New()
	code, err := eng.Run(context.Background(), engine.RunConfig{
		Args: os.Args[1:],
		Cols: 80,
		Rows: 24,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "bayan-v2: %v\n", err)
	}
	os.Exit(code)
}
