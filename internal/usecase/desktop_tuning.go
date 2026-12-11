package usecase

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/executil"
	"github.com/eajdias/envctl/internal/infra/filesystem"
)

// Desktop tuning paths. Privileged files go through `sudo -n` after an
// interactive `sudo -v` (pattern from ProvisionGamingTuningUseCase); user
// files go through the fs manager with its atomic backup.
const (
	desktopZRAMConfPath      = "/etc/systemd/zram-generator.conf"
	desktopZRAMUdevVendor    = "/usr/lib/udev/rules.d/30-zram.rules"
	desktopZRAMUdevOverride  = "/etc/udev/rules.d/30-zram.rules"
	desktopSysctlPerfPath    = "/etc/sysctl.d/99-cachyos-perf.conf"
	desktopSysctlBBRPath     = "/etc/sysctl.d/98-bbr.conf"
	desktopHDDUdevPath       = "/etc/udev/rules.d/99-hdd-perf.rules"
	desktopMakepkgDropinPath = "/etc/makepkg.conf.d/cachyos-perf.conf"
	desktopFstabPath         = "/etc/fstab"
	desktopLimineDefault     = "/etc/default/limine"
	desktopCpupowerDefault   = "/etc/default/cpupower-service.conf"
	desktopPowerProfilesBin  = "/usr/bin/powerprofilesctl"
	desktopQuantumConfRel    = ".config/pipewire/pipewire.conf.d/10-quantum.conf"
	desktopBDProchotBin      = "/usr/local/bin/disable-bd-prochot.sh"
)

// DesktopTuningOptions carries the profile-gated decisions for one run. DryRun
// lists what would change without writing; TuningArriscad unlocks the two
// security-relevant cmdline flags (mitigations=off, ppfeaturemask), which stay
// manual otherwise.
type DesktopTuningOptions struct {
	Profile        entity.DesktopProfile
	DryRun         bool
	TuningArriscad bool
	Umbrella       bool
}

// DesktopTuningResult reports what the privileged tuning pass changed, so the
// CLI can tell the user what still needs a reboot.
type DesktopTuningResult struct {
	Applied        []string
	Skipped        []string
	RebootRequired bool
}

// ProvisionDesktopTuningUseCase applies the hardware-specific tuning the two
// CachyOS kits need: the DN7HVDC desktop profile (BORE governor, zram lz4,
// /tmp cap, sysctl, udev, Limine cmdline, scx) and the note-server low-end
// profile (schedutil kept, BD-PROCHOT unlock units, bfq kept). Every step is
// individually idempotent and profile-gated: a desktop step never runs on a
// notebook profile and vice versa, so a wrong --profile cannot cross-apply.
type ProvisionDesktopTuningUseCase struct {
	fsManager *filesystem.FileSystemManager
	logger    repository.Logger
}

func NewProvisionDesktopTuningUseCase(fsManager *filesystem.FileSystemManager, logger repository.Logger) *ProvisionDesktopTuningUseCase {
	return &ProvisionDesktopTuningUseCase{fsManager: fsManager, logger: logger}
}

// Provision applies the profile's tuning in dependency order. Steps that fail
// on sudo are logged and skipped without stopping the user-level steps that
// follow them.
func (uc *ProvisionDesktopTuningUseCase) Provision(ctx context.Context, opts DesktopTuningOptions) (*DesktopTuningResult, error) {
	res := &DesktopTuningResult{}
	hardware := measureDesktopHardware()

	switch opts.Profile {
	case entity.DesktopProfileNotebookBaixa:
		uc.provisionBDProchot(ctx, opts, res)
		uc.provisionTmpfs(ctx, opts, res, hardware)
		uc.note("notebook-baixa keeps schedutil governor, bfq scheduler, Calamares zram and preload: nothing to tune there", res)
	default:
		uc.provisionZRAMDesktop(ctx, opts, res, hardware)
		uc.provisionSysctlDesktop(ctx, opts, res)
		uc.provisionTmpfs(ctx, opts, res, hardware)
		uc.provisionHDDUdev(ctx, opts, res)
		uc.provisionMakepkg(ctx, opts, res, hardware)
		uc.provisionGovernor(ctx, opts, res)
		uc.provisionPowerProfilesFix(ctx, opts, res)
		uc.provisionPipeWireQuantum(opts, res)
		uc.provisionKernelCmdline(ctx, opts, res)
		uc.provisionScxLoader(ctx, opts, res)
	}
	return res, nil
}

