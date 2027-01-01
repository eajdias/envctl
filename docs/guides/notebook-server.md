# Notebook server (note-server) — headless services

Provision: `envctl run services` (or `run desktop --profile notebook-baixa --with-servicos`)
on the notebook. All privileged writes go through sudo with backup; secrets
are generated, never versioned.

## What the provisioner does

- Installs runtimes: `ntfy` 2.38.1 (GitHub tarball, checksum-verified),
  `nginx` + `aria2` + `qbittorrent-nox` (pacman), `uptime-kuma` (git tag
  v2.5.12, needs one `npm install --omit=dev` in /opt/uptime-kuma as
  noteserver), `n8n` 2.35.7 (`npm i -g` in the service user's mise Node),
  `changedetection` 0.70.4 (pip venv), `filebrowser-quantum` 2.0.2
  (resolve the linux/amd64 asset at the GitHub release page — API
  rate-limits headless runs — install to /usr/local/bin/filebrowser-quantum).
- Writes the 8 units (MemoryMax per service, `RequiresMountsFor=/dados` only
  for aria2/qbit/filebrowser), enables them, opens each port on
  `tailscale0` + `wlan0` only (one `ufw allow in on <iface>` per port).
- Generates `/root/token-aria2.txt` (0600) once; seeds `qBittorrent.conf`
  (`[LegalNotice] Accepted=true`, WebUI 8090) only when absent.

## First-run manual steps (operator, WebUI/API — never in the repo)

- Kuma (`:3001`): create the admin account on first visit.
- n8n (`:5678`): owner via `POST /rest/owner/setup`; login uses
  `emailOrLdapLoginId`; needs `N8N_SECURE_COOKIE=false` behind plain HTTP on
  the tailnet (transport is WireGuard-encrypted; port opens only on
  `tailscale0`/`wlan0`).
- changedetection (`:5000`): API key in
  `/var/lib/changedetection/datastore/changedetection.json`
  (`api_access_token`); `ALLOW_IANA_RESTRICTED_ADDRESSES=true` is set in the
  unit because the tailnet is a private IP range.
- qBittorrent (`:8090`): change `admin`/`adminadmin` (Tools → Options →
  WebUI); set share ratio limit 0 + "pause on completion" (no seeding).
- FileBrowser (`:8091`): create admin on first visit; root is `/dados`;
  v2 database is incompatible with v1 — start fresh (a v1 db backup, if any,
  stays wherever it was).
- Aria2 (`:6800` RPC): token in `/root/token-aria2.txt` (0600), already set
  in `aria2.conf` and AriaNg.
- Populate `/srv/www` with the versioned statics (IT-Tools, AriaNg, Dashy);
  nginx serves `:8080` on the tailnet, stock `:80` answers loopback only.

## Verify

`systemctl is-active ntfy nginx aria2 qbittorrent-nox filebrowser uptime-kuma n8n changedetection`
+ `curl` each port on the tailnet IP. `envctl doctor` reports per-service
state (WARN only when adopted but down).
