package usecase

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/embedded"
	"github.com/eajdias/envctl/internal/infra/environment"
	"github.com/eajdias/envctl/internal/infra/executil"
	"github.com/eajdias/envctl/internal/infra/filesystem"
)

// ProvisionProvidersUseCase is the "phase 0" preflight: before packages,
// toolchains or configs, make sure the agent CLIs themselves are present and
// current, so a fresh machine can reach the agents without a manual step.
//
// Policy per tool, learned from the machines this runs on: every provider
// here ships its own installer (official zip/script, refreshed within its
// major). Node is the system runtime: winget latest on Windows, the latest
// stable official tarball into ~/.local on Linux (ADR 0012), pacman on Arch
// (mise is per-project pinning only). A binary owned by the OS is
// authoritative: on Arch, an envctl-owned user copy is archived so pacman keeps
// ownership; on Ubuntu/Debian, a legacy system v1 is the one deliberate
// exception because it cannot load the V2-native config.
type ProvisionProvidersUseCase struct {
	manifestRepo *embedded.ManifestRepository
	fsManager    *filesystem.FileSystemManager
	envManager   *environment.WindowsEnvManager
	managers     map[entity.PackageType]repository.PackageManager
	logger       repository.Logger
	// latestVersionFn resolves the newest available version of a standalone
	// provider binary. It is a field (not a bare function) so tests can inject a
	// deterministic latest without hitting the network; production wires the
	// default below.
	latestVersionFn func(ctx context.Context, binary string) string
}

func NewProvisionProvidersUseCase(
	manifestRepo *embedded.ManifestRepository,
	fsManager *filesystem.FileSystemManager,
	envManager *environment.WindowsEnvManager,
	managers map[entity.PackageType]repository.PackageManager,
	logger repository.Logger,
) *ProvisionProvidersUseCase {
	return &ProvisionProvidersUseCase{
		manifestRepo:    manifestRepo,
		fsManager:       fsManager,
		envManager:      envManager,
		managers:        managers,
		logger:          logger,
		latestVersionFn: defaultLatestProviderVersion,
	}
}

// logInfo logs through the optional logger.
func (uc *ProvisionProvidersUseCase) logInfo(format string, args ...any) {
	uc.logger.Info(format, args...)
}

// toolchainEnv builds the environment used for provider probes, so mise shims
// resolve even when envctl runs from a non-login shell (ssh, systemd, agent).
// The directory list lives in executil; this stays a thin wrapper because a
// Windows process PATH is already complete and must pass through untouched.
func toolchainEnv() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" || runtime.GOOS == "windows" {
		return os.Environ()
	}
	return executil.ToolchainEnv(home)
}

// runWithToolchain runs a command against the toolchain PATH and returns its
// trimmed combined output.
func runWithToolchain(ctx context.Context, name string, args ...string) (string, error) {
	return runWithToolchainEnv(ctx, toolchainEnv(), name, args...)
}

// runWithToolchainEnv is the testable core: it resolves the binary against the
// PATH declared in the supplied environment and runs it with that environment.
//
// Resolving first is not optional. exec.Command resolves the binary against the
// PROCESS PATH at construction time, so assigning cmd.Env afterwards never
// affects which executable runs. A non-login shell (ssh, systemd, an agent) has
// a minimal process PATH, so a tool the profile had just installed into
// ~/.local/share/mise/shims was reported as "executable file not found in $PATH". That made
// the Node runtime fails on a freshly provisioned VPS and
// forced a second `run all` to converge.
func runWithToolchainEnv(ctx context.Context, env []string, name string, args ...string) (string, error) {
	// Fall back to the bare name so a genuinely absent tool still produces the
	// familiar error from exec, naming the binary the operator expects.
	resolved := name
	if path, err := executil.LookPathIn(pathValueFromEnv(env), name); err == nil {
		resolved = path
	}
	cmd := exec.CommandContext(ctx, resolved, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// pathValueFromEnv returns the PATH declared in env, or "" when there is none.
func pathValueFromEnv(env []string) string {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			return v
		}
	}
	return ""
}

