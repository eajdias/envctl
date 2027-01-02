package cli

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"

	"github.com/pterm/pterm"
	"github.com/spf13/cobra"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/infra/executil"
	"github.com/eajdias/envctl/internal/usecase"
)

// runTarget is one boilerplate run subcommand: banner plus a single
// provisioning call. Anything with flags or dispatch logic (all, windows,
// vps, cachyos, performance) stays an explicit command below.
type runTarget struct {
	name  string
	short string
	run   func()
}

// runTargets generates the trivial subcommands. Adding a subsystem means
// adding one row here; the help text and the unknown-subsystem error list
// both derive from the registered commands, so neither can drift again.
var runTargets = []runTarget{
	{"winget", "Provision Winget system packages and CLI tools", func() { runPackagesProvisioning(entity.PackageTypeWinget) }},
	{"apt", "Provision Debian/Ubuntu APT packages", func() { runPackagesProvisioning(entity.PackageTypeApt) }},
	{"pacman", "Provision Arch/CachyOS pacman packages", func() { runPackagesProvisioning(entity.PackageTypePacman) }},
	{"paru", "Provision Arch AUR packages via paru", func() { runPackagesProvisioning(entity.PackageTypeParu) }},
	{"gaming", "Provision opt-in gaming stack (Steam, emulators, MangoHud) on Arch/CachyOS", func() { runGamingProvisioning() }},
	{"extras", "Provision opt-in optional apps (owner preferences; never part of a default run)", func() { runExtrasProvisioning() }},
	{"debloat", "Apply opt-in Windows 11 debloat (telemetry/privacy registry, gaming visuals, Appx removal, services, startup entries)", func() { runDebloatProvisioning() }},
	{"winutil", "Run Chris Titus Tech WinUtil Standard preset (external extra debloat, Windows only — github.com/ChrisTitusTech/winutil)", func() { runWinUtilProvisioning() }},
	{"providers", "Phase 0 preflight: system Node first, then the OpenCode CLI present and current", func() { runProvidersProvisioning() }},
	{"bootstrap", "Provision the Linux toolchain (Node, OpenCode CLI, gh, delta, yq, uv, ruff, fd)", func() { runBootstrapProvisioning() }},
	{"npm", "Provision npm global packages (latest)", func() { runPackagesProvisioning(entity.PackageTypeNpm) }},
	{"pip", "Provision global Python packages (pyyaml, requests, etc.)", func() { runPackagesProvisioning(entity.PackageTypePip) }},
	{"shell", "Provision environment variables, restricted directories, and shell configs (.bashrc, etc.)", func() { runShellProvisioning() }},
	{"skills", "Provision and deploy agent skills (OpenCode)", func() { runSkillsProvisioning() }},
	{"tweaks", "Provision Windows 11 registry tweaks only (LongPaths, DevMode, Explorer, Themes)", func() { runWindowsProvisioning() }},
	{"cleanup", "Clean agent storage accumulation (legacy configs, duplicate cache, oversized tool-output, stale scratch)", func() { runCleanup() }},
}

// runSubsystemNames lists every registered run target in help order, so the
// unknown-subsystem error can never drift behind the Use: lines again (it
// once omitted tweaks and extras entirely).
func runSubsystemNames(cmd *cobra.Command) []string {
	names := make([]string, 0, len(cmd.Commands()))
	for _, sub := range cmd.Commands() {
		names = append(names, sub.Name())
	}
	sort.Strings(names)
	return names
}

func newRunCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "run [subsystem]",
		Short: "Provision and configure the environment",
		Long:  `Executes idempotent provisioning tasks for system packages, shell, and skills.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 || args[0] == "all" {
				err := runMaybeUI(cmd.Context(), defaultUIRuntime(), "all", dryRun, func() error {
					if withExtras {
						runExtrasProvisioning()
					}
					return runAllProvisioning()
				})
				if err != nil {
					pterm.Error.Printf("%v\n", err)
					os.Exit(1)
				}
				return nil
			}
			if err := cmd.Help(); err != nil {
				return err
			}
			return fmt.Errorf("unknown subsystem '%s' (valid: %s)", args[0], strings.Join(runSubsystemNames(cmd), ", "))
		},
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "all",
		Short: "Provision the full profile for this machine (dispatches to windows, vps or cachyos)",
		Run: func(cmd *cobra.Command, args []string) {
			// --with-extras makes `run all` also install the owner's optional
			// apps (extras.yaml); without it the default profile stays neutral.
			err := runMaybeUI(cmd.Context(), defaultUIRuntime(), "all", dryRun, func() error {
				if withExtras {
					runExtrasProvisioning()
				}
				return runAllProvisioning()
			})
			if err != nil {
				pterm.Error.Printf("%v\n", err)
				os.Exit(1)
			}
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "windows",
		Short: "Full Windows 11 workstation profile (tweaks + packages + shell + skills; debloat opt-in via --with-debloat)",
		Run: func(cmd *cobra.Command, args []string) {
			if err := runMaybeUI(cmd.Context(), defaultUIRuntime(), "windows", dryRun, func() error {
				runWindowsProfile()
				return nil
			}); err != nil {
				pterm.Error.Printf("%v\n", err)
				os.Exit(1)
			}
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "vps",
		Short: "Ubuntu Server 24+ profile (providers + bootstrap + apt + performance + shell + skills)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMaybeUI(cmd.Context(), defaultUIRuntime(), "vps", dryRun, func() error {
				return runVPSProfile(usecase.PerformanceOptions{Umbrella: true})
			})
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "cachyos",
		Short: "Full CachyOS desktop profile (providers + bootstrap + pacman/paru + gaming + performance + shell + skills)",
		Run: func(cmd *cobra.Command, args []string) {
			if err := runMaybeUI(cmd.Context(), defaultUIRuntime(), "cachyos", dryRun, func() error {
				runCachyOSProfile()
				return nil
			}); err != nil {
				pterm.Error.Printf("%v\n", err)
				os.Exit(1)
			}
		},
	})

	desktopCmd := &cobra.Command{
		Use:   "desktop",
		Short: "Adaptive desktop profile (desktop-atual/generico/notebook-alta/notebook-baixa) with selective --with-* categories (no category = validation only; --dry-run previews)",
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cmd.Flags()
			profileFlag := mustString(flags, "profile")
			profile := entity.DefaultDesktopProfile(entity.DetectedPlatform())
			if profileFlag != "" {
				parsed, err := entity.ParseDesktopProfile(profileFlag)
				if err != nil {
					return err
				}
				profile = parsed
			}
			cats := entity.DesktopCategories{
				Games:          mustBool(flags, "with-games"),
				Dev:            mustBool(flags, "with-dev"),
				Performance:    mustBool(flags, "with-performance"),
				Media:          mustBool(flags, "with-media"),
				Browser:        mustBool(flags, "with-browser"),
				Rede:           mustBool(flags, "with-rede"),
				Emuladores:     mustBool(flags, "with-emuladores"),
				Servicos:       mustBool(flags, "with-servicos"),
				TuningArriscad: mustBool(flags, "with-tuning-arriscado"),
				AgentesComple:  mustBool(flags, "with-agentes-completos"),
				DryRun:         mustBool(flags, "dry-run"),
			}
			return runMaybeUI(cmd.Context(), defaultUIRuntime(), "desktop", cats.DryRun, func() error {
				PrintBanner()
				runDesktopPlan(profile, cats)
				return nil
			})
		},
	}
	desktopCmd.Flags().String("profile", "", "Desktop profile: desktop-atual|desktop-generico|notebook-alta|notebook-baixa|windows-dev (default: auto-safe generic)")
	desktopCmd.Flags().Bool("with-games", false, "Include gaming category (Steam/Proton/MangoHud)")
	desktopCmd.Flags().Bool("with-dev", false, "Include dev toolchain category (fish/git/pacman runtimes)")
	desktopCmd.Flags().Bool("with-performance", false, "Include kernel/zram/tmp/sysctl tuning category")
	desktopCmd.Flags().Bool("with-media", false, "Include media apps category (VLC/Gwenview)")
	desktopCmd.Flags().Bool("with-browser", false, "Include Brave Origin category (policies/flags)")
	desktopCmd.Flags().Bool("with-rede", false, "Include network/storage/maintenance category")
	desktopCmd.Flags().Bool("with-emuladores", false, "Include emulators category (AVX2-gated)")
	desktopCmd.Flags().Bool("with-servicos", false, "Include headless server services category (notebook-only)")
	desktopCmd.Flags().Bool("with-tuning-arriscado", false, "Include risky tuning (mitigations=off, ppfeaturemask, OC) with confirmation")
	desktopCmd.Flags().Bool("with-agentes-completos", false, "Deploy full agent config (5 subagents + MCP) instead of minimal browse-only")
	// --dry-run is the persistent run flag below (inherited here).
	cmd.AddCommand(desktopCmd)

	servicesCmd := &cobra.Command{
		Use:   "services",
		Short: "Provision notebook headless services (ntfy/nginx/aria2/qbit/filebrowser/kuma/n8n/changedetection; notebook-only)",
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cmd.Flags()
			profile := entity.DesktopProfileNotebookBaixa
			if profileFlag := mustString(flags, "profile"); profileFlag != "" {
				parsed, err := entity.ParseDesktopProfile(profileFlag)
				if err != nil {
					return err
				}
				profile = parsed
			}
			dryRun := mustBool(flags, "dry-run")
			return runMaybeUI(cmd.Context(), defaultUIRuntime(), "services", dryRun, func() error {
				PrintBanner()
				if err := executil.SudoPreflight(); err != nil && !dryRun {
					pterm.Warning.Printf("Privileged services steps skipped: %v\n", err)
					pterm.Info.Println("Run 'sudo -v && envctl run services' to install units and configs.")
					return nil
				}
				res, err := appCtx.DesktopServicesUC.Provision(context.Background(), usecase.DesktopServicesOptions{
					Profile: profile,
					DryRun:  dryRun,
				})
				if err != nil {
					return err
				}
				for _, applied := range res.Applied {
					pterm.Success.Printf("  • %s\n", applied)
				}
				for _, skipped := range res.Skipped {
					pterm.Info.Printf("  • (skip) %s\n", skipped)
				}
				return nil
			})
		},
	}
	servicesCmd.Flags().String("profile", "", "Notebook profile: notebook-baixa|notebook-alta (default: notebook-baixa; other profiles refuse with INFO)")
	// --dry-run is the persistent run flag below (inherited here).
	cmd.AddCommand(servicesCmd)
	for _, target := range runTargets {
		t := target
		cmd.AddCommand(&cobra.Command{
			Use:   t.name,
			Short: t.short,
			Run: func(cmd *cobra.Command, args []string) {
				if err := runMaybeUI(cmd.Context(), defaultUIRuntime(), t.name, dryRun, func() error {
					PrintBanner()
					t.run()
					return nil
				}); err != nil {
					pterm.Error.Printf("%v\n", err)
					os.Exit(1)
				}
			},
		})
	}

	performanceCmd := &cobra.Command{
		Use:   "performance",
		Short: "Apply the exact Ubuntu Server 24+ or CachyOS performance profile",
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cmd.Flags()
			opts := usecase.PerformanceOptions{
				DryRun:             mustBool(flags, "dry-run"),
				NoDaemonReexec:     mustBool(flags, "no-daemon-reexec"),
				Timezone:           mustString(flags, "timezone"),
				AllowDebloat:       mustBool(flags, "allow-debloat"),
				DebloatOnly:        mustBool(flags, "debloat-only"),
				ForceRebootPending: mustBool(flags, "force-reboot-pending"),
			}
			if err := opts.Validate(); err != nil {
				return err
			}
			return runMaybeUI(cmd.Context(), defaultUIRuntime(), "performance", opts.DryRun, func() error {
				PrintBanner()
				return runPerformanceProvisioning(cmd.Context(), opts)
			})
		},
	}
	// --dry-run is the persistent run flag below (inherited here).
	performanceCmd.Flags().Bool("no-daemon-reexec", false, "Write the limits drop-ins without re-executing PID 1 (the new defaults then apply on the next reboot)")
	performanceCmd.Flags().String("timezone", "", "Enforce an IANA timezone instead of only verifying the host's (for example America/Sao_Paulo)")
	performanceCmd.Flags().Bool("allow-debloat", false, "Also remove the packages listed in manifests/debloat_linux.yaml (opt-in: this destroys installed packages)")
	performanceCmd.Flags().Bool("debloat-only", false, "Run only the package removal, skipping every other step")
	performanceCmd.Flags().Bool("force-reboot-pending", false, "Proceed even though /var/run/reboot-required exists")
	cmd.AddCommand(performanceCmd)

	// --with-extras opts `run all` (or the bare `run`) into the optional apps
	// manifest (extras.yaml). Default stays neutral: the public repo never
	// installs the owner's preference apps without an explicit opt-in.
	cmd.PersistentFlags().BoolVar(&withExtras, "with-extras", false,
		"Also provision the optional owner-preferred apps (extras.yaml)")
	// --force opts overwrite-mode config deploys into replacing proven
	// operator customization (with timestamped backup as always). Default
	// skips customized files with a diagnostic instead of touching them.
	cmd.PersistentFlags().BoolVar(&forceOverwrite, "force", false,
		"Overwrite operator-customized config files (backup kept)")
	// --with-debloat opts the Windows profile into the debloat layer.
	// Default off: the standalone `run debloat` applies it explicitly, and
	// the profile must not remove/telemetry-tweak a fresh machine by
	// surprise (doctor never warns on debloat drift for the same reason).
	cmd.PersistentFlags().BoolVar(&withDebloat, "with-debloat", false,
		"Also apply the Windows debloat layer in the windows profile (telemetry/privacy/Appx/services/startup)")
	// --dry-run previews the plan: package steps only probe (already
	// installed vs would install) and every write step is skipped with a
	// notice. Steps without a dry mode say so instead of running.
	cmd.PersistentFlags().BoolVar(&dryRun, "dry-run", false,
		"Preview what would run without changing anything (package steps probe only; write steps are skipped)")
	return cmd
}

// withExtras gates the optional apps layer on `run` / `run all`.
var withExtras bool

// forceOverwrite gates destructive config replacement on `run`.
var forceOverwrite bool

// withDebloat gates the debloat layer inside the windows profile.
var withDebloat bool

// dryRun previews a run without applying writes (see the flag definition).
var dryRun bool

// dryRunSkip reports whether a standalone step must not execute under
// --dry-run (it has no preview mode), printing the notice once.
func dryRunSkip(step string) bool {
	if !dryRun {
		return false
	}
	pterm.Warning.Printf("  • --dry-run: the %s step has no preview mode; nothing was changed\n", step)
	return true
}

func runAllProvisioning() error {
	PrintBanner()
	platform := entity.DetectedPlatform()
	switch {
	case platform.GOOS == "windows":
		runWindowsProfile()
		return nil
	case entity.PerformanceProfileMatchesOS(entity.PerformanceProfileCachyOS, platform):
		runCachyOSProfile()
		return nil
	default:
		return runVPSProfile(usecase.PerformanceOptions{Umbrella: true})
	}
}

// requireSudoNOPASSWD warns once on Linux when passwordless sudo is missing,
// since package installs and performance tuning fail without it.
func requireSudoNOPASSWD() {
	privileged := executil.SudoAvailable()
	if privileged {
		privileged = exec.Command("sudo", "-n", "true").Run() == nil
	}
	if !privileged {
		user := os.Getenv("USER")
		if user == "" {
			user = "$USER"
		}
		pterm.Warning.Println("sudo NOPASSWD is not configured. Package installs will fail.")
		pterm.Info.Printf("Fix: echo '%s ALL=(ALL) NOPASSWD:ALL' | sudo tee /etc/sudoers.d/%s-nopasswd\n", user, user)
		pterm.Println()
	}
}

func finishProfile(title string) {
	pterm.Println()
	pterm.DefaultBox.WithTitle(pterm.LightGreen("🎉 Provisioning Completed Successfully")).Println(
		title + "\nRun 'envctl doctor' at any time to verify system health.",
	)
	pterm.Info.Println("Open a new terminal so the updated PATH and environment variables take effect.")
	pterm.Info.Println("If OpenCode was already running, restart it — its service freezes the environment at startup.")

	PrintSecretGuidance()
}

// finishDryRun closes a --dry-run profile: the plan was shown, nothing applied.
func finishDryRun() {
	pterm.Println()
	pterm.DefaultBox.WithTitle(pterm.LightGreen("Dry run complete")).Println(
		"Nothing was changed. Re-run without --dry-run to apply the plan above.",
	)
}

// profileStep is one numbered section of an umbrella profile. The runner
// numbers them, so adding a step can never leave a stale "4/7" behind.
// dryRunOK marks steps that only probe under --dry-run (packages); every
// write step is listed and skipped instead.
type profileStep struct {
	title    string
	run      func() error
	dryRunOK bool
}

// runProfileSteps prints each section header in order and runs it, stopping
// at the first error. Titles carry no numbers; the runner derives "n/total".
// Under --dry-run only dryRunOK steps execute (they probe); the rest print
// their would-run notice.
func runProfileSteps(steps []profileStep) error {
	for i, step := range steps {
		PrintSection(fmt.Sprintf("%d/%d %s", i+1, len(steps), step.title))
		if dryRun && !step.dryRunOK {
			pterm.Info.Printf("  • [dry-run] would run this step; skipped\n")
			continue
		}
		if err := step.run(); err != nil {
			return err
		}
	}
	return nil
}

func runWindowsProfile() {
	PrintBanner()
	pterm.DefaultHeader.WithFullWidth().Println("Starting Windows 11 Workstation Provisioning")

	if runtime.GOOS != "windows" {
		pterm.Warning.Println("Windows profile requested on a non-Windows host; Windows-only steps will be skipped.")
		pterm.Println()
	}

	steps := []profileStep{
		{"Phase 0: Ensuring providers (OpenCode CLI)", func() error {
			runProvidersProvisioning()
			return nil
		}, false},
		{"Provisioning Windows 11 Registry Tweaks, Features & Fonts", func() error {
			runWindowsProvisioning()
			return nil
		}, false},
		{"Provisioning Windows 11 Debloat (telemetry/privacy/gaming/Appx/services/startup)", func() error {
			if !withDebloat {
				pterm.Info.Println("  • Skipped: debloat is opt-in in this profile — pass --with-debloat to apply it")
				return nil
			}
			runDebloatProvisioning()
			return nil
		}, false},
		{"Provisioning System Packages & Toolchains", func() error {
			runPackagesProvisioning("")
			return nil
		}, true},
		{"Provisioning Shell, Environment Variables & Config Files", func() error {
			runShellProvisioning()
			return nil
		}, false},
		{"Provisioning Playwright Chromium (browser)", func() error {
			runPlaywrightBrowserProvisioning()
			return nil
		}, false},
		{"Provisioning Agent Skills (OpenCode)", func() error {
			runSkillsProvisioning()
			return nil
		}, false},
	}
	if err := runProfileSteps(steps); err != nil {
		pterm.Error.Printf("%v\n", err)
		os.Exit(1)
	}
	if dryRun {
		finishDryRun()
		return
	}

	finishProfile("All Windows workstation components, toolchains, skills, and shell configurations have been applied.")
}

func runVPSProfile(perfOpts usecase.PerformanceOptions) error {
	PrintBanner()
	pterm.DefaultHeader.WithFullWidth().Println("Starting Ubuntu/Debian Server (VPS) Provisioning")

	requireSudoNOPASSWD()

	steps := []profileStep{
		{"Phase 0: Ensuring providers (OpenCode CLI)", func() error {
			runProvidersProvisioning()
			return nil
		}, false},
		{"Provisioning Linux Toolchain (mise, Node, OpenCode CLI & CLI tools)", func() error {
			runBootstrapProvisioning()
			return nil
		}, false},
		{"Provisioning System Packages & Toolchains", func() error {
			runPackagesProvisioning("")
			return nil
		}, true},
		{"Provisioning Playwright Chromium (browser + OS dependencies)", func() error {
			runPlaywrightBrowserProvisioning()
			return nil
		}, false},
		// The profile is a hard requirement on this path, not an optional extra:
		// the owner declared Ubuntu Server 24+ as the only server target, so a host
		// outside the manifest's declared minimum must fail loudly instead of
		// silently skipping every performance change.
		{"Applying Ubuntu Server Performance Profile (zram + sysctl)", func() error {
			if err := runPerformanceProvisioning(context.Background(), perfOpts); err != nil {
				return fmt.Errorf("the ubuntu-server performance profile is required by `run vps`: %w", err)
			}
			return nil
		}, false},
		{"Provisioning Shell, Environment Variables & Config Files", func() error {
			runShellProvisioning()
			return nil
		}, false},
		{"Provisioning Agent Skills (OpenCode)", func() error {
			runSkillsProvisioning()
			return nil
		}, false},
	}
	if err := runProfileSteps(steps); err != nil {
		return err
	}
	if dryRun {
		finishDryRun()
		return nil
	}

	finishProfile("All server components, performance tuning, toolchains, skills, and shell configurations have been applied.")
	return nil
}

func runCachyOSProfile() {
	PrintBanner()
	pterm.DefaultHeader.WithFullWidth().Println("Starting CachyOS Desktop Provisioning")

	requireSudoNOPASSWD()

	steps := []profileStep{
		{"Phase 0: Ensuring providers (OpenCode CLI)", func() error {
			runProvidersProvisioning()
			return nil
		}, false},
		{"Provisioning Linux Toolchain (mise, Node, OpenCode CLI & CLI tools)", func() error {
			runBootstrapProvisioning()
			return nil
		}, false},
		{"Provisioning System Packages & Toolchains", func() error {
			runPackagesProvisioning("")
			return nil
		}, true},
		{"Provisioning Gaming Stack (Steam, Proton, emulators, MangoHud)", func() error {
			runGamingProvisioning()
			return nil
		}, false},
		{"Applying CachyOS Performance Profile (zram)", func() error {
			if err := runPerformanceProvisioning(context.Background(), usecase.PerformanceOptions{Umbrella: true}); err != nil {
				pterm.Warning.Printf("Performance profile skipped: %v\n", err)
			}
			return nil
		}, false},
		{"Provisioning Shell, Environment Variables & Config Files", func() error {
			runShellProvisioning()
			return nil
		}, false},
		{"Provisioning Agent Skills (OpenCode)", func() error {
			runSkillsProvisioning()
			return nil
		}, false},
	}
	if err := runProfileSteps(steps); err != nil {
		pterm.Error.Printf("%v\n", err)
		os.Exit(1)
	}
	if dryRun {
		finishDryRun()
		return
	}

	finishProfile("All CachyOS desktop components, gaming, performance tuning, toolchains, skills, and shell configurations have been applied.")
}

// runDesktopPlan reports the adaptive desktop plan without provisioning.
// Tasks 02-09 wire each category behind its --with-* flag; until then the
// command is a validated plan (never writes privileged state), so `run
// desktop` can never regress `run cachyos` by accident.
func runDesktopPlan(profile entity.DesktopProfile, cats entity.DesktopCategories) {
	pterm.DefaultHeader.WithFullWidth().Println("Starting Adaptive Desktop Plan (no changes applied yet)")
	pterm.Info.Printf("Profile: %s (explicit --profile required for machine-specific tuning)\n", profile)
	selected := []string{}
	if cats.Games {
		selected = append(selected, "games")
	}
	if cats.Dev {
		selected = append(selected, "dev")
	}
	if cats.Performance {
		selected = append(selected, "performance")
	}
	if cats.Media {
		selected = append(selected, "media")
	}
	if cats.Browser {
		selected = append(selected, "browser")
	}
	if cats.Rede {
		selected = append(selected, "rede")
	}
	if cats.Emuladores {
		selected = append(selected, "emuladores")
	}
	if cats.Servicos {
		selected = append(selected, "servicos")
	}
	if len(selected) == 0 {
		pterm.Info.Println("No --with-* category selected: validation only (use --dry-run to preview, add --with-dev etc. to select).")
	} else {
		pterm.Info.Printf("Selected categories: %s\n", joinNames(selected))
	}
	if cats.TuningArriscad {
		pterm.Warning.Println("Risky tuning requested (--with-tuning-arriscado): mitigations=off, ppfeaturemask and OC stay gated behind explicit confirmation.")
	}
	if cats.Servicos && profile != entity.DesktopProfileNotebookBaixa && profile != entity.DesktopProfileNotebookAlta {
		pterm.Warning.Println("Services category is notebook-only: it will skip with INFO on desktop profiles.")
	}
	if (cats.Games || cats.Emuladores || cats.Browser || cats.Media) && (profile == entity.DesktopProfileNotebookBaixa) {
		pterm.Warning.Println("Games/emulators/browser/media skip with INFO on notebook-baixa (no AVX2/Vulkan/DE).")
	}
	if cats.DryRun {
		res, tuneErr := appCtx.DesktopTuningUC.Provision(context.Background(), usecase.DesktopTuningOptions{
			Profile:        profile,
			DryRun:         true,
			TuningArriscad: cats.TuningArriscad,
			Umbrella:       true,
		})
		if tuneErr != nil {
			pterm.Error.Printf("Desktop tuning dry-run failed: %v\n", tuneErr)
		}
		if res != nil {
			for _, applied := range res.Applied {
				pterm.Info.Printf("  • %s\n", applied)
			}
		}
		rede, redeErr := appCtx.DesktopRedeUC.Provision(context.Background(), usecase.DesktopRedeOptions{
			Profile:  profile,
			DryRun:   true,
			Umbrella: true,
		})
		if redeErr != nil {
			pterm.Error.Printf("Desktop network dry-run failed: %v\n", redeErr)
		}
		if rede != nil {
			for _, applied := range rede.Applied {
				pterm.Info.Printf("  • %s\n", applied)
			}
		}
		apps, appsErr := appCtx.DesktopAppsUC.Provision(context.Background(), usecase.DesktopAppsOptions{
			Profile: profile,
			Browser: cats.Browser,
			Media:   cats.Media,
			Dev:     cats.Dev,
			DryRun:  true,
		})
		if appsErr != nil {
			pterm.Error.Printf("Desktop apps dry-run failed: %v\n", appsErr)
		}
		if apps != nil {
			for _, applied := range apps.Applied {
				pterm.Info.Printf("  • %s\n", applied)
			}
		}
		if cats.Servicos {
			svcs, svcsErr := appCtx.DesktopServicesUC.Provision(context.Background(), usecase.DesktopServicesOptions{
				Profile: profile,
				DryRun:  true,
			})
			if svcsErr != nil {
				pterm.Error.Printf("Desktop services dry-run failed: %v\n", svcsErr)
			}
			if svcs != nil {
				for _, applied := range svcs.Applied {
					pterm.Info.Printf("  • %s\n", applied)
				}
			}
		}
		pterm.Info.Println("Dry-run: nothing was written.")
		return
	}
	if cats.Performance {
		runDesktopTuning(profile, cats)
	}
	if cats.Rede {
		runDesktopRede(profile)
	}
	if cats.Browser || cats.Media || cats.Dev {
		runDesktopApps(profile, cats)
	}
	if cats.Servicos {
		runDesktopServices(profile, cats)
		return
	}
	if cats.AgentesComple {
		runAgentProvisioning("opencode", "OpenCode", "")
	} else {
		seedMinimalOpencode()
	}
	pterm.Info.Println("Plan validated. Provisioning per category lands in tasks 02-09; re-run with --dry-run to preview.")
}

