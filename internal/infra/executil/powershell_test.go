package executil

import (
	"strings"
	"testing"
)

func TestPowerShellEnvStripsModulePath(t *testing.T) {
	t.Setenv("PSModulePath", `C:\Users\u\Documents\PowerShell\Modules`)
	t.Setenv("ENVCTL_KEEP_ME", "1")

	env := PowerShellEnv()
	var kept bool
	for _, kv := range env {
		key, val, _ := strings.Cut(kv, "=")
		if strings.EqualFold(key, "PSModulePath") {
			t.Fatalf("PowerShellEnv kept %s=%s", key, val)
		}
		if key == "ENVCTL_KEEP_ME" && val == "1" {
			kept = true
		}
	}
	if !kept {
		t.Fatal("PowerShellEnv dropped unrelated environment variables")
	}
}
