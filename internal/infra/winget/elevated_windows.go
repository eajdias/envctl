//go:build windows

package winget

import "golang.org/x/sys/windows"

// isElevated reports whether the current process runs with an elevated UAC
// token.
func isElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}
