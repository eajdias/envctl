package cli

import (
	"context"
	"fmt"
	"io/fs"
	"os"

	"github.com/pterm/pterm"
	"github.com/spf13/cobra"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/apt"
	"github.com/eajdias/envctl/internal/infra/arch"
	"github.com/eajdias/envctl/internal/infra/embedded"
	"github.com/eajdias/envctl/internal/infra/environment"
	"github.com/eajdias/envctl/internal/infra/filesystem"
	"github.com/eajdias/envctl/internal/infra/git"
	"github.com/eajdias/envctl/internal/infra/logger"
	"github.com/eajdias/envctl/internal/infra/performance"
	"github.com/eajdias/envctl/internal/infra/toolchain"
	"github.com/eajdias/envctl/internal/infra/windows"
	"github.com/eajdias/envctl/internal/infra/winget"
	"github.com/eajdias/envctl/internal/usecase"
)

type AppContext struct {
	EmbeddedFS      fs.FS
	ManifestRepo    *embedded.ManifestRepository
	FSManager       *filesystem.FileSystemManager
	EnvManager      *environment.WindowsEnvManager
	GitManager      *git.GitManager
	TweaksManager   *windows.TweaksManager
	Logger          repository.Logger
	PackageManagers map[entity.PackageType]repository.PackageManager

	// UseCases
	ProvisionPkgsUC        *usecase.ProvisionPackagesUseCase
	ProvisionPerformanceUC *usecase.ProvisionPerformanceUseCase
	ProvisionShellUC       *usecase.ProvisionShellUseCase
	ProvisionSkillsUC      *usecase.ProvisionSkillsUseCase
	ProvisionWindowsUC     *usecase.ProvisionTweaksUseCase
	ProvisionDebloatUC     *usecase.ProvisionTweaksUseCase
	ProvisionBootstrapUC   *usecase.ProvisionBootstrapUseCase
	ProvisionProvidersUC   *usecase.ProvisionProvidersUseCase
	GamingTuningUC         *usecase.ProvisionGamingTuningUseCase
	DesktopTuningUC        *usecase.ProvisionDesktopTuningUseCase
	DesktopRedeUC          *usecase.ProvisionDesktopRedeUseCase
	DesktopAppsUC          *usecase.ProvisionDesktopAppsUseCase
	DesktopServicesUC      *usecase.ProvisionDesktopServicesUseCase
	DoctorAuditUC          *usecase.DoctorAuditUseCase
	UpdateUC               *usecase.UpdateUseCase
	SelfUpdateUC           *usecase.SelfUpdateUseCase
	TempHygieneUC          *usecase.TempHygieneUseCase
	CleanupOpenCodeUC      *usecase.CleanupOpenCodeUseCase
}

var (
	logDirFlag string

	rootCmd = &cobra.Command{
		Use:   "envctl",
		Short: "envctl: Universal Development Environment Provisioner (Windows 11 PRO & Ubuntu Linux / OpenCode)",
		Long:  `envctl is an idempotent, Clean Architecture CLI tool designed to provision, audit, and synchronize your development environments across Windows 11 PRO workstations and Ubuntu Linux VPS servers. Supports the OpenCode AI agent.`,
		PersistentPostRun: func(cmd *cobra.Command, args []string) {
			if appCtx != nil && appCtx.Logger != nil {
				logPath := appCtx.Logger.GetLogFilePath()
				_ = appCtx.Logger.Close()
				pterm.Println()
				pterm.Info.Printf("Detailed execution log saved to: %s\n", logPath)
			}
		},
	}

	appCtx *AppContext
	// appVersion is injected from cmd/envctl via InitApp; it is set at build
	// time through -ldflags "-X main.Version=$VERSION" (Makefile/release.yml).
	appVersion = "dev"
)