// resolveOnToolchainPath resolves against the PATH built by toolchainEnv(), so
// probes see what execution sees. It shares executil.LookPathIn with the runner, which
// matters: a probe and the command it guards must resolve a tool identically or
// the probe reports a tool as absent while the command could have run it.
func resolveOnToolchainPath(name string) (string, error) {
	pathValue := pathValueFromEnv(toolchainEnv())
	if pathValue == "" {
		return exec.LookPath(name)
	}
	return executil.LookPathIn(pathValue, name)
}

// openCodeLinuxV2Installer installs the official OpenCode V2 channel. The
// legacy https://opencode.ai/install endpoint still serves the 1.x line; the
// V2-native configs deployed by this repository require the /v2 installer.
// The official installer selects the current architecture, baseline, and musl
// artifact and manages the user's PATH. Shared by phase 0 and Linux bootstrap.
const openCodeLinuxV2Installer = `set -e
export PATH="$HOME/.opencode/bin:$HOME/.local/share/mise/shims:$HOME/.local/bin:$PATH"
curl -fsSL https://opencode.ai/v2/install | bash`

// openCodePathDir is the official V2 install directory persisted in shell
// profiles. Written in the literal $HOME form so the idempotence guard matches
// the lines the legacy shell installer wrote.
const openCodePathDir = "$HOME/.opencode/bin"

// nodeVersionSelector turns nodejs.org/dist/index.json (newest first) into the
// newest stable version. Pre-releases carry a semver "-" (for example
// v27.0.0-alpha.0.6.0, which the index lists before the v26 LTS line) and must
// never become the default Node just because they are the newest entry.
const nodeVersionSelector = `sed -n 's/.*"version":"v\([0-9][^"]*\)".*/\1/p' | grep -m1 -v -- '-'`

// nodeLinuxTarballInstaller installs the latest stable official Node into
// ~/.local (the tarball's bin/lib layout lands under the prefix), so node/npm
// resolve from ~/.local/bin — already a ToolchainDirs entry. Mirrored by the
// Linux bootstrap step, same as the browse installer pair.
const nodeLinuxTarballInstaller = `set -e
ARCH=$(uname -m); case "$ARCH" in x86_64|amd64) NODE_ARCH=x64;; aarch64|arm64) NODE_ARCH=arm64;; *) echo "Unsupported arch: $ARCH"; exit 1;; esac
VER=$(curl -fsSL https://nodejs.org/dist/index.json | ` + nodeVersionSelector + `)
[ -n "$VER" ] || { echo "could not resolve the latest stable Node version"; exit 1; }
curl -fsSL "https://nodejs.org/dist/v${VER}/node-v${VER}-linux-${NODE_ARCH}.tar.gz" -o /tmp/envctl-node.tgz
mkdir -p "$HOME/.local"
tar -xzf /tmp/envctl-node.tgz -C "$HOME/.local" --strip-components=1
rm -f /tmp/envctl-node.tgz
export PATH="$HOME/.local/bin:$PATH"
node --version`

// standaloneProviderCanReplace reports whether envctl may replace a standalone
// binary. User-local installs are owned by envctl. A system-owned binary is
// normally left alone, except on hosts without a pacman-owned opencode:
// Ubuntu/Debian may have a legacy v1 npm copy that must not shadow the
// V2-native configuration.
func standaloneProviderCanReplace(source string, pacmanOwns bool) bool {
	return !pacmanOwns && source != sourceAbsent
}

// providerCLI is one agent-facing CLI phase 0 is responsible for.
type providerCLI struct {
	name             string // human name for diagnostics
	binary           string // binary that must resolve on PATH
	windowsInstaller string // PowerShell installer used on Windows
	installer        string // shell installer used on Linux
	requiredMajor    int    // minimum compatible major version, zero when unconstrained
}

