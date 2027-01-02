package usecase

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
)

// 5. Audit Packages
//
//nolint:errcheck // audit continues with an empty list when the manifest fails to load.
func (uc *DoctorAuditUseCase) auditEnvPackages(ctx context.Context, addDiag func(entity.Diagnostic)) {
	packages, _ := uc.manifestRepo.LoadPackages()
	for _, pkg := range packages {
		if !entity.MatchesPackage(pkg) {
			continue
		}

		mgr, ok := uc.managers[pkg.Type]
		if !ok || !mgr.IsAvailable(ctx) {
			// A package whose manager does not exist on this machine (e.g.
			// pacman entries on Ubuntu/Debian, winget entries on Linux) is
			// not applicable here — skip silently instead of warning, or
			// every Ubuntu doctor would drown in 20+ pacman warnings.
			continue
		}

		//nolint:errcheck // an IsInstalled error is indistinguishable from "not installed" here; the diagnostic reflects it.
		installed, info, _ := mgr.IsInstalled(ctx, pkg)
		if !installed {
			addDiag(entity.Warn(
				string(pkg.Type),
				pkg.ID,
				"Not installed",
				fmt.Sprintf("run 'envctl run %s'", pkg.Type),
			))
		} else {
			addDiag(entity.OK(
				string(pkg.Type),
				pkg.ID,
				fmt.Sprintf("Installed (%s)", info),
			))
		}
	}
}

// 9. Audit Browser & Playwright
// 9.1 Playwright bundled Chromium + pw wrapper: deterministic automation
// (`playwright-cli` via `pw`) runs on the bundled build, so verify at least
// one usable binary exists under the playwright cache
// (%LOCALAPPDATA%\ms-playwright on Windows, ~/.cache/ms-playwright on
// POSIX), plus the provisioned wrapper itself. Google Chrome and the
// chrome-devtools MCP are no longer provisioned (removed 2027-01-01).
func (uc *DoctorAuditUseCase) auditBrowserStack(addDiag func(entity.Diagnostic)) {
	browserCacheDir := ""
	pwWrapper := ""
	if runtime.GOOS == "windows" {
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			browserCacheDir = filepath.Join(localAppData, "ms-playwright")
		}
		//nolint:errcheck // an unresolvable home yields an empty path and the check below is skipped.
		if homeDir, _ := uc.fsManager.ExpandUserPath("~"); homeDir != "" {
			pwWrapper = filepath.Join(homeDir, ".local", "bin", "pw.cjs")
		}
	} else {
		//nolint:errcheck // an unresolvable home yields an empty path and the check below is skipped.
		if homeDir, _ := uc.fsManager.ExpandUserPath("~"); homeDir != "" {
			browserCacheDir = filepath.Join(homeDir, ".cache", "ms-playwright")
			pwWrapper = filepath.Join(homeDir, ".local", "bin", "pw.cjs")
		}
	}
	if browserCacheDir != "" {
		usable, missing := playwrightChromiumUsable(browserCacheDir)
		switch {
		case usable:
			addDiag(entity.OK(
				"Browser",
				"Playwright Chromium",
				fmt.Sprintf("Bundled Chromium present and loadable in %s (playwright-cli ready)", browserCacheDir),
			))
		case len(missing) > 0:
			addDiag(entity.Warn(
				"Browser",
				"Playwright Chromium",
				fmt.Sprintf("Bundled Chromium present in %s but cannot launch — missing system libraries: %s", browserCacheDir, strings.Join(missing, ", ")),
				"run 'playwright-cli install-browser chromium --with-deps'",
			))
		default:
			hint := "run 'playwright-cli install-browser chromium'"
			if runtime.GOOS == "linux" {
				hint = "run 'playwright-cli install-browser chromium --with-deps'"
			}
			addDiag(entity.Warn(
				"Browser",
				"Playwright Chromium",
				fmt.Sprintf("No bundled Chromium in %s — playwright-cli cannot launch a browser", browserCacheDir),
				hint,
			))
		}
	}

	// 9.3 Audit pw wrapper: the hang-safe runner must be provisioned, or
	// agents fall back to raw playwright-cli and hang on Windows.
	if pwWrapper == "" {
		//nolint:errcheck // an unresolvable home yields an empty path and the check below is skipped.
		if homeDir, _ := uc.fsManager.ExpandUserPath("~"); homeDir != "" {
			pwWrapper = filepath.Join(homeDir, ".local", "bin", "pw.cjs")
		}
	}
	if pwWrapper != "" {
		if uc.fsManager.Exists(pwWrapper) {
			addDiag(entity.OK(
				"Browser",
				"pw wrapper",
				fmt.Sprintf("Hang-safe runner present at %s", pwWrapper),
			))
		} else {
			addDiag(entity.Warn(
				"Browser",
				"pw wrapper",
				"pw wrapper missing — agents have no hang-safe playwright-cli path on Windows",
				"run 'envctl run shell' to provision ~/.local/bin/pw.cjs",
			))
		}
	}
}

