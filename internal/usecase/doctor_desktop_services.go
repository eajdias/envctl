package usecase

import (
	"github.com/eajdias/envctl/internal/domain/entity"
)

// serviceUnits mirrors manifests/services.yaml unit names. The doctor never
// parses the manifest here: the audit must keep working even if a unit file
// was hand-written, so presence is detected from systemd/the filesystem.
var serviceUnits = []string{
	"ntfy.service",
	"nginx.service",
	"aria2.service",
	"qbittorrent-nox.service",
	"filebrowser.service",
	"uptime-kuma.service",
	"n8n.service",
	"changedetection.service",
}

func (uc *DoctorAuditUseCase) auditDesktopServices(snapshot entity.PerformanceSnapshot, addDiag func(entity.Diagnostic)) {
	platform := entity.DetectedPlatform()
	if uc.platform != nil {
		platform = uc.platform()
	}
	if platform.GOOS != "linux" || platform.Family != entity.DistroArch || platform.ID != "cachyos" {
		return
	}

	byName := map[string]entity.ServiceState{}
	for _, svc := range snapshot.Services {
		byName[svc.Name] = svc
	}
	adopted := false
	for _, unit := range serviceUnits {
		if st, ok := byName[unit]; ok && (st.Enabled != "" || st.Active != "") {
			adopted = true
			break
		}
	}
	if !adopted {
		addDiag(entity.Info(
			"Performance",
			"services",
			"headless services not installed (adopt with `envctl run services` on the notebook)",
		))
		return
	}
	for _, unit := range serviceUnits {
		st, ok := byName[unit]
		name := unit
		if !ok || st.Active == "" {
			addDiag(entity.Info("Performance", "service "+name, "state unknown"))
			continue
		}
		if st.Active == "active" {
			addDiag(entity.OK("Performance", "service "+name, "active"))
		} else {
			addDiag(entity.Warn(
				"Performance",
				"service "+name,
				"not active (enabled="+st.Enabled+")",
				"run `systemctl status "+name+"` then `sudo systemctl restart "+name+"`; journal: `journalctl -u "+name+" -n 50`",
			))
		}
	}
}
