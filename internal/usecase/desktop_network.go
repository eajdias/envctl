package usecase

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/executil"
	"github.com/eajdias/envctl/internal/infra/filesystem"
)

// Desktop network/storage paths. Privileged files go through `sudo -n` after
// an interactive `sudo -v`; user content never touches them.
const (
	desktopChronyPath      = "/etc/chrony.conf"
	desktopSSHDDir         = "/etc/ssh/sshd_config.d"
	desktopLogindOverride  = "/etc/systemd/logind.conf.d/99-server.conf"
	desktopNSSwitchPath    = "/etc/nsswitch.conf"
	desktopSmartdConf      = "/etc/smartd.conf"
	desktopSmartdBackup    = "/etc/smartd.conf.bak-envctl"
	desktopHdparmIdleBin   = "/usr/local/bin/hdparm-idle.sh"
	desktopHdparmIdleSvc   = "/etc/systemd/system/hdparm-idle.service"
	desktopHdparmIdleTimer = "/etc/systemd/system/hdparm-idle.timer"
)

// DesktopRedeOptions carries the profile gate. Notebook and desktop diverge
// on purpose: key-only SSH + chrony + Cloudflare on the desktop, password SSH
// + timesyncd + DHCP on the notebook. The files differ so one profile can
// never downgrade the other.
type DesktopRedeOptions struct {
	Profile  entity.DesktopProfile
	DryRun   bool
	Umbrella bool
}

// DesktopRedeResult reports what the network/storage pass changed.
type DesktopRedeResult struct {
	Applied        []string
	Skipped        []string
	RebootRequired bool
}

// ProvisionDesktopRedeUseCase applies the kits' network, SSH, storage and
// maintenance state. Destructive operations (ufw reset, fstab writes with
// UUIDs, formatting) are deliberately absent: fstab entries with device UUIDs
// are machine-specific and stay manual + doctor INFO; only mount-point
// directories are ensured. ufw is additive-only, never reset.
type ProvisionDesktopRedeUseCase struct {
	fsManager *filesystem.FileSystemManager
	logger    repository.Logger
}

func NewProvisionDesktopRedeUseCase(fsManager *filesystem.FileSystemManager, logger repository.Logger) *ProvisionDesktopRedeUseCase {
	return &ProvisionDesktopRedeUseCase{fsManager: fsManager, logger: logger}
}

func (uc *ProvisionDesktopRedeUseCase) note(res *DesktopRedeResult, detail string) {
	uc.logger.Info(detail)
	res.Skipped = append(res.Skipped, detail)
}

// Provision applies the profile's network/storage steps in dependency order.
func (uc *ProvisionDesktopRedeUseCase) Provision(ctx context.Context, opts DesktopRedeOptions) (*DesktopRedeResult, error) {
	res := &DesktopRedeResult{}
	notebook := opts.Profile == entity.DesktopProfileNotebookBaixa || opts.Profile == entity.DesktopProfileNotebookAlta

	uc.ensureMountDirs(opts, res)
	if notebook {
		uc.provisionLogindIgnore(ctx, opts, res)
		uc.provisionTimesyncd(ctx, opts, res)
		uc.provisionSSHNotebook(ctx, opts, res)
		uc.provisionUFWBase(ctx, opts, res)
		uc.provisionSmartdNotebook(ctx, opts, res)
		uc.provisionHdparmIdle(ctx, opts, res)
		uc.provisionSnapperSkip(opts, res)
	} else {
		uc.provisionChrony(ctx, opts, res)
		uc.provisionSSHDesktop(ctx, opts, res)
		uc.provisionUFWBase(ctx, opts, res)
		uc.provisionAvahi(ctx, opts, res)
		uc.provisionNSSwitch(ctx, opts, res)
		uc.provisionSnapper(ctx, opts, res)
	}
	return res, nil
}

func desktopChronyConf() string {
	return `server time.cloudflare.com iburst
server a.st1.ntp.br iburst
driftfile /var/lib/chrony/drift
makestep 1.0 3
rtcsync
`
}

func desktopSSHDKeyOnly(user string) string {
	return fmt.Sprintf(`PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
PermitEmptyPasswords no
PermitRootLogin no
AllowUsers %s
UseDNS no
MaxAuthTries 3
LoginGraceTime 30
ClientAliveInterval 60
ClientAliveCountMax 3
`, user)
}

func notebookSSHPassword() string {
	return `PasswordAuthentication yes
PubkeyAuthentication yes
PermitRootLogin no
`
}

func desktopLogindIgnore() string {
	return `[Login]
HandleLidSwitch=ignore
HandleLidSwitchExternalPower=ignore
HandleLidSwitchDocked=ignore
`
}

