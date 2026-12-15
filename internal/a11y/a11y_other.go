//go:build !windows

package a11y

func detectScreenReaderOS() bool {
	return false
}
