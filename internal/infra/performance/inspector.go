package performance

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
)

type PerformanceInspector struct {
	root string
	run  commandRunner
	// sysctlDirs are the drop-in directories systemd-sysctl reads, in
	// precedence order. Tests point it at a fixture tree.
	sysctlDirs []string
}

// NewPerformanceInspector creates a read-only Linux performance inspector.
func NewPerformanceInspector() *PerformanceInspector {
	return newPerformanceInspector("/", func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, name, args...).CombinedOutput()
	})
}

func newPerformanceInspector(root string, run commandRunner) *PerformanceInspector {
	return &PerformanceInspector{root: root, run: run, sysctlDirs: sysctlDropinDirs}
}

func (i *PerformanceInspector) Snapshot(ctx context.Context) entity.PerformanceSnapshot {
	journaldConfig := i.output(ctx, "systemd-analyze", "cat-config", "systemd/journald.conf")
	snapshot := entity.PerformanceSnapshot{
		Swap:            readSwapTable(filepath.Join(i.root, "proc/swaps")),
		ZRAM:            i.readZRAM(ctx),
		CPUGovernors:    readCPUGovernors(filepath.Join(i.root, "sys/devices/system/cpu")),
		BlockSchedulers: readBlockSchedulers(filepath.Join(i.root, "sys/block")),
		Journald: entity.JournaldState{
			DiskUsage:      parseJournaldDiskUsage(i.output(ctx, "journalctl", "--disk-usage")),
			Storage:        parseJournaldValue(journaldConfig, "Storage="),
			SystemMaxUse:   parseJournaldValue(journaldConfig, "SystemMaxUse="),
			SystemKeepFree: parseJournaldValue(journaldConfig, "SystemKeepFree="),
		},
		FSTRIMTimer:            i.readTimer(ctx, "fstrim.timer"),
		Services:               i.readServices(ctx, []string{"scx_loader", "lactd", "ananicy-cpp", "power-profiles-daemon", "systemd-oomd", "sshd", "chronyd", "avahi-daemon", "ntfy", "nginx", "aria2", "qbittorrent-nox", "filebrowser", "uptime-kuma", "n8n", "changedetection"}),
		MemoryKB:               readMemTotalKB(filepath.Join(i.root, "proc/meminfo")),
		UdevSwappinessOverride: readUdevSwappinessOverride(filepath.Join(i.root, "etc/udev/rules.d/30-zram.rules")),
		SysctlPerfConfPresent:  fileExists(filepath.Join(i.root, "etc/sysctl.d/99-cachyos-perf.conf")),
		BDProchotScriptPresent: fileExists(filepath.Join(i.root, "usr/local/bin/disable-bd-prochot.sh")),
		TmpfsTmp:               i.readTmpMount(ctx),
		MSR:                    i.readMSRParity(ctx),
		SchedExt:               readTrimmed(filepath.Join(i.root, "sys/kernel/sched_ext/state")),
		Mounts:                 readMountTable(filepath.Join(i.root, "proc/mounts")),
		UfwEnabled:             readUfwEnabled(filepath.Join(i.root, "etc/ufw/ufw.conf")),
		SnapperRoot:            fileExists(filepath.Join(i.root, "etc/snapper/configs/root")),
	}
	if i.sysctlDirs != nil {
		snapshot.Sysctls = resolveSysctlAssignments(i.sysctlDirs, sysctlDropinPath)
	}
	if snapshot.ZRAM.Present && snapshot.ZRAM.Priority == 0 {
		for _, device := range snapshot.Swap {
			if device.Name == snapshot.ZRAM.Name {
				snapshot.ZRAM.Priority = device.Priority
				break
			}
		}
	}
	return snapshot
}

func (i *PerformanceInspector) output(ctx context.Context, name string, args ...string) string {
	if i.run == nil {
		return ""
	}
	out, err := i.run(ctx, name, args...)
	if err != nil && len(out) == 0 {
		return ""
	}
	return string(out)
}

