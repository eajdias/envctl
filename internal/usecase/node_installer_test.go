package usecase

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// nodejs.org/dist/index.json lists pre-releases first (for example
// v27.0.0-alpha.0.6.0 before the v26 LTS line). The Linux Node installer must
// pick the newest stable version instead of blindly taking the first entry.
func TestNodeVersionSelectorSkipsPrereleases(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nodeVersionSelector runs under bash on Linux")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}

	// One JSON object per line, matching the shape of nodejs.org's index.json.
	const index = `[
{"version":"v27.0.0-alpha.0.6.0","date":"2026-12-29","files":[],"lts":false},
{"version":"v27.0.0-alpha.0.5.0","date":"2026-12-23","files":[],"lts":false},
{"version":"v26.15.1","date":"2026-12-17","files":[],"lts":"Lithium"},
{"version":"v26.15.0","date":"2026-12-07","files":[],"lts":"Lithium"}
]`

	cmd := exec.Command("bash", "-c", nodeVersionSelector)
	cmd.Stdin = strings.NewReader(index)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("nodeVersionSelector failed: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != "26.15.1" {
		t.Fatalf("nodeVersionSelector picked %q, want the newest stable 26.15.1", got)
	}
	if !strings.Contains(nodeLinuxTarballInstaller, nodeVersionSelector) {
		t.Error("nodeLinuxTarballInstaller does not use nodeVersionSelector")
	}
}