func providerCLIs() []providerCLI {
	return []providerCLI{
		{
			name:      "OpenCode CLI",
			binary:    "opencode",
			installer: openCodeLinuxV2Installer,
			// A running opencode.exe locks the file, so Expand-Archive -Force
			// fails with access denied when the agent re-runs providers while
			// an old session is alive. Stop it first, and when the lock is
			// still held (process exiting, handle leak), retry the move over
			// the old binary instead of failing the update.
			windowsInstaller: `$ErrorActionPreference='Stop'; $bin=Join-Path $HOME '.local\bin'; New-Item -ItemType Directory -Force -Path $bin | Out-Null; Get-Process opencode -ErrorAction SilentlyContinue | Stop-Process -Force; $ver=(Invoke-RestMethod 'https://opencode.ai/update/api/latest/cli/npm').version; $arch='x64'; if ($env:PROCESSOR_ARCHITECTURE -match 'ARM64') { $arch='arm64' }; $variant="opencode-windows-$arch.zip"; try { Add-Type -MemberDefinition '[DllImport("kernel32.dll")] public static extern bool IsProcessorFeaturePresent(int f);' -Name K32 -Namespace W32 -PassThru | Out-Null; if ($arch -eq 'x64' -and -not [W32.K32]::IsProcessorFeaturePresent(40)) { $variant='opencode-windows-x64-baseline.zip' } } catch {}; $url="https://opencode.ai/files/bin/$ver/$variant"; $tmp=Join-Path $env:TEMP 'opencode-win.zip'; Invoke-WebRequest -Uri $url -OutFile $tmp -UseBasicParsing; $stage=Join-Path $env:TEMP 'opencode-win-stage'; if (Test-Path $stage) { Remove-Item -Recurse -Force $stage }; New-Item -ItemType Directory -Force -Path $stage | Out-Null; Expand-Archive -Path $tmp -DestinationPath $stage -Force; Remove-Item $tmp -Force; $target=Join-Path $bin 'opencode.exe'; $staged=Join-Path $stage 'opencode.exe'; $done=$false; for ($i=0; $i -lt 10 -and -not $done; $i++) { try { if ($i -gt 0) { Start-Sleep -Seconds 1 }; Move-Item -Path $staged -Destination $target -Force; $done=$true } catch { if ($i -eq 9) { throw } } }; Remove-Item -Recurse -Force $stage -ErrorAction SilentlyContinue; $p=[Environment]::GetEnvironmentVariable('Path','User'); if ($p -notlike "*$bin*") { [Environment]::SetEnvironmentVariable('Path', "$p;$bin", 'User') }`,
			requiredMajor:    2,
		},
		{
			// The only MCP the shipped templates provision (all OSes).
			// Linux installer mirrors bootstrap step 7c (same npm
			// prefix target, so whichever runs first wins and the
			// other skips); Windows had no install path before.
			name:   "browse MCP server",
			binary: "browse",
			installer: `set -e
npm install -g --prefix "$HOME/.local" @opencode/browse
"$HOME/.local/bin/browse" --version`,
			windowsInstaller: `$ErrorActionPreference='Stop'; $bin=Join-Path $HOME '.local\bin'; New-Item -ItemType Directory -Force -Path $bin | Out-Null; npm install -g --prefix $bin @opencode/browse; if (-not (Test-Path (Join-Path $bin 'browse.cmd'))) { throw 'browse.cmd was not installed under ~/.local/bin' }; $p=[Environment]::GetEnvironmentVariable('Path','User'); if ($p -notlike "*$bin*") { [Environment]::SetEnvironmentVariable('Path', "$p;$bin", 'User') }`,
		},
	}
}

