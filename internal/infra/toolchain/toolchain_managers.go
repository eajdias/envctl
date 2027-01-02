package toolchain

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/executil"
)

// pipPythonBin returns the correct python binary name for the current OS.
func pipPythonBin() string {
	if runtime.GOOS == "linux" {
		return "python3"
	}
	return "python"
}

// PipManager installs Python packages exclusively through uv: tools go to
// isolated tool envs (`uv tool install`), importable libraries go to the
// system environment (`uv pip install --system`, refused by uv itself on
// PEP 668 externally-managed hosts instead of overridden). There is no pip
// install path: raw pip can neither isolate nor fail closed.
type PipManager struct{}

func NewPipManager() repository.PackageManager {
	return &PipManager{}
}

func (p *PipManager) Type() entity.PackageType {
	return entity.PackageTypePip
}

func (p *PipManager) IsAvailable(ctx context.Context) bool {
	// uv-only: without it there is no PEP 668-safe install path, so report
	// unavailable (fail closed) instead of falling back to raw pip. A uv
	// installed moments ago by winget is invisible to this process's PATH
	// until refreshed from the registry.
	if executil.ExecTool(ctx, "uv", "--version").Run() == nil {
		return true
	}
	executil.RefreshWindowsPath(ctx)
	return executil.ExecTool(ctx, "uv", "--version").Run() == nil
}

func (p *PipManager) IsInstalled(ctx context.Context, pkg entity.Package) (bool, string, error) {
	if pkg.CheckCommand != "" {
		if out, ok := executil.ProbeCheckCommand(ctx, pkg.CheckCommand); ok {
			return true, out, nil
		}
	}
	// #nosec G204 -- pkg.ID comes from the embedded manifest, never from user input.
	cmd := exec.CommandContext(ctx, pipPythonBin(), "-m", "pip", "show", pkg.ID)
	out, err := cmd.CombinedOutput()
	if err == nil && pipShowHasPackage(string(out), pkg.ID) {
		return true, "installed via pip", nil
	}
	return false, "", nil
}

// pipShowHasPackage matches `pip show` output case-insensitively: manifest IDs
// are lowercase (pyyaml) while package metadata may be cased (Name: PyYAML).
func pipShowHasPackage(out, id string) bool {
	return strings.Contains(strings.ToLower(out), "name: "+strings.ToLower(id))
}

func (p *PipManager) Install(ctx context.Context, pkg entity.Package) error {
	// Libraries (manifest check_command `py -m pip show <id>`) have no binary
	// to isolate: install into the system environment, which uv refuses on
	// externally-managed hosts instead of overriding. Tools go to an
	// isolated `uv tool` env.
	args := []string{"tool", "install", "--upgrade", pkg.ID}
	if isPipLibrary(pkg) {
		args = []string{"pip", "install", "--system", "--upgrade", pkg.ID}
	}
	cmd := executil.ExecTool(ctx, "uv", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("uv %s failed: %s (%w)", strings.Join(args, " "), string(out), err)
	}
	return nil
}

// isPipLibrary reports whether a manifest entry is an importable library
// rather than a CLI tool: libraries are probed with `py -m pip show`.
func isPipLibrary(pkg entity.Package) bool {
	return strings.Contains(pkg.CheckCommand, "pip show")
}

func (p *PipManager) ListInstalled(ctx context.Context) ([]entity.Package, error) {
	// #nosec G204 -- fixed binary invocation (python -m pip list), no user input.
	cmd := exec.CommandContext(ctx, pipPythonBin(), "-m", "pip", "list", "--format=freeze")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(out), "\n")
	var pkgs []entity.Package
	for _, line := range lines {
		parts := strings.Split(line, "==")
		if len(parts) == 2 {
			pkgs = append(pkgs, entity.Package{
				ID:      parts[0],
				Name:    parts[0],
				Version: parts[1],
				Type:    entity.PackageTypePip,
				Status:  entity.StatusInstalled,
			})
		}
	}
	return pkgs, nil
}

// NpmManager installs global npm packages with the system Node's own npm.
// Globals therefore live in npm's default prefix (%APPDATA%\npm on Windows),
// which survives Node updates; mise owns only per-project pinning and never
// global npm packages on Windows. On Linux a user-local prefix is pinned
// because distro npm resolves the global prefix to a root-owned directory.
type NpmManager struct{}

func NewNpmManager() repository.PackageManager {
	return &NpmManager{}
}

func (n *NpmManager) Type() entity.PackageType {
	return entity.PackageTypeNpm
}

