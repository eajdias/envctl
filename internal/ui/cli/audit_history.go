package cli

import (
	"os"
	"path/filepath"
)

// auditHistoryDir resolves the envctl state dir (~/.envctl) that holds audit
// snapshots, preferring the wired filesystem manager's path expansion.
func auditHistoryDir() string {
	if appCtx != nil && appCtx.FSManager != nil {
		if dir, err := appCtx.FSManager.ExpandUserPath("~/.envctl"); err == nil && dir != "" {
			return dir
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".envctl")
	}
	return ""
}
