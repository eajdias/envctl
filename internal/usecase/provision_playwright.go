package usecase

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/infra/executil"
)

// playwrightBrowserCacheDir returns the Playwright browser cache directory for
// the current OS: %LOCALAPPDATA%\ms-playwright on Windows, ~/.cache/ms-playwright
// elsewhere.
func playwrightBrowserCacheDir(home string) string {
	if runtime.GOOS == "windows" {
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			return filepath.Join(localAppData, "ms-playwright")
		}
	}
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".cache", "ms-playwright")
}

// playwrightChromiumBinary locates a bundled Chromium (or headless shell)
// executable under the Playwright cache. Returns "" when no browser build is
// installed. Glob matches are sorted so the newest build wins deterministically.
func playwrightChromiumBinary(cacheDir string) string {
	if cacheDir == "" {
		return ""
	}
	patterns := []string{
		filepath.Join(cacheDir, "chromium-*", "chrome-linux64", "chrome"),
		filepath.Join(cacheDir, "chromium-*", "chrome-linux", "chrome"),
		filepath.Join(cacheDir, "chromium_headless_shell-*", "chrome-headless-shell-linux64", "chrome-headless-shell"),
		filepath.Join(cacheDir, "chromium-*", "chrome-win64", "chrome.exe"),
		filepath.Join(cacheDir, "chromium-*", "chrome-win", "chrome.exe"),
		filepath.Join(cacheDir, "chromium_headless_shell-*", "chrome-headless-shell-win64", "chrome-headless-shell.exe"),
	}
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err == nil && len(matches) > 0 {
			sort.Strings(matches)
			return matches[len(matches)-1]
		}
	}
	return ""
}

// parseLddMissingLibraries extracts the library names reported as
// "=> not found" by ldd. An empty result means the binary's shared libraries
// resolve.
func parseLddMissingLibraries(output string) []string {
	seen := map[string]bool{}
	var missing []string
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, "=> not found") {
			continue
		}
		name := strings.TrimSpace(strings.SplitN(line, "=>", 2)[0])
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		missing = append(missing, name)
	}
	sort.Strings(missing)
	return missing
}

// linuxMissingSharedLibs runs ldd on a bundled browser binary and returns the
// unresolved libraries. A missing ldd binary is reported as no missing libs so
// the check never blocks provisioning on minimal hosts.
func linuxMissingSharedLibs(binary string) []string {
	if runtime.GOOS != "linux" || binary == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// #nosec G204 -- binary comes from the Playwright cache glob, not user input.
	out, err := exec.CommandContext(ctx, "ldd", binary).CombinedOutput()
	if err != nil && len(out) == 0 {
		return nil
	}
	return parseLddMissingLibraries(string(out))
}

// playwrightChromiumUsable reports whether a bundled Chromium build exists and,
// on Linux, whether its shared libraries resolve. Checking only the cache
// directory is not enough: a downloaded browser without OS libraries (libatk,
// libgbm, libcups, libasound, ...) cannot launch, which is exactly what
// `playwright-cli install-browser chromium --with-deps` fixes.
func playwrightChromiumUsable(cacheDir string) (bool, []string) {
	binary := playwrightChromiumBinary(cacheDir)
	if binary == "" {
		return false, nil
	}
	if missing := linuxMissingSharedLibs(binary); len(missing) > 0 {
		return false, missing
	}
	return true, nil
}

// playwrightCLIAvailable reports whether playwright-cli resolves. Windows
// reloads PATH from the registry first because run shell (which persists the
// npm global dir) may have just updated it; POSIX uses the toolchain shell.
func (uc *ProvisionBootstrapUseCase) playwrightCLIAvailable(ctx context.Context) bool {
	if runtime.GOOS == "windows" {
		executil.RefreshWindowsPath(ctx)
		_, err := exec.LookPath("playwright-cli")
		return err == nil
	}
	_, err := uc.runShell(ctx, "command -v playwright-cli >/dev/null 2>&1")
	return err == nil
}

// runPlaywrightCLI runs playwright-cli with the platform-native runner and
// returns trimmed combined output.
func (uc *ProvisionBootstrapUseCase) runPlaywrightCLI(ctx context.Context, args ...string) (string, error) {
	if runtime.GOOS == "windows" {
		executil.RefreshWindowsPath(ctx)
		out, err := executil.ExecTool(ctx, "playwright-cli", args...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	return uc.runShell(ctx, "playwright-cli "+strings.Join(args, " "))
}

// EnsurePlaywrightBrowser installs the bundled Playwright Chromium (and, on
// Debian/Ubuntu, the OS libraries it needs via --with-deps) when the cache has
// no usable build. It runs after the npm packages step, which installs
// @playwright/cli, and mirrors what was validated on the VPS fleet:
// playwright-cli install-browser chromium --with-deps.
func (uc *ProvisionBootstrapUseCase) EnsurePlaywrightBrowser(ctx context.Context) entity.Diagnostic {
	home := uc.userHome()
	cacheDir := playwrightBrowserCacheDir(home)
	if usable, missing := playwrightChromiumUsable(cacheDir); usable {
		uc.logger.LogIdempotency("Playwright", "Chromium browser", true, "already installed")
		return entity.OK("Playwright", "Chromium browser", fmt.Sprintf("Bundled Chromium present and loadable in %s", cacheDir))
	} else if len(missing) > 0 {
		uc.logger.Info("Playwright: Chromium present but missing system libraries: %s", strings.Join(missing, ", "))
	}

	if !uc.playwrightCLIAvailable(ctx) {
		return entity.Warn("Playwright", "Chromium browser", "playwright-cli not found on PATH",
			"run 'envctl run npm' (installs @playwright/cli), then re-run provisioning")
	}

	args := []string{"install-browser", "chromium"}
	hint := "playwright-cli install-browser chromium"
	if runtime.GOOS == "linux" && entity.DetectedPlatform().Family == entity.DistroDebian {
		args = append(args, "--with-deps")
		hint += " --with-deps"
	}
	if out, err := uc.runPlaywrightCLI(ctx, args...); err != nil {
		return entity.Warn("Playwright", "Chromium browser", fmt.Sprintf("install-browser failed: %v (%s)", err, out),
			"run '"+hint+"' manually")
	}

	if usable, missing := playwrightChromiumUsable(cacheDir); usable {
		uc.logger.LogIdempotency("Playwright", "Chromium browser", false, "installed with system dependencies")
		return entity.OK("Playwright", "Chromium browser", fmt.Sprintf("Bundled Chromium installed and loadable in %s", cacheDir))
	} else if len(missing) > 0 {
		return entity.Warn("Playwright", "Chromium browser",
			fmt.Sprintf("Chromium installed but still missing system libraries: %s", strings.Join(missing, ", ")),
			"run 'playwright-cli install-browser chromium --with-deps'")
	}
	return entity.Warn("Playwright", "Chromium browser", fmt.Sprintf("install-browser reported success but no Chromium binary was found in %s", cacheDir),
		"run 'playwright-cli install-browser chromium --with-deps'")
}
