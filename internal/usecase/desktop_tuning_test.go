package usecase

import (
	"strings"
	"testing"
)

func TestZRAMSizeForMemCapsAt12G(t *testing.T) {
	if got := zramSizeForMem(24 * 1024); got != 12288 {
		t.Fatalf("24G RAM: zram size = %d, want 12288", got)
	}
	if got := zramSizeForMem(8 * 1024); got != 4096 {
		t.Fatalf("8G RAM: zram size = %d, want 4096 (half of RAM)", got)
	}
	if got := zramSizeForMem(0); got != 0 {
		t.Fatalf("0 RAM: zram size = %d, want 0", got)
	}
}

func TestTmpfsSizeForMemNeverEatsTheMachine(t *testing.T) {
	if got := tmpfsSizeForMem(24*1024, false); got != 8192 {
		t.Fatalf("24G desktop: /tmp cap = %d, want 8192 (kit value)", got)
	}
	// 8G notebook: 8G cap would be half the machine. 25% = 2G.
	if got := tmpfsSizeForMem(8*1024, true); got != 2048 {
		t.Fatalf("8G notebook: /tmp cap = %d, want 2048", got)
	}
}

func TestMakeflagsForCPUNeverZero(t *testing.T) {
	if got := makeflagsForCPU(8); got != 8 {
		t.Fatalf("8 CPUs: -j%d, want -j8 (kit value)", got)
	}
	if got := makeflagsForCPU(2); got != 2 {
		t.Fatalf("2 CPUs: -j%d, want -j2 (N, never N+1 on a Celeron)", got)
	}
	if got := makeflagsForCPU(0); got != 1 {
		t.Fatalf("0 CPUs: -j%d, want -j1", got)
	}
}

func TestCcacheSizeScalesDownOnNotebookOrTightDisk(t *testing.T) {
	if got := ccacheSizeForProfile("desktop-atual", 500*1024*1024*1024); got != "20G" {
		t.Fatalf("desktop with room: ccache %q, want 20G", got)
	}
	if got := ccacheSizeForProfile("notebook-baixa", 500*1024*1024*1024); got != "5G" {
		t.Fatalf("notebook-baixa: ccache %q, want 5G (250G HDD)", got)
	}
	if got := ccacheSizeForProfile("desktop-atual", 10*1024*1024*1024); got != "5G" {
		t.Fatalf("tight disk: ccache %q, want 5G (20G would fill it)", got)
	}
}

func TestZRAMUdevOverrideSwapsOnly150(t *testing.T) {
	vendor := "ACTION==\"x\", SYSCTL{vm.swappiness}=\"150\", GOTO=\"end\"\n"
	merged, changed := zramUdevOverride(vendor)
	if !changed {
		t.Fatal("vendor rule with 150: changed = false, want true")
	}
	if strings.Contains(merged, `"150"`) || !strings.Contains(merged, `SYSCTL{vm.swappiness}="20"`) {
		t.Fatalf("override wrong: %q", merged)
	}
	if _, changed := zramUdevOverride("no swappiness here\n"); changed {
		t.Fatal("rule without 150: changed = true, want false (leave newer vendor rules alone)")
	}
}

func TestMergeFstabTmpfsNeverRewritesExisting(t *testing.T) {
	line := fstabTmpfsLine(8192)
	merged := mergeFstabTmpfs([]byte("UUID=x / ext4 defaults 0 1\n"), line)
	if !strings.Contains(string(merged), "/tmp") {
		t.Fatal("fstab without /tmp: entry not appended")
	}
	withTmp := []byte("UUID=x / ext4 defaults 0 1\ntmpfs /tmp tmpfs defaults,size=2G 0 0\n")
	if out := mergeFstabTmpfs(withTmp, line); string(out) != string(withTmp) {
		t.Fatalf("existing /tmp line was rewritten: %q", string(out))
	}
}

func TestWantedLimineParamsGateRiskyFlags(t *testing.T) {
	safe := wantedLimineParams(false)
	for _, risky := range []string{"mitigations=off", "amdgpu.ppfeaturemask=0xffffffff"} {
		for _, p := range safe {
			if p == risky {
				t.Fatalf("safe params contain %q without --with-tuning-arriscado", risky)
			}
		}
	}
	risky := wantedLimineParams(true)
	found := 0
	for _, p := range risky {
		if p == "mitigations=off" || p == "amdgpu.ppfeaturemask=0xffffffff" {
			found++
		}
	}
	if found != 2 {
		t.Fatalf("arriscado params missing risky flags: %q", risky)
	}
	if len(risky) != len(safe)+2 {
		t.Fatalf("arriscado adds more than the 2 gated flags: %q vs %q", risky, safe)
	}
}

func TestDesktopZRAMConfUsesLz4AndCap(t *testing.T) {
	conf := desktopZRAMConf(24 * 1024)
	if !strings.Contains(conf, "lz4") {
		t.Fatalf("zram conf must use lz4 (low CPU on Sandy Bridge):\n%s", conf)
	}
	if !strings.Contains(conf, "12288") {
		t.Fatalf("zram conf must cap 12G:\n%s", conf)
	}
}

func TestBDProchotUnitsHaveInstallWantedBy(t *testing.T) {
	for name, content := range map[string]string{
		"service": bdProchotService(),
		"resume":  bdProchotResumeService(),
		"timer":   bdProchotMonitorTimer(),
	} {
		if !strings.Contains(content, "WantedBy=") {
			t.Fatalf("%s unit lacks [Install] WantedBy (enable would fail):\n%s", name, content)
		}
	}
	if !strings.Contains(bdProchotMonitorTimer(), "OnUnitActiveSec=30s") {
		t.Fatal("monitor timer must fire every 30s (kit protocol, EC was quiet 120s)")
	}
	if !strings.Contains(bdProchotScript(), "16#$cur & 1") {
		t.Fatal("unlock script must test bit0 idempotently (only write when odd)")
	}
}