// Execute ensures mise, a default Node runtime and the provider CLIs. It is
// idempotent: a converged machine reports OK for everything and changes nothing.
func (uc *ProvisionProvidersUseCase) Execute(ctx context.Context) ([]entity.Diagnostic, error) {
	var diags []entity.Diagnostic
	add := func(status entity.DiagnosticStatus, target, details, hint string) {
		diags = append(diags, entity.Diagnostic{
			Category: status, System: "Providers", Target: target, Details: details, FixHint: hint,
		})
	}

	// Arch ownership (30/11/2026): pacman owns Node/Go/pnpm and Python
	// centralizes on uv, so mise is never installed or consulted there.
	// Only standalone providers (OpenCode) converge on this path.
	if entity.DetectedPlatform().Family == entity.DistroArch {
		add(entity.DiagInfo, "Mise", "Skipped on Arch (pacman owns Node/Go; Python via uv)", "")
		for _, tool := range providerCLIs() {
			uc.ensureProviderCLI(ctx, tool, add)
		}
		return diags, nil
	}

	miseReady := uc.ensureMise(ctx, add)
	if !miseReady {
		// Providers ship standalone installers and do not depend on mise
		// (notably OpenCode's official Linux installer), so still converge
		// them. Node is ensured independently: via winget on Windows, where
		// the browse provider's npm step needs it.
		uc.ensureNodeRuntime(ctx, add)
		for _, tool := range providerCLIs() {
			uc.ensureProviderCLI(ctx, tool, add)
		}
		return diags, nil
	}

	uc.ensureNodeRuntime(ctx, add)

	for _, tool := range providerCLIs() {
		uc.ensureProviderCLI(ctx, tool, add)
	}
	return diags, nil
}

// ensureMise installs mise when it is missing and reports whether it is
// available afterwards. mise has no self-update command: updating it means
// re-running its installer, which the bootstrap already does when it is absent.
func (uc *ProvisionProvidersUseCase) ensureMise(ctx context.Context, add func(entity.DiagnosticStatus, string, string, string)) bool {
	if version := installedVersion(ctx, "mise"); version != "" {
		add(entity.DiagOK, "Mise", fmt.Sprintf("v%s available", version), "")
		return true
	}

	if runtime.GOOS == "windows" {
		if mgr, ok := uc.managers[entity.PackageTypeWinget]; ok && mgr.IsAvailable(ctx) {
			if err := mgr.Install(ctx, entity.Package{ID: "jdx.mise", Type: entity.PackageTypeWinget}); err == nil {
				add(entity.DiagOK, "Mise", "Installed via winget (jdx.mise)", "")
				return true
			}
		}
		add(entity.DiagWarning, "Mise", "Not installed and winget could not install it",
			"Run 'envctl run winget' to install jdx.mise")
		return false
	}

	uc.logInfo("Providers: installing mise")
	installer := `curl -fsSL https://mise.run | sh`
	cmd := exec.CommandContext(ctx, "bash", "-lc", installer)
	if out, err := cmd.CombinedOutput(); err != nil {
		add(entity.DiagWarning, "Mise", fmt.Sprintf("Installer failed: %v (%s)", err, strings.TrimSpace(string(out))),
			"Run 'curl -fsSL https://mise.run | sh' manually, then 'envctl run providers'")
		return false
	}
	add(entity.DiagOK, "Mise", "Installed via the official installer", "")
	return true
}

// ensureNodeRuntime guarantees a default Node before the providers run.
// The global Node is the OS/latest channel on every platform (winget on
// Windows, official tarball into ~/.local on Linux, pacman on Arch — the
// Arch branch of Execute returns before this point). mise stays
// per-project only; no platform gets a global `mise use -g` Node anymore.
func (uc *ProvisionProvidersUseCase) ensureNodeRuntime(ctx context.Context, add func(entity.DiagnosticStatus, string, string, string)) {
	switch runtime.GOOS {
	case "windows":
		uc.ensureSystemNodeRuntime(ctx, add)
	case "linux":
		uc.ensureLinuxNodeRuntime(ctx, add)
	}
}

// ensureLinuxNodeRuntime installs the latest official Node tarball when no
// node resolves. Runs before the providers because browse shells out to npm.
func (uc *ProvisionProvidersUseCase) ensureLinuxNodeRuntime(ctx context.Context, add func(entity.DiagnosticStatus, string, string, string)) {
	if installedVersion(ctx, "node") != "" {
		return
	}
	uc.logInfo("Providers: installing the latest Node.js (official tarball into ~/.local)")
	out, err := runWithToolchain(ctx, "bash", "-lc", nodeLinuxTarballInstaller)
	if err != nil {
		add(entity.DiagWarning, "Node runtime", fmt.Sprintf("Node tarball installer failed: %v (%s)", err, out),
			"Run 'envctl run bootstrap' to install Node, then 'envctl run providers' again")
		return
	}
	if version := installedVersion(ctx, "node"); version != "" {
		add(entity.DiagOK, "Node runtime", fmt.Sprintf("Installed Node.js v%s (latest, ~/.local)", version), "")
		return
	}
	add(entity.DiagWarning, "Node runtime", "installer reported success but node does not resolve yet",
		"Run 'envctl run bootstrap' to verify the Node install")
}

