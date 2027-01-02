package executil

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

// PowerShellEnv returns the current environment without PSModulePath. envctl
// usually runs from PowerShell 7 (pwsh); when it spawns Windows PowerShell 5.1
// (powershell.exe), the inherited pwsh module path omits
// Documents\WindowsPowerShell\Modules and can resolve PS7-only modules. That
// makes Expand-Archive fail and breaks Import-Module during provisioning. A
// clean environment lets powershell.exe compute its own default module path.
func PowerShellEnv() []string {
	env := os.Environ()
	out := make([]string, 0, len(env))
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		if strings.EqualFold(key, "PSModulePath") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// PowerShellCmd builds a non-interactive Windows PowerShell command with a
// clean module search path. Production code should use this instead of
// exec.CommandContext("powershell.exe", ...).
func PowerShellCmd(ctx context.Context, script string) *exec.Cmd {
	return PowerShellArgs(ctx, "-NoProfile", "-NonInteractive", "-Command", script)
}

// PowerShellArgs builds a Windows PowerShell command with the given arguments
// and a clean module search path.
func PowerShellArgs(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "powershell.exe", args...)
	cmd.Env = PowerShellEnv()
	return cmd
}
