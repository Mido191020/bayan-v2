package a11y

import (
	"os"
	"sync"
)

// State holds accessibility and color environment flags.
type State struct {
	ScreenReader bool
	NoColor      bool
	ForceColor   bool
}

func detectUncached() State {
	_, noColor := os.LookupEnv("NO_COLOR")
	forceColor := os.Getenv("CLICOLOR_FORCE") != "" && os.Getenv("CLICOLOR_FORCE") != "0"
	sr := os.Getenv("BAYAN_A11Y") == "1" || detectScreenReaderOS()
	return State{
		ScreenReader: sr,
		NoColor:      noColor,
		ForceColor:   forceColor,
	}
}

// Detect returns the lazily-cached accessibility state via sync.OnceValue.
var Detect = sync.OnceValue(detectUncached)