func InitApp(embeddedFS fs.FS, version string) {
	if version != "" {
		appVersion = version
	}
	rootCmd.PersistentFlags().StringVar(&logDirFlag, "log-dir", "", "Custom directory for execution logs (defaults to ~/.envctl/logs)")
	registerUIFlags(rootCmd.PersistentFlags())

	fsManager := filesystem.NewFileSystemManager()
	manifestRepo := embedded.NewManifestRepository(embeddedFS, "")
	envManager := environment.NewWindowsEnvManager()
	gitManager := git.NewGitManager()

	fileLogger, err := logger.NewFileLogger(logDirFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to initialize file logger: %v\n", err)
		fileLogger = logger.NewNoopLogger()
	}

	windowsTweaksMgr := windows.NewWindowsTweaksManager(fileLogger)

	pkgManagers := map[entity.PackageType]repository.PackageManager{
		entity.PackageTypeWinget: winget.NewWingetManager(),
		entity.PackageTypeApt:    apt.NewAptManager(),
		entity.PackageTypePacman: arch.NewPacmanManager(),
		entity.PackageTypeParu:   arch.NewParuManager(),
		entity.PackageTypeNpm:    toolchain.NewNpmManager(),
		entity.PackageTypePip:    toolchain.NewPipManager(),
	}

	packagesUC := usecase.NewProvisionPackagesUseCase(manifestRepo, pkgManagers, fileLogger)
	sysctlManager := performance.NewSysctlManager()
	zramManager := performance.NewZRAMManager()
	performanceInspector := performance.NewPerformanceInspector()

	appCtx = &AppContext{
		EmbeddedFS:      embeddedFS,
		ManifestRepo:    manifestRepo,
		FSManager:       fsManager,
		EnvManager:      envManager,
		GitManager:      gitManager,
		TweaksManager:   windowsTweaksMgr,
		Logger:          fileLogger,
		PackageManagers: pkgManagers,
		ProvisionPkgsUC: packagesUC,
		ProvisionPerformanceUC: usecase.NewProvisionPerformanceUseCase(manifestRepo, packagesUC, sysctlManager, zramManager, fileLogger, entity.DetectedPlatform, performance.NewTimezoneManager(), performance.NewJournaldManager(), performance.NewResourceLimitsManager(), performance.NewHardwareProbe(), performance.NewSwapfileManager(),
			performance.NewLinuxDebloatManager("", "", packageInstalledProbe(pkgManagers))),
		ProvisionShellUC:     usecase.NewProvisionShellUseCase(manifestRepo, fsManager, envManager, gitManager, embeddedFS, fileLogger),
		ProvisionSkillsUC:    usecase.NewProvisionSkillsUseCase(manifestRepo, fsManager, embeddedFS, fileLogger),
		ProvisionWindowsUC:   usecase.NewProvisionWindowsUseCase(manifestRepo, windowsTweaksMgr, fileLogger),
		ProvisionDebloatUC:   usecase.NewProvisionDebloatUseCase(manifestRepo, windowsTweaksMgr, fileLogger),
		ProvisionBootstrapUC: usecase.NewProvisionBootstrapUseCase(fsManager, manifestRepo, envManager, pkgManagers, fileLogger),
		ProvisionProvidersUC: usecase.NewProvisionProvidersUseCase(manifestRepo, fsManager, envManager, pkgManagers, fileLogger),
		GamingTuningUC:       usecase.NewProvisionGamingTuningUseCase(fsManager, fileLogger),
		DesktopTuningUC:      usecase.NewProvisionDesktopTuningUseCase(fsManager, fileLogger),
		DesktopRedeUC:        usecase.NewProvisionDesktopRedeUseCase(fsManager, fileLogger),
		DesktopAppsUC:        usecase.NewProvisionDesktopAppsUseCase(fsManager, fileLogger),
		DesktopServicesUC:    usecase.NewProvisionDesktopServicesUseCase(fsManager, manifestRepo, fileLogger),
		DoctorAuditUC:        usecase.NewDoctorAuditUseCase(manifestRepo, fsManager, envManager, gitManager, windowsTweaksMgr, pkgManagers, fileLogger, performanceInspector),
		UpdateUC:             usecase.NewUpdateUseCase(usecase.NewRealUpdateEnv()),
		SelfUpdateUC:         usecase.NewSelfUpdateUseCase(),
		TempHygieneUC:        usecase.NewTempHygieneUseCase(fileLogger),
		CleanupOpenCodeUC:    usecase.NewCleanupOpenCodeUseCase(fsManager, fileLogger),
	}

	// Persist every completed audit under ~/.envctl/audits/ so `doctor --last`
	// and future features can consult the latest findings without re-auditing.
	if historyDir, err := fsManager.ExpandUserPath("~/.envctl"); err == nil {
		appCtx.DoctorAuditUC.SetHistoryDir(historyDir)
	}

	// The doctor's freshness audit compares the running binary against the repo
	// checkout; wire the ldflags-injected version through so it can.
	appCtx.DoctorAuditUC.SetEnvctlVersion(appVersion)
	// The opt-in release check reuses the self-update lookup: one network
	// call per explicit invocation, silent when the network fails.
	appCtx.DoctorAuditUC.SetLatestRelease(appCtx.SelfUpdateUC.Latest)

	registerCommands()
}

// packageInstalledProbe answers "is this package present" through the same
// package managers the provisioner uses, so the debloat decision and the doctor
// audit can never disagree about what is installed.
func packageInstalledProbe(managers map[entity.PackageType]repository.PackageManager) func(context.Context, entity.Package) (bool, string, error) {
	return func(ctx context.Context, pkg entity.Package) (bool, string, error) {
		manager, ok := managers[pkg.Type]
		if !ok {
			return false, "", fmt.Errorf("no package manager configured for type %q", pkg.Type)
		}
		return manager.IsInstalled(ctx, pkg)
	}
}

func registerCommands() {
	rootCmd.AddCommand(newRunCmd())
	rootCmd.AddCommand(newOpenCodeCmd())
	rootCmd.AddCommand(newDoctorCmd())
	rootCmd.AddCommand(runUpdateCommand())
	rootCmd.AddCommand(newSelfUpdateCmd())
	rootCmd.AddCommand(newVersionCmd())
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print envctl version",
		Run: func(cmd *cobra.Command, args []string) {
			PrintBanner()
			PrintInfo(fmt.Sprintf("envctl %s (Windows 11 PRO & Ubuntu Linux / OpenCode)", appVersion))
		},
	}
}
