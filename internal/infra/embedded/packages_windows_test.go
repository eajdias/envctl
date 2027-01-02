package embedded

import (
	"strings"
	"testing"

	"github.com/eajdias/envctl"
	"github.com/eajdias/envctl/internal/domain/entity"
)

// The Windows global layer is the system: Node latest via winget and npm
// globals via type npm. No mise-managed package type exists anymore — mise
// is per-project pinning only on every OS.
func TestWindowsPackagesUseWingetNodeAndNpmGlobals(t *testing.T) {
	repo := NewManifestRepository(envctl.EmbeddedFS, "")
	pkgs, err := repo.LoadPackages()
	if err != nil {
		t.Fatalf("failed to load packages manifest: %v", err)
	}

	windows := entity.PlatformInfo{GOOS: "windows", Family: "windows"}
	var hasNode, hasPython, hasTypeScript, hasPlaywright bool
	for _, p := range pkgs {
		if !entity.PackageMatchesPlatform(p, windows) {
			continue
		}
		switch {
		case p.Type == entity.PackageTypeWinget && p.ID == "OpenJS.NodeJS":
			hasNode = true
			if p.CheckCommand != "" {
				t.Errorf("OpenJS.NodeJS has check_command %q; a mise shim can satisfy it and hide the missing winget package", p.CheckCommand)
			}
		case p.Type == entity.PackageTypeWinget && strings.HasPrefix(p.ID, "Python.Python."):
			hasPython = true
			if p.CheckCommand != "" {
				t.Errorf("%s has check_command %q; a mise shim can satisfy it and hide the missing winget package", p.ID, p.CheckCommand)
			}
		case p.Type == entity.PackageTypeNpm && p.ID == "typescript":
			hasTypeScript = true
		case p.Type == entity.PackageTypeNpm && p.ID == "@playwright/cli":
			hasPlaywright = true
		}
	}
	if !hasNode {
		t.Error("no winget OpenJS.NodeJS entry applies to Windows")
	}
	if !hasPython {
		t.Error("no winget Python entry applies to Windows")
	}
	if !hasTypeScript {
		t.Error("no npm typescript entry applies to Windows")
	}
	if !hasPlaywright {
		t.Error("no npm @playwright/cli entry applies to Windows")
	}
}