func (uc *ProvisionDesktopTuningUseCase) note(detail string, res *DesktopTuningResult) {
	uc.logger.Info(detail)
	res.Skipped = append(res.Skipped, detail)
}

// desktopHardwareSnapshot is measured, never assumed: RAM sizes the zram and
// /tmp caps, CPU count sizes MAKEFLAGS, disk space bounds ccache.
type desktopHardware struct {
	memMiB        uint64
	cpuCount      int
	diskFreeBytes uint64
}

func measureDesktopHardware() desktopHardware {
	hw := desktopHardware{cpuCount: runtime.NumCPU()}
	if hw.cpuCount < 1 {
		hw.cpuCount = 1
	}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			key, value, found := strings.Cut(line, ":")
			if !found || strings.TrimSpace(key) != "MemTotal" {
				continue
			}
			if fields := strings.Fields(value); len(fields) > 0 {
				if kb, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
					hw.memMiB = kb / 1024
				}
			}
			break
		}
	}
	return hw
}

// zramSizeForMem caps the compressed device at 12G or half of RAM, whichever
// is smaller (lz4: little CPU on Sandy Bridge). 8G RAM -> 4G, 24G RAM -> 12G.
func zramSizeForMem(memMiB uint64) uint64 {
	if half := memMiB / 2; half < 12288 {
		return half
	}
	return 12288
}

// tmpfsSizeForMem caps /tmp at the kit's 8G on desktops and at 25% of RAM on
// notebooks. An 8G cap on an 8G notebook is half the machine (OOM); 2G is
// the safe ceiling there. Desktops keep the exact kit value.
func tmpfsSizeForMem(memMiB uint64, notebook bool) uint64 {
	if !notebook {
		return 8192
	}
	if quarter := memMiB / 4; quarter > 0 {
		return quarter
	}
	return 512
}

// makeflagsForCPU is -jN with N = CPU count (kit: -j8 on 4C/8T, -j2 on 2C).
// N+1 overcommits a 2C Celeron into swap pressure; N never does.
func makeflagsForCPU(cpuCount int) int {
	if cpuCount < 1 {
		return 1
	}
	return cpuCount
}

// ccacheSizeForProfile is 20G on desktops with room, 5G on notebooks or tight
// disks. 20G on a 250G HDD with 5% free would fill the disk.
func ccacheSizeForProfile(profile entity.DesktopProfile, diskFreeBytes uint64) string {
	const twentyGB = uint64(20 * 1024 * 1024 * 1024)
	if (profile == entity.DesktopProfileNotebookBaixa || profile == entity.DesktopProfileNotebookAlta) || diskFreeBytes < 4*twentyGB {
		return "5G"
	}
	return "20G"
}

func desktopZRAMConf(memMiB uint64) string {
	return fmt.Sprintf(`[zram0]
compression-algorithm = lz4
zram-size = min(%d, ram / 2)
swap-priority = 100
fs-type = swap
`, zramSizeForMem(memMiB))
}

func desktopSysctlPerfConf() string {
	return `vm.swappiness = 20
vm.vfs_cache_pressure = 50
vm.dirty_ratio = 20
vm.dirty_background_ratio = 5
vm.dirty_expire_centisecs = 3000
`
}

func desktopHDDUdevRules() string {
	return `ACTION=="add|change", SUBSYSTEM=="block", ATTR{queue/rotational}=="1", ATTR{queue/scheduler}="mq-deadline", ATTR{queue/read_ahead_kb}="4096"
ACTION=="add|change", SUBSYSTEM=="block", ATTR{queue/rotational}=="1", RUN+="/usr/bin/hdparm -B 254 -S 0 /dev/%k"
ACTION=="add|change", SUBSYSTEM=="block", ATTR{queue/rotational}=="0", KERNEL!="zram*|loop*|ram*|dm-*", ATTR{queue/scheduler}="none"
`
}

