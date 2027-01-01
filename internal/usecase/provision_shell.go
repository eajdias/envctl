package usecase

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/embedded"
	"github.com/eajdias/envctl/internal/infra/environment"
	"github.com/eajdias/envctl/internal/infra/executil"
	"github.com/eajdias/envctl/internal/infra/filesystem"
	"github.com/eajdias/envctl/internal/infra/git"
)

type ProvisionShellUseCase struct {
	manifestRepo *embedded.ManifestRepository
	fsManager    *filesystem.FileSystemManager
	envManager   *environment.WindowsEnvManager
	gitManager   *git.GitManager
	embeddedFS   fs.FS
	logger       repository.Logger
	// snapshotPath overrides the deploy-snapshot index location (default
	// ~/.envctl/deploys.json). Tests point it at a temp dir so the real
	// home is never touched; production leaves it empty.
	snapshotPath string
	// forceOverwrite re-applies overwrite-mode files even when they carry
	// proven operator customization (live differs from template and from
	// the last deploy). Default off: customized files are skipped with a
	// diagnostic. Wired from the run --force flag.
	forceOverwrite bool
}

// SetForceOverwrite allows overwrite-mode deploys over proven operator
// customization (with timestamped backup as always).
func (uc *ProvisionShellUseCase) SetForceOverwrite(force bool) {
	uc.forceOverwrite = force
}

// snapshotIndex returns the last-deploy record index, honoring the test
// seam. Production reads ~/.envctl/deploys.json (or snapshotPath).
func (uc *ProvisionShellUseCase) snapshotIndex() map[string]DeployRecord {
	store := newDeploySnapshotStore(uc.fsManager)
	if uc.snapshotPath != "" {
		store.path = uc.snapshotPath
	}
	return store.Load()
}

func NewProvisionShellUseCase(
	manifestRepo *embedded.ManifestRepository,
	fsManager *filesystem.FileSystemManager,
	envManager *environment.WindowsEnvManager,
	gitManager *git.GitManager,
	embeddedFS fs.FS,
	logger repository.Logger,
) *ProvisionShellUseCase {
	return &ProvisionShellUseCase{
		manifestRepo: manifestRepo,
		fsManager:    fsManager,
		envManager:   envManager,
		gitManager:   gitManager,
		embeddedFS:   embeddedFS,
		logger:       logger,
	}
}

type ProvisionShellResult struct {
	EnvDiagnostics    []entity.Diagnostic
	GitDiagnostics    []entity.Diagnostic
	CreatedBackups    map[string]string // destPath -> backupPath
	ConfigDiagnostics []entity.Diagnostic
	RestrictedDirs    []string
}

// categoryAllowed reports whether an entry belongs to one of the requested
// agent subsystems. An empty filter provisions everything (machine-level
// entries included, which is what `envctl run shell`/`run all` do); a filter
// limits the run to the listed categories, so `envctl opencode` never
// touches opencode files and vice versa.
func categoryAllowed(category string, filter []string) bool {
	if len(filter) == 0 {
		return true
	}
	for _, f := range filter {
		if f == category {
			return true
		}
	}
	return false
}