// ensureSystemNodeRuntime guarantees the latest system Node from winget
// (OpenJS.NodeJS). It runs before the providers because the browse installer
// shells out to npm; the winget manager refreshes this process's PATH after
// installing, so the very next steps already see node/npm by bare name.
//
// Presence is checked against the winget package, not bare `node`: a mise
// shim can make `node -v` succeed while system Node is absent, which would
// send global npm installs to mise's prefix (%APPDATA%\npm stays empty).
func (uc *ProvisionProvidersUseCase) ensureSystemNodeRuntime(ctx context.Context, add func(entity.DiagnosticStatus, string, string, string)) {
	mgr, ok := uc.managers[entity.PackageTypeWinget]
	if !ok || !mgr.IsAvailable(ctx) {
		add(entity.DiagWarning, "Node runtime", "node not found and winget is unavailable to install it",
			"Run 'envctl run winget' to install OpenJS.NodeJS")
		return
	}
	pkg := entity.Package{ID: "OpenJS.NodeJS", Type: entity.PackageTypeWinget}
	if installed, _, err := mgr.IsInstalled(ctx, pkg); err == nil && installed {
		if installedVersion(ctx, "node") != "" {
			return
		}
		executil.RefreshWindowsPath(ctx)
		if installedVersion(ctx, "node") != "" {
			return
		}
		add(entity.DiagWarning, "Node runtime", "OpenJS.NodeJS is installed via winget but node does not resolve on PATH",
			"Open a new shell, then run 'envctl run providers' again")
		return
	}
	uc.logInfo("Providers: installing the latest Node.js via winget (OpenJS.NodeJS)")
	if err := mgr.Install(ctx, pkg); err != nil {
		add(entity.DiagWarning, "Node runtime", fmt.Sprintf("winget install OpenJS.NodeJS failed: %v", err),
			"Run 'envctl run winget' to install OpenJS.NodeJS")
		return
	}
	if version := installedVersion(ctx, "node"); version != "" {
		add(entity.DiagOK, "Node runtime", fmt.Sprintf("Installed Node.js v%s via winget (latest)", version), "")
		return
	}
	add(entity.DiagWarning, "Node runtime", "winget reported success but node does not resolve yet",
		"Open a new shell, then run 'envctl run providers' again")
}