func (i *PerformanceInspector) readZRAM(ctx context.Context) entity.ZRAMState {
	root := filepath.Join(i.root, "sys/block/zram0")
	algorithm := readTrimmed(filepath.Join(root, "comp_algorithm"))
	if selected, _ := parseScheduler(algorithm); selected != "" {
		algorithm = selected
	}
	if algorithm == "" {
		return parseZramctl(i.output(ctx, "zramctl"))
	}

	state := entity.ZRAMState{
		Present:    true,
		Name:       "/dev/zram0",
		Algorithm:  algorithm,
		SizeBytes:  readUint(filepath.Join(root, "disksize")),
		DataBytes:  readUint(filepath.Join(root, "mem_used_total")),
		TotalBytes: readUint(filepath.Join(root, "mem_total")),
		Priority:   safeUintToInt(readUint(filepath.Join(root, "priority"))),
	}
	return state
}

func (i *PerformanceInspector) readTimer(ctx context.Context, name string) entity.TimerState {
	return entity.TimerState{
		Name:    name,
		Enabled: strings.TrimSpace(i.output(ctx, "systemctl", "is-enabled", name)),
		Active:  strings.TrimSpace(i.output(ctx, "systemctl", "is-active", name)),
	}
}

func (i *PerformanceInspector) readServices(ctx context.Context, names []string) []entity.ServiceState {
	services := make([]entity.ServiceState, 0, len(names))
	for _, name := range names {
		services = append(services, entity.ServiceState{
			Name:    name,
			Enabled: strings.TrimSpace(i.output(ctx, "systemctl", "is-enabled", name)),
			Active:  strings.TrimSpace(i.output(ctx, "systemctl", "is-active", name)),
		})
	}
	return services
}

func readSwapTable(path string) []entity.SwapDevice {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parseSwapTable(string(data))
}

func parseSwapTable(data string) []entity.SwapDevice {
	var devices []entity.SwapDevice
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] == "Filename" {
			continue
		}
		size, sizeErr := strconv.ParseUint(fields[2], 10, 64)
		if sizeErr != nil {
			continue
		}
		used, usedErr := strconv.ParseUint(fields[3], 10, 64)
		if usedErr != nil {
			continue
		}
		priority, priorityErr := strconv.Atoi(fields[4])
		if priorityErr != nil {
			continue
		}
		devices = append(devices, entity.SwapDevice{
			Name:     fields[0],
			Type:     fields[1],
			SizeKB:   size,
			UsedKB:   used,
			Priority: priority,
		})
	}
	return devices
}

func parseZramctl(data string) entity.ZRAMState {
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 || fields[0] == "NAME" || !strings.HasPrefix(fields[0], "/dev/zram") {
			continue
		}
		return entity.ZRAMState{
			Present:    true,
			Name:       fields[0],
			Algorithm:  fields[1],
			SizeBytes:  parseSizeBytes(fields[2]),
			DataBytes:  parseSizeBytes(fields[3]),
			TotalBytes: parseSizeBytes(fields[5]),
		}
	}
	return entity.ZRAMState{}
}

func parseScheduler(value string) (selected, available string) {
	// Re-read the original value so bracketed scheduler names remain exact.
	available = strings.Join(strings.Fields(value), " ")
	for _, field := range strings.Fields(value) {
		if strings.HasPrefix(field, "[") && strings.HasSuffix(field, "]") {
			selected = strings.Trim(field, "[]")
		}
	}
	if selected == "" {
		return "", available
	}
	for _, field := range strings.Fields(value) {
		clean := strings.Trim(field, "[]")
		available = strings.ReplaceAll(available, "["+clean+"]", clean)
	}
	return selected, available
}

var journaldUsagePattern = regexp.MustCompile(`take up\s+([0-9]+(?:[.,][0-9]+)?[KMGTP]?B?)`)

func parseJournaldDiskUsage(data string) string {
	matches := journaldUsagePattern.FindStringSubmatch(data)
	if len(matches) == 2 {
		return strings.Replace(matches[1], ",", ".", 1)
	}
	return ""
}

func parseJournaldValue(data, key string) string {
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, key) {
			return strings.TrimSpace(strings.TrimPrefix(line, key))
		}
	}
	return ""
}

func readCPUGovernors(root string) []string {
	paths, err := filepath.Glob(filepath.Join(root, "cpu*", "cpufreq", "scaling_governor"))
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var governors []string
	for _, path := range paths {
		governor := readTrimmed(path)
		if governor == "" || seen[governor] {
			continue
		}
		seen[governor] = true
		governors = append(governors, governor)
	}
	sort.Strings(governors)
	return governors
}