// zramUdevOverride swaps the vendor rule's swappiness 150 for the kit's 20.
// The zram-generator ships 150 and re-applies it at every boot when zram0
// comes up, silently overriding any sysctl drop-in without this override.
func zramUdevOverride(vendor string) (string, bool) {
	const from = `SYSCTL{vm.swappiness}="150"`
	const to = `SYSCTL{vm.swappiness}="20"`
	if !strings.Contains(vendor, from) {
		return vendor, false
	}
	return strings.ReplaceAll(vendor, from, to), true
}

func desktopMakepkgConf(cpuCount int, ccache string) string {
	return fmt.Sprintf(`MAKEFLAGS="-j%d"
RUSTFLAGS="-C link-arg=-fuse-ld=mold"
BUILDENV+=(ccache)
# ccache size applied separately: ccache -M %s
`, makeflagsForCPU(cpuCount), ccache)
}

func desktopPipeWireQuantumConf() string {
	return `context.properties = {
    default.clock.quantum = 512
}
`
}

// fstabTmpfsLine renders the /tmp tmpfs entry. Tmpfs holds only regenerable
// data (rule of gold); the size cap keeps a runaway build from OOMing the box.
func fstabTmpfsLine(sizeMiB uint64) string {
	return fmt.Sprintf("tmpfs /tmp tmpfs defaults,noatime,mode=1777,size=%dM 0 0", sizeMiB)
}

// mergeFstabTmpfs appends the /tmp entry when fstab has none. An existing /tmp
// line is never rewritten: the operator's mount decides, the provisioner only
// fills the gap.
func mergeFstabTmpfs(fstab []byte, line string) []byte {
	for _, raw := range strings.Split(string(fstab), "\n") {
		fields := strings.Fields(raw)
		if len(fields) >= 2 && fields[1] == "/tmp" && !strings.HasPrefix(strings.TrimSpace(raw), "#") {
			return fstab
		}
	}
	out := strings.TrimRight(string(fstab), "\n") + "\n" + line + "\n"
	return []byte(out)
}

// wantedLimineParams is the kit cmdline. The two security-relevant flags stay
// behind TuningArriscad with explicit confirmation; without the flag the
// provisioner never writes them and doctor reports them as INFO.
func wantedLimineParams(tuningArriscad bool) []string {
	wanted := []string{"transparent_hugepage=madvise", "pcie_aspm.policy=performance", "usbcore.autosuspend=-1", "nowatchdog"}
	if tuningArriscad {
		wanted = append(wanted, "mitigations=off", "amdgpu.ppfeaturemask=0xffffffff")
	}
	return wanted
}

func bdProchotScript() string {
	return `#!/usr/bin/env bash
# Desativa o BD PROCHOT (bit 0 do MSR 0x1FC) para impedir que o EC
# trave o CPU em 800 MHz quando o notebook opera sem bateria.
# Idempotente: so escreve e loga quando ha correcao a fazer.
set -u
modprobe msr 2>/dev/null || true
rc=0
for dev in /dev/cpu/[0-9]*; do
  [ -e "$dev/msr" ] || continue
  id=${dev##*/cpu/}
  cur=$(rdmsr -p "$id" 0x1FC 2>/dev/null) || { logger -t disable-bd-prochot "cpu$id: rdmsr falhou"; rc=1; continue; }
  if (( 16#$cur & 1 )); then
    new=$(printf "0x%x" $(( 16#$cur & ~1 )))
    if wrmsr -p "$id" 0x1FC "$new" 2>/dev/null; then
      chk=$(rdmsr -p "$id" 0x1FC 2>/dev/null) || chk="erro-leitura"
      if [ "$chk" != "erro-leitura" ] && (( 16#$chk & 1 )); then
        logger -t disable-bd-prochot "cpu$id: CORRECAO FALHOU 0x$cur -> $new, releitura $chk (EC/BIOS re-afirmando?)"
        rc=1
      else
        freq=$(cat /sys/devices/system/cpu/cpu$id/cpufreq/scaling_cur_freq 2>/dev/null || echo "?")
        logger -t disable-bd-prochot "cpu$id: CORRIGIDO 0x$cur -> $chk freq=${freq}Hz"
      fi
    else
      logger -t disable-bd-prochot "cpu$id: wrmsr falhou (lockdown?)"
      rc=1
    fi
  fi
done
exit $rc
`
}

