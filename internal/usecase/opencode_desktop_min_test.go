package usecase

import (
	"os"
	"path/filepath"
	"testing"
)

// The zero-friction desktop template must stay loadable by the runtime and
// clean under the same Config shape audit as the full template: minimal
// means fewer keys, never legacy ones.
func TestDesktopMinimalOpencodeConfigShape(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "configs", "opencode.desktop-min.json"))
	if err != nil {
		t.Fatalf("read minimal template: %v", err)
	}
	if problems := validateOpenCodeConfigShape(data); len(problems) != 0 {
		t.Fatalf("minimal template fails Config shape: %v", problems)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// internal/usecase -> repository root
	return filepath.Join(dir, "..", "..")
}
