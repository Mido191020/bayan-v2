package a11y

import "testing"

func TestDetect(t *testing.T) {
	st := detectUncached()
	_ = st.ScreenReader
	_ = st.NoColor
	_ = st.ForceColor
	// Verify detectScreenReaderOS runs without panicking
	_ = detectScreenReaderOS()
}

func TestA11yEnvVars(t *testing.T) {
	t.Setenv("BAYAN_A11Y", "1")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("CLICOLOR_FORCE", "1")
	st := detectUncached()
	if !st.ScreenReader {
		t.Fatalf("expected ScreenReader=true when BAYAN_A11Y=1")
	}
	if !st.NoColor {
		t.Fatalf("expected NoColor=true when NO_COLOR=1")
	}
	if !st.ForceColor {
		t.Fatalf("expected ForceColor=true when CLICOLOR_FORCE=1")
	}
	t.Setenv("CLICOLOR_FORCE", "0")
	if detectUncached().ForceColor {
		t.Fatalf("expected ForceColor=false when CLICOLOR_FORCE=0")
	}
}
