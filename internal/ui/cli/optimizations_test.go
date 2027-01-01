package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/usecase"
)

func optionByID(t *testing.T, opts []usecase.OptimizationOption, id string) usecase.OptimizationOption {
	t.Helper()
	for _, o := range opts {
		if o.ID == id {
			return o
		}
	}
	t.Fatalf("option %q missing from catalog: %+v", id, opts)
	return usecase.OptimizationOption{}
}

func TestBuildOptimizationOptionsWindowsIncludesDebloatAndWinUtilCredit(t *testing.T) {
	opts := buildOptimizationOptions(entity.PlatformInfo{GOOS: "windows", Family: entity.DistroWindows}, "", nil, 100, 0)

	debloat := optionByID(t, opts, "windows.debloat")
	if !debloat.Available || debloat.Command != "envctl run debloat" || !strings.Contains(debloat.Description, "100") {
		t.Fatalf("windows.debloat = %+v", debloat)
	}
	winutil := optionByID(t, opts, "windows.winutil")
	if !winutil.Available || !winutil.External || winutil.Command != "envctl run winutil" {
		t.Fatalf("windows.winutil metadata = %+v", winutil)
	}
	if winutil.SourceCommand != `& ([ScriptBlock]::Create((irm https://christitus.com/win))) -Preset Standard` {
		t.Fatalf("winutil source command = %q", winutil.SourceCommand)
	}
	if !strings.Contains(winutil.Credit, "Chris Titus Tech") || winutil.CreditURL != "https://github.com/ChrisTitusTech/winutil" {
		t.Fatalf("winutil credit = %q / %q", winutil.Credit, winutil.CreditURL)
	}
	tweaks := optionByID(t, opts, "windows.tweaks")
	if !tweaks.Available || tweaks.Command != "envctl run tweaks" {
		t.Fatalf("windows.tweaks = %+v", tweaks)
	}
	cleanup := optionByID(t, opts, "cleanup")
	if !cleanup.Available || cleanup.Command != "envctl run cleanup" {
		t.Fatalf("cleanup = %+v", cleanup)
	}
	for _, o := range opts {
		if strings.HasPrefix(o.ID, "linux.") {
			t.Fatalf("Windows catalog leaked linux option %q", o.ID)
		}
	}
}

func TestWinUtilPowerShellArgsUseExactCommand(t *testing.T) {
	args := winUtilPowerShellArgs()
	if len(args) != 5 {
		t.Fatalf("winutil args = %v, want 5 args", args)
	}
	if args[0] != "-NoProfile" || args[1] != "-ExecutionPolicy" || args[2] != "Bypass" || args[3] != "-Command" {
		t.Fatalf("winutil args prefix = %v", args[:4])
	}
	if args[4] != `& ([ScriptBlock]::Create((irm https://christitus.com/win))) -Preset Standard` {
		t.Fatalf("winutil -Command = %q", args[4])
	}
}

func TestRunCommandRegistersWinUtilTarget(t *testing.T) {
	cmd := newRunCmd()
	for _, sub := range cmd.Commands() {
		if sub.Name() == "winutil" {
			if sub.Short == "" || !strings.Contains(strings.ToLower(sub.Short), "winutil") {
				t.Fatalf("winutil command Short = %q, want description mentioning WinUtil", sub.Short)
			}
			return
		}
	}
	t.Fatal("run winutil subcommand not registered")
}

func TestBuildOptimizationOptionsLinuxDetection(t *testing.T) {
	ubuntu := entity.PlatformInfo{GOOS: "linux", Family: entity.DistroDebian, ID: "ubuntu", VersionID: "24.04"}
	opts := buildOptimizationOptions(ubuntu, entity.PerformanceProfileUbuntuServer, nil, 0, 6)
	perf := optionByID(t, opts, "linux.performance")
	if !perf.Available || perf.Command != "envctl run performance" || !strings.Contains(perf.Title, "Ubuntu Server") {
		t.Fatalf("linux.performance = %+v", perf)
	}
	debloat := optionByID(t, opts, "linux.debloat")
	if !debloat.Available || debloat.Command != "envctl run performance --debloat-only" || !strings.Contains(debloat.Description, "6") {
		t.Fatalf("linux.debloat = %+v", debloat)
	}
	for _, o := range opts {
		if strings.HasPrefix(o.ID, "windows.") {
			t.Fatalf("Ubuntu catalog leaked windows option %q", o.ID)
		}
	}

	// Ubuntu below the manifest floor: both options appear but unavailable with reason.
	reason := errors.New("this host (ubuntu 22.04, family=debian) does not satisfy any performance profile; the declared minimum release is 24.04")
	old := buildOptimizationOptions(entity.PlatformInfo{GOOS: "linux", Family: entity.DistroDebian, ID: "ubuntu", VersionID: "22.04"}, "", reason, 0, 6)
	for _, id := range []string{"linux.performance", "linux.debloat"} {
		o := optionByID(t, old, id)
		if o.Available || o.UnavailableReason == "" || !strings.Contains(o.UnavailableReason, "24.04") {
			t.Fatalf("%s on ubuntu 22.04 = %+v, want unavailable with min-release reason", id, o)
		}
	}

	// CachyOS: performance available, apt debloat list unavailable.
	cachy := buildOptimizationOptions(entity.PlatformInfo{GOOS: "linux", Family: entity.DistroArch, ID: "cachyos", VersionID: "rolling"}, entity.PerformanceProfileCachyOS, nil, 0, 6)
	if p := optionByID(t, cachy, "linux.performance"); !p.Available || !strings.Contains(p.Title, "CachyOS") {
		t.Fatalf("cachyos performance = %+v", p)
	}
	if d := optionByID(t, cachy, "linux.debloat"); d.Available || d.UnavailableReason == "" {
		t.Fatalf("cachyos debloat = %+v, want unavailable with reason", d)
	}
}
