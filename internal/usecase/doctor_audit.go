package usecase

import (
	"context"
	"time"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/embedded"
	"github.com/eajdias/envctl/internal/infra/environment"
	"github.com/eajdias/envctl/internal/infra/filesystem"
	"github.com/eajdias/envctl/internal/infra/git"
	"github.com/eajdias/envctl/internal/infra/performance"
	"github.com/eajdias/envctl/internal/infra/windows"
)

type DoctorAuditUseCase struct {
	manifestRepo         *embedded.ManifestRepository
	fsManager            *filesystem.FileSystemManager
	envManager           *environment.WindowsEnvManager
	gitManager           *git.GitManager
	tweaksManager        *windows.TweaksManager
	managers             map[entity.PackageType]repository.PackageManager
	performanceInspector *performance.PerformanceInspector
	// platform is a seam so the performance audit resolves the same profile a
	// run would without reading the host's /etc/os-release. Tests set it;
	// production leaves it nil and gets entity.DetectedPlatform.
	platform func() entity.PlatformInfo
	logger   repository.Logger
	// envctlVersion is the version baked into the running binary (main.Version,
	// injected via -ldflags). Empty or "dev" means an untagged build, which the
	// freshness audit flags when a repo checkout is available to compare.
	envctlVersion string
	// gitDescribe runs `git describe --tags --always` in the repo checkout and
	// returns its trimmed output. A function so the freshness audit is testable
	// without a real checkout; production wires the git-backed default.
	gitDescribe func(ctx context.Context, repoDir string) (string, error)
	// specsProbe is a seam for the Windows hardware collector. Tests inject a
	// fake readout; production leaves it nil and calls the real probe.
	specsProbe func(ctx context.Context) (map[string]string, error)
	// deploySnapshots is a seam for the last-deploy record index. Tests
	// inject a fake map; production leaves it nil and reads
	// ~/.envctl/deploys.json through DeploySnapshotStore.
	deploySnapshots func() map[string]DeployRecord
	// showDiff enables template-vs-live previews for divergent overwrite
	// config files, collected into AuditReport.Diffs. Wired from the
	// doctor --diff flag; off by default so the table stays compact.
	showDiff bool
	// latestRelease resolves the newest published tag (nil in tests that do
	// not cover the update check). Production wires SelfUpdateUseCase.Latest.
	latestRelease func(ctx context.Context) (string, error)
	// checkUpdates enables the opt-in release comparison behind
	// doctor --check-updates. Off by default: the doctor stays offline.
	checkUpdates bool
	// onDiagnostic, when set (web console), receives each diagnostic as soon
	// as its check finishes so the UI can show live progress instead of
	// waiting for the whole audit. CLI leaves it nil.
	onDiagnostic func(entity.Diagnostic)
	// historyDir, when set (CLI wiring: ~/.envctl), persists each audit
	// snapshot under <historyDir>/audits/ for `doctor --last` and future reads.
	historyDir       string
	lastSnapshotPath string
}

// SetHistoryDir enables persisting each completed audit under
// <dir>/audits/<timestamp>.json plus latest.json. Empty disables it.
func (uc *DoctorAuditUseCase) SetHistoryDir(dir string) {
	uc.historyDir = dir
}

// LastSnapshotPath returns the snapshot path written by the last Execute, or
// "" when persisting is disabled or the write failed.
func (uc *DoctorAuditUseCase) LastSnapshotPath() string {
	return uc.lastSnapshotPath
}

// SetDiagnosticObserver registers a callback invoked as each check completes.
// It does not change the returned report; nil clears the observer.
func (uc *DoctorAuditUseCase) SetDiagnosticObserver(fn func(entity.Diagnostic)) {
	uc.onDiagnostic = fn
}

func NewDoctorAuditUseCase(
	manifestRepo *embedded.ManifestRepository,
	fsManager *filesystem.FileSystemManager,
	envManager *environment.WindowsEnvManager,
	gitManager *git.GitManager,
	tweaksManager *windows.TweaksManager,
	managers map[entity.PackageType]repository.PackageManager,
	logger repository.Logger,
	performanceInspector *performance.PerformanceInspector,
) *DoctorAuditUseCase {
	return &DoctorAuditUseCase{
		manifestRepo:         manifestRepo,
		fsManager:            fsManager,
		envManager:           envManager,
		gitManager:           gitManager,
		tweaksManager:        tweaksManager,
		managers:             managers,
		performanceInspector: performanceInspector,
		logger:               logger,
		gitDescribe:          defaultGitDescribe,
	}
}

// SetEnvctlVersion records the version baked into the running binary, so the
// freshness audit can compare it against the repo checkout. Production wires it
// from main.Version via InitApp; tests call it directly.
func (uc *DoctorAuditUseCase) SetEnvctlVersion(version string) {
	uc.envctlVersion = version
}

// defaultGitDescribe reports the repo's describe output from repoDir, or an
// error when the directory is not a git checkout (or git is missing).
func defaultGitDescribe(ctx context.Context, repoDir string) (string, error) {
	out, err := runWithToolchain(ctx, "git", "-C", repoDir, "describe", "--tags", "--always")
	return out, err
}

type AuditReport struct {
	Diagnostics []entity.Diagnostic `json:"diagnostics"`
	TotalChecks int                 `json:"total_checks"`
	Passed      int                 `json:"passed"`
	Warnings    int                 `json:"warnings"`
	Errors      int                 `json:"errors"`
	// Diffs holds template-vs-live previews for divergent overwrite config
	// files. Populated only when diff preview is enabled (SetShowDiff);
	// empty otherwise, so the default report shape is unchanged.
	Diffs []FileDiff `json:"diffs,omitempty"`
}