// seedMinimalOpencode writes the zero-friction desktop template only when the
// operator has no opencode.json yet. An existing file — complete or custom —
// always wins: the complete flavor arrives explicitly via --with-agentes-completos.
func seedMinimalOpencode() {
	dest, err := appCtx.FSManager.ExpandUserPath("~/.config/opencode/opencode.json")
	if err != nil || dest == "" {
		return
	}
	if appCtx.FSManager.Exists(dest) {
		return
	}
	data, err := fs.ReadFile(appCtx.EmbeddedFS, "configs/opencode.desktop-min.json")
	if err != nil {
		pterm.Warning.Printf("Minimal opencode template unavailable: %v\n", err)
		return
	}
	if _, err := appCtx.FSManager.WriteWithBackup(dest, data, 0o644); err != nil {
		pterm.Warning.Printf("Cannot seed minimal opencode.json: %v\n", err)
		return
	}
	pterm.Success.Println("Seeded minimal opencode.json (zero-friction desktop; --with-agentes-completos upgrades to the full config)")
}

func runDesktopTuning(profile entity.DesktopProfile, cats entity.DesktopCategories) {
	ctx := context.Background()
	if err := executil.SudoPreflight(); err != nil {
		pterm.Warning.Printf("Privileged tuning steps skipped: %v\n", err)
		pterm.Info.Println("Run 'sudo -v && envctl run desktop' to apply kernel/zram/udev tuning.")
		return
	}
	res, err := appCtx.DesktopTuningUC.Provision(ctx, usecase.DesktopTuningOptions{
		Profile:        profile,
		DryRun:         false,
		TuningArriscad: cats.TuningArriscad,
		Umbrella:       true,
	})
	if err != nil {
		pterm.Error.Printf("Desktop tuning failed: %v\n", err)
		return
	}
	for _, applied := range res.Applied {
		pterm.Success.Printf("  • %s\n", applied)
	}
	for _, skipped := range res.Skipped {
		pterm.Info.Printf("  • (skip) %s\n", skipped)
	}
	if res.RebootRequired {
		pterm.Warning.Println("Reboot required for kernel/udev/zram changes to take effect.")
	}
}