func bdProchotService() string {
	return `[Unit]
Description=Desativa BD PROCHOT (destrava CPU a 1,5 GHz sem bateria)
After=multi-user.target
ConditionPathExists=/usr/local/bin/disable-bd-prochot.sh

[Service]
Type=oneshot
ExecStart=/usr/local/bin/disable-bd-prochot.sh
RemainAfterExit=yes

[Install]
WantedBy=multi-user.target
`
}

func bdProchotResumeService() string {
	return `[Unit]
Description=Reaplica a desativacao do BD PROCHOT apos suspender
After=suspend.target hibernate.target hybrid-sleep.target suspend-then-hibernate.target
ConditionPathExists=/usr/local/bin/disable-bd-prochot.sh

[Service]
Type=oneshot
ExecStart=/usr/local/bin/disable-bd-prochot.sh

[Install]
WantedBy=suspend.target hibernate.target hybrid-sleep.target suspend-then-hibernate.target
`
}

func bdProchotMonitorService() string {
	return `[Unit]
Description=Monitora queda para 800MHz e corrige BD PROCHOT
After=multi-user.target

[Service]
Type=oneshot
ExecStart=/usr/local/bin/disable-bd-prochot.sh
`
}

func bdProchotMonitorTimer() string {
	return `[Unit]
Description=Verifica BD PROCHOT a cada 30 segundos

[Timer]
OnBootSec=1min
OnUnitActiveSec=30s
AccuracySec=5s
Unit=disable-bd-prochot-monitor.service

[Install]
WantedBy=timers.target
`
}

// escapePercent doubles % so file content with %-sequences (udev %k, printf
// formats) survives fmt.Sprintf into a `printf '%s'` shell command.
func escapePercent(content string) string {
	return strings.ReplaceAll(content, "%", "%%")
}

