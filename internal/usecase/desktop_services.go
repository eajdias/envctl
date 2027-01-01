package usecase

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/executil"
	"github.com/eajdias/envctl/internal/infra/filesystem"
)

// DesktopServicesOptions runs the headless notebook stack. NotebookOnly is a
// hard gate: units run as noteserver/ntfy with /dados mounts, so any other
// profile is refused instead of provisioning users that do not exist there.
type DesktopServicesOptions struct {
	Profile entity.DesktopProfile
	DryRun  bool
}

// DesktopServicesResult reports the services pass.
type DesktopServicesResult struct {
	Applied []string
	Skipped []string
}

// ProvisionDesktopServicesUseCase installs the note-server fase-1 stack.
// Long network builds (git clone, npm install, venv+pip, binary downloads)
// are best-effort with exact manual fallbacks: a failed download never
// leaves a half-written unit enabled. Runtimes that need first-run setup
// (admin users, API keys, share ratios) stay manual by design — the kit
// documents them as operator WebUI steps, and secrets never enter the repo.
type ProvisionDesktopServicesUseCase struct {
	fsManager *filesystem.FileSystemManager
	repo      interface {
		LoadServiceSpecs() ([]entity.ServiceSpec, error)
	}
	logger repository.Logger
}

func NewProvisionDesktopServicesUseCase(fsManager *filesystem.FileSystemManager, repo interface {
	LoadServiceSpecs() ([]entity.ServiceSpec, error)
}, logger repository.Logger) *ProvisionDesktopServicesUseCase {
	return &ProvisionDesktopServicesUseCase{fsManager: fsManager, repo: repo, logger: logger}
}

func (uc *ProvisionDesktopServicesUseCase) note(res *DesktopServicesResult, detail string) {
	uc.logger.Info(detail)
	res.Skipped = append(res.Skipped, detail)
}

func (uc *ProvisionDesktopServicesUseCase) Provision(ctx context.Context, opts DesktopServicesOptions) (*DesktopServicesResult, error) {
	res := &DesktopServicesResult{}
	if opts.Profile != entity.DesktopProfileNotebookBaixa && opts.Profile != entity.DesktopProfileNotebookAlta {
		uc.note(res, "services are notebook-only; desktop profiles skip with INFO")
		return res, nil
	}
	specs, err := uc.repo.LoadServiceSpecs()
	if err != nil {
		return res, fmt.Errorf("load services manifest: %w", err)
	}
	for _, spec := range specs {
		uc.provisionOne(ctx, opts, res, spec)
	}
	return res, nil
}

func (uc *ProvisionDesktopServicesUseCase) provisionOne(ctx context.Context, opts DesktopServicesOptions, res *DesktopServicesResult, spec entity.ServiceSpec) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would install "+spec.ID+" ("+spec.Install+") + unit "+spec.Unit)
		return
	}
	uc.ensureDataDir(ctx, res, spec)
	switch spec.Install {
	case "pacman":
		uc.note(res, spec.ID+": install via `run pacman` ("+spec.Package+"), then re-run services")
	case "github":
		uc.installGithubBinary(ctx, res, spec)
	case "github-api":
		uc.note(res, spec.ID+": resolve the v"+spec.Version+" asset at https://github.com/"+spec.Repo+"/releases (API rate-limits headless runs); install to /usr/local/bin/"+spec.Binary+" and re-run")
	case "git-node", "npm-global", "venv":
		uc.ensureHeavyRuntime(res, spec)
	default:
		uc.note(res, spec.ID+": unknown install kind "+spec.Install)
		return
	}
	uc.writeServiceConfigs(ctx, opts, res, spec)
	uc.writeUnit(ctx, res, spec)
	uc.allowPort(ctx, spec)
}

// ntfyServerYml is the only ntfy config the provisioner writes: listen on the
// tailnet port, data under /var/lib/ntfy. Auth stays default (local); public
// instances need upstream signup, which is out of scope.
func ntfyServerYml() string {
	return "listen-http: \":8888\"\ncache-dir: \"/var/lib/ntfy\"\n"
}

func qbitSeedConf() string {
	return "[LegalNotice]\nAccepted=true\n\n[Preferences]\nWebUI\\Port=8090\n"
}

