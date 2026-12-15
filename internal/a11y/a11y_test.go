package a11y

import "testing"

func TestDetect(t *testing.T) {
	st := Detect()
	_ = st.ScreenReader
	_ = st.NoColor
	_ = st.ForceColor
	// Verify detectScreenReaderOS runs without panicking
	_ = detectScreenReaderOS()
}