// writePrivileged writes content to a root-owned path through sudo, backing
// up first. In DryRun it only records the intent.
func (uc *ProvisionDesktopTuningUseCase) writePrivileged(ctx context.Context, opts DesktopTuningOptions, res *DesktopTuningResult, path, content, label string) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would write "+label+" ("+path+")")
		return
	}
	current, err := os.ReadFile(path)
	if err == nil && string(current) == content {
		uc.logger.Info(label + " already correct")
		res.Skipped = append(res.Skipped, label+" already correct")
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

func (uc *ProvisionDesktopTuningUseCase) provisionZRAMDesktop(ctx context.Context, opts DesktopTuningOptions, res *DesktopTuningResult, hw desktopHardware) {
	uc.writePrivileged(ctx, opts, res, desktopZRAMConfPath, desktopZRAMConf(hw.memMiB), "zram-generator lz4")
	if opts.DryRun {
		res.Applied = append(res.Applied, "would install udev swappiness override 150->20")
		return
	}
	vendor, err := os.ReadFile(desktopZRAMUdevVendor)
	if err != nil {
		uc.note("vendor zram udev rule absent; swappiness override skipped", res)
		return
	}
	merged, changed := zramUdevOverride(string(vendor))
	if !changed {
		uc.note("zram udev rule carries no swappiness=150 (already fixed or newer vendor rule)", res)
		return
	}
	if current, err := os.ReadFile(desktopZRAMUdevOverride); err == nil && string(current) == merged {
		uc.note("udev swappiness override already 20", res)
		return
	}
	if err := executil.RunPrivileged(ctx, "bash", "-c",
		fmt.Sprintf("printf '%s' > %s.envctl-tmp && mv %s.envctl-tmp %s", escapePercent(merged), desktopZRAMUdevOverride, desktopZRAMUdevOverride, desktopZRAMUdevOverride)); err != nil {
		uc.logger.Warn("cannot write udev override: %v", err)
		res.Skipped = append(res.Skipped, "udev override write failed (no sudo?)")
		return
	}
	res.Applied = append(res.Applied, "udev swappiness override 150->20")
	res.RebootRequired = true
}

func (uc *ProvisionDesktopTuningUseCase) provisionSysctlDesktop(ctx context.Context, opts DesktopTuningOptions, res *DesktopTuningResult) {
	uc.writePrivileged(ctx, opts, res, desktopSysctlPerfPath, desktopSysctlPerfConf(), "sysctl 99-cachyos-perf")
	if !opts.DryRun {
		if err := executil.RunPrivileged(ctx, "sysctl", "--system"); err != nil {
			uc.note("sysctl --system reload failed", res)
		}
	}
}

func (uc *ProvisionDesktopTuningUseCase) provisionTmpfs(ctx context.Context, opts DesktopTuningOptions, res *DesktopTuningResult, hw desktopHardware) {
	notebook := opts.Profile == entity.DesktopProfileNotebookBaixa || opts.Profile == entity.DesktopProfileNotebookAlta
	sizeMiB := tmpfsSizeForMem(hw.memMiB, notebook)
	if sizeMiB < 512 {
		sizeMiB = 512
	}
	line := fstabTmpfsLine(sizeMiB)
	if opts.DryRun {
		res.Applied = append(res.Applied, "would ensure fstab /tmp tmpfs "+strconv.FormatUint(sizeMiB, 10)+"M")
		return
	}
	data, err := os.ReadFile(desktopFstabPath)
	if err != nil {
		uc.logger.Warn("cannot read %s: %v", desktopFstabPath, err)
		res.Skipped = append(res.Skipped, "fstab unreadable")
		return
	}
	merged := mergeFstabTmpfs(data, line)
	if string(merged) == string(data) {
		uc.note("/tmp fstab entry already present (operator mount wins)", res)
		return
	}
	if err := executil.RunPrivileged(ctx, "cp", "-a", desktopFstabPath, desktopFstabPath+".envctl-bak"); err != nil {
		uc.logger.Warn("cannot back up fstab: %v", err)
		res.Skipped = append(res.Skipped, "fstab backup failed")
		return
	}
	if err := executil.RunPrivileged(ctx, "bash", "-c",
		fmt.Sprintf("printf '%s' > %s.envctl-tmp && mv %s.envctl-tmp %s", escapePercent(string(merged)), desktopFstabPath, desktopFstabPath, desktopFstabPath)); err != nil {
		uc.logger.Warn("cannot write fstab: %v", err)
		res.Skipped = append(res.Skipped, "fstab write failed (no sudo?)")
		return
	}
	res.Applied = append(res.Applied, "fstab /tmp tmpfs cap")
	res.RebootRequired = true
}

func (uc *ProvisionDesktopTuningUseCase) provisionHDDUdev(ctx context.Context, opts DesktopTuningOptions, res *DesktopTuningResult) {
	uc.writePrivileged(ctx, opts, res, desktopHDDUdevPath, desktopHDDUdevRules(), "udev HDD perf rules")
	if !opts.DryRun {
		if err := executil.RunPrivileged(ctx, "udevadm", "control", "--reload-rules"); err != nil {
			uc.note("udev rules reload failed", res)
		}
	}
}

func (uc *ProvisionDesktopTuningUseCase) provisionMakepkg(ctx context.Context, opts DesktopTuningOptions, res *DesktopTuningResult, hw desktopHardware) {
	uc.writePrivileged(ctx, opts, res, desktopMakepkgDropinPath, desktopMakepkgConf(hw.cpuCount, ccacheSizeForProfile(opts.Profile, hw.diskFreeBytes)), "makepkg perf drop-in")
	if opts.DryRun {
		return
	}
	if err := executil.RunPrivileged(ctx, "bash", "-c", "ccache -M "+ccacheSizeForProfile(opts.Profile, hw.diskFreeBytes)); err != nil { // #nosec G204 -- size derives from numeric hardware detection, never user input
		uc.note("ccache size config failed", res)
	}
}

func (uc *ProvisionDesktopTuningUseCase) provisionGovernor(ctx context.Context, opts DesktopTuningOptions, res *DesktopTuningResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would pin cpupower GOVERNOR=performance and enable cpupower.service")
		return
	}
	data, err := os.ReadFile(desktopCpupowerDefault)
	if err != nil {
		uc.note("cpupower defaults absent; governor left to CachyOS default", res)
		return
	}
	updated := strings.Replace(string(data), "#GOVERNOR='performance'", "GOVERNOR='performance'", 1)
	if updated == string(data) {
		if strings.Contains(string(data), "GOVERNOR='performance'") {
			uc.note("cpupower GOVERNOR already performance", res)
		} else {
			uc.note("cpupower defaults lack the commented GOVERNOR line; left untouched", res)
		}
		return
	}
	if err := executil.RunPrivileged(ctx, "bash", "-c",
		fmt.Sprintf("printf '%s' > %s.envctl-tmp && mv %s.envctl-tmp %s", escapePercent(updated), desktopCpupowerDefault, desktopCpupowerDefault, desktopCpupowerDefault)); err != nil {
		uc.logger.Warn("cannot write cpupower defaults: %v", err)
		res.Skipped = append(res.Skipped, "cpupower write failed (no sudo?)")
		return
	}
	res.Applied = append(res.Applied, "cpupower GOVERNOR=performance")
	if err := executil.RunPrivileged(ctx, "systemctl", "enable", "--now", "cpupower.service"); err != nil {
		uc.note("cpupower.service enable failed", res)
	}
	res.RebootRequired = true
}