func runDesktopServices(profile entity.DesktopProfile, cats entity.DesktopCategories) {
	ctx := context.Background()
	if err := executil.SudoPreflight(); err != nil && !cats.DryRun {
		pterm.Warning.Printf("Privileged services steps skipped: %v\n", err)
		pterm.Info.Println("Run 'sudo -v && envctl run desktop --with-servicos' to install units and configs.")
		return
	}
	res, err := appCtx.DesktopServicesUC.Provision(ctx, usecase.DesktopServicesOptions{
		Profile: profile,
		DryRun:  cats.DryRun,
	})
	if err != nil {
		pterm.Error.Printf("Desktop services provisioning failed: %v\n", err)
		return
	}
	for _, applied := range res.Applied {
		pterm.Success.Printf("  • %s\n", applied)
	}
	for _, skipped := range res.Skipped {
		pterm.Info.Printf("  • (skip) %s\n", skipped)
	}
}

func runDesktopRede(profile entity.DesktopProfile) {
	ctx := context.Background()
	if err := executil.SudoPreflight(); err != nil {
		pterm.Warning.Printf("Privileged network steps skipped: %v\n", err)
		pterm.Info.Println("Run 'sudo -v && envctl run desktop' to apply chrony/sshd/ufw/storage tuning.")
		return
	}
	res, err := appCtx.DesktopRedeUC.Provision(ctx, usecase.DesktopRedeOptions{
		Profile:  profile,
		DryRun:   false,
		Umbrella: true,
	})
	if err != nil {
		pterm.Error.Printf("Desktop network provisioning failed: %v\n", err)
		return
	}
	for _, applied := range res.Applied {
		pterm.Success.Printf("  • %s\n", applied)
	}
	for _, skipped := range res.Skipped {
		pterm.Info.Printf("  • (skip) %s\n", skipped)
	}
}

