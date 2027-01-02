package environment

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/infra/executil"
	"github.com/eajdias/envctl/internal/infra/filesystem"
)

type WindowsEnvManager struct{}

// NewWindowsEnvManager creates an environment variable manager for Windows and POSIX.
func NewWindowsEnvManager() *WindowsEnvManager {
	return &WindowsEnvManager{}
}

func (e *WindowsEnvManager) GetEnvVar(scope, name string) (string, error) {
	if runtime.GOOS != "windows" {
		// The rc files are the source of truth for vars persisted by envctl:
		// they keep the portable $HOME form, while the process environment
		// may hold the shell-expanded copy inherited from the login shell.
		if val := e.getEnvVarFromRC(name); val != "" {
			return val, nil
		}
		if val := os.Getenv(name); val != "" {
			return val, nil
		}
		return "", nil
	}
	psCmd := fmt.Sprintf("[System.Environment]::GetEnvironmentVariable('%s', '%s')", executil.PSQuote(name), executil.PSQuote(scope))
	cmd := exec.Command("powershell.exe", "-NoProfile", "-Command", psCmd)
	cmd.Env = executil.PowerShellEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (e *WindowsEnvManager) SetEnvVar(scope, name, value string) error {
	if runtime.GOOS != "windows" {
		// Persist for future shells and set for the current process.
		if err := e.persistEnvVar(name, value); err != nil {
			return err
		}
		return os.Setenv(name, value)
	}
	psCmd := fmt.Sprintf("[System.Environment]::SetEnvironmentVariable('%s', '%s', '%s')", executil.PSQuote(name), executil.PSQuote(value), executil.PSQuote(scope))
	cmd := exec.Command("powershell.exe", "-NoProfile", "-Command", psCmd)
	cmd.Env = executil.PowerShellEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to set env var %s=%s (%s): %s (%w)", name, value, scope, string(out), err)
	}
	return nil
}

// shellRC is one shell startup file plus the syntax used to persist variables
// and PATH entries in it.
type shellRC struct {
	path string
	fish bool
}

// rcFiles lists the startup files envctl keeps aligned. Fish is a first-class
// target: on hosts where fish is the login shell (CachyOS and many Arch
// installs) ~/.profile and ~/.bashrc are never read, so variables written only
// there would silently never reach an interactive session.
func (e *WindowsEnvManager) rcFiles() []shellRC {
	home, err := resolveHome()
	if err != nil || home == "" {
		return nil
	}
	return []shellRC{
		{path: filepath.Join(home, ".profile")},
		{path: filepath.Join(home, ".bashrc")},
		{path: filepath.Join(home, ".config", "fish", "config.fish"), fish: true},
	}
}

// resolveHome returns the user's home directory, the base directory every shell
// startup file must stay inside.
func resolveHome() (string, error) {
	if home := os.Getenv("HOME"); home != "" {
		return home, nil
	}
	return os.UserHomeDir()
}

// fishAvailable reports whether the fish shell is installed. Both rc
// writers skip conjuring a fish config on hosts without fish: the legacy
// shell installers only touched fish when `command -v fish` hit, and a
// created file would flip an "already present" legacy line into "written".
func fishAvailable() bool {
	_, err := exec.LookPath("fish")
	return err == nil
}