func (n *NpmManager) IsAvailable(ctx context.Context) bool {
	if executil.ExecTool(ctx, "npm", "-v").Run() == nil {
		return true
	}
	// Node installed moments ago via winget is invisible to this process's
	// PATH until refreshed from the registry (see RefreshWindowsPath).
	executil.RefreshWindowsPath(ctx)
	return executil.ExecTool(ctx, "npm", "-v").Run() == nil
}

func (n *NpmManager) IsInstalled(ctx context.Context, pkg entity.Package) (bool, string, error) {
	if pkg.CheckCommand != "" {
		if out, ok := executil.ProbeCheckCommand(ctx, pkg.CheckCommand); ok {
			return true, out, nil
		}
	}
	if out, ok := npmGlobalListHas(ctx, runtime.GOOS, "", pkg.ID); ok {
		return true, out, nil
	}
	// On Linux Install pins --prefix ~/.local (distro npm's default prefix is
	// root-owned), so the probe must inspect the same prefix. Without this a
	// package whose CheckCommand exits non-zero (taplo --version prints the
	// version but exits 1) is reported missing even though it is installed.
	if runtime.GOOS != "windows" {
		if prefix, err := npmUserLocalPrefix(); err == nil {
			if out, ok := npmGlobalListHas(ctx, runtime.GOOS, prefix, pkg.ID); ok {
				return true, out, nil
			}
		}
	}
	return false, "", nil
}

// npmGlobalListHas runs `npm list -g [--prefix <prefix>] --depth=0 <id>` and
// reports the package when npm's tree carries id@<version>.
func npmGlobalListHas(ctx context.Context, goos, prefix, id string) (string, bool) {
	cmd := executil.ExecTool(ctx, "npm", npmListArgs(goos, prefix, id)...)
	out, err := cmd.CombinedOutput()
	if err == nil && npmGlobalInstalled(string(out), id) {
		return "installed globally via npm", true
	}
	return "", false
}

// npmListArgs builds the argv probing global npm packages, honouring the same
// user-local prefix rule as npmInstallArgs.
func npmListArgs(goos, prefix, id string) []string {
	args := []string{"list", "-g"}
	if goos != "windows" && prefix != "" {
		args = append(args, "--prefix", prefix)
	}
	return append(args, "--depth=0", id)
}

func (n *NpmManager) Install(ctx context.Context, pkg entity.Package) error {
	prefix := ""
	if runtime.GOOS != "windows" {
		var err error
		if prefix, err = npmUserLocalPrefix(); err != nil {
			return err
		}
	}
	// #nosec G204 -- pkg.ID comes from the embedded manifest, never from user input.
	cmd := executil.ExecTool(ctx, "npm", npmInstallArgs(pkg.ID, runtime.GOOS, prefix)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("npm install -g %s failed: %s (%w)", pkg.ID, string(out), err)
	}
	return nil
}

func (n *NpmManager) ListInstalled(ctx context.Context) ([]entity.Package, error) {
	cmd := executil.ExecTool(ctx, "npm", "list", "-g", "--depth=0", "--json")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Dependencies map[string]struct {
			Version string `json:"version"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return nil, err
	}
	var pkgs []entity.Package
	for name, dep := range parsed.Dependencies {
		pkgs = append(pkgs, entity.Package{
			ID:      name,
			Name:    name,
			Version: dep.Version,
			Type:    entity.PackageTypeNpm,
			Status:  entity.StatusInstalled,
		})
	}
	return pkgs, nil
}

// npmInstallArgs builds the global install argv for an OS: a pinned
// user-local prefix off Windows, the npm default prefix on Windows.
func npmInstallArgs(id, goos, prefix string) []string {
	args := []string{"install", "-g"}
	if goos != "windows" && prefix != "" {
		args = append(args, "--prefix", prefix)
	}
	return append(args, id)
}

// npmGlobalInstalled reports whether `npm list -g` output carries id@<version>
// at a line start (tree glyphs stripped), so a scoped sibling
// ("@foo/prettier@1") never satisfies a bare "prettier" probe.
func npmGlobalInstalled(out, id string) bool {
	for _, line := range strings.Split(out, "\n") {
		// Strip tree glyphs from both npm's Unicode tree (├──/└──/│) and the
		// legacy ASCII fallback (`-- / +--). npm 11 on Windows emits `--.
		trimmed := strings.TrimLeft(strings.TrimSpace(line), "├└│─+`- ")
		if strings.HasPrefix(trimmed, id+"@") {
			return true
		}
	}
	return false
}

// npmUserLocalPrefix returns ~/.local, creating it when missing, so global
// installs land in a user-writable prefix.
func npmUserLocalPrefix() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", fmt.Errorf("cannot resolve user home directory")
	}
	prefix := filepath.Join(home, ".local")
	if err := os.MkdirAll(prefix, 0o750); err != nil {
		return "", err
	}
	return prefix, nil
}