// ensureProviderCLI installs the CLI when missing and updates it through its
// own installer when the channel has moved on; a tool owned by the OS is
// reported instead of being shadowed.
func (uc *ProvisionProvidersUseCase) ensureProviderCLI(ctx context.Context, tool providerCLI, add func(entity.DiagnosticStatus, string, string, string)) {
	installed := installedVersion(ctx, tool.binary)
	source := installSource(tool.binary)
	pacmanOwns := tool.binary == "opencode" && uc.pacmanOwnsOpenCode(ctx)

	// A user-local copy must never keep winning over a package that pacman
	// owns. Archive every active non-system copy, then let the next probe see
	// the system binary; the package path is verified below before success.
	var ok bool
	installed, source, ok = archiveShadowedUserCopies(ctx, uc.logInfo, tool.name, tool.binary,
		"Remove the stale user-local opencode binary, then run 'envctl run providers' again",
		"Move the stale user-local binary aside, then run 'envctl run providers' again",
		pacmanOwns, installed, source,
		func(target, details, fixHint string) { add(entity.DiagWarning, target, details, fixHint) })
	if !ok {
		return
	}

	switch {
	case installed == "":
		uc.installStandaloneProvider(ctx, tool, add, false)

	case tool.requiredMajor > 0 && !versionMajorAtLeast(installed, tool.requiredMajor):
		if pacmanOwns {
			uc.updatePacmanOpenCode(ctx, tool, add)
			return
		}
		if !standaloneProviderCanReplace(source, pacmanOwns) {
			add(entity.DiagWarning, tool.name,
				fmt.Sprintf("v%s is managed by the system package manager; it cannot load the V2-native configuration", installed),
				"Update the distro-owned opencode package, then run 'envctl run providers' again")
			return
		}
		uc.logInfo("Providers: upgrading %s to major v%d (%s -> official installer)", tool.name, tool.requiredMajor, installed)
		uc.installStandaloneProvider(ctx, tool, add, source != sourceSystem)

	case tool.binary == "opencode":
		// Same major, but the official channel may have moved on within it
		// (2.0.15 -> 2.0.23). The required-major guard above already passed, so
		// only a genuine newer minor/patch triggers the standalone installer.
		latest := uc.latestVersionFn(ctx, tool.binary)
		if latest == "" {
			add(entity.DiagOK, tool.name, fmt.Sprintf("v%s (latest unknown — kept as-is)", installed), "")
			return
		}
		if !openCodeWithinMajorUpdateNeeded(installed, latest, tool.requiredMajor) {
			add(entity.DiagOK, tool.name, fmt.Sprintf("v%s (current)", installed), "")
			return
		}
		if !standaloneProviderCanReplace(source, pacmanOwns) {
			add(entity.DiagOK, tool.name, fmt.Sprintf("v%s (%s; newer v%s available, update with its own manager)", installed, sourceLabel(source), latest), "")
			return
		}
		uc.logInfo("Providers: updating %s %s -> %s", tool.name, installed, latest)
		uc.installStandaloneProvider(ctx, tool, add, source != sourceSystem)

	default:
		// Present via its own installer. Never shadow a package-managed binary: the
		// copy envctl placed would win on PATH and freeze that version.
		if tool.binary == "opencode" && source != sourceSystem && !uc.ensureOpenCodeShellPath(ctx, tool, add) {
			return
		}
		add(entity.DiagOK, tool.name, fmt.Sprintf("v%s (%s; update it with its own manager)", installed, sourceLabel(source)), "")
	}
}

// ensureOpenCodeShellPath persists the official Linux install directory in
// POSIX and fish profiles. The upstream installer may see envctl's temporary
// toolchain PATH and skip its own rc write, so envctl owns this idempotent
// persistence step explicitly.
func (uc *ProvisionProvidersUseCase) ensureOpenCodeShellPath(ctx context.Context, tool providerCLI, add func(entity.DiagnosticStatus, string, string, string)) bool {
	if runtime.GOOS != "linux" || tool.binary != "opencode" {
		return true
	}
	if uc.envManager == nil {
		return true
	}
	if _, err := uc.envManager.EnsurePathEntry(ctx, openCodePathDir); err != nil {
		add(entity.DiagWarning, tool.name, fmt.Sprintf("could not persist ~/.opencode/bin in shell profiles: %v", err),
			"Run 'envctl run shell' after installing OpenCode")
		return false
	}
	return true
}