func readBlockSchedulers(root string) []entity.BlockScheduler {
	paths, err := filepath.Glob(filepath.Join(root, "*", "queue", "scheduler"))
	if err != nil {
		return nil
	}
	var schedulers []entity.BlockScheduler
	for _, path := range paths {
		selected, available := parseScheduler(readTrimmed(path))
		if selected == "" {
			continue
		}
		device := filepath.Base(filepath.Dir(filepath.Dir(path)))
		schedulers = append(schedulers, entity.BlockScheduler{Device: device, Selected: selected, Available: available})
	}
	sort.Slice(schedulers, func(i, j int) bool { return schedulers[i].Device < schedulers[j].Device })
	return schedulers
}

// readMemTotalKB reports MemTotal in kilobytes, the unit the tier boundaries are
// written in. It is the one number that decides which memory band a host is in.
func readMemTotalKB(path string) uint64 {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, found := strings.Cut(line, ":")
		if !found || strings.TrimSpace(key) != "MemTotal" {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) == 0 {
			return 0
		}
		total, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return 0
		}
		return total
	}
	return 0
}

func readTrimmed(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// readUdevSwappinessOverride reports whether the zram-generator vendor rule is
// overridden to swappiness 20. Without the override the vendor default 150
// returns at every boot when zram0 comes up, silently discarding the sysctl
// drop-in the desktop kit declares.
func readUdevSwappinessOverride(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return strings.Contains(string(data), `SYSCTL{vm.swappiness}="20"`)
}

// readTmpMount describes the /tmp mount as "SIZE FSTYPE" (e.g. "8G tmpfs"),
// empty when findmnt reports nothing (tests stub the runner).
func (i *PerformanceInspector) readTmpMount(ctx context.Context) string {
	out := strings.TrimSpace(i.output(ctx, "findmnt", "-n", "-o", "SIZE,FSTYPE", "-T", "/tmp"))
	fields := strings.Fields(out)
	if len(fields) < 2 {
		return ""
	}
	return fields[0] + " " + fields[1]
}

// readMountTable parses /proc/mounts into mount points. Unparseable lines
// are skipped, never fatal: a partial table still audits what it has.
func readMountTable(path string) []entity.MountPoint {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var mounts []entity.MountPoint
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		mounts = append(mounts, entity.MountPoint{Path: fields[1], FSType: fields[2], Opts: fields[3]})
	}
	return mounts
}

// readUfwEnabled reports ENABLED=yes from ufw.conf. Absent file means
// unknown (not disabled): doctor reports INFO, never a finding.
func readUfwEnabled(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ENABLED=") && strings.TrimSpace(strings.TrimPrefix(line, "ENABLED=")) == "yes" {
			return true
		}
	}
	return false
}

// readMSRParity reports the BD-PROCHOT bit across CPUs: "par" when every
// readable CPU shows an even 0x1FC (unlocked), "odd" when any shows odd
// (EC asserting the throttle), "unknown" when rdmsr is unavailable (no
// msr-tools, no privilege, or test fixture without the command).
func (i *PerformanceInspector) readMSRParity(ctx context.Context) string {
	out := strings.TrimSpace(i.output(ctx, "rdmsr", "-a", "0x1FC"))
	if out == "" {
		return "unknown"
	}
	for _, field := range strings.Fields(out) {
		last := field[len(field)-1]
		if strings.ContainsRune("13579bdfBDF", rune(last)) {
			return "odd"
		}
	}
	return "par"
}

func readUint(path string) uint64 {
	value, err := strconv.ParseUint(readTrimmed(path), 10, 64)
	if err != nil {
		return 0
	}
	return value
}

func safeUintToInt(value uint64) int {
	maxInt := uint64(^uint(0) >> 1)
	if value > maxInt {
		return int(maxInt)
	}
	return int(value)
}

func parseSizeBytes(value string) uint64 {
	value = strings.TrimSpace(strings.Replace(value, ",", ".", 1))
	if value == "" {
		return 0
	}
	multiplier := uint64(1)
	last := value[len(value)-1]
	switch last {
	case 'K', 'k':
		multiplier = 1_000
		value = value[:len(value)-1]
	case 'M', 'm':
		multiplier = 1_000_000
		value = value[:len(value)-1]
	case 'G', 'g':
		multiplier = 1_000_000_000
		value = value[:len(value)-1]
	case 'T', 't':
		multiplier = 1_000_000_000_000
		value = value[:len(value)-1]
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || number < 0 {
		return 0
	}
	return uint64(number * float64(multiplier))
}