// 11. Audit Linux Toolchain Bootstrap (Linux only)
func (uc *DoctorAuditUseCase) auditLinuxToolchain(ctx context.Context, addDiag func(entity.Diagnostic)) {
	if runtime.GOOS == "linux" {
		userHomeDir, homeErr := uc.fsManager.ExpandUserPath("~")
		if homeErr != nil {
			uc.logger.Warn("Could not expand the home directory for the Linux toolchain audit: %v", homeErr)
		}
		env := executil.ToolchainEnv(userHomeDir)
		bootstrapTools := []struct {
			name string
			desc string
		}{
			{"mise", "mise dev-tool manager"},
			{"node", "Node.js (latest, tarball oficial)"},
			{"opencode", "OpenCode CLI"},
			{"gh", "GitHub CLI"},
			{"delta", "git-delta pager"},
			{"yq", "yq YAML/JSON processor"},
			{"uv", "uv Python package manager"},
			{"ruff", "ruff linter (via uv)"},
			{"fd", "fd (fdfind symlink)"},
			{"golangci-lint", "golangci-lint (CI lint gate)"},
			{"go", "Go programming language SDK"},
			{"fzf", "fzf (built-in directory walker)"},
		}

		// fzf needs to be new enough to own its directory walker (0.47+):
		// older distro builds fall back to `find`, which is slow and blind to
		// ignore-files. Read the version once and reuse it in both branches.
		fzfVersion := ""
		if out, err := func() ([]byte, error) {
			c := exec.CommandContext(ctx, "bash", "-lc", "fzf --version 2>/dev/null | awk '{print $1}'")
			c.Env = env
			return c.Output()
		}(); err == nil {
			fzfVersion = strings.TrimSpace(string(out))
		}
		for _, t := range bootstrapTools {
			// Arch ownership (30/11/2026): pacman owns Node/Go; mise is not
			// expected there, so its absence is context, never a warning.
			if entity.DetectedPlatform().Family == entity.DistroArch && (t.name == "mise" || t.name == "node") {
				addDiag(entity.Info(
					"LinuxBootstrap",
					t.desc,
					"Skipped on Arch (pacman owns Node/Go; Python via uv)",
				))
				continue
			}
			found := false
			if t.name == "fzf" {
				found = fzfHasWalker(fzfVersion)
			} else if t.name == "playwright-chromium" {
				// Not a PATH binary: the bundled build lives under
				// ~/.cache/ms-playwright (see the Browser/Playwright
				// Chromium check). Mirror that logic here so both
				// diagnostics agree — including the Linux shared-library
				// check (a downloaded browser without OS libs cannot launch).
				found, _ = playwrightChromiumUsable(playwrightBrowserCacheDir(userHomeDir))
			} else {
				found = func() bool {
					//nolint:gosec // G204: t.name is a manifest-declared tool name, not user input.
					c := exec.CommandContext(ctx, "bash", "-lc", "command -v "+t.name+" >/dev/null 2>&1")
					c.Env = env
					return c.Run() == nil
				}()
			}
			if found {
				details := "Tool available on PATH (" + t.name + ")"
				if t.name == "playwright-chromium" {
					details = "Bundled Chromium present in ~/.cache/ms-playwright"
				}
				if t.name == "fzf" {
					details = "fzf " + fzfVersion + " (built-in directory walker)"
				}
				addDiag(entity.OK(
					"LinuxBootstrap",
					t.desc,
					details,
				))
			} else {
				details := "Tool not found on PATH (" + t.name + ")"
				fixHint := "run 'envctl run bootstrap'"
				if t.name == "playwright-chromium" {
					details = "No usable bundled Chromium in ~/.cache/ms-playwright"
					fixHint = "run 'playwright-cli install-browser chromium --with-deps'"
				}
				if t.name == "fzf" {
					if fzfVersion == "" {
						details = "fzf not found on PATH"
					} else {
						details = "fzf " + fzfVersion + " is older than 0.47 — no built-in directory walker (falls back to `find`)"
					}
				}
				addDiag(entity.Warn(
					"LinuxBootstrap",
					t.desc,
					details,
					fixHint,
				))
			}
		}
	}
}