// withinHome reports whether path resolves inside the user's home directory, so
// a malformed HOME can never make provisioning write outside it.
func withinHome(path string) bool {
	home, err := resolveHome()
	if err != nil || home == "" {
		return false
	}
	rel, err := filepath.Rel(home, filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// exportLine renders the declaration for this shell's syntax.
func (rc shellRC) exportLine(name, value string) string {
	if rc.fish {
		return fmt.Sprintf("set -gx %s %q", name, value)
	}
	return fmt.Sprintf("export %s=%q", name, value)
}

// declarationPrefix is what precedes the value in an already-present line.
func (rc shellRC) declarationPrefix(name string) string {
	if rc.fish {
		return "set -gx " + name + " "
	}
	return "export " + name + "="
}

// persistEnvVar writes the export into every supported shell startup file,
// replacing any existing declaration so the variable survives shell restarts.
func (e *WindowsEnvManager) persistEnvVar(name, value string) error {
	for _, rc := range e.rcFiles() {
		if rc.path == "" || !withinHome(rc.path) {
			continue
		}
		data, err := os.ReadFile(rc.path)
		if err != nil {
			if !os.IsNotExist(err) {
				return fmt.Errorf("failed to read %s: %w", rc.path, err)
			}
			if rc.fish && !fishAvailable() {
				continue
			}
		}
		existing := strings.TrimSpace(string(data))
		var lines []string
		if existing != "" {
			lines = strings.Split(existing, "\n")
		}
		prefix := rc.declarationPrefix(name)
		exportLine := rc.exportLine(name, value)
		var out []string
		replaced := false
		for _, line := range lines {
			if strings.HasPrefix(line, prefix) {
				if !replaced {
					out = append(out, exportLine)
					replaced = true
				}
				continue
			}
			out = append(out, line)
		}
		if !replaced {
			out = append(out, exportLine)
		}
		content := strings.Join(out, "\n") + "\n"
		if err := os.MkdirAll(filepath.Dir(rc.path), 0o750); err != nil {
			return err
		}
		// #nosec G703 -- target is HOME plus a fixed file name and is rejected by
		// withinHome when it would escape the home directory.
		if err := os.WriteFile(rc.path, []byte(content), 0600); err != nil {
			return fmt.Errorf("failed to write %s: %w", rc.path, err)
		}
	}
	return nil
}

// cleanupStaleShimReferences drops sourcing lines for tool shims that no longer
// exist, and returns how many lines were removed. It runs on every provisioning
// pass (not only when a variable changes) so an already-converged machine still
// loses the broken line.
func (e *WindowsEnvManager) cleanupStaleShimReferences() int {
	home, err := resolveHome()
	if err != nil || home == "" {
		return 0
	}

	paths := make([]string, 0, 4)
	for _, rc := range e.rcFiles() {
		paths = append(paths, rc.path)
	}
	// ~/.bash_profile is inspected only when it already exists: creating it
	// would make bash stop reading ~/.profile, where the user's own setup may
	// live.
	bashProfile := filepath.Join(home, ".bash_profile")
	if _, statErr := os.Stat(bashProfile); statErr == nil {
		paths = append(paths, bashProfile)
	}

	removed := 0
	for _, path := range paths {
		if path == "" || !withinHome(path) {
			continue
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			continue
		}
		lines := strings.Split(string(data), "\n")
		out := make([]string, 0, len(lines))
		fileRemoved := 0
		for _, line := range lines {
			if isStaleToolShimReference(line) {
				fileRemoved++
				continue
			}
			out = append(out, line)
		}
		if fileRemoved == 0 {
			continue
		}
		// #nosec G703 -- path is HOME plus a fixed startup-file name and is
		// rejected by withinHome when it would escape the home directory.
		if writeErr := os.WriteFile(path, []byte(strings.Join(out, "\n")), 0600); writeErr != nil {
			continue
		}
		removed += fileRemoved
	}
	return removed
}

// isStaleToolShimReference reports whether a shell line sources a tool shim
// that no longer exists — currently only uv's ~/.local/bin/env. uv writes that
// shim exclusively when ~/.local/bin is not already on PATH, and envctl
// guarantees the PATH entry, so an older install leaves a line pointing at a
// file nothing recreates: every login shell then prints "No such file or
// directory" on stderr, which also corrupts callers that merge stderr into
// stdout. The line is redundant on a managed PATH, so it is dropped.
func isStaleToolShimReference(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.Contains(trimmed, ".local/bin/env") {
		return false
	}
	if !strings.HasPrefix(trimmed, ".") && !strings.HasPrefix(trimmed, "source ") {
		return false
	}
	home, err := resolveHome()
	if err != nil || home == "" {
		return false
	}
	_, statErr := os.Stat(filepath.Join(home, ".local", "bin", "env"))
	return os.IsNotExist(statErr)
}

// getEnvVarFromRC reads the current value of a variable from the shell rc files.
func (e *WindowsEnvManager) getEnvVarFromRC(name string) string {
	for _, rc := range e.rcFiles() {
		if rc.path == "" {
			continue
		}
		data, err := os.ReadFile(rc.path)
		if err != nil {
			continue
		}
		prefix := rc.declarationPrefix(name)
		for _, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(trimmed, prefix) {
				continue
			}
			val := strings.Trim(strings.TrimPrefix(trimmed, prefix), "\"'")
			if val != "" {
				return val
			}
		}
	}
	return ""
}

// declarationsAligned reports whether every supported shell startup file
// already declares name with exactly the given value. A value present in a
// single rc file is not enough: a host whose login shell is fish would keep
// working with bash while the interactive shell never sees the variable.
func (e *WindowsEnvManager) declarationsAligned(name, value string) bool {
	files := e.rcFiles()
	if len(files) == 0 {
		return false
	}
	for _, rc := range files {
		data, err := os.ReadFile(rc.path)
		if err != nil {
			return false
		}
		if !strings.Contains(string(data), rc.exportLine(name, value)) {
			return false
		}
	}
	return true
}

func (e *WindowsEnvManager) EnsureEnvVars(ctx context.Context, vars []entity.EnvironmentVar) ([]entity.Diagnostic, error) {
	var diagnostics []entity.Diagnostic

	for _, v := range vars {
		if !entity.MatchesOS(v.OS) {
			continue
		}

		currentVal, err := e.GetEnvVar(v.Scope, v.Name)
		if err != nil {
			currentVal = ""
		}
		aligned := currentVal == v.Value
		if aligned && runtime.GOOS != "windows" {
			aligned = e.declarationsAligned(v.Name, v.Value)
		}
		if !aligned {
			if err := e.SetEnvVar(v.Scope, v.Name, v.Value); err != nil {
				diagnostics = append(diagnostics, entity.Error(
					"Environment",
					v.Name,
					fmt.Sprintf("Failed to set %s=%s: %v", v.Name, v.Value, err),
				))
			} else {
				diagnostics = append(diagnostics, entity.OK(
					"Environment",
					v.Name,
					fmt.Sprintf("Configured %s=%s (Scope: %s)", v.Name, v.Value, v.Scope),
				))
			}
		} else {
			diagnostics = append(diagnostics, entity.OK(
				"Environment",
				v.Name,
				fmt.Sprintf("Already set %s=%s (Scope: %s)", v.Name, v.Value, v.Scope),
			))
		}
	}

	if removed := e.cleanupStaleShimReferences(); removed > 0 {
		diagnostics = append(diagnostics, entity.OK(
			"ShellProfile",
			"stale shim references",
			fmt.Sprintf("Removed %d sourcing line(s) pointing at shims that no longer exist", removed),
		))
	}

	return diagnostics, nil
}

// PathEntryPersisted reports whether dir is declared on a PATH line in any
// managed shell startup file. A mention in a comment or in another variable
// does not count.
func (e *WindowsEnvManager) PathEntryPersisted(dir string) bool {
	home, err := resolveHome()
	if err != nil || home == "" {
		return false
	}
	for _, rc := range e.rcFiles() {
		if rc.path == "" || !withinHome(rc.path) {
			continue
		}
		data, readErr := os.ReadFile(rc.path)
		if readErr != nil {
			continue
		}
		if hasPathEntry(string(data), dir, home, rc.fish) {
			return true
		}
	}
	return false
}

// EnsurePathEntry guarantees that dir is present in the user PATH,
// prepending it when missing. Windows: User-scope Path registry value.
// POSIX: `export PATH="<dir>:$PATH"` in ~/.profile and ~/.bashrc; fish:
// `set -gx PATH "<dir>" $PATH` in ~/.config/fish/config.fish.
// A differing live file is backed up first (.bak.YYYYMMDD-HHMMSS), following
// the repo's atomic-backup convention.
//
// The presence guard is line-aware (see pathLineDirs): a declaration already
// present in any portable spelling ($HOME, ${HOME}, ~, absolute) counts as a
// hit, while a path mentioned in a comment, in another variable, or in a
// sibling directory with the same prefix does not. A plain substring match got
// both wrong — it appended a duplicate for every installer-written `$HOME`
// line and silently skipped the write when a comment mentioned the path.
//
// Returns changed=true when a PATH line was added.
func (e *WindowsEnvManager) EnsurePathEntry(ctx context.Context, dir string) (bool, error) {
	if dir == "" {
		return false, fmt.Errorf("empty dir provided")
	}
	if runtime.GOOS == "windows" {
		current, err := e.GetEnvVar("User", "Path")
		if err != nil {
			return false, err
		}
		for _, p := range strings.Split(current, ";") {
			if strings.EqualFold(strings.TrimSpace(p), dir) {
				return false, nil
			}
		}
		updated := dir + ";" + current
		if strings.Trim(current, "; ") == "" {
			updated = dir
		}
		if err := e.SetEnvVar("User", "Path", updated); err != nil {
			return false, err
		}
		return true, nil
	}
	home, err := resolveHome()
	if err != nil || home == "" {
		return false, fmt.Errorf("cannot resolve the home directory for %s", dir)
	}
	changed := false
	for _, rc := range e.rcFiles() {
		if rc.path == "" || !withinHome(rc.path) {
			continue
		}
		line := fmt.Sprintf(`export PATH="%s:$PATH"`, dir)
		if rc.fish {
			line = fmt.Sprintf("set -gx PATH %q $PATH", dir)
		}
		data, err := os.ReadFile(rc.path)
		if err != nil {
			if !os.IsNotExist(err) {
				return changed, fmt.Errorf("failed to read %s: %w", rc.path, err)
			}
			if rc.fish && !fishAvailable() {
				continue
			}
		}
		if hasPathEntry(string(data), dir, home, rc.fish) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(rc.path), 0o750); err != nil {
			return changed, err
		}
		if len(data) > 0 {
			//nolint:gosec // backup path derived from rc.path in user home
			if err := os.WriteFile(filesystem.BackupPathFor(rc.path), data, 0600); err != nil {
				return changed, fmt.Errorf("failed to back up %s: %w", rc.path, err)
			}
		}
		f, err := os.OpenFile(rc.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			return changed, fmt.Errorf("failed to open %s: %w", rc.path, err)
		}
		if _, err := f.WriteString(line + "\n"); err != nil {
			f.Close()
			return changed, fmt.Errorf("failed to write %s: %w", rc.path, err)
		}
		f.Close()
		changed = true
	}
	return changed, nil
}
