package usecase

import (
	"testing"

	"github.com/eajdias/envctl/internal/domain/entity"
)

func cachyosDoctor() *DoctorAuditUseCase {
	return &DoctorAuditUseCase{platform: func() entity.PlatformInfo {
		return entity.PlatformInfo{GOOS: "linux", Family: entity.DistroArch, ID: "cachyos"}
	}}
}

func collectDesktopDiags() (func(entity.Diagnostic), *[]entity.Diagnostic) {
	var got []entity.Diagnostic
	return func(d entity.Diagnostic) { got = append(got, d) }, &got
}

func TestAuditDesktopTuningStockMachineIsInfoOnly(t *testing.T) {
	add, got := collectDesktopDiags()
	cachyosDoctor().auditDesktopTuning(entity.PerformanceSnapshot{}, add)
	for _, d := range *got {
		if d.Category == entity.DiagWarning || d.Category == entity.DiagError {
			t.Fatalf("stock machine must never warn: got %+v", d)
		}
	}
	if len(*got) != 2 {
		t.Fatalf("stock machine: want 2 INFO lines (desktop + notebook), got %+v", *got)
	}
}

func TestAuditDesktopTuningAdoptedEnforcesSwappiness(t *testing.T) {
	add, got := collectDesktopDiags()
	cachyosDoctor().auditDesktopTuning(entity.PerformanceSnapshot{
		UdevSwappinessOverride: true,
		Sysctls:                []entity.SysctlAssignment{{Key: "vm.swappiness", Boot: "20", Live: "150"}},
		TmpfsTmp:               "8G tmpfs",
	}, add)
	warns := 0
	for _, d := range *got {
		if d.Category == entity.DiagWarning {
			warns++
		}
	}
	if warns != 1 {
		t.Fatalf("adopted tuning with live 150: want 1 WARN (swappiness), got %+v", *got)
	}
}

func TestAuditDesktopTuningAdoptedGreenWhenConverged(t *testing.T) {
	add, got := collectDesktopDiags()
	cachyosDoctor().auditDesktopTuning(entity.PerformanceSnapshot{
		UdevSwappinessOverride: true,
		Sysctls:                []entity.SysctlAssignment{{Key: "vm.swappiness", Boot: "20", Live: "20"}},
		TmpfsTmp:               "8G tmpfs",
	}, add)
	for _, d := range *got {
		if d.Target == "desktop-tuning/swappiness" && d.Category != entity.DiagOK {
			t.Fatalf("converged tuning must be OK: got %+v", d)
		}
		if d.Target == "desktop-tuning/tmp" && d.Category != entity.DiagOK {
			t.Fatalf("sized /tmp must be OK: got %+v", d)
		}
	}
}

func TestAuditDesktopTuningNotebookMSROddWarns(t *testing.T) {
	add, got := collectDesktopDiags()
	cachyosDoctor().auditDesktopTuning(entity.PerformanceSnapshot{
		BDProchotScriptPresent: true,
		MSR:                    "odd",
	}, add)
	found := false
	for _, d := range *got {
		if d.Target == "notebook-tuning/msr" && d.Category == entity.DiagWarning {
			found = true
		}
	}
	if !found {
		t.Fatalf("MSR odd with unlock installed must WARN: got %+v", *got)
	}
}

func TestAuditDesktopTuningSkipsNonCachyOS(t *testing.T) {
	uc := &DoctorAuditUseCase{platform: func() entity.PlatformInfo {
		return entity.PlatformInfo{GOOS: "linux", Family: entity.DistroDebian, ID: "ubuntu", VersionID: "24.04"}
	}}
	add, got := collectDesktopDiags()
	uc.auditDesktopTuning(entity.PerformanceSnapshot{
		UdevSwappinessOverride: true,
		Sysctls:                []entity.SysctlAssignment{{Key: "vm.swappiness", Boot: "20", Live: "150"}},
	}, add)
	if len(*got) != 0 {
		t.Fatalf("non-CachyOS host: want no lines, got %+v", *got)
	}
}