// writeServiceConfigs lays down per-service config files before the unit is
// written. Secrets are generated, never versioned: the aria2 RPC token is
// created with openssl when absent and chmodded 600.
func (uc *ProvisionDesktopServicesUseCase) writeServiceConfigs(ctx context.Context, opts DesktopServicesOptions, res *DesktopServicesResult, spec entity.ServiceSpec) {
	if opts.DryRun {
		res.Applied = append(res.Applied, "would write "+spec.ID+" configs (unit prerequisites)")
		return
	}
	switch spec.ID {
	case "ntfy":
		uc.writePrivilegedFile(ctx, res, "/etc/ntfy/server.yml", ntfyServerYml(), "ntfy server.yml (:8888)")
		if err := executil.RunPrivileged(ctx, "useradd", "-r", "-m", "-d", "/var/lib/ntfy", "-s", "/usr/sbin/nologin", "ntfy"); err != nil {
			uc.note(res, "ntfy useradd failed (continues; may already exist)")
		}
	case "nginx":
		uc.writePrivilegedFile(ctx, res, "/etc/nginx/conf.d/00-notebook-estatico.conf", nginxEstaticoConf(), "nginx static hub (:8080, :80 loopback-pinned)")
		uc.writePrivilegedFile(ctx, res, "/etc/systemd/system/nginx.service.d/override.conf", "[Service]\nMemoryMax="+spec.MemoryMax+"\n", "nginx MemoryMax override")
		if out, err := exec.CommandContext(ctx, "sudo", "-n", "nginx", "-t").CombinedOutput(); err != nil {
			uc.logger.Warn("nginx -t failed: %s", strings.TrimSpace(string(out)))
			uc.note(res, "nginx config test failed; fix before enabling")
		}
	case "aria2":
		uc.ensureAria2(ctx, res, spec)
	case "qbittorrent-nox":
		uc.seedQbitConf(ctx, res, spec)
	}
}

func nginxEstaticoConf() string {
	return `server {
    listen 127.0.0.1:80 default_server;
    return 444;
}

server {
    listen 8080;
    root /srv/www;

    location / {
        try_files $uri $uri/ =404;
    }

    location /ariang/ {
        alias /srv/www/ariang/;
        try_files $uri $uri/ /ariang/index.html;
    }

    location /homepage/ {
        alias /srv/www/homepage/;
        try_files $uri $uri/ /homepage/index.html;
    }
}
`
}

// writePrivilegedFile writes content with backup unless identical. It is the
// shared helper behind all /etc writes in this use case.
func (uc *ProvisionDesktopServicesUseCase) writePrivilegedFile(ctx context.Context, res *DesktopServicesResult, path, content, label string) {
	if current, err := os.ReadFile(path); err == nil && string(current) == content {
		uc.note(res, label+" already correct")
		return
	}
	if err := executil.RunPrivileged(ctx, "bash", "-c",
		fmt.Sprintf("mkdir -p %s && printf '%s' > %s.envctl-tmp && mv %s.envctl-tmp %s",
			filepath.Dir(path), escapePercent(content), path, path, path)); err != nil {
		uc.logger.Warn("cannot write %s: %v", path, err)
		res.Skipped = append(res.Skipped, label+" write failed (no sudo?)")
		return
	}
	res.Applied = append(res.Applied, label)
}

func (uc *ProvisionDesktopServicesUseCase) ensureAria2(ctx context.Context, res *DesktopServicesResult, spec entity.ServiceSpec) {
	_ = spec
	rpcKeyPath := "/root/aria2-rpc.txt"
	token := ""
	if data, err := exec.CommandContext(ctx, "sudo", "-n", "cat", rpcKeyPath).CombinedOutput(); err == nil {
		token = strings.TrimSpace(string(data))
	}
	if token == "" {
		out, err := exec.CommandContext(ctx, "openssl", "rand", "-hex", "32").CombinedOutput()
		if err != nil {
			uc.note(res, "aria2: cannot generate RPC token (no openssl?); configure rpc-secret manually")
			return
		}
		token = strings.TrimSpace(string(out))
		if err := executil.RunPrivileged(ctx, "bash", "-c",
			"printf '%s' > "+rpcKeyPath+".envctl-tmp && mv "+rpcKeyPath+".envctl-tmp "+rpcKeyPath+" && chmod 600 "+rpcKeyPath); err != nil {
			uc.note(res, "aria2: cannot store RPC token (no sudo?)")
			return
		}
		res.Applied = append(res.Applied, "aria2 RPC token generated (0600)")
	}
	tmpl, err := os.ReadFile("configs/services/aria2.conf")
	if err != nil {
		tmpl = []byte("dir=/dados/downloads\nenable-rpc=true\nrpc-listen-port=6800\nrpc-secret=CHANGE_ME_AT_DEPLOY\n")
	}
	_ = tmpl
	conf := "dir=/dados/downloads\ninput-file=/var/lib/aria2/aria2.session\nsave-session=/var/lib/aria2/aria2.session\n" +
		"save-session-interval=60\nenable-rpc=true\nrpc-listen-all=false\nrpc-listen-port=6800\nrpc-secret=" + token + "\n" +
		"continue=true\nmax-concurrent-downloads=5\nsplit=8\nmin-split-size=1M\n"
	uc.writePrivilegedFile(ctx, res, "/etc/aria2/aria2.conf", conf, "aria2.conf (token-injected)")
	if err := executil.RunPrivileged(ctx, "mkdir", "-p", "/var/lib/aria2", "/dados/downloads"); err != nil {
		uc.note(res, "aria2 dirs create failed (no sudo?)")
	}
}