// installStandaloneProvider installs a provider that ships its own installer
// instead of an npm package (OpenCode: official v2 installer on Linux,
// PowerShell-native official zip on Windows, pacman on Arch).
func (uc *ProvisionProvidersUseCase) installStandaloneProvider(ctx context.Context, tool providerCLI, add func(entity.DiagnosticStatus, string, string, string), preferUserInstaller bool) {
	if runtime.GOOS == "windows" && tool.windowsInstaller != "" {
		uc.logInfo("Providers: installing %s", tool.name)
		//nolint:gosec // G204: command/args come from the local provider table, not user input.
		cmd := executil.PowerShellCmd(ctx, tool.windowsInstaller)
		if out, err := cmd.CombinedOutput(); err != nil {
			add(entity.DiagWarning, tool.name, fmt.Sprintf("installer failed: %v (%s)", err, strings.TrimSpace(string(out))),
				"Run the Windows installer manually (see docs/os-and-agent-matrix.md Fase 0)")
			return
		}
		if !uc.requireStandaloneProviderVersion(ctx, tool, add) {
			return
		}
		add(entity.DiagOK, tool.name, "Installed via the standalone PowerShell installer (~/.local/bin)", "")
		return
	}

	// Arch/CachyOS owns opencode via the `extra` repo (manifests/packages.yaml):
	// prefer the distro channel for a fresh install so phase 0 never shadows a
	// system package. An existing user-local V1 is different: it must be replaced
	// in ~/.opencode/bin, otherwise PATH would continue to select that stale copy.
	// This pacman preference is opencode-only (it installs the "opencode"
	// package); other standalone tools fall through to their own installer.
	if tool.binary == "opencode" && uc.pacmanManagerAvailable(ctx) && !preferUserInstaller {
		mgr, ok := uc.managers[entity.PackageTypePacman]
		if !ok {
			add(entity.DiagWarning, tool.name, "pacman is available but no package manager was configured",
				"Run 'envctl run pacman' after restoring the package manager configuration")
			return
		}
		if err := mgr.Install(ctx, entity.Package{ID: "opencode", Type: entity.PackageTypePacman}); err == nil {
			if !uc.requireStandaloneProviderVersion(ctx, tool, add) {
				return
			}
			add(entity.DiagOK, tool.name, "Installed via pacman (extra)", "")
			return
		}
		add(entity.DiagWarning, tool.name, "pacman could not install opencode",
			"Run 'envctl run pacman' to install opencode")
		return
	}

	if tool.installer == "" {
		add(entity.DiagWarning, tool.name, "Not installed and no installer is known for this platform",
			"Install "+tool.name+" manually")
		return
	}

	uc.logInfo("Providers: installing %s", tool.name)
	out, err := runWithToolchain(ctx, "bash", "-lc", tool.installer)
	if err != nil {
		add(entity.DiagWarning, tool.name, fmt.Sprintf("installer failed: %v (%s)", err, out),
			"Run '"+tool.installer+"' manually")
		return
	}
	if !uc.requireStandaloneProviderVersion(ctx, tool, add) || !uc.ensureOpenCodeShellPath(ctx, tool, add) {
		return
	}
	add(entity.DiagOK, tool.name, "Installed via the standalone installer", "")
}

// updatePacmanOpenCode updates the distro-owned package and verifies that the
// active system binary is compatible. It never falls back to a user-local copy.
func (uc *ProvisionProvidersUseCase) updatePacmanOpenCode(ctx context.Context, tool providerCLI, add func(entity.DiagnosticStatus, string, string, string)) {
	mgr, ok := uc.managers[entity.PackageTypePacman]
	if !ok {
		add(entity.DiagWarning, tool.name, "pacman owns opencode but its package manager is unavailable",
			"Run 'envctl run pacman' after restoring the pacman manager")
		return
	}
	if err := mgr.Install(ctx, entity.Package{ID: "opencode", Type: entity.PackageTypePacman}); err != nil {
		add(entity.DiagWarning, tool.name, fmt.Sprintf("pacman could not update opencode: %v", err),
			"Run 'envctl run pacman' to update opencode")
		return
	}
	after := installedVersion(ctx, tool.binary)
	if !versionMajorAtLeast(after, tool.requiredMajor) {
		add(entity.DiagWarning, tool.name,
			fmt.Sprintf("pacman update completed but OpenCode %s is not a verified v%d binary", printableVersion(after), tool.requiredMajor),
			"Update the distro repository/package, then run 'envctl run providers' again")
		return
	}
	add(entity.DiagOK, tool.name, fmt.Sprintf("Updated/verified OpenCode %s via pacman (extra)", printableVersion(after)), "")
}

// pacmanManagerAvailable reports whether this Linux host has a usable pacman
// manager. It is only an installation capability check, not proof that the
// opencode package is installed.
func (uc *ProvisionProvidersUseCase) pacmanManagerAvailable(ctx context.Context) bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if mgr, ok := uc.managers[entity.PackageTypePacman]; ok {
		return mgr.IsAvailable(ctx)
	}
	_, err := resolveOnToolchainPath("pacman")
	return err == nil
}