// mergeNSSwitch ensures the hosts line carries mdns_minimal [NOTFOUND=return]
// (Steam Link/Remote Play, consoles, KDE Connect, DIAL). Any other hosts line
// is preserved byte-for-byte; only the mdns tokens are inserted after
// `mymachines` when missing. A file without a hosts line is left untouched.
func mergeNSSwitch(data string) (string, bool) {
	lines := strings.Split(data, "\n")
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "hosts:") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.Contains(line, "mdns_minimal") {
			continue
		}
		idx := strings.Index(line, "mymachines")
		if idx < 0 {
			continue
		}
		insert := idx + len("mymachines")
		lines[i] = line[:insert] + " mdns_minimal [NOTFOUND=return]" + line[insert:]
		changed = true
	}
	if !changed {
		return data, false
	}
	return strings.Join(lines, "\n"), true
}

func hdparmIdleScript(device string) string {
	return fmt.Sprintf(`#!/usr/bin/env bash
# Puts %s in STANDBY after 1h without I/O (bridge ASM1051E ignores ATA -S).
# State in /run (tmpfs, resets at boot). Installed by envctl run desktop.
set -u
DEV="%s"
STATE=/run/hdparm-idle.state
IDLE_SECS=3600
read_io() { awk -v d="$(basename "$DEV")" '$3==d {print $6+$10}' /proc/diskstats; }
now=$(date +%%s)
cur=$(read_io)
if [ -f "$STATE" ]; then
  read -r last_t last_io < "$STATE" 2>/dev/null || { last_t=$now; last_io=$cur; }
else
  last_t=$now; last_io=$cur
fi
if [ "$cur" != "$last_io" ]; then
  printf '%%s %%s\n' "$now" "$cur" > "$STATE"
  exit 0
fi
if [ $((now - last_t)) -ge $IDLE_SECS ]; then
  /usr/sbin/hdparm -y "$DEV" >/dev/null 2>&1 && printf '%%s %%s\n' "$now" "$(read_io)" > "$STATE"
fi
`, device, device)
}

func hdparmIdleService() string {
	return `[Unit]
Description=Standby external disk after 1h without I/O
After=multi-user.target

[Service]
Type=oneshot
ExecStart=/usr/local/bin/hdparm-idle.sh
`
}

func hdparmIdleTimer() string {
	return `[Unit]
Description=Check external disk idleness every 15 minutes

[Timer]
OnBootSec=15min
OnUnitActiveSec=15min
AccuracySec=1min
Unit=hdparm-idle.service

[Install]
WantedBy=timers.target
`
}

func (uc *ProvisionDesktopRedeUseCase) writePrivileged(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult, path, content, label string) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would write "+label+" ("+path+")")
		return
	}
	if current, err := os.ReadFile(path); err == nil && string(current) == content {
		uc.note(res, label+" already correct")
		return
	}
	if err := executil.RunPrivileged(ctx, "cp", "-a", path, path+".envctl-bak"); err != nil {
		uc.logger.Warn("cannot back up %s (may be new): %v", path, err)
	}
	if err := executil.RunPrivileged(ctx, "bash", "-c",
		fmt.Sprintf("printf '%s' > %s.envctl-tmp && mv %s.envctl-tmp %s", escapePercent(content), path, path, path)); err != nil {
		uc.logger.Warn("cannot write %s: %v", path, err)
		res.Skipped = append(res.Skipped, label+" write failed (no sudo?)")
		return
	}
	res.Applied = append(res.Applied, label)
}

// ensureMountDirs creates the kits' mount points. Creating directories never
// formats anything: fstab entries with device UUIDs stay manual + doctor INFO.
func (uc *ProvisionDesktopRedeUseCase) ensureMountDirs(opts DesktopRedeOptions, res *DesktopRedeResult) {
	for _, dir := range []string{"/mnt/games", "/mnt/ROMS", "/dados"} {
		if opts.DryRun {
			res.Applied = append(res.Applied, "would ensure mount dir "+dir)
			continue
		}
		if err := os.MkdirAll(dir, 0o750); err != nil {
			uc.note(res, "mount dir "+dir+" not creatable (no privilege?)")
			continue
		}
		res.Applied = append(res.Applied, "mount dir "+dir+" present")
	}
}

func (uc *ProvisionDesktopRedeUseCase) provisionChrony(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult) {
	uc.writePrivileged(ctx, opts, res, desktopChronyPath, desktopChronyConf(), "chrony Cloudflare + ntp.br")
	if opts.DryRun {
		return
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "disable", "--now", "systemd-timesyncd"); err != nil {
		uc.note(res, "systemd-timesyncd disable failed; chrony may conflict")
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "enable", "--now", "chronyd"); err != nil {
		uc.note(res, "chronyd enable failed")
	}
}

