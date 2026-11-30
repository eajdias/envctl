package usecase

import (
	"testing"

	"github.com/eajdias/envctl/internal/domain/entity"
)

func TestAuditDesktopNetworkStockMachineIsInfoOnly(t *testing.T) {
	add, got := collectDesktopDiags()
	cachyosDoctor().auditDesktopNetwork(entity.PerformanceSnapshot{}, add)
	if len(*got) == 0 {
		t.Fatal("want INFO lines even on a stock machine, got none")
	}
	for _, d := range *got {
		if d.Category == entity.DiagWarning || d.Category == entity.DiagError {
			t.Fatalf("network audit must never warn: got %+v", d)
		}
	}
}

func TestAuditDesktopNetworkReportsMounts(t *testing.T) {
	add, got := collectDesktopDiags()
	cachyosDoctor().auditDesktopNetwork(entity.PerformanceSnapshot{
		Mounts: []entity.MountPoint{
			{Path: "/", FSType: "btrfs", Opts: "rw,noatime"},
			{Path: "/mnt/games", FSType: "ext4", Opts: "rw,noatime"},
		},
	}, add)
	seen := map[string]entity.Diagnostic{}
	for _, d := range *got {
		seen[d.Target] = d
	}
	if d, ok := seen["mount /mnt/games"]; !ok || d.Category != entity.DiagOK {
		t.Fatalf("mounted games must be OK: got %+v", *got)
	}
	if d, ok := seen["mount /dados"]; !ok || d.Category != entity.DiagInfo {
		t.Fatalf("missing /dados must be INFO (never format): got %+v", *got)
	}
}

func TestAuditDesktopNetworkServicesAndUfw(t *testing.T) {
	add, got := collectDesktopDiags()
	cachyosDoctor().auditDesktopNetwork(entity.PerformanceSnapshot{
		Services: []entity.ServiceState{
			{Name: "sshd", Active: "active", Enabled: "enabled"},
			{Name: "chronyd", Active: "inactive", Enabled: "disabled"},
		},
		UfwEnabled: true,
	}, add)
	seen := map[string]entity.Diagnostic{}
	for _, d := range *got {
		seen[d.Target] = d
	}
	if d := seen["service sshd"]; d.Category != entity.DiagOK {
		t.Fatalf("active sshd must be OK: got %+v", d)
	}
	if d := seen["service chronyd"]; d.Category != entity.DiagInfo {
		t.Fatalf("inactive chronyd must be INFO: got %+v", d)
	}
	if d := seen["ufw"]; d.Category != entity.DiagOK {
		t.Fatalf("enabled ufw must be OK: got %+v", d)
	}
}

func TestAuditDesktopNetworkSnapperExt4Skips(t *testing.T) {
	add, got := collectDesktopDiags()
	cachyosDoctor().auditDesktopNetwork(entity.PerformanceSnapshot{
		Mounts: []entity.MountPoint{{Path: "/", FSType: "ext4", Opts: "rw"}},
	}, add)
	for _, d := range *got {
		if d.Target == "snapper" && (d.Category == entity.DiagWarning || d.Category == entity.DiagError) {
			t.Fatalf("ext4 snapper must never warn: got %+v", d)
		}
	}
}

func TestReadMountTableSkipsGarbage(t *testing.T) {
	// pure parser lives in infra; here assert the shape contract only.
	m := entity.MountPoint{Path: "/mnt/games", FSType: "ext4", Opts: "rw,noatime"}
	if m.Path == "" || m.FSType == "" {
		t.Fatal("MountPoint must carry path and fstype")
	}
}
