package usecase

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/executil"
	"github.com/eajdias/envctl/internal/infra/filesystem"
)

// Desktop browser/media/devshell paths.
const (
	desktopBravePoliciesJSON = `{"BraveWalletDisabled":true,"BraveRewardsDisabled":false,"BraveAdsEnabled":false,"WebDiscoveryEnabled":false,"MetricsReportingEnabled":false,"SearchSuggestEnabled":false,"BackgroundModeEnabled":false,"HardwareAccelerationModeEnabled":true,"DefaultBrowserSettingEnabled":false,"SmartScreenEnabled":true,"ComponentUpdatesEnabled":true}`
	desktopBraveOrigin       = "brave-origin.desktop"
)

// DesktopAppsOptions carries the selective flags. Browser policies need
// root; xdg-mime and fisher are user-level and fail soft headless/offline.
type DesktopAppsOptions struct {
	Profile entity.DesktopProfile
	Browser bool
	Media   bool
	Dev     bool
	DryRun  bool
}

// DesktopAppsResult reports the browser/media/devshell pass.
type DesktopAppsResult struct {
	Applied []string
	Skipped []string
}

// ProvisionDesktopAppsUseCase applies the kits' browser, media defaults and
// fish plugin layer. Everything is idempotent and headless-safe: GUI sandbox
// steps are skipped with INFO when there is no display, network steps fail
// soft, and the login shell is never changed automatically (chsh needs a
// relogin and stays a documented manual step).
type ProvisionDesktopAppsUseCase struct {
	fsManager *filesystem.FileSystemManager
	logger    repository.Logger
}

func NewProvisionDesktopAppsUseCase(fsManager *filesystem.FileSystemManager, logger repository.Logger) *ProvisionDesktopAppsUseCase {
	return &ProvisionDesktopAppsUseCase{fsManager: fsManager, logger: logger}
}

func (uc *ProvisionDesktopAppsUseCase) note(res *DesktopAppsResult, detail string) {
	uc.logger.Info(detail)
	res.Skipped = append(res.Skipped, detail)
}

// Provision runs the selected browser/media/dev categories.
func (uc *ProvisionDesktopAppsUseCase) Provision(ctx context.Context, opts DesktopAppsOptions) (*DesktopAppsResult, error) {
	res := &DesktopAppsResult{}
	if opts.Browser {
		uc.provisionBravePolicies(ctx, opts, res)
		uc.provisionBraveDefault(ctx, opts, res)
	}
	if opts.Media {
		uc.provisionMimeDefaults(ctx, opts, res)
	}
	if opts.Dev {
		uc.provisionFisher(ctx, opts, res)
	}
	return res, nil
}

func bravePolicyDirs() []string {
	return []string{
		"/etc/brave/policies/managed",
		"/etc/brave-origin/policies/managed",
		"/etc/chromium/policies/managed",
	}
}

func (uc *ProvisionDesktopAppsUseCase) provisionBravePolicies(ctx context.Context, opts DesktopAppsOptions, res *DesktopAppsResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would write Brave debloat policies (3 managed dirs)")
		return
	}
	ok := true
	for _, dir := range bravePolicyDirs() {
		if err := executil.RunPrivileged(ctx, "mkdir", "-p", dir); err != nil {
			uc.logger.Warn("cannot create %s: %v", dir, err)
			ok = false
			continue
		}
		if err := executil.RunPrivileged(ctx, "bash", "-c",
			fmt.Sprintf("printf '%s' > %s/00-cachyos.json.envctl-tmp && mv %s/00-cachyos.json.envctl-tmp %s/00-cachyos.json",
				escapePercent(desktopBravePoliciesJSON), dir, dir, dir)); err != nil {
			uc.logger.Warn("cannot write brave policy in %s: %v", dir, err)
			ok = false
		}
	}
	if !ok {
		res.Skipped = append(res.Skipped, "Brave policies incomplete (no sudo?)")
		return
	}
	res.Applied = append(res.Applied, "Brave policies ensured (wallet/ads/telemetry off, Widevine updates on)")
}