func (uc *ProvisionDesktopRedeUseCase) provisionTimesyncd(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would keep systemd-timesyncd (notebook default, no chrony)")
		return
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "enable", "--now", "systemd-timesyncd"); err != nil {
		uc.note(res, "systemd-timesyncd enable failed")
		return
	}
	uc.note(res, "timesyncd kept (notebook default; chrony would conflict)")
}

func sshdUser() string {
	if user := os.Getenv("SUDO_USER"); user != "" {
		return user
	}
	if user := os.Getenv("USER"); user != "" {
		return user
	}
	return "noteserver"
}

func (uc *ProvisionDesktopRedeUseCase) provisionSSHDesktop(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult) {
	uc.writePrivileged(ctx, opts, res, desktopSSHDDir+"/99-cachyos.conf", desktopSSHDKeyOnly(sshdUser()), "sshd key-only (AllowUsers scoped)")
	if opts.DryRun {
		return
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "enable", "--now", "sshd"); err != nil {
		uc.note(res, "sshd enable failed")
	}
}

func (uc *ProvisionDesktopRedeUseCase) provisionSSHNotebook(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult) {
	uc.writePrivileged(ctx, opts, res, desktopSSHDDir+"/99-notebook.conf", notebookSSHPassword(), "sshd notebook (Password yes + Root no)")
	if opts.DryRun {
		return
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "enable", "--now", "sshd"); err != nil {
		uc.note(res, "sshd enable failed")
	}
}

func (uc *ProvisionDesktopRedeUseCase) provisionUFWBase(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would ensure ufw enabled with deny-incoming/allow-outgoing + SSH from LAN only (additive, never reset)")
		return
	}
	// Additive only: `ufw --force reset` would drop tailnet/SSH rules and lock
	// out a remote session. Rules below are idempotent (ufw skips duplicates).
	ufwFailed := false
	for _, args := range [][]string{
		{"ufw", "default", "deny", "incoming"},
		{"ufw", "default", "allow", "outgoing"},
		{"ufw", "allow", "from", "192.168.0.0/16", "to", "any", "port", "22", "proto", "tcp"},
		{"ufw", "--force", "enable"},
	} {
		if err := executil.RunPrivileged(ctx, args...); err != nil {
			uc.note(res, "ufw step failed: "+strings.Join(args, " "))
			ufwFailed = true
		}
	}
	if !ufwFailed {
		res.Applied = append(res.Applied, "ufw base policy (additive)")
	}
}

func (uc *ProvisionDesktopRedeUseCase) provisionAvahi(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would enable avahi-daemon (Steam Link/Remote Play/DIAL parity)")
		return
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "enable", "--now", "avahi-daemon"); err != nil {
		uc.note(res, "avahi-daemon enable failed")
	} else {
		res.Applied = append(res.Applied, "avahi-daemon enabled")
	}
}

func (uc *ProvisionDesktopRedeUseCase) provisionNSSwitch(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would merge mdns_minimal into nsswitch hosts line")
		return
	}
	data, err := os.ReadFile(desktopNSSwitchPath)
	if err != nil {
		uc.note(res, "nsswitch.conf unreadable")
		return
	}
	merged, changed := mergeNSSwitch(string(data))
	if !changed {
		uc.note(res, "nsswitch hosts line already carries mdns_minimal")
		return
	}
	if err := executil.RunPrivileged(ctx, "cp", "-a", desktopNSSwitchPath, desktopNSSwitchPath+".envctl-bak"); err != nil {
		uc.note(res, "nsswitch backup failed")
		return
	}
	if err := executil.RunPrivileged(ctx, "bash", "-c",
		fmt.Sprintf("printf '%s' > %s.envctl-tmp && mv %s.envctl-tmp %s", escapePercent(merged), desktopNSSwitchPath, desktopNSSwitchPath, desktopNSSwitchPath)); err != nil {
		uc.logger.Warn("cannot write nsswitch: %v", err)
		res.Skipped = append(res.Skipped, "nsswitch write failed (no sudo?)")
		return
	}
	res.Applied = append(res.Applied, "nsswitch mdns_minimal merged")
}

func (uc *ProvisionDesktopRedeUseCase) provisionLogindIgnore(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult) {
	uc.writePrivileged(ctx, opts, res, desktopLogindOverride, desktopLogindIgnore(), "logind ignore lid (headless)")
}