// Execute provisions the shell, environment and config layers. Pass category
// the "opencode" filter to restrict the run to the agent.
func (uc *ProvisionShellUseCase) Execute(ctx context.Context, categories ...string) (*ProvisionShellResult, error) {
	uc.logger.Info("Starting shell, environment, git, and configs provisioning (categories: %v)", categories)

	result := &ProvisionShellResult{
		CreatedBackups: make(map[string]string),
	}

	// 1. Environment Variables (machine-level: skipped when a category filter
	// limits the run to one agent subsystem).
	envVars, err := uc.manifestRepo.LoadEnvVars()
	if err == nil && len(envVars) > 0 && len(categories) == 0 {
		//nolint:errcheck // per-var failures surface as diagnostics inside diags, not as a use-case error.
		diags, _ := uc.envManager.EnsureEnvVars(ctx, envVars)
		result.EnvDiagnostics = diags
		for _, d := range diags {
			uc.logger.LogIdempotency("Environment", d.Target, d.Category == entity.DiagOK, d.Details)
		}
		if localBin, err := uc.fsManager.ExpandUserPath("~/.local/bin"); err == nil {
			if changed, err := uc.envManager.EnsurePathEntry(ctx, localBin); err != nil {
				uc.logger.Warn("Failed to ensure ~/.local/bin on PATH: %v", err)
			} else if changed {
				uc.logger.LogIdempotency("Environment", "PATH", false, "~/.local/bin prepended to user PATH")
			}
		}
		// On Windows, npm globals of the system Node live in %APPDATA%\npm
		// (the default prefix, which survives Node updates). Guarantee it on
		// the user PATH instead of depending on the Node installer having
		// added it; the mise shims prepend below still wins inside projects
		// that pin their own tools.
		if runtime.GOOS == "windows" {
			npmGlobalDir := ""
			if appData := os.Getenv("APPDATA"); appData != "" {
				npmGlobalDir = filepath.Join(appData, "npm")
			} else if home, err := os.UserHomeDir(); err == nil && home != "" {
				npmGlobalDir = filepath.Join(home, "AppData", "Roaming", "npm")
			}
			if npmGlobalDir != "" {
				if changed, err := uc.envManager.EnsurePathEntry(ctx, npmGlobalDir); err != nil {
					uc.logger.Warn("Failed to ensure %s on PATH: %v", npmGlobalDir, err)
				} else if changed {
					uc.logger.LogIdempotency("Environment", "PATH", false, "npm global dir prepended to user PATH")
				}
			}
		}
		// Mise shims must precede ~/.local/bin (ToolchainDirs order) so
		// per-project tool pins win over user-local helpers.
		// EnsurePathEntry prepends, and this runs after the block above.
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if shimDir := executil.MiseShimDir(home); shimDir != "" {
				if changed, err := uc.envManager.EnsurePathEntry(ctx, shimDir); err != nil {
					uc.logger.Warn("Failed to ensure mise shims on PATH: %v", err)
				} else if changed {
					uc.logger.LogIdempotency("Environment", "PATH", false, "mise shims prepended to user PATH")
				}
			}
		}
	}

	// 2. Git Performance Configurations (machine-level: skipped when a category
	// filter limits the run to one agent subsystem).
	gitConfigs, err := uc.manifestRepo.LoadGitConfigs()
	if err == nil && len(gitConfigs) > 0 && len(categories) == 0 {
		var applicable []entity.GitConfig
		for _, gc := range gitConfigs {
			if !entity.MatchesOS(gc.OS) {
				continue
			}
			applicable = append(applicable, gc)
		}
		//nolint:errcheck // per-key failures surface as diagnostics inside diags, not as a use-case error.
		diags, _ := uc.gitManager.EnsureGlobalConfigs(ctx, applicable)
		result.GitDiagnostics = diags
		for _, d := range diags {
			uc.logger.LogIdempotency("Git", d.Target, d.Category == entity.DiagOK, d.Details)
		}
	}

	// 3. Restricted Directories (SSH Keys, Secrets, OpenCode, Projects)
	dirs, dirsErr := uc.manifestRepo.LoadDirectories()
	if dirsErr != nil || len(dirs) == 0 {
		dirs = []entity.RestrictedDir{
			{Path: "~/Documents/SSH-keys", StrictACL: true, Description: "Restricted directory for VPS and server SSH private keys"},
			{Path: "~/.ssh", StrictACL: true, Description: "Standard user SSH configuration directory"},
			{Path: "~/.config/opencode/skills", Description: "OpenCode agent skills directory"},
			{Path: "~/projetos/git-privado", Description: "Directory for private git projects"},
			{Path: "~/projetos/git-publico", Description: "Directory for public open-source git projects"},
		}
		if runtime.GOOS == "windows" {
			dirs[3].Path = "C:/projetos/git-privado"
			dirs[4].Path = "C:/projetos/git-publico"
		}
	}

	for _, dir := range dirs {
		if !entity.MatchesOS(dir.OS) {
			continue
		}
		if !categoryAllowed(dir.Category, categories) {
			continue
		}

		dirErr := uc.fsManager.EnsureDirectory(dir.Path, 0700)
		if dirErr != nil && runtime.GOOS == "linux" {
			// Root-level directories (e.g. /temp) require sudo; retry via
			// NOPASSWD sudo and leave a world-writable sticky scratch folder.
			//nolint:gosec // G204: dir.Path comes from the manifests/directories.yaml spec, not user input.
			if _, serr := exec.Command("sudo", "-n", "mkdir", "-p", dir.Path).CombinedOutput(); serr == nil {
				//nolint:errcheck // best-effort sticky-bit fixup; the mkdir above already succeeded.
				_ = exec.Command("sudo", "-n", "chmod", "1777", dir.Path).Run()
				dirErr = nil
				uc.logger.Info("Created root-level directory '%s' via sudo", dir.Path)
			}
		}
		if dirErr != nil {
			uc.logger.Error("Failed to ensure directory '%s': %v", dir.Path, dirErr)
			result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.Error(
				"Directory",
				dir.Path,
				fmt.Sprintf("Failed to create directory: %v", dirErr),
			))
			continue
		}

		if dir.StrictACL {
			if err := uc.fsManager.SetStrictWindowsACL(dir.Path); err != nil {
				uc.logger.Warn("Could not apply strict ACLs on '%s': %v", dir.Path, err)
			} else {
				uc.logger.Info("Applied strict ACLs (current user only) to '%s'", dir.Path)
			}
			result.RestrictedDirs = append(result.RestrictedDirs, dir.Path)
		}

		result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.OK(
			"Directory",
			dir.Path,
			"Directory verified and permissions secured",
		))
	}

	// 4. Configuration Files (.bashrc, .bash_profile, nsswitch.conf, opencode.jsonc, AGENTS.md)
	configFiles, err := uc.manifestRepo.LoadConfigFiles()
	if err != nil {
		uc.logger.Error("Failed to load config files manifest: %v", err)
		return result, fmt.Errorf("failed to load config files manifest: %w", err)
	}

	for _, cf := range configFiles {
		if !entity.MatchesOS(cf.OS) {
			continue
		}
		if !categoryAllowed(cf.Category, categories) {
			continue
		}

		// Read source from disk if exists, otherwise embedded FS
		var content []byte
		var readErr error

		// Try disk relative to configs/
		content, readErr = uc.fsManager.ReadFile(cf.Source)
		if readErr != nil {
			// Read from embedded FS
			embeddedPath := filepath.ToSlash(cf.Source)
			content, readErr = fs.ReadFile(uc.embeddedFS, embeddedPath)
		}

		if readErr != nil {
			uc.logger.Error("Source file missing for '%s' (%s): %v", cf.Destination, cf.Source, readErr)
			result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.Error(
				"ConfigFile",
				cf.Destination,
				fmt.Sprintf("Source file missing (%s): %v", cf.Source, readErr),
			))
			continue
		}

		// Windows overlay for the single opencode.json base: the template
		// carries no shell key (the old linux copy differed only here), so
		// the Windows entry injects "shell": "pwsh" at deploy time.
		if cf.ID == "opencode_config" {
			content = withWindowsShellOverlay(content)
		}

		// OS overlay for the single ssh-config base: the template carries no
		// OS-only lines (the old linux copy differed only in the Control*
		// block, the header suffix and the windows key lookups), so each OS
		// entry injects its delta at deploy time.
		if cf.ID == "ssh_config" {
			content = withSSHOSOverlay(content, false)
		}
		if cf.ID == "ssh_config_linux" {
			content = withSSHOSOverlay(content, true)
		}

		// Write with atomic backup; sensitive files get strict permissions.
		perm := os.FileMode(0644)
		if cf.StrictACL {
			perm = 0600
		}

		// Seed mode: write the baseline only when the destination does not
		// exist yet (e.g. agent memory templates — per-machine additions must
		// never be overwritten by provisioning).
		if cf.SeedIfMissing && uc.fsManager.Exists(cf.Destination) {
			uc.logger.LogIdempotency("ConfigFile", cf.Destination, true, "seed baseline skipped (destination already exists with per-machine content)")
			result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.OK(
				"ConfigFile",
				cf.Destination,
				"Seed baseline present (destination already exists — per-machine content preserved)",
			))
			continue
		}

		// Merge modes combine the template with whatever is already on disk
		// instead of replacing it, so user-owned content (ssh host stanzas,
		// extra npm dependencies, user markdown blocks, JSON customizations)
		// is never silently discarded.
		existedBefore := uc.fsManager.Exists(cf.Destination)
		if cf.Merge != entity.MergeOverwrite && existedBefore {
			existingContent, readErr := uc.fsManager.ReadFile(cf.Destination)
			if readErr == nil {
				if cf.Merge == entity.MergeMarkdownSections || cf.Merge == entity.MergeScriptSections {
					// Marker migration: an unmarked destination identical to the
					// template managed section carries no operator content, so the
					// first marked deploy starts clean instead of duplicating.
					existingContent = freshMigrationTarget(content, existingContent, cf.Merge)
				}
				mergedContent, mergeErr := applyConfigMerge(cf.Merge, content, existingContent)
				if mergeErr != nil {
					// Never replace an unparseable user file with the template.
					uc.logger.Warn("Keeping '%s' untouched: %v", cf.Destination, mergeErr)
					result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.Warn(
						"ConfigFile",
						cf.Destination,
						fmt.Sprintf("Preserved user content (not mergeable: %v)", mergeErr),
						"Fix the JSON syntax so provisioning can merge the managed baseline",
					))
					continue
				}
				content = mergedContent
			}
		}

		// Overwrite guard: never silently replace proven operator
		// customization. A live file that differs from the template AND from
		// the last deploy we recorded is skipped unless --force; everything
		// else converges with backup as before.
		if cf.Merge == entity.MergeOverwrite && !cf.SeedIfMissing && !cf.RuntimeManaged && existedBefore {
			if live, readErr := uc.fsManager.ReadFile(cf.Destination); readErr == nil && string(live) != string(content) {
				if snap, ok := uc.snapshotIndex()[cf.Destination]; ok && sha256Hex(live) != snap.SHA256 && !uc.forceOverwrite {
					result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.OK(
						"ConfigFile",
						cf.Destination,
						"Skipped - customized by operator after last deploy (re-run with --force to overwrite; backup kept)",
					))
					uc.logger.LogIdempotency("ConfigFile", cf.Destination, true, "operator customization preserved, skipped without --force")
					continue
				}
			}
		}

		backupPath, writeErr := uc.fsManager.WriteWithBackup(cf.Destination, content, perm)
		if writeErr != nil {
			uc.logger.Error("Failed to write config file '%s': %v", cf.Destination, writeErr)
			result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.Error(
				"ConfigFile",
				cf.Destination,
				fmt.Sprintf("Failed to write config: %v", writeErr),
			))
		} else {
			if cf.StrictACL {
				if err := uc.fsManager.SetStrictWindowsACL(cf.Destination); err != nil {
					uc.logger.Warn("Could not apply strict ACLs to '%s': %v", cf.Destination, err)
				}
			}
			// Executable scripts (e.g. ~/.local/bin helpers): ensure the
			// POSIX exec bit survives provisioning (WriteWithBackup writes
			// 0644; Windows ignores the bit harmlessly).
			if cf.Executable && runtime.GOOS != "windows" {
				if expanded, err := uc.fsManager.ExpandUserPath(cf.Destination); err == nil {
					//nolint:gosec // G302: scripts deployed under ~/.local/bin need the POSIX exec bit; user-owned, never world-writable.
					if err := os.Chmod(expanded, 0755); err != nil {
						uc.logger.Warn("Could not set executable bit on '%s': %v", cf.Destination, err)
					}
				}
			}

			// Report what actually happened: a newly created file and an
			// already-identical one both skip the backup, but only the latter
			// is "up to date".
			var detail string
			switch {
			case backupPath != "":
				result.CreatedBackups[cf.Destination] = backupPath
				detail = fmt.Sprintf("Updated (Backup saved to %s)", filepath.Base(backupPath))
				uc.logger.LogIdempotency("ConfigFile", cf.Destination, false, fmt.Sprintf("content updated, backup created at %s", backupPath))
			case !existedBefore:
				detail = "Created"
				uc.logger.LogIdempotency("ConfigFile", cf.Destination, false, "file created")
			default:
				detail = "Already up to date"
				uc.logger.LogIdempotency("ConfigFile", cf.Destination, true, "content byte-for-byte identical, skipped backup/write")
			}

			result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.OK(
				"ConfigFile",
				cf.Destination,
				detail,
			))

			// Pin the deployed bytes for overwrite-mode files the operator
			// is allowed to edit (AGENTS.md, opencode.json, ...): the
			// doctor compares template vs live vs this record, so operator
			// customization stops looking like template drift. Merge, seed
			// and runtime-managed files have their own semantics and are
			// never snapshotted. Recording on "Already up to date" too
			// backfills machines deployed before this store existed.
			if cf.Merge == entity.MergeOverwrite && !cf.SeedIfMissing && !cf.RuntimeManaged {
				store := newDeploySnapshotStore(uc.fsManager)
				if uc.snapshotPath != "" {
					store.path = uc.snapshotPath
				}
				if err := store.Record(cf.Destination, content); err != nil {
					uc.logger.Warn("Could not record deploy snapshot for '%s': %v", cf.Destination, err)
				}
			}
		}
	}

	// 4.5. Cleanup stale files that conflict with the current provisioning
	// (e.g. the legacy opencode.jsonc after standardizing on opencode.json).
	cleanupItems, cleanupErr := uc.manifestRepo.LoadCleanupItems()
	if cleanupErr == nil {
		for _, item := range cleanupItems {
			if !entity.MatchesOS(item.OS) {
				continue
			}
			if !categoryAllowed(item.Category, categories) {
				continue
			}
			expandedPath, err := uc.fsManager.ExpandUserPath(item.Path)
			if err != nil {
				continue
			}
			if !uc.fsManager.Exists(expandedPath) {
				continue
			}
			if item.KeepNewest > 0 {
				pruned, err := pruneTimestampedBackups(expandedPath, item.KeepNewest)
				if err != nil {
					uc.logger.Warn("Failed to prune backups in '%s': %v", expandedPath, err)
					continue
				}
				uc.logger.Info("Pruned %d old backup(s) in %s (%s)", len(pruned), expandedPath, item.Description)
				if len(pruned) > 0 {
					result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.OK(
						"Cleanup",
						expandedPath,
						fmt.Sprintf("Pruned %d old backup(s), kept newest %d per file: %s", len(pruned), item.KeepNewest, item.Description),
					))
				}
				continue
			}
			if disarmGlobalHooksPath(ctx, uc.fsManager.ExpandUserPath, nil, expandedPath) {
				uc.logger.Info("Unset global core.hooksPath pointing at removed %s (it overrides every repository's own hooks)", expandedPath)
				result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.OK(
					"Cleanup",
					"core.hooksPath",
					"Global hooksPath unset before removing "+expandedPath,
				))
			}
			if item.Recursive {
				err = os.RemoveAll(expandedPath)
			} else {
				err = os.Remove(expandedPath)
			}
			if err != nil {
				uc.logger.Warn("Failed to remove stale file '%s': %v", expandedPath, err)
			} else {
				uc.logger.Info("Removed stale file: %s (%s)", expandedPath, item.Description)
				result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.OK(
					"Cleanup",
					expandedPath,
					"Stale file removed: "+item.Description,
				))
			}
		}
	}

	// 5. OpenCode Plugins npm dependencies installation (opencode subsystem only)
	//nolint:errcheck // an unresolvable path is guarded by the Exists check below.
	opencodeConfigDir, _ := uc.fsManager.ExpandUserPath("~/.config/opencode")
	packageJsonPath := filepath.Join(opencodeConfigDir, "package.json")
	if categoryAllowed("opencode", categories) && uc.fsManager.Exists(packageJsonPath) {
		nodeModulesPath := filepath.Join(opencodeConfigDir, "node_modules")
		if !uc.fsManager.Exists(nodeModulesPath) {
			uc.logger.Info("Installing OpenCode plugin dependencies in ~/.config/opencode via npm")
			cmd := exec.CommandContext(ctx, "npm", "install", "--no-audit", "--no-fund")
			cmd.Dir = opencodeConfigDir
			out, err := cmd.CombinedOutput()
			if err != nil {
				uc.logger.Warn("Failed to install OpenCode plugins via npm: %s (%v)", string(out), err)
				result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.Warn(
					"OpenCodePlugins",
					packageJsonPath,
					fmt.Sprintf("npm install warning: %v", err),
					"Run 'npm install' manually inside ~/.config/opencode",
				))
			} else {
				uc.logger.Info("Successfully installed OpenCode plugins in ~/.config/opencode")
				uc.logger.LogIdempotency("OpenCodePlugins", packageJsonPath, false, "Installed plugins successfully")
				result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.OK(
					"OpenCodePlugins",
					packageJsonPath,
					"OpenCode plugins installed (@opencode/plugin)",
				))
			}
		} else {
			uc.logger.LogIdempotency("OpenCodePlugins", packageJsonPath, true, "node_modules already exists in ~/.config/opencode")
		}
	}

	// 6. User Home npm dependencies (agent automation libs: axios, cheerio, papaparse).
	// Browser automation is MCP-only with the bundled browser — no Playwright
	// Node API module and no separate Chromium provisioning here.
	//nolint:errcheck // an unresolvable home yields an empty path; the Exists check below skips.
	userHomeDir, _ := uc.fsManager.ExpandUserPath("~")
	userPackageJsonPath := filepath.Join(userHomeDir, "package.json")
	if categoryAllowed("runtimes", categories) && uc.fsManager.Exists(userPackageJsonPath) {
		userNodeModulesPath := filepath.Join(userHomeDir, "node_modules")
		nodeModulesMissing := !uc.fsManager.Exists(userNodeModulesPath)
		pkgJsonInfo, pkgJSONErr := os.Stat(userPackageJsonPath)
		nmInfo, nodeModulesErr := os.Stat(userNodeModulesPath)
		depsOutdated := pkgJSONErr == nil && nodeModulesErr == nil && pkgJsonInfo.ModTime().After(nmInfo.ModTime())
		if nodeModulesMissing || depsOutdated {
			uc.logger.Info("Installing user root dependencies (agent libs) in %s via npm", userHomeDir)
			cmd := exec.CommandContext(ctx, "npm", "install", "--no-audit", "--no-fund")
			cmd.Dir = userHomeDir
			out, err := cmd.CombinedOutput()
			if err != nil {
				uc.logger.Warn("Failed to install user root dependencies via npm: %s (%v)", string(out), err)
				result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.Warn(
					"UserRuntime",
					userPackageJsonPath,
					fmt.Sprintf("npm install warning: %v", err),
					"Run 'npm install' in user home directory",
				))
			} else {
				uc.logger.Info("Successfully installed user root npm dependencies")
				uc.logger.LogIdempotency("UserRuntime", userPackageJsonPath, false, "Installed user root dependencies")
				result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.OK(
					"UserRuntime",
					userPackageJsonPath,
					"User root npm dependencies installed (axios, cheerio, papaparse)",
				))
			}
		} else {
			uc.logger.LogIdempotency("UserRuntime", userPackageJsonPath, true, "user node_modules already up to date")
			result.ConfigDiagnostics = append(result.ConfigDiagnostics, entity.OK(
				"UserRuntime",
				userPackageJsonPath,
				"User root npm dependencies verified in user root",
			))
		}

	}

	return result, nil
}

