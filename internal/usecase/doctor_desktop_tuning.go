package usecase

import (
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
)

// auditDesktopTuning audits the two CachyOS kits' privileged tuning against
// the adopted-state gate: markers present mean the operator adopted desktop
// (or notebook) tuning, so drift warns; markers absent mean a stock machine,
// which reports INFO, never WARN. A green audit on a stock host must stay
// green — the tuning is opt-in per profile, not a default the audit imposes.
func (uc *DoctorAuditUseCase) auditDesktopTuning(snapshot entity.PerformanceSnapshot, addDiag func(entity.Diagnostic)) {
	platform := entity.DetectedPlatform()
	if uc.platform != nil {
		platform = uc.platform()
	}
	if platform.GOOS != "linux" || platform.Family != entity.DistroArch || platform.ID != "cachyos" {
		return
	}

	desktopAdopted := snapshot.UdevSwappinessOverride || snapshot.SysctlPerfConfPresent
	if !desktopAdopted {
		addDiag(entity.Info(
			"Performance",
			"desktop-tuning",
			"desktop tuning not applied (stock CachyOS zram/governor; adopt with `envctl run desktop --profile desktop-atual --with-performance`)",
		))
	} else {
		swappiness := ""
		for _, setting := range snapshot.Sysctls {
			if setting.Key == "vm.swappiness" {
				swappiness = setting.Live
			}
		}
		if strings.TrimSpace(swappiness) == "20" {
			addDiag(entity.OK("Performance", "desktop-tuning/swappiness", "vm.swappiness is 20 as declared"))
		} else {
			addDiag(entity.Warn(
				"Performance",
				"desktop-tuning/swappiness",
				"desktop tuning adopted but the kernel holds vm.swappiness="+swappiness+" (want 20): the zram-generator vendor rule returns 150 at boot without the udev override",
				"run `envctl run desktop --profile desktop-atual --with-performance` to re-apply the override",
			))
		}
		if snapshot.TmpfsTmp == "" {
			addDiag(entity.Warn(
				"Performance",
				"desktop-tuning/tmp",
				"desktop tuning adopted but /tmp is not a sized tmpfs (overflow risks OOM)",
				"run `envctl run desktop --profile desktop-atual --with-performance` to restore the fstab cap",
			))
		} else {
			addDiag(entity.OK("Performance", "desktop-tuning/tmp", "/tmp mount: "+snapshot.TmpfsTmp))
		}
	}

	if snapshot.BDProchotScriptPresent {
		switch snapshot.MSR {
		case "par":
			addDiag(entity.OK("Performance", "notebook-tuning/msr", "BD-PROCHOT off on all CPUs (unlocked)"))
		case "odd":
			addDiag(entity.Warn(
				"Performance",
				"notebook-tuning/msr",
				"BD-PROCHOT asserted (MSR 0x1FC odd: EC throttling to 800 MHz)",
				"check `journalctl -t disable-bd-prochot --since '30 min ago'`; the 30s monitor corrects isolated re-arms, repeated CORRECAO FALHOU means source/jack investigation",
			))
		default:
			addDiag(entity.Info(
				"Performance",
				"notebook-tuning/msr",
				"BD-PROCHOT unlock installed but MSR unreadable (needs sudo or msr module)",
			))
		}
	} else {
		addDiag(entity.Info(
			"Performance",
			"notebook-tuning",
			"notebook unlock not installed (only battery-less Celeron hosts need `run desktop --profile notebook-baixa --with-performance`)",
		))
	}
}