func (uc *ProvisionDesktopRedeUseCase) provisionSnapper(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would ensure snapper root config + timeline (btrfs only)")
		return
	}
	if fstype, err := os.ReadFile("/proc/mounts"); err == nil {
		rootBtrfs := false
		for _, line := range strings.Split(string(fstype), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 3 && fields[1] == "/" && fields[2] == "btrfs" {
				rootBtrfs = true
			}
		}
		if !rootBtrfs {
			uc.note(res, "root is not btrfs: snapper skipped with INFO (ext4 hosts use no snapshots)")
			return
		}
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "enable", "--now", "fstrim.timer"); err != nil {
		uc.note(res, "fstrim.timer enable failed")
	} else {
		res.Applied = append(res.Applied, "fstrim.timer enabled")
	}
	uc.note(res, "snapper root config: run `snapper -c root create-config /` once if absent (manual, one-time)")
}

func (uc *ProvisionDesktopRedeUseCase) provisionSnapperSkip(opts DesktopRedeOptions, res *DesktopRedeResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would skip snapper (notebook is ext4)")
		return
	}
	uc.note(res, "snapper skipped: notebook root is ext4 (no btrfs snapshots by design)")
}

func (uc *ProvisionDesktopRedeUseCase) provisionSmartdNotebook(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would set smartd DEVICESCAN -n standby (no disk wakeups)")
		return
	}
	data, err := os.ReadFile(desktopSmartdConf)
	if err != nil {
		uc.note(res, "smartd.conf absent; smartd left untouched")
		return
	}
	if strings.Contains(string(data), "DEVICESCAN -n standby") {
		uc.note(res, "smartd already -n standby")
		return
	}
	updated := strings.Replace(string(data), "DEVICESCAN", "DEVICESCAN -n standby", 1)
	if updated == string(data) {
		uc.note(res, "smartd.conf has no DEVICESCAN line; left untouched")
		return
	}
	if err := executil.RunPrivileged(ctx, "cp", "-a", desktopSmartdConf, desktopSmartdBackup); err != nil {
		uc.note(res, "smartd backup failed; conf untouched")
		return
	}
	if err := executil.RunPrivileged(ctx, "bash", "-c",
		fmt.Sprintf("printf '%s' > %s.envctl-tmp && mv %s.envctl-tmp %s", escapePercent(updated), desktopSmartdConf, desktopSmartdConf, desktopSmartdConf)); err != nil {
		uc.logger.Warn("cannot write smartd.conf: %v", err)
		res.Skipped = append(res.Skipped, "smartd write failed (no sudo?)")
		return
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "restart", "smartd"); err != nil {
		uc.note(res, "smartd restart failed")
	} else {
		res.Applied = append(res.Applied, "smartd -n standby (backup kept)")
	}
}

func (uc *ProvisionDesktopRedeUseCase) provisionHdparmIdle(ctx context.Context, opts DesktopRedeOptions, res *DesktopRedeResult) {
	script := hdparmIdleScript("/dev/sdb")
	units := map[string]string{
		desktopHdparmIdleBin:   script,
		desktopHdparmIdleSvc:   hdparmIdleService(),
		desktopHdparmIdleTimer: hdparmIdleTimer(),
	}
	if opts.DryRun {
		res.Applied = append(res.Applied, "would install hdparm-idle standby (ASM1051E ignores -S; -y after 1h idle)")
		return
	}
	for path, content := range units {
		if current, err := os.ReadFile(path); err == nil && string(current) == content {
			continue
		}
		if err := executil.RunPrivileged(ctx, "bash", "-c",
			fmt.Sprintf("printf '%s' > %s.envctl-tmp && mv %s.envctl-tmp %s", escapePercent(content), path, path, path)); err != nil {
			uc.logger.Warn("cannot write %s: %v", path, err)
			res.Skipped = append(res.Skipped, "hdparm-idle write failed (no sudo?)")
			return
		}
	}
	hdparmFailed := false
	for _, args := range [][]string{
		{"bash", "-c", "chmod 0755 /usr/local/bin/hdparm-idle.sh"}, // #nosec G204 -- fixed literal command, no external input
		{"systemctl", "daemon-reload"},
		{"systemctl", "enable", "--now", "hdparm-idle.timer"},
	} {
		if err := executil.RunPrivileged(ctx, args...); err != nil {
			uc.note(res, "hdparm-idle activation step failed: "+strings.Join(args, " "))
			hdparmFailed = true
		}
	}
	if !hdparmFailed {
		res.Applied = append(res.Applied, "hdparm-idle standby installed (1h idle -> -y)")
	}
}