func runDesktopApps(profile entity.DesktopProfile, cats entity.DesktopCategories) {
	ctx := context.Background()
	if (cats.Browser) && os.Geteuid() == 0 {
		pterm.Warning.Println("Running as root: user-level steps (xdg-mime, fisher) apply to root, not your user. Prefer `sudo -v` as your user.")
	}
	if cats.Browser {
		if err := executil.SudoPreflight(); err != nil {
			pterm.Warning.Printf("Privileged browser steps skipped: %v\n", err)
		}
	}
	res, err := appCtx.DesktopAppsUC.Provision(ctx, usecase.DesktopAppsOptions{
		Profile: profile,
		Browser: cats.Browser,
		Media:   cats.Media,
		Dev:     cats.Dev,
		DryRun:  false,
	})
	if err != nil {
		pterm.Error.Printf("Desktop apps provisioning failed: %v\n", err)
		return
	}
	for _, applied := range res.Applied {
		pterm.Success.Printf("  • %s\n", applied)
	}
	for _, skipped := range res.Skipped {
		pterm.Info.Printf("  • (skip) %s\n", skipped)
	}
}

func runProvidersProvisioning() {
	if dryRunSkip("providers") {
		return
	}
	spinner, _ := pterm.DefaultSpinner.Start("Ensuring providers (OpenCode CLI)...")
	ctx := context.Background()

	diags, err := appCtx.ProvisionProvidersUC.Execute(ctx)
	if err != nil {
		spinner.Fail(fmt.Sprintf("Failed providers preflight: %v", err))
		return
	}

	failed := 0
	for _, d := range diags {
		if d.Category == entity.DiagOK {
			pterm.Success.Printf("  • [Providers] %s: %s\n", d.Target, d.Details)
			continue
		}
		failed++
		pterm.Warning.Printf("  • [Providers] %s: %s\n", d.Target, d.Details)
		if d.FixHint != "" {
			pterm.Info.Printf("      fix: %s\n", d.FixHint)
		}
	}

	if failed > 0 {
		spinner.Warning("Providers preflight finished with warnings")
		return
	}
	spinner.Success("Providers ready")
}

