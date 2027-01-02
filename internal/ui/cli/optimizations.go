package cli

import (
	"context"
	"fmt"
	"os"
	"runtime"

	"github.com/pterm/pterm"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/infra/executil"
	"github.com/eajdias/envctl/internal/usecase"
)

const (
	// winUtilSourceCommand is the exact Chris Titus Tech WinUtil invocation
	// (Standard preset) exposed as envctl's extra debloat.
	winUtilSourceCommand = `& ([ScriptBlock]::Create((irm https://christitus.com/win))) -Preset Standard`
	winUtilCredit        = "Chris Titus Tech — WinUtil (MIT)"
	winUtilProjectURL    = "https://github.com/ChrisTitusTech/winutil"
)

func winUtilPowerShellArgs() []string {
	return []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", winUtilSourceCommand}
}

func runWinUtil(ctx context.Context) error {
	//nolint:gosec // fixed executable + fixed documented arguments; no user-controlled input.
	cmd := executil.PowerShellArgs(ctx, winUtilPowerShellArgs()...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("winutil: %w", err)
	}
	return nil
}

func runWinUtilProvisioning() {
	if runtime.GOOS != "windows" {
		pterm.Info.Printf("WinUtil (Chris Titus Tech) é um extra de debloat exclusivo do Windows — %s\n", winUtilProjectURL)
		return
	}
	pterm.Info.Printf("%s\n  fonte: %s\n  command: %s\n", winUtilCredit, winUtilProjectURL, winUtilSourceCommand)
	if dryRunSkip("winutil") {
		return
	}
	if err := runWinUtil(context.Background()); err != nil {
		pterm.Error.Printf("WinUtil failed: %v\n", err)
		return
	}
	pterm.Success.Println("WinUtil (preset Standard) finalizado")
}

// buildOptimizationOptions builds the OS-detected optimization catalog. Pure
// on its inputs so the detection rules are testable on any host.
func buildOptimizationOptions(
	platform entity.PlatformInfo,
	profile entity.PerformanceProfile,
	profileErr error,
	windowsDebloatCount int,
	linuxDebloatCount int,
) []usecase.OptimizationOption {
	options := make([]usecase.OptimizationOption, 0, 5)
	switch platform.GOOS {
	case "windows":
		debloatDesc := "Telemetria, privacidade, ajustes visuais de gaming, apps Appx, serviços e entradas de startup do manifesto debloat_windows.yaml."
		if windowsDebloatCount > 0 {
			debloatDesc = fmt.Sprintf("%d itens idempotentes do manifesto debloat_windows.yaml (telemetria, privacidade, gaming, Appx, serviços, startup).", windowsDebloatCount)
		}
		options = append(options,
			usecase.OptimizationOption{
				ID: "windows.debloat", Group: "debloat",
				Title:       "Debloat nativo do envctl",
				Description: debloatDesc,
				Command:     "envctl run debloat",
				Risk:        "medium", RequiresAdmin: true, Undoable: false, Available: true,
			},
			usecase.OptimizationOption{
				ID: "windows.winutil", Group: "debloat",
				Title:         "Debloat extra — Chris Titus Tech WinUtil (preset Standard)",
				Description:   "Executa o utilitário externo do Chris Titus (apps, tweaks e debloat). Baixa o script de christitus.com/win; sem desfazer pelo envctl.",
				Command:       "envctl run winutil",
				SourceCommand: winUtilSourceCommand,
				Risk:          "high", RequiresAdmin: true, Undoable: false, External: true,
				Credit: winUtilCredit, CreditURL: winUtilProjectURL,
				Available: true,
			},
			usecase.OptimizationOption{
				ID: "windows.tweaks", Group: "optimization",
				Title:       "Ajustes e otimizações do Windows",
				Description: "Long paths, Developer Mode, Explorer, tema escuro, fonte Cascadia e módulos PowerShell declarados em windows.yaml.",
				Command:     "envctl run tweaks",
				Risk:        "low", RequiresAdmin: false, Undoable: false, Available: true,
			},
		)
	case "linux":
		if profileErr != nil || profile == "" {
			reason := "nenhum perfil de performance aplicável a este host"
			if profileErr != nil {
				reason = profileErr.Error()
			}
			options = append(options, usecase.OptimizationOption{
				ID: "linux.performance", Group: "optimization",
				Title:       "Perfil de performance",
				Description: "sysctl, zram, journald, limites de recursos e timezone do perfil do host.",
				Command:     "envctl run performance",
				Risk:        "medium", RequiresAdmin: true, Undoable: false,
				Available: false, UnavailableReason: reason,
			})
		} else if profile == entity.PerformanceProfileUbuntuServer {
			options = append(options, usecase.OptimizationOption{
				ID: "linux.performance", Group: "optimization",
				Title:       "Perfil de performance — Ubuntu Server",
				Description: "sysctl, zram, journald, limites de recursos, timezone e pacotes declarados no perfil ubuntu-server.",
				Command:     "envctl run performance",
				Risk:        "medium", RequiresAdmin: true, Undoable: false, Available: true,
			})
		} else {
			options = append(options, usecase.OptimizationOption{
				ID: "linux.performance", Group: "optimization",
				Title:       "Perfil de performance — CachyOS",
				Description: "zram-generator, pacotes e ajustes declarados no perfil CachyOS.",
				Command:     "envctl run performance",
				Risk:        "medium", RequiresAdmin: true, Undoable: false, Available: true,
			})
		}
		debloatDesc := "Remoção opt-in de pacotes do manifesto debloat_linux.yaml (daemons de desktop, storage, rede). Destrutivo e sem desfazer."
		if linuxDebloatCount > 0 {
			debloatDesc = fmt.Sprintf("Remoção opt-in de %d pacotes do manifesto debloat_linux.yaml (daemons de desktop, storage, rede). Destrutivo, sem desfazer.", linuxDebloatCount)
		}
		debloatOption := usecase.OptimizationOption{
			ID: "linux.debloat", Group: "debloat",
			Title:       "Debloat de pacotes (opt-in) — Ubuntu/Debian",
			Description: debloatDesc,
			Command:     "envctl run performance --debloat-only",
			Risk:        "high", RequiresAdmin: true, Undoable: false,
			Available: profile == entity.PerformanceProfileUbuntuServer && platform.Family == entity.DistroDebian,
		}
		if !debloatOption.Available {
			if profileErr != nil {
				debloatOption.UnavailableReason = profileErr.Error()
			} else {
				debloatOption.UnavailableReason = "disponível em Ubuntu/Debian com perfil ubuntu-server"
			}
		}
		options = append(options, debloatOption)
	}
	options = append(options, usecase.OptimizationOption{
		ID: "cleanup", Group: "cleanup",
		Title:       "Limpeza de temporários e storage dos agentes",
		Description: "Remove scratch antigo (ENVCTL_TEMP) e acúmulo do OpenCode (cache, tool-output grande, sessões antigas).",
		Command:     "envctl run cleanup",
		Risk:        "low", RequiresAdmin: false, Undoable: false, Available: true,
	})
	return options
}

