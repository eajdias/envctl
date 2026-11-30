package usecase

import (
	"os"
	"os/user"
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
)

func (uc *DoctorAuditUseCase) auditDesktopApps(addDiag func(entity.Diagnostic)) {
	platform := entity.DetectedPlatform()
	if uc.platform != nil {
		platform = uc.platform()
	}
	if platform.GOOS != "linux" || platform.Family != entity.DistroArch || platform.ID != "cachyos" {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	flagsPath := home + "/.config/brave-origin-flags.conf"
	data, err := os.ReadFile(flagsPath)
	if err != nil {
		addDiag(entity.Info("Performance", "browser/flags", "brave-origin-flags.conf absent (seed with `envctl run shell`)"))
	} else if strings.Contains(string(data), "--ozone-platform=x11") && strings.Contains(string(data), "VaapiVideoDecoder") {
		addDiag(entity.OK("Performance", "browser/flags", "Brave Origin flags: XWayland workaround + VA-API"))
	} else {
		addDiag(entity.Info("Performance", "browser/flags", "brave-origin-flags.conf present but edited (user tuning wins)"))
	}

	mimePath := home + "/.config/mimeapps.list"
	mime, mimeErr := os.ReadFile(mimePath)
	if mimeErr != nil {
		addDiag(entity.Info("Performance", "media/mimeapps", "mimeapps.list absent (seed with `envctl run desktop --with-media`)"))
	} else if strings.Contains(string(mime), "vlc.desktop") {
		addDiag(entity.OK("Performance", "media/mimeapps", "VLC handles video MIME types"))
	} else {
		addDiag(entity.Info("Performance", "media/mimeapps", "VLC not the video default (set once with xdg-mime or KDE Settings)"))
	}

	shell := ""
	if u, uerr := user.Current(); uerr == nil && u != nil {
		if data, derr := os.ReadFile("/etc/passwd"); derr == nil {
			shell = loginShellForUser(u.Username, string(data))
		}
	}
	switch {
	case isFishShell(shell):
		addDiag(entity.OK("Performance", "shell/login", "login shell is fish (kit decision 3)"))
	case shell == "":
		addDiag(entity.Info("Performance", "shell/login", "login shell unknown (getent failed)"))
	default:
		addDiag(entity.Info("Performance", "shell/login", "login shell is "+shell+" (kit wants fish: run `chsh -s /usr/bin/fish` once, then relogin)"))
	}
}

// isFishShell accepts both hardlink paths (/usr/bin/fish and /bin/fish are
// the same file on Arch; getent may report either).
func isFishShell(shell string) bool {
	return shell == "/usr/bin/fish" || shell == "/bin/fish"
}

// loginShellForUser extracts the login shell from passwd-format data. Pure
// so the fish-vs-bash audit is unit-testable without touching /etc/passwd.
func loginShellForUser(username, passwdData string) string {
	for _, line := range strings.Split(passwdData, "\n") {
		fields := strings.Split(strings.TrimSpace(line), ":")
		if len(fields) == 7 && fields[0] == username {
			return fields[6]
		}
	}
	return ""
}