func runBootstrapProvisioning() {
	if dryRunSkip("bootstrap") {
		return
	}
	spinner, _ := pterm.DefaultSpinner.Start("Bootstrapping Linux toolchain (mise, Node, OpenCode CLI, tools)...")
	ctx := context.Background()

	res, err := appCtx.ProvisionBootstrapUC.Execute(ctx)
	if err != nil {
		spinner.Fail(fmt.Sprintf("Failed Linux toolchain bootstrap: %v", err))
		return
	}

	for _, d := range res.Diagnostics {
		if d.Category == entity.DiagOK {
			pterm.Success.Printf("  • [Bootstrap] %s: %s\n", d.Target, d.Details)
		} else {
			pterm.Warning.Printf("  • [Bootstrap] %s: %s\n", d.Target, d.Details)
		}
	}

	spinner.Success("Linux toolchain bootstrap complete")
}

func runPackagesProvisioning(filterType entity.PackageType) {
	if dryRun {
		pkgs, err := appCtx.ManifestRepo.LoadPackages()
		if err != nil {
			pterm.Error.Printf("  • failed to load packages manifest: %v\n", err)
			return
		}
		runPackageList("Inspecting packages (dry-run)...", "Failed package dry-run: %v", "Dry-run inspected %d applicable packages",
			func(ctx context.Context, onProgress usecase.PackageProgressHandler) ([]entity.Package, error) {
				return appCtx.ProvisionPkgsUC.ExecuteList(ctx, pkgs, filterType, true, onProgress)
			})
		return
	}
	runPackageList("Inspecting and installing packages...", "Failed package provisioning: %v", "Processed %d packages",
		func(ctx context.Context, onProgress usecase.PackageProgressHandler) ([]entity.Package, error) {
			return appCtx.ProvisionPkgsUC.Execute(ctx, filterType, onProgress)
		})
}