func platformLabel(platform entity.PlatformInfo) string {
	if platform.GOOS == "windows" {
		return "windows"
	}
	if platform.ID != "" {
		if platform.VersionID != "" {
			return fmt.Sprintf("%s · %s %s", platform.GOOS, platform.ID, platform.VersionID)
		}
		return fmt.Sprintf("%s · %s", platform.GOOS, platform.ID)
	}
	return platform.GOOS
}

// consoleOptimizations builds the live catalog + executors for the web console
// from the detected OS and the existing idempotent usecases.
func (a *AppContext) consoleOptimizations() ([]usecase.OptimizationOption, map[string]usecase.OptimizationExecutor, string) {
	if a == nil || a.ManifestRepo == nil {
		return nil, nil, ""
	}
	platform := entity.DetectedPlatform()
	var profile entity.PerformanceProfile
	var profileErr error
	metas, err := a.ManifestRepo.ListPerformanceProfiles()
	if err != nil {
		profileErr = fmt.Errorf("failed to discover performance profiles: %w", err)
	} else {
		profile, profileErr = selectPerformanceProfile(platform, metas)
	}
	windowsDebloatCount := 0
	if tweaks, err := a.ManifestRepo.LoadDebloatTweaks(); err == nil {
		windowsDebloatCount = len(tweaks)
	}
	linuxDebloatCount := 0
	if spec, err := a.ManifestRepo.LoadLinuxDebloatSpec(); err == nil {
		linuxDebloatCount = len(spec.Removals)
	}
	options := buildOptimizationOptions(platform, profile, profileErr, windowsDebloatCount, linuxDebloatCount)
	runners := make(map[string]usecase.OptimizationExecutor)
	if a.CleanupOpenCodeUC != nil || a.TempHygieneUC != nil {
		runners["cleanup"] = func(ctx context.Context) error {
			if a.CleanupOpenCodeUC != nil {
				if _, err := a.CleanupOpenCodeUC.Execute(ctx); err != nil {
					return err
				}
			}
			if a.TempHygieneUC != nil {
				if _, err := a.TempHygieneUC.Cleanup(ctx); err != nil {
					return err
				}
			}
			return nil
		}
	}
	if platform.GOOS == "windows" {
		if a.ProvisionDebloatUC != nil {
			runners["windows.debloat"] = func(ctx context.Context) error {
				diags, err := a.ProvisionDebloatUC.Execute(ctx, nil)
				if err != nil {
					return err
				}
				return failedTweakDiagnostics(diags, "debloat")
			}
		}
		if a.ProvisionWindowsUC != nil {
			runners["windows.tweaks"] = func(ctx context.Context) error {
				diags, err := a.ProvisionWindowsUC.Execute(ctx, nil)
				if err != nil {
					return err
				}
				return failedTweakDiagnostics(diags, "tweaks")
			}
		}
		runners["windows.winutil"] = func(ctx context.Context) error {
			return runWinUtil(ctx)
		}
	}
	if platform.GOOS == "linux" && profileErr == nil && a.ProvisionPerformanceUC != nil {
		selected := profile
		noopProgress := func(entity.Package, string, error) {}
		runners["linux.performance"] = func(ctx context.Context) error {
			_, _, err := a.ProvisionPerformanceUC.ExecutePerformanceWithOptions(ctx, selected, usecase.PerformanceOptions{}, noopProgress)
			return err
		}
		if selected == entity.PerformanceProfileUbuntuServer && platform.Family == entity.DistroDebian {
			runners["linux.debloat"] = func(ctx context.Context) error {
				_, _, err := a.ProvisionPerformanceUC.ExecutePerformanceWithOptions(ctx, selected, usecase.PerformanceOptions{DebloatOnly: true}, noopProgress)
				return err
			}
		}
	}
	return options, runners, platformLabel(platform)
}

func failedTweakDiagnostics(diags []entity.Diagnostic, label string) error {
	failed := 0
	for _, d := range diags {
		if d.Category == entity.DiagError {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d item(ns) de %s falharam (alguns exigem privilégios de Administrador)", failed, label)
	}
	return nil
}