// hasDisplay reports a GUI session for xdg-settings/xdg-mime default-browser
// writes. Headless servers skip those steps with INFO: mimeapps.list edits
// still apply (they are plain files), only the default-browser query needs DBus.
func hasDisplay() bool {
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("XDG_CURRENT_DESKTOP") != ""
}

func (uc *ProvisionDesktopAppsUseCase) provisionBraveDefault(ctx context.Context, opts DesktopAppsOptions, res *DesktopAppsResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would set Brave Origin as default browser")
		return
	}
	if !hasDisplay() {
		uc.note(res, "headless session: default-browser left untouched (set once in a GUI session)")
		return
	}
	if out, err := exec.Command("xdg-settings", "get", "default-web-browser").Output(); err == nil {
		if strings.TrimSpace(string(out)) == desktopBraveOrigin {
			uc.note(res, "Brave Origin already the default browser")
			return
		}
	}
	if err := exec.Command("xdg-settings", "set", "default-web-browser", desktopBraveOrigin).Run(); err != nil {
		uc.note(res, "xdg-settings failed (no DBus session); set Brave default once in KDE Settings")
		return
	}
	res.Applied = append(res.Applied, "Brave Origin set as default browser")
}

func mimeDefaults() [][2]string {
	return [][2]string{
		{"video/mp4", "vlc.desktop"},
		{"video/x-matroska", "vlc.desktop"},
		{"video/avi", "vlc.desktop"},
		{"audio/mpeg", "org.strawberrymusicplayer.strawberry.desktop"},
		{"audio/flac", "org.strawberrymusicplayer.strawberry.desktop"},
		{"audio/wav", "org.strawberrymusicplayer.strawberry.desktop"},
		{"audio/mp4", "org.strawberrymusicplayer.strawberry.desktop"},
		{"image/png", "org.kde.gwenview.desktop"},
		{"image/jpeg", "org.kde.gwenview.desktop"},
		{"image/gif", "org.kde.gwenview.desktop"},
		{"image/webp", "org.kde.gwenview.desktop"},
		{"image/bmp", "org.kde.gwenview.desktop"},
		{"image/tiff", "org.kde.gwenview.desktop"},
	}
}

func (uc *ProvisionDesktopAppsUseCase) provisionMimeDefaults(ctx context.Context, opts DesktopAppsOptions, res *DesktopAppsResult) {
	_ = ctx
	if opts.DryRun {
		res.Applied = append(res.Applied, "would set xdg-mime defaults (vlc/strawberry/gwenview)")
		return
	}
	if _, err := exec.LookPath("xdg-mime"); err != nil {
		uc.note(res, "xdg-mime absent; mime defaults skipped")
		return
	}
	applied := 0
	for _, pair := range mimeDefaults() {
		if err := exec.Command("xdg-mime", "default", pair[1], pair[0]).Run(); err == nil {
			applied++
		}
	}
	if applied == 0 {
		uc.note(res, "xdg-mime defaults failed (headless or missing .desktop files)")
		return
	}
	res.Applied = append(res.Applied, "xdg-mime defaults set (vlc/strawberry/gwenview)")
}

func (uc *ProvisionDesktopAppsUseCase) provisionFisher(ctx context.Context, opts DesktopAppsOptions, res *DesktopAppsResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would install fisher + fzf.fish (soft-fail offline)")
		return
	}
	if _, err := exec.LookPath("fish"); err != nil {
		uc.note(res, "fish absent; fisher skipped")
		return
	}
	cmd := exec.CommandContext(ctx, "fish", "-c", "curl -sL https://raw.githubusercontent.com/jorgebucaran/fisher/main/functions/fisher.fish | source; and fisher install jorgebucaran/fisher PatrickF1/fzf.fish 2>/dev/null; or true")
	if out, err := cmd.CombinedOutput(); err != nil {
		uc.logger.Warn("fisher install failed (offline?): %s", strings.TrimSpace(string(out)))
		uc.note(res, "fisher install failed soft (offline?); rerun with network")
		return
	}
	res.Applied = append(res.Applied, "fisher + fzf.fish ensured")
}