// runPlaywrightBrowserProvisioning ensures the bundled Playwright Chromium
// (with OS dependencies on Debian/Ubuntu) is installed after the npm packages
// step has provided playwright-cli. Without --with-deps the browser downloads
// but cannot launch on a minimal Ubuntu Server (missing libatk/libgbm/libcups/...).
func runPlaywrightBrowserProvisioning() {
	if dryRunSkip("playwright browser") {
		return
	}
	spinner, _ := pterm.DefaultSpinner.Start("Ensuring Playwright Chromium (browser + OS dependencies)...")
	ctx := context.Background()

	diag := appCtx.ProvisionBootstrapUC.EnsurePlaywrightBrowser(ctx)
	if diag.Category == entity.DiagOK {
		spinner.Success(fmt.Sprintf("  [Playwright] %s: %s", diag.Target, diag.Details))
		return
	}
	spinner.Warning(fmt.Sprintf("  [Playwright] %s: %s", diag.Target, diag.Details))
	if diag.FixHint != "" {
		pterm.Info.Printf("      fix: %s\n", diag.FixHint)
	}
}

func runGamingProvisioning() {
	if dryRunSkip("gaming") {
		return
	}
	ctx := context.Background()
	runPackageList("Inspecting and installing gaming packages...", "Failed gaming provisioning: %v", "Processed %d gaming packages",
		func(listCtx context.Context, onProgress usecase.PackageProgressHandler) ([]entity.Package, error) {
			return appCtx.ProvisionPkgsUC.ExecuteGaming(listCtx, onProgress)
		})

	// The privileged tuning pass (kernel cmdline, LACT, scx_loader) needs a
	// sudo timestamp: refresh it once, interactively, so the steps below can
	// run non-interactively. The user-level steps (kwinrc) run regardless.
	if err := executil.SudoPreflight(); err != nil {
		pterm.Warning.Printf("Privileged tuning steps skipped: %v\n", err)
		pterm.Info.Println("Run 'sudo envctl run gaming' to also apply kernel cmdline, LACT and scx_loader tuning.")
	} else {
		res, tuningErr := appCtx.GamingTuningUC.Provision(ctx)
		if tuningErr != nil {
			pterm.Warning.Printf("Some tuning steps failed: %v\n", tuningErr)
		}
		if res != nil && res.KwinrcWritten {
			pterm.Success.Println("kwinrc compositing bypass merged (fullscreen games skip the compositor).")
		}
		if res != nil && res.ScxLavdEnabled {
			pterm.Success.Println("scx_lavd scheduler enabled (reversible trial: MangoHud frametime; disable on regress).")
		}
		if res != nil && res.KernelCmdlineChanged {
			pterm.Warning.Println("Kernel cmdline updated: reboot for it to take effect (limine-update already ran).")
		}
	}
}

func runExtrasProvisioning() {
	if dryRun {
		pkgs, err := appCtx.ManifestRepo.LoadExtrasPackages()
		if err != nil {
			pterm.Error.Printf("  • failed to load extras manifest: %v\n", err)
			return
		}
		runPackageList("Inspecting optional apps (dry-run)...", "Failed extras dry-run: %v", "Dry-run inspected %d applicable apps",
			func(ctx context.Context, onProgress usecase.PackageProgressHandler) ([]entity.Package, error) {
				return appCtx.ProvisionPkgsUC.ExecuteList(ctx, pkgs, "", true, onProgress)
			})
		return
	}
	runPackageList("Inspecting and installing optional apps (extras)...", "Failed extras provisioning: %v", "Processed %d optional apps",
		func(ctx context.Context, onProgress usecase.PackageProgressHandler) ([]entity.Package, error) {
			return appCtx.ProvisionPkgsUC.ExecuteExtras(ctx, onProgress)
		})
}

// runPackageList is the single spinner+callback+count runner behind the
// package-list subcommands (packages, gaming, extras). Only the Execute call
// differs per list, so it arrives as a parameter; every visible string stays
// at the call edge.
func runPackageList(spinnerMsg, failMsg, doneMsg string, exec func(ctx context.Context, onProgress usecase.PackageProgressHandler) ([]entity.Package, error)) {
	spinner, _ := pterm.DefaultSpinner.Start(spinnerMsg)
	ctx := context.Background()

	pkgs, err := exec(ctx, func(pkg entity.Package, status string, err error) {
		if err != nil {
			pterm.Warning.Printf("  • %s: %s (%v)\n", pkg, status, err)
		} else {
			pterm.Success.Printf("  • %s: %s\n", pkg, status)
		}
	})

	if err != nil {
		spinner.Fail(fmt.Sprintf(failMsg, err))
		return
	}

	if len(pkgs) == 0 {
		pterm.Info.Println("  • nothing in this filter applies to this platform (check the manifest os scopes — e.g. only mise-managed runtimes would have run here before, and mise is per-project now)")
	}
	spinner.Success(fmt.Sprintf(doneMsg, len(pkgs)))
}

func runShellProvisioning(categories ...string) {
	if dryRunSkip("shell") {
		return
	}
	spinner, _ := pterm.DefaultSpinner.Start("Configuring shell, environment and configs...")
	ctx := context.Background()

	appCtx.ProvisionShellUC.SetForceOverwrite(forceOverwrite)
	res, err := appCtx.ProvisionShellUC.Execute(ctx, categories...)
	if err != nil {
		spinner.Fail(fmt.Sprintf("Failed shell provisioning: %v", err))
		return
	}

	for _, d := range res.EnvDiagnostics {
		if d.Category == entity.DiagOK {
			pterm.Success.Printf("  • [Env] %s: %s\n", d.Target, d.Details)
		} else {
			pterm.Warning.Printf("  • [Env] %s: %s\n", d.Target, d.Details)
		}
	}

	for _, d := range res.GitDiagnostics {
		pterm.Success.Printf("  • [Git] %s: %s\n", d.Target, d.Details)
	}

	for _, d := range res.ConfigDiagnostics {
		if d.Category == entity.DiagOK {
			pterm.Success.Printf("  • [%s] %s: %s\n", d.System, d.Target, d.Details)
		} else {
			pterm.Error.Printf("  • [%s] %s: %s\n", d.System, d.Target, d.Details)
		}
	}

	spinner.Success("Shell and configuration files aligned")
}

