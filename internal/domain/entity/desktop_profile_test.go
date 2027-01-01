package entity

import "testing"

func TestParseDesktopProfile(t *testing.T) {
	for _, valid := range []string{"desktop-atual", "desktop-generico", "notebook-alta", "notebook-baixa", "windows-dev"} {
		if _, err := ParseDesktopProfile(valid); err != nil {
			t.Fatalf("ParseDesktopProfile(%q) = %v, want nil", valid, err)
		}
	}
	if _, err := ParseDesktopProfile("desktop"); err == nil {
		t.Fatal("ParseDesktopProfile(desktop) = nil, want error")
	}
	if _, err := ParseDesktopProfile(""); err == nil {
		t.Fatal("ParseDesktopProfile(empty) = nil, want error")
	}
}

func TestDefaultDesktopProfileIsNeverMachineSpecific(t *testing.T) {
	cachyos := PlatformInfo{GOOS: "linux", Family: DistroArch, ID: "cachyos"}
	if got := DefaultDesktopProfile(cachyos); got != DesktopProfileGenerico {
		t.Fatalf("DefaultDesktopProfile(cachyos) = %q, want desktop-generico (never desktop-atual without explicit flag)", got)
	}
	windows := PlatformInfo{GOOS: "windows", Family: "windows"}
	if got := DefaultDesktopProfile(windows); got != DesktopProfileWindowsDev {
		t.Fatalf("DefaultDesktopProfile(windows) = %q, want windows-dev", got)
	}
}

func TestHasAVX2FromFlagsRequiresExactToken(t *testing.T) {
	withAVX2 := "flags\t\t: fpu avx avx2 sse4_1\n"
	if !HasAVX2FromFlags(withAVX2) {
		t.Fatal("HasAVX2FromFlags with avx2 = false, want true")
	}
	// avx alone must not match: installing _v3 builds on a B800/i7-2600
	// produces SIGILL.
	withoutAVX2 := "flags\t\t: fpu avx sse4_1 sse4_2\n"
	if HasAVX2FromFlags(withoutAVX2) {
		t.Fatal("HasAVX2FromFlags without avx2 = true, want false (avx != avx2)")
	}
	if HasAVX2FromFlags("") {
		t.Fatal("HasAVX2FromFlags(empty) = true, want false")
	}
}

func TestHasBatteryMatchesBATPrefix(t *testing.T) {
	if !HasBattery([]string{"AC0", "BAT0"}) {
		t.Fatal("HasBattery with BAT0 = false, want true")
	}
	if HasBattery([]string{"AC0"}) {
		t.Fatal("HasBattery without BAT = true, want false (note-server has no battery)")
	}
	if HasBattery(nil) {
		t.Fatal("HasBattery(nil) = true, want false")
	}
}

func TestIsAMDGPU(t *testing.T) {
	if !IsAMDGPU("0x1002") {
		t.Fatal("IsAMDGPU(0x1002) = false, want true")
	}
	if IsAMDGPU("0x8086") {
		t.Fatal("IsAMDGPU(0x8086 i915) = true, want false (notebook skips LACT)")
	}
}

func TestNotebookBaixaSignature(t *testing.T) {
	// B800 reality: no AVX2, no battery, Intel i915, rotational HDD.
	if !NotebookBaixaSignature(false, false, false, true) {
		t.Fatal("NotebookBaixaSignature(B800) = false, want true")
	}
	// DN7HVDC desktop: AVX (not AVX2) but AMD + SSD + battery-absent desktop
	// is not the notebook signature (desktop has no BAT either, but AMD+SSD).
	if NotebookBaixaSignature(false, false, true, false) {
		t.Fatal("NotebookBaixaSignature(desktop RX580/SSD) = true, want false")
	}
}
