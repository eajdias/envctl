package entity

import (
	"fmt"
	"strings"
)

// DesktopProfile selects which hardware kit `run desktop` reproduces.
// The default is always the safe generic profile: explicit
// `--profile desktop-atual` (or notebook-baixa) is required before any
// privileged tuning is applied, so a fresh machine never converges to the
// DN7HVDC/B800 tuning by accident.
type DesktopProfile string

const (
	DesktopProfileAtual         DesktopProfile = "desktop-atual"
	DesktopProfileGenerico      DesktopProfile = "desktop-generico"
	DesktopProfileNotebookAlta  DesktopProfile = "notebook-alta"
	DesktopProfileNotebookBaixa DesktopProfile = "notebook-baixa"
	DesktopProfileWindowsDev    DesktopProfile = "windows-dev"
)

// ParseDesktopProfile validates a --profile flag value.
func ParseDesktopProfile(s string) (DesktopProfile, error) {
	switch DesktopProfile(strings.TrimSpace(s)) {
	case DesktopProfileAtual,
		DesktopProfileGenerico,
		DesktopProfileNotebookAlta,
		DesktopProfileNotebookBaixa,
		DesktopProfileWindowsDev:
		return DesktopProfile(strings.TrimSpace(s)), nil
	default:
		return "", fmt.Errorf("unknown desktop profile %q (valid: desktop-atual, desktop-generico, notebook-alta, notebook-baixa, windows-dev)", s)
	}
}

// DefaultDesktopProfile never returns a machine-specific tuning profile.
// CachyOS hosts get the generic (detect-and-skip) profile, Windows hosts
// get windows-dev, everything else gets the generic profile with INFO.
func DefaultDesktopProfile(platform PlatformInfo) DesktopProfile {
	if platform.GOOS == "windows" {
		return DesktopProfileWindowsDev
	}
	return DesktopProfileGenerico
}

// DesktopCategories carries the selective `--with-*` flags. Every category
// defaults to false: `run desktop` without flags only validates and reports,
// it never writes privileged state.
type DesktopCategories struct {
	Games          bool
	Dev            bool
	Performance    bool
	Media          bool
	Browser        bool
	Rede           bool
	Emuladores     bool
	Servicos       bool
	TuningArriscad bool
	AgentesComple  bool
	DryRun         bool
}

// HasAVX2FromFlags reports AVX2 support from a /proc/cpuinfo flags line.
// It is the pure, testable core of the hostHasAVX2 probe: callers read the
// file, this function decides. A wrong answer here installs SIGILL builds,
// so the match is an exact `avx2` token, never a substring.
func HasAVX2FromFlags(cpuinfo string) bool {
	for _, raw := range strings.Split(cpuinfo, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "flags") {
			continue
		}
		for _, flag := range strings.Fields(line) {
			if flag == "avx2" {
				return true
			}
		}
	}
	return false
}

// HasBattery reports whether any power-supply entry looks like a battery.
// The caller lists /sys/class/power_supply; names starting with BAT (BAT0,
// BAT1) count. Absent battery + Celeron B800 is the BD-PROCHOT signature.
func HasBattery(supplyNames []string) bool {
	for _, name := range supplyNames {
		if strings.HasPrefix(strings.TrimSpace(name), "BAT") {
			return true
		}
	}
	return false
}

// IsAMDGPU reports whether a DRM vendor string is AMD (0x1002).
// LACT/Polaris tuning is gated on this: Intel i915 (0x8086) skips it.
func IsAMDGPU(vendor string) bool {
	return strings.TrimSpace(vendor) == "0x1002"
}

// NotebookBaixaSignature reports whether the measured host matches the
// note-server B800 reality: no AVX2, no battery, Intel GPU, rotational disk.
// It is advisory (INFO), never a gate that forces tuning.
func NotebookBaixaSignature(avx2, battery, amdgpu, rotational bool) bool {
	return !avx2 && !battery && !amdgpu && rotational
}