// pacmanOwnsOpenCode queries pacman's package database directly. Leaving
// CheckCommand empty is intentional: a stale ~/.opencode/bin/opencode can make
// the generic check pass even when no pacman package is installed.
func (uc *ProvisionProvidersUseCase) pacmanOwnsOpenCode(ctx context.Context) bool {
	if runtime.GOOS != "linux" {
		return false
	}
	mgr, ok := uc.managers[entity.PackageTypePacman]
	if !ok || !mgr.IsAvailable(ctx) {
		return false
	}
	installed, _, err := mgr.IsInstalled(ctx, entity.Package{ID: "opencode", Type: entity.PackageTypePacman})
	return err == nil && installed
}

// requireStandaloneProviderVersion verifies the minimum major after an
// installer returns successfully. A successful download alone is not enough:
// the repository's V2-native config would still fail against a v1 binary.
func (uc *ProvisionProvidersUseCase) requireStandaloneProviderVersion(ctx context.Context, tool providerCLI, add func(entity.DiagnosticStatus, string, string, string)) bool {
	if tool.requiredMajor == 0 {
		return true
	}
	version := installedVersion(ctx, tool.binary)
	if versionMajorAtLeast(version, tool.requiredMajor) {
		return true
	}
	details := fmt.Sprintf("installer completed but opencode %s is not a verified v%d binary", printableVersion(version), tool.requiredMajor)
	add(entity.DiagWarning, tool.name, details,
		"Run 'curl -fsSL https://opencode.ai/v2/install | bash' and verify 'opencode --version'")
	return false
}

// Install sources. These are stable identifiers compared against in code; use
// sourceLabel for anything a human reads.
const (
	sourceAbsent = "absent"
	sourceMise   = "mise"
	sourceEnvctl = "envctl"
	sourceSystem = "system"
)

// sourceLabel renders an install source for diagnostics.
func sourceLabel(source string) string {
	switch source {
	case sourceMise:
		return "mise"
	case sourceEnvctl:
		return "envctl"
	default:
		return "system package"
	}
}

// defaultLatestProviderVersion resolves the newest version of a standalone
// provider. OpenCode publishes its own update channel, separate from npm (which
// lags the release line); the official installer itself reads this same URL.
func defaultLatestProviderVersion(ctx context.Context, binary string) string {
	switch binary {
	case "opencode":
		out, err := runWithToolchain(ctx, "curl", "-fsSL", "https://opencode.ai/update/api/latest/cli/npm")
		if err != nil {
			return ""
		}
		return latestFromJSON(out)
	default:
		return ""
	}
}

// archiveShadowedUserCopies archives every active non-system copy of binary
// while pacman owns it, re-probing version and source after each archive so
// the caller decides on the distro-owned binary. Phase 0 and the Linux
// bootstrap share this loop so both converge a stale user-local copy the
// same way; the surrounding flows keep their own diagnostics and log
// prefixes, which is why the wording arrives as parameters. The returned
// ok is false when archival failed and the caller must stop.
func archiveShadowedUserCopies(
	ctx context.Context,
	log func(format string, args ...any),
	name, binary, locateHint, archiveHint string,
	pacmanOwns bool,
	installed, source string,
	warn func(target, details, fixHint string),
) (string, string, bool) {
	for pacmanOwns && source != sourceSystem {
		path, err := resolveOnToolchainPath(binary)
		if err != nil {
			warn(name, fmt.Sprintf("could not locate the user-local binary to archive: %v", err), locateHint)
			return installed, source, false
		}
		backup, err := filesystem.ArchivePath(path)
		if err != nil {
			warn(name, fmt.Sprintf("could not archive user-local opencode at %s: %v", path, err), archiveHint)
			return installed, source, false
		}
		log("archived user-local %s at %s; pacman remains authoritative", binary, backup)
		installed = installedVersion(ctx, binary)
		source = installSource(binary)
	}
	return installed, source, true
}