// runSkillsForTarget deploys the manifest skills to one target directory and
// returns how many were deployed, how many stale ones were quarantined, and how
// many quarantined entries aged out of the recovery window.
func runSkillsForTarget(label, targetBaseDir string) (deployed int, quarantined int, expired int) {
	ctx := context.Background()

	results, prunedNames, expiredNames, err := appCtx.ProvisionSkillsUC.Execute(ctx, targetBaseDir)
	if err != nil {
		pterm.Error.Printf("  • [%s] skills deployment failed: %v\n", label, err)
		return 0, 0, 0
	}

	for _, r := range results {
		if r.Status == entity.DiagOK {
			deployed++
		} else {
			pterm.Warning.Printf("  • [%s] skill %s failed: %s\n", label, r.SkillName, r.ErrorMessage)
		}
	}
	for _, name := range prunedNames {
		pterm.Info.Printf("  • [%s] quarantined stale skill: %s\n", label, name)
	}
	for _, name := range expiredNames {
		pterm.Info.Printf("  • [%s] expired quarantined skill (past the recovery window): %s\n", label, name)
	}
	return deployed, len(prunedNames), len(expiredNames)
}

func runSkillsProvisioning() {
	if dryRunSkip("skills") {
		return
	}
	pterm.Info.Println("Deploying agent skills to OpenCode...")

	deployedOC, prunedOC, expiredOC := runSkillsForTarget("OpenCode", "")

	pterm.Success.Printf("Deployed %d skills to OpenCode (quarantined %d stale, expired %d)\n",
		deployedOC, prunedOC, expiredOC)
}

// runAgentProvisioning provisions a single agent end to end — its config files,
// agent directories, cleanup items and skill tree — leaving the other agent
// untouched. Machine-level layers (packages, toolchains, shell/git
// config) stay with `envctl run all`.
func runAgentProvisioning(category, label, skillsTarget string) {
	PrintSection(fmt.Sprintf("Provisioning %s (configs, agents, MCP, skills)", label))
	runShellProvisioning(category)

	PrintSection(fmt.Sprintf("Deploying %s skills", label))
	deployed, pruned, expired := runSkillsForTarget(label, skillsTarget)

	pterm.Println()
	pterm.Success.Printf("%s provisioning complete (%d skills deployed, %d quarantined, %d expired). Run 'envctl doctor' to verify.", label, deployed, pruned, expired)
}

func runCleanup() {
	if dryRunSkip("cleanup") {
		return
	}
	spinner, _ := pterm.DefaultSpinner.Start("Cleaning agent storage accumulation (OpenCode)...")
	ctx := context.Background()

	res, err := appCtx.CleanupOpenCodeUC.Execute(ctx)
	if err != nil {
		spinner.Fail(fmt.Sprintf("Failed cleanup: %v", err))
		return
	}

	removed := res.RemovedFiles
	freed := res.FreedBytes

	if res.StoreNote != "" {
		pterm.Info.Printf("  • OpenCode session store: %s\n", res.StoreNote)
	}

	if appCtx.TempHygieneUC != nil {
		tempReport, tempErr := appCtx.TempHygieneUC.Cleanup(ctx)
		if tempErr == nil {
			if tempReport.Removed > 0 {
				removed = append(removed, fmt.Sprintf("temp hygiene: %d stale entries (%.1f MB)", tempReport.Removed, float64(tempReport.FreedBytes)/(1024*1024)))
			}
			freed += tempReport.FreedBytes
			removed = append(removed, tempReport.Skipped...)
			removed = append(removed, tempReport.Failed...)
		}
	}

	if len(removed) == 0 {
		spinner.Success("Nothing to clean — agent storage is already tidy")
		return
	}

	spinner.Success(fmt.Sprintf("Removed %d items, freed %.1f MB", len(removed), float64(freed)/(1024*1024)))
	for _, f := range removed {
		pterm.Success.Printf("  • %s\n", f)
	}
}

func runWindowsProvisioning() {
	if dryRunSkip("tweaks") {
		return
	}
	runTweakStack(
		"Applying Windows 11 system tweaks, registry settings & fonts...",
		"Failed Windows tweaks provisioning: %v",
		"Processed %d Windows system tweaks and customizations",
		appCtx.ProvisionWindowsUC,
	)
}

func runDebloatProvisioning() {
	if dryRunSkip("debloat") {
		return
	}
	runTweakStack(
		"Applying opt-in Windows 11 debloat (run as Administrator for Appx/HKLM/services/startup)...",
		"Failed debloat provisioning: %v",
		"Processed %d debloat tweaks (telemetry/privacy/gaming/apps/services/startup)",
		appCtx.ProvisionDebloatUC,
	)
}

func runTweakStack(spinnerMsg, failMsg, doneMsg string, uc *usecase.ProvisionTweaksUseCase) {
	spinner, _ := pterm.DefaultSpinner.Start(spinnerMsg)
	ctx := context.Background()

	results, err := uc.Execute(ctx, func(tweak entity.WindowsTweak, status, details string) {
		targetName := usecase.TweakDisplayName(tweak)
		switch status {
		case "applied", "skipped":
			pterm.Success.Printf("  • %s: %s\n", targetName, details)
		case "failed":
			pterm.Error.Printf("  • %s: %s\n", targetName, details)
		}
	})

	if err != nil {
		spinner.Fail(fmt.Sprintf(failMsg, err))
		return
	}

	spinner.Success(fmt.Sprintf(doneMsg, len(results)))
}

func joinNames(names []string) string {
	out := ""
	for i, name := range names {
		if i > 0 {
			out += ", "
		}
		out += name
	}
	return out
}