// SetShowDiff enables template-vs-live previews for divergent overwrite
// config files. Wired from the doctor --diff flag.
func (uc *DoctorAuditUseCase) SetShowDiff(show bool) {
	uc.showDiff = show
}

// SetLatestRelease wires the release lookup behind doctor --check-updates.
func (uc *DoctorAuditUseCase) SetLatestRelease(fn func(ctx context.Context) (string, error)) {
	uc.latestRelease = fn
}

// SetCheckUpdates enables the opt-in comparison against the latest
// published release. Wired from the doctor --check-updates flag.
func (uc *DoctorAuditUseCase) SetCheckUpdates(check bool) {
	uc.checkUpdates = check
}

func (uc *DoctorAuditUseCase) Execute(ctx context.Context) (*AuditReport, error) {
	uc.logger.Info("Starting system audit and diagnostic verification")

	report := &AuditReport{}

	addDiag := func(diag entity.Diagnostic) {
		report.Diagnostics = append(report.Diagnostics, diag)
		report.TotalChecks++
		switch diag.Category {
		case entity.DiagOK:
			report.Passed++
			uc.logger.Info("[AUDIT-PASS] [%s] %s: %s", diag.System, diag.Target, diag.Details)
		case entity.DiagWarning:
			report.Warnings++
			uc.logger.Warn("[AUDIT-WARN] [%s] %s: %s (Fix: %s)", diag.System, diag.Target, diag.Details, diag.FixHint)
		case entity.DiagError:
			report.Errors++
			uc.logger.Error("[AUDIT-FAIL] [%s] %s: %s (Fix: %s)", diag.System, diag.Target, diag.Details, diag.FixHint)
		default:
			// DiagInfo and future informational categories count as passed:
			// they carry context, not problems.
			report.Passed++
			uc.logger.Info("[AUDIT-INFO] [%s] %s: %s", diag.System, diag.Target, diag.Details)
		}
		if uc.onDiagnostic != nil {
			uc.onDiagnostic(diag)
		}
	}

	// 1. Audit Environment Variables
	uc.auditEnvVars(addDiag)
	// 1.5. Audit ~/.local/bin on PATH (bootstrap tools and helper binaries live here).
	uc.auditLocalBinPATH(addDiag)
	// 1.5c. Audit the `py` launcher default (free-threaded default breaks
	// C-extension imports with green pip metadata; Windows only).
	uc.auditPyLauncherDefault(ctx, addDiag)
	// 2. Audit Git Global Configurations
	uc.auditGitConfigs(ctx, addDiag)
	// 3. Audit Config Files
	uc.auditConfigFiles(addDiag, report)
	// 4. Audit OpenCode Global Rules (AGENTS.md)
	uc.auditAGENTSRules(addDiag)
	// 4.5. Audit OpenCode MCP file references: opencode fails hard at
	uc.auditOpenCodeMCPRefs(ctx, addDiag)
	// 5. Audit Packages
	uc.auditEnvPackages(ctx, addDiag)
	// 5.5. Audit Gaming stack (Arch/CachyOS only, opt-in: silent unless Steam
	// is installed, so a non-gaming Arch box stays at zero warnings).
	uc.auditGamingStack(ctx, addDiag)

	// 5.6. Audit read-only OS performance state. Optional differences are
	// informational; this audit never applies a performance tweak.
	if uc.performanceInspector != nil {
		uc.auditLinuxPerformance(uc.performanceInspector.Snapshot(ctx), func(diagnostic entity.Diagnostic) {
			addDiag(diagnostic)
		})
	}

	// 6. Audit Skills (only the ones that belong on this OS and are enabled).
	uc.auditSkills(addDiag)

	// 8. Audit Windows 11 Registry Tweaks, Features & Fonts (Windows only)
	uc.auditWindowsTweaks(ctx, addDiag)
	// 9. Audit Browser & Playwright
	uc.auditBrowserStack(addDiag)
	// 10. Audit Git Worktree Support
	uc.auditWorktreeSupport(ctx, addDiag)
	// 10.5 Audit legacy global hook wiring absence
	uc.auditLegacyGlobalWiring(addDiag)
	// 11. Audit Linux Toolchain Bootstrap (Linux only)
	uc.auditLinuxToolchain(ctx, addDiag)
	// 11.5. Audit WSL Ubuntu secondary shell (Windows only)
	uc.auditWSLSecondary(ctx, addDiag)
	// 11.6. Audit Windows console code page (UTF-8 required for Unicode glyph rendering)
	uc.auditConsoleCodePage(ctx, addDiag)
	// 12. Audit OpenCode storage accumulation & standardized temp folder
	uc.auditTempAndScratch(addDiag)
	// 14. Audit System Specs (Windows-only hardware inventory; informational,
	// never a warning: absence is context). Other platforms are silent.
	uc.auditSystemSpecs(ctx, addDiag)

	if uc.historyDir != "" {
		path, saveErr := SaveAuditSnapshot(uc.historyDir, report, uc.envctlVersion, time.Now())
		if saveErr != nil {
			if uc.logger != nil {
				uc.logger.Warn("[AUDIT-SAVE] failed to save audit snapshot: %v", saveErr)
			}
		} else {
			uc.lastSnapshotPath = path
			if uc.logger != nil {
				uc.logger.Info("[AUDIT-SAVED] audit snapshot saved to %s", path)
			}
		}
	}
	return report, nil
}