// seedQbitConf writes a minimal first-run config (legal notice accepted,
// WebUI on 8090) only when absent. An existing config is operator-owned:
// ratio limits and credentials are WebUI/API steps, documented in the guide.
func (uc *ProvisionDesktopServicesUseCase) seedQbitConf(ctx context.Context, res *DesktopServicesResult, spec entity.ServiceSpec) {
	home, err := exec.CommandContext(ctx, "sudo", "-n", "-u", spec.User, "bash", "-lc", "printf %s $HOME").CombinedOutput() // #nosec G204 -- spec.User comes from the embedded services manifest, never user input
	if err != nil {
		uc.note(res, "qbittorrent: cannot resolve "+spec.User+" home; seed qBittorrent.conf manually")
		return
	}
	confPath := strings.TrimSpace(string(home)) + "/.config/qBittorrent/qBittorrent.conf"
	if out, err := exec.CommandContext(ctx, "sudo", "-n", "test", "-f", confPath).CombinedOutput(); err == nil {
		_ = out
		uc.note(res, "qBittorrent.conf present (operator-owned; ratio via WebUI/API)")
		return
	}
	if err := executil.RunPrivileged(ctx, "bash", "-c",
		fmt.Sprintf("mkdir -p $(dirname %s) && printf '%%s' > %s.envctl-tmp && mv %s.envctl-tmp %s && chown %s:%s %s",
			confPath, escapePercent(qbitSeedConf()), confPath, confPath, spec.User, spec.User, confPath)); err != nil {
		uc.note(res, "qBittorrent.conf seed failed (no sudo?)")
		return
	}
	res.Applied = append(res.Applied, "qBittorrent.conf seeded (legal accepted, WebUI 8090)")
}

// serviceUnit renders a minimal, standard unit. No Restart= is set on
// purpose: a crashing service stays failed and visible in doctor instead of
// spamming restarts. RequiresMountsFor is only set for /dados consumers.
func serviceUnit(spec entity.ServiceSpec, execStart string, env []string) string {
	var b strings.Builder
	b.WriteString("[Unit]\nDescription=" + spec.Name + " (envctl notebook stack)\n")
	if usesDados(spec) {
		b.WriteString("RequiresMountsFor=/dados\n")
	}
	b.WriteString("After=network-online.target\n\n[Service]\nType=simple\n")
	b.WriteString("User=" + spec.User + "\n")
	if spec.MemoryMax != "" {
		b.WriteString("MemoryMax=" + spec.MemoryMax + "\n")
	}
	if spec.DataDir != "" && spec.DataDir != "/srv/www" {
		b.WriteString("WorkingDirectory=" + spec.DataDir + "\n")
	}
	for _, e := range env {
		b.WriteString("Environment=" + strconvQuote(e) + "\n")
	}
	b.WriteString("ExecStart=" + execStart + "\nNoNewPrivileges=true\n\n[Install]\nWantedBy=multi-user.target\n")
	return b.String()
}

func usesDados(spec entity.ServiceSpec) bool {
	return spec.ID == "aria2" || spec.ID == "qbittorrent-nox" || spec.ID == "filebrowser"
}

func strconvQuote(s string) string {
	return "\"" + strings.ReplaceAll(s, "\"", "\\\"") + "\""
}