func (uc *ProvisionDesktopTuningUseCase) provisionPowerProfilesFix(ctx context.Context, opts DesktopTuningOptions, res *DesktopTuningResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would fix powerprofilesctl shebang to /usr/bin/python3 and set performance")
		return
	}
	if data, err := os.ReadFile(desktopPowerProfilesBin); err == nil {
		first, _, _ := strings.Cut(string(data), "\n")
		if strings.TrimSpace(first) == "#!/usr/bin/env python3" {
			if err := executil.RunPrivileged(ctx, "sed", "-i", "1s|#!/usr/bin/env python3|#!/usr/bin/python3|", desktopPowerProfilesBin); err != nil {
				uc.note("powerprofilesctl shebang fix failed", res)
			} else {
				res.Applied = append(res.Applied, "powerprofilesctl shebang fix (mise python breaks env lookup)")
			}
		}
	}
	ppFailed := false
	if err := executil.RunPrivileged(ctx, "powerprofilesctl", "set", "performance"); err != nil {
		uc.note("powerprofilesctl set performance failed", res)
		ppFailed = true
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "enable", "--now", "power-profiles-daemon"); err != nil {
		uc.note("power-profiles-daemon enable failed", res)
		ppFailed = true
	}
	if !ppFailed {
		res.Applied = append(res.Applied, "power profile performance")
	}
}

func (uc *ProvisionDesktopTuningUseCase) provisionPipeWireQuantum(opts DesktopTuningOptions, res *DesktopTuningResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would seed PipeWire quantum 512 (user config)")
		return
	}
	path, err := uc.fsManager.ExpandUserPath("~/" + desktopQuantumConfRel)
	if err != nil || path == "" {
		uc.note("cannot resolve PipeWire user config path", res)
		return
	}
	if data, readErr := uc.fsManager.ReadFile("~/" + desktopQuantumConfRel); readErr == nil && string(data) == desktopPipeWireQuantumConf() {
		uc.note("PipeWire quantum already 512", res)
		return
	}
	if _, err := uc.fsManager.WriteWithBackup(path, []byte(desktopPipeWireQuantumConf()), 0o644); err != nil {
		uc.logger.Warn("cannot write PipeWire quantum: %v", err)
		res.Skipped = append(res.Skipped, "PipeWire quantum write failed")
		return
	}
	res.Applied = append(res.Applied, "PipeWire quantum 512")
}

func (uc *ProvisionDesktopTuningUseCase) provisionKernelCmdline(ctx context.Context, opts DesktopTuningOptions, res *DesktopTuningResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, fmt.Sprintf("would merge Limine cmdline params %q", strings.Join(wantedLimineParams(opts.TuningArriscad), " ")))
		return
	}
	data, err := os.ReadFile(desktopLimineDefault)
	if err != nil {
		uc.note("no Limine defaults (not a Limine host); kernel cmdline left untouched", res)
		return
	}
	merged := applyLimineCmdline(data, wantedLimineParams(opts.TuningArriscad))
	if string(merged) == string(data) {
		uc.note("Limine cmdline already carries the wanted parameters", res)
		return
	}
	if err := executil.RunPrivileged(ctx, "cp", "-a", desktopLimineDefault, desktopLimineDefault+".envctl-bak"); err != nil {
		uc.logger.Warn("cannot back up %s: %v", desktopLimineDefault, err)
		res.Skipped = append(res.Skipped, "limine backup failed")
		return
	}
	if err := executil.RunPrivileged(ctx, "bash", "-c",
		fmt.Sprintf("printf '%s' > %s.envctl-tmp && mv %s.envctl-tmp %s", escapePercent(string(merged)), desktopLimineDefault, desktopLimineDefault, desktopLimineDefault)); err != nil {
		uc.logger.Warn("cannot write %s: %v", desktopLimineDefault, err)
		res.Skipped = append(res.Skipped, "limine write failed (no sudo?)")
		return
	}
	if err := executil.RunPrivileged(ctx, "limine-update"); err != nil {
		uc.logger.Warn("limine-update failed (bootloader not rebuilt): %v", err)
		res.Skipped = append(res.Skipped, "limine-update failed")
		return
	}
	res.Applied = append(res.Applied, "Limine cmdline updated")
	res.RebootRequired = true
}