// isProvisioningBackup reports whether name is a `<name>.bak.YYYYMMDD-HHMMSS`
// file produced by the atomic writer. Shared by the prune and the reverse
// snapshot so a backup is never treated as curated content in either direction.
func isProvisioningBackup(name string) bool {
	idx := strings.Index(name, ".bak.")
	return idx >= 0 && validBackupSuffix(name[idx+len(".bak."):])
}

// pruneTimestampedBackups removes `<name>.bak.YYYYMMDD-HHMMSS` files inside dir,
// keeping the newest keep per original file. The walk is recursive: the agent
// skill trees are nested (`skills/<name>/SKILL.md`), and a top-level-only scan
// left one backup per redeploy accumulating forever inside them. Returns the
// removed paths, relative to dir.
func pruneTimestampedBackups(dir string, keep int) ([]string, error) {
	groups := make(map[string][]string)
	walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if !isProvisioningBackup(name) {
			return nil
		}
		idx := strings.Index(name, ".bak.")
		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			rel = path
		}
		// Group by the original file's path so two files with the same base name
		// in different directories never compete for the same keep slot.
		groups[filepath.Join(filepath.Dir(rel), name[:idx])] = append(
			groups[filepath.Join(filepath.Dir(rel), name[:idx])], rel)
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	var removed []string
	for _, files := range groups {
		if len(files) <= keep {
			continue
		}
		// Newest first; a filesystem that refuses to stat falls back to the
		// timestamped name, which sorts chronologically for a fixed-width format.
		sort.Slice(files, func(i, j int) bool {
			ii, iErr := os.Stat(filepath.Join(dir, files[i]))
			jj, jErr := os.Stat(filepath.Join(dir, files[j]))
			if iErr != nil || jErr != nil {
				return files[i] > files[j]
			}
			if ii.ModTime().Equal(jj.ModTime()) {
				return files[i] > files[j]
			}
			return ii.ModTime().After(jj.ModTime())
		})
		for _, f := range files[keep:] {
			if err := os.Remove(filepath.Join(dir, f)); err != nil {
				return removed, err
			}
			removed = append(removed, f)
		}
	}
	sort.Strings(removed)
	return removed, nil
}