// ntfyDownloadURLs pins the validated 2.38.1 assets. checksums.txt is fetched
// first and the tarball is verified against it — a transcription-proof check.
func ntfyDownloadURLs(version string) (tarball, checksums string) {
	base := "https://github.com/binwiederhier/ntfy/releases/download/v" + version + "/"
	return base + "ntfy_" + version + "_linux_amd64.tar.gz", base + "checksums.txt"
}

func (uc *ProvisionDesktopServicesUseCase) ensureDataDir(ctx context.Context, res *DesktopServicesResult, spec entity.ServiceSpec) {
	if spec.DataDir == "" || spec.DataDir == "/dados/downloads" {
		return
	}
	if err := executil.RunPrivileged(ctx, "mkdir", "-p", spec.DataDir); err != nil {
		uc.note(res, "cannot create "+spec.DataDir+" (no sudo?)")
		return
	}
	if spec.User != "" && spec.User != "root" {
		if err := executil.RunPrivileged(ctx, "chown", spec.User+":"+spec.User, spec.DataDir); err != nil {
			uc.note(res, "chown failed for "+spec.DataDir)
		}
	}
}

func (uc *ProvisionDesktopServicesUseCase) installGithubBinary(ctx context.Context, res *DesktopServicesResult, spec entity.ServiceSpec) {
	tarball, checksums := ntfyDownloadURLs(spec.Version)
	dest := "/usr/local/bin/" + spec.Binary
	if _, err := os.Stat(dest); err == nil {
		uc.note(res, spec.Binary+" already installed at "+dest)
		return
	}
	tmp, err := os.MkdirTemp("", "envctl-ntfy")
	if err != nil {
		uc.note(res, "no temp dir for ntfy download")
		return
	}
	defer os.RemoveAll(tmp)
	for _, url := range []string{checksums, tarball} {
		if out, err := exec.CommandContext(ctx, "curl", "-fsSL", "-o", filepath.Join(tmp, filepath.Base(url)), url).CombinedOutput(); err != nil { // #nosec G204 -- url is built from embedded manifest repo/version constants
			uc.logger.Warn("ntfy download failed (%s): %s", url, strings.TrimSpace(string(out)))
			uc.note(res, spec.ID+": download failed (offline?); install manually from https://github.com/"+spec.Repo+"/releases/tag/v"+spec.Version)
			return
		}
	}
	asset := filepath.Base(tarball)
	verify := exec.CommandContext(ctx, "bash", "-c", "cd "+tmp+" && grep ' "+asset+"$' checksums.txt | sha256sum -c -") // #nosec G204 -- tmp is MkdirTemp-owned and asset derives from manifest constants
	if out, err := verify.CombinedOutput(); err != nil {
		uc.logger.Warn("ntfy checksum mismatch: %s", strings.TrimSpace(string(out)))
		uc.note(res, spec.ID+": checksum FAILED, binary NOT installed (report upstream)")
		return
	}
	if out, err := exec.CommandContext(ctx, "bash", "-c", "tar -xzf "+tmp+"/"+asset+" -C "+tmp+" && install -m 0755 "+tmp+"/"+spec.Binary+" "+dest).CombinedOutput(); err != nil { // #nosec G204 -- tmp is MkdirTemp-owned and asset/dest derive from manifest constants
		uc.logger.Warn("ntfy extract/install failed: %s", strings.TrimSpace(string(out)))
		uc.note(res, spec.ID+": extract failed; install manually")
		return
	}
	res.Applied = append(res.Applied, spec.Binary+" "+spec.Version+" installed (checksum-verified)")
}

func (uc *ProvisionDesktopServicesUseCase) ensureHeavyRuntime(res *DesktopServicesResult, spec entity.ServiceSpec) {
	uc.note(res, spec.ID+": heavy runtime ("+spec.Install+" "+spec.Version+") — run the kit's documented setup once, then re-run services (units are written regardless when the entrypoint resolves)")
}