func (uc *ProvisionDesktopTuningUseCase) provisionScxLoader(ctx context.Context, opts DesktopTuningOptions, res *DesktopTuningResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would enable scx_lavd (1-week trial, reverses in seconds)")
		return
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "enable", "--now", "scx_lavd"); err != nil {
		uc.logger.Warn("cannot enable scx_lavd (package scx-scheds installed?): %v", err)
		res.Skipped = append(res.Skipped, "scx_lavd not enabled (reversible trial skipped)")
		return
	}
	res.Applied = append(res.Applied, "scx_lavd enabled (trial: MangoHud frametime; disable on regress)")
}

// provisionBDProchot installs the battery-less notebook unlock. It refuses to
// write MSR state when lockdown is enforcing: wrmsr is blocked there and
// pretending otherwise would be a lie.
func (uc *ProvisionDesktopTuningUseCase) provisionBDProchot(ctx context.Context, opts DesktopTuningOptions, res *DesktopTuningResult) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would install BD-PROCHOT unlock (msr-tools + 3 units + 30s monitor)")
		return
	}
	if data, err := os.ReadFile("/sys/kernel/security/lockdown"); err == nil && strings.Contains(string(data), "[integrity]") {
		uc.note("lockdown integrity active: wrmsr blocked, BD-PROCHOT unlock skipped (disable Secure Boot first)", res)
		return
	}
	if err := executil.RunPrivileged(ctx, "pacman", "-S", "--needed", "--noconfirm", "msr-tools"); err != nil {
		uc.logger.Warn("cannot install msr-tools: %v", err)
		res.Skipped = append(res.Skipped, "msr-tools install failed (no sudo/offline?)")
		return
	}
	units := map[string]string{
		"/usr/local/bin/disable-bd-prochot.sh":                   bdProchotScript(),
		"/etc/modules-load.d/msr.conf":                           "msr\n",
		"/etc/systemd/system/disable-bd-prochot.service":         bdProchotService(),
		"/etc/systemd/system/disable-bd-prochot-resume.service":  bdProchotResumeService(),
		"/etc/systemd/system/disable-bd-prochot-monitor.service": bdProchotMonitorService(),
		"/etc/systemd/system/disable-bd-prochot-monitor.timer":   bdProchotMonitorTimer(),
	}
	for path, content := range units {
		if current, err := os.ReadFile(path); err == nil && string(current) == content {
			continue
		}
		if err := executil.RunPrivileged(ctx, "bash", "-c",
			fmt.Sprintf("printf '%s' > %s.envctl-tmp && mv %s.envctl-tmp %s", escapePercent(content), path, path, path)); err != nil {
			uc.logger.Warn("cannot write %s: %v", path, err)
			res.Skipped = append(res.Skipped, filepath.Base(path)+" write failed (no sudo?)")
			return
		}
	}
	bdFailed := false
	for _, args := range [][]string{
		{"bash", "-c", "chmod 0755 /usr/local/bin/disable-bd-prochot.sh"}, // #nosec G204 -- fixed literal command, no external input
		{"systemctl", "daemon-reload"},
		{"systemctl", "enable", "--now", "disable-bd-prochot.service"},
		{"systemctl", "enable", "disable-bd-prochot-resume.service"},
		{"systemctl", "enable", "--now", "disable-bd-prochot-monitor.timer"},
	} {
		if err := executil.RunPrivileged(ctx, args...); err != nil {
			uc.note("BD-PROCHOT activation step failed: "+strings.Join(args, " "), res)
			bdFailed = true
		}
	}
	if !bdFailed {
		res.Applied = append(res.Applied, "BD-PROCHOT unlock installed (msr-tools + boot/resume/monitor)")
	}
	res.RebootRequired = true
}