// validBackupSuffix reports whether s matches the provisioning backup
// timestamp format YYYYMMDD-HHMMSS (e.g. 20260916-140849).
func validBackupSuffix(s string) bool {
	if len(s) != 15 || s[8] != '-' {
		return false
	}
	for i, c := range s {
		if i == 8 {
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// disarmGlobalHooksPath removes a global core.hooksPath that points at (or
// into) targetDir. Deleting the directory a global hooksPath points to would
// leave git silently ignoring every repository's own pre-commit/commit-msg —
// exactly the wiring this cleanup exists to undo. A hooksPath pointing anywhere
// else is user-owned and is never touched. expand resolves "~" the same way the
// rest of provisioning does; env lets tests isolate the git config
// (GIT_CONFIG_GLOBAL) instead of touching the real one.
func disarmGlobalHooksPath(ctx context.Context, expand func(string) (string, error), env []string, targetDir string) bool {
	git := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "git", args...)
		if len(env) > 0 {
			cmd.Env = append(os.Environ(), env...)
		}
		return cmd
	}
	out, err := git("config", "--global", "--get", "core.hooksPath").Output()
	value := strings.TrimSpace(string(out))
	if err != nil || value == "" {
		return false
	}
	expanded, err := expand(value)
	if err != nil {
		return false
	}
	expanded = filepath.Clean(expanded)
	target := filepath.Clean(targetDir)
	if expanded != target && !strings.HasPrefix(expanded, target+string(filepath.Separator)) {
		return false
	}
	return git("config", "--global", "--unset", "core.hooksPath").Run() == nil
}