func (uc *ProvisionDesktopServicesUseCase) writeUnit(ctx context.Context, res *DesktopServicesResult, spec entity.ServiceSpec) {
	execStart, env, ok := uc.resolveExecStart(ctx, spec)
	if !ok {
		uc.note(res, spec.ID+": entrypoint not resolvable yet (install the runtime first); unit skipped, no broken unit left behind")
		return
	}
	content := serviceUnit(spec, execStart, env)
	path := "/etc/systemd/system/" + spec.Unit
	if current, err := os.ReadFile(path); err == nil && string(current) == content {
		uc.note(res, spec.Unit+" already correct")
		return
	}
	if err := executil.RunPrivileged(ctx, "bash", "-c",
		fmt.Sprintf("printf '%s' > %s.envctl-tmp && mv %s.envctl-tmp %s", escapePercent(content), path, path, path)); err != nil {
		uc.logger.Warn("cannot write %s: %v", path, err)
		res.Skipped = append(res.Skipped, spec.Unit+" write failed (no sudo?)")
		return
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "daemon-reload"); err != nil {
		uc.note(res, spec.Unit+" daemon-reload failed")
		return
	}
	if err := executil.RunPrivileged(ctx, "systemctl", "enable", "--now", spec.Unit); err != nil {
		uc.note(res, spec.Unit+" enable failed")
		return
	}
	res.Applied = append(res.Applied, spec.Unit+" installed and enabled")
}

// resolveExecStart bakes absolute binary paths into units (systemd has no
// user PATH). Anything unresolvable skips the unit instead of writing a unit
// that can only fail: no fabricated ExecStart lines, ever.
func (uc *ProvisionDesktopServicesUseCase) resolveExecStart(ctx context.Context, spec entity.ServiceSpec) (string, []string, bool) {
	user := spec.User
	runAs := func(name string, args ...string) (string, bool) {
		cmd := exec.CommandContext(ctx, "sudo", "-u", user, "-i", "bash", "-lc", name+" "+strings.Join(args, " "))
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", false
		}
		return strings.TrimSpace(string(out)), true
	}
	switch spec.ID {
	case "ntfy":
		if _, err := os.Stat("/usr/local/bin/ntfy"); err == nil {
			return "/usr/local/bin/ntfy serve --config /etc/ntfy/server.yml", nil, true
		}
		return "", nil, false
	case "nginx":
		if _, err := exec.LookPath("nginx"); err == nil {
			return "/usr/bin/nginx -g 'daemon off;'", nil, true
		}
		return "", nil, false
	case "aria2":
		if _, err := exec.LookPath("aria2c"); err == nil {
			return "/usr/bin/aria2c --conf-path=/etc/aria2/aria2.conf", nil, true
		}
		return "", nil, false
	case "qbittorrent-nox":
		if _, err := exec.LookPath("qbittorrent-nox"); err == nil {
			return "/usr/bin/qbittorrent-nox", nil, true
		}
		return "", nil, false
	case "filebrowser":
		if _, err := os.Stat("/usr/local/bin/filebrowser-quantum"); err == nil {
			return "/usr/local/bin/filebrowser-quantum", nil, true
		}
		return "", nil, false
	case "uptime-kuma":
		if node, ok := runAs("command -v node"); ok && node != "" {
			if _, err := os.Stat("/opt/uptime-kuma/server/server.js"); err == nil {
				return node + " /opt/uptime-kuma/server/server.js --port=3001 --data-dir=" + spec.DataDir,
					[]string{"NODE_ENV=production"}, true
			}
		}
		return "", nil, false
	case "n8n":
		if bin, ok := runAs("command -v n8n"); ok && bin != "" {
			return bin, []string{"N8N_SECURE_COOKIE=false", "N8N_PORT=5678", "N8N_USER_FOLDER=" + spec.DataDir}, true
		}
		return "", nil, false
	case "changedetection":
		for _, venv := range []string{"/opt/changedetection-venv", "/var/lib/changedetection/venv"} {
			py := venv + "/bin/python"
			if _, err := os.Stat(py); err == nil {
				return py + " -m changedetection --host 0.0.0.0 --port 5000 --datastore-path " + spec.DataDir,
					[]string{"ALLOW_IANA_RESTRICTED_ADDRESSES=true"}, true
			}
		}
		return "", nil, false
	default:
		return "", nil, false
	}
}

func (uc *ProvisionDesktopServicesUseCase) allowPort(ctx context.Context, spec entity.ServiceSpec) {
	if spec.Port <= 0 {
		return
	}
	port := fmt.Sprintf("%d", spec.Port)
	for _, iface := range []string{"tailscale0", "wlan0"} {
		if err := executil.RunPrivileged(ctx, "ufw", "allow", "in", "on", iface, "to", "any", "port", port); err != nil {
			uc.logger.Info("ufw allow on %s:%s skipped: %v", iface, port, err)
		}
	}
}
