package usecase

import (
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
)

// kitMounts are the machine-specific mount points the kits document. Fstab
// entries with device UUIDs stay manual (UUIDs differ per machine): the audit
// reports presence, never formats, never writes.
var kitMounts = []string{"/mnt/games", "/mnt/ROMS", "/dados"}

// auditDesktopNetwork reports the kits' network/storage state. Every line is
// OK or INFO, never WARN/ERROR: daemons legitimately stop, USB disks unplug,
// and DHCP networks change. Real regressions (throttle bits, swappiness
// drift) live in auditDesktopTuning, which does warn.
func (uc *DoctorAuditUseCase) auditDesktopNetwork(snapshot entity.PerformanceSnapshot, addDiag func(entity.Diagnostic)) {
	platform := entity.DetectedPlatform()
	if uc.platform != nil {
		platform = uc.platform()
	}
	if platform.GOOS != "linux" || platform.Family != entity.DistroArch || platform.ID != "cachyos" {
		return
	}

	byPath := map[string]entity.MountPoint{}
	for _, m := range snapshot.Mounts {
		byPath[m.Path] = m
	}
	for _, path := range kitMounts {
		if m, ok := byPath[path]; ok {
			addDiag(entity.OK("Performance", "mount "+path, m.FSType+" ("+m.Opts+")"))
		} else {
			addDiag(entity.Info(
				"Performance",
				"mount "+path,
				"not mounted (register manually from the kit guide; envctl never formats or writes fstab UUIDs)",
			))
		}
	}

	reportService := func(name, hint string) {
		for _, svc := range snapshot.Services {
			if svc.Name != name {
				continue
			}
			if strings.TrimSpace(svc.Active) == "active" {
				addDiag(entity.OK("Performance", "service "+name, "active"))
			} else {
				addDiag(entity.Info("Performance", "service "+name, "not active ("+hint+")"))
			}
			return
		}
		addDiag(entity.Info("Performance", "service "+name, "state unavailable ("+hint+")"))
	}
	reportService("sshd", "enable with `envctl run desktop --with-rede`")
	reportService("chronyd", "desktop NTP; notebooks use timesyncd instead")
	reportService("avahi-daemon", "enable with `envctl run desktop --with-rede`")

	if snapshot.UfwEnabled {
		addDiag(entity.OK("Performance", "ufw", "enabled (additive rules; envctl never resets)"))
	} else {
		addDiag(entity.Info("Performance", "ufw", "not enabled (apply with `envctl run desktop --with-rede`)"))
	}

	rootBtrfs := false
	for _, m := range snapshot.Mounts {
		if m.Path == "/" && m.FSType == "btrfs" {
			rootBtrfs = true
		}
	}
	if !rootBtrfs {
		addDiag(entity.Info("Performance", "snapper", "root is not btrfs (ext4 hosts use no snapshots by design)"))
	} else if snapshot.SnapperRoot {
		addDiag(entity.OK("Performance", "snapper", "root config present"))
	} else {
		addDiag(entity.Info("Performance", "snapper", "no root config (one-time manual: `snapper -c root create-config /`)"))
	}
}
