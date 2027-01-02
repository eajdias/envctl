//go:build !windows

package winget

// isElevated is Windows-only; other platforms never run winget.
func isElevated() bool {
	return false
}
