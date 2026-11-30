# Task 08 — Serviços headless note-server (ntfy/nginx/aria2/qbit/filebrowser/kuma/n8n/changedetection)

## Escopo

Entra: fase 1 `07-servicos` do notebook como `--with-servicos` (só `notebook-baixa`/`notebook-alta`, nunca desktop): `ntfy 2.38.1` bin GitHub checksum + `ntfy.service` 150M user `ntfy` :8888 `/var/lib/ntfy`, `nginx 1.30.7` + estáticos `/srv/www/*` + override 100M `:8080` (`/ /ariang/ /homepage/`; stock `:80` preso `127.0.0.1`), `aria2 1.37` 150M :6800 RPC token `/root/token-aria2.txt 600` + `/var/lib/aria2` + `/dados/downloads`, `qbittorrent-nox 5.3` 400M :8090 `ratio 0 pause` (`max_ratio=0/enabled/act=0` + `Session\GlobalMaxRatio=0`), `filebrowser-quantum 2.0.2` bin 300M :8091 `/var/lib/filebrowser-quantum` raiz `/dados`, `uptime-kuma 2.5.12` git + Node 22.23.5 mise 450M :3001 `/var/lib/uptime-kuma` (`--port= --data-dir=` com `=`), `n8n 2.35.7` npm mise 1G :5678 `/var/lib/n8n` + `N8N_SECURE_COOKIE=false` (HTTP tailnet via WireGuard), `changedetection 0.70.4` pip venv 400M :5000 + `ALLOW_IANA_RESTRICTED_ADDRESSES=true` + `api_access_token`. Comum: `RequiresMountsFor=/dados` + fstab `nofail,automount`, `ufw allow in on tailscale0|wlan0` 1 porta por vez, `linger` user, Node via mise pinado (repo quebrado `libsimdjson`).
NÃO entra: senhas/tokens/keys (`CREDENCIAIS.md`, `token-aria2.txt`, `service.json`, admin WebUI, `api_access_token`) — nunca no repo; criação admin (Kuma/FileBrowser/qbit) via WebUI manual documentada.

## Arquivos

- criar: `manifests/services.yaml` (novo: `services` com `unit/memorymax/user/port/datadir`), `configs/services/*.service` + `*.timer` templates, `configs/nginx-estatico.conf`, `configs/aria2.conf`, `configs/qbit-setpreferences.json`
- modificar: `internal/usecase/provision_services.go` (novo, pattern `gaming.go` + `SudoPreflight`), `internal/ui/cli/run.go` (`run services` + `--with-servicos`), `internal/usecase/doctor_services.go` (novo: `systemctl is-active` + `curl :port` smoke + `RequiresMountsFor`), `docs/os-and-agent-matrix.md`, `docs/guides/notebook-server.md` (novo)
- testar: `provision_services_test.go`, `doctor_services_test.go`

## Passos

- [ ] modelar `ServiceSpec{Unit, MemoryMax, User, Port, DataDir, RequiresMountsFor}` + NOVO loader `LoadServicesSpec` em `manifest_repo.go` + testes (só existem `LoadPerformanceSpec/LoadLinuxDebloatSpec`); download binários GitHub com `sha256` pinado (PROVADO `ntfy v2.38.1 linux_amd64.tar.gz + checksums.txt`, `filebrowser-quantum v2.0.2-stable` fork gtsteffaniak com migração v1→v2 incompatível — começar do zero + backup sqlite) + `chmod +x` + `verify`
- [ ] units com `MemoryMax` por serviço (150M–1G) + `WantedBy=multi-user.target` + `RequiresMountsFor=/dados` exato do fstab; `loginctl enable-linger <user>` pré-requisito para user units; PATH do serviço inclui mise shims absoluto (`/home/<user>/.local/share/mise/shims`) ou binário absoluto — nunca `mise` bare
- [ ] `ufw allow in on <iface>` 1 porta por vez; se `tailscale0` ausente, registra INFO e retry no `doctor` (não falha provision); `doctor` curl com retry 3x timeout 8s (kuma/npm lentos)
- [ ] units com `MemoryMax` por serviço (150M–1G) + `WantedBy=multi-user.target`; nginx override; kuma `ExecStart` com `=`; n8n/changedetection envs tailnet
- [ ] `ufw allow in on <iface>` 1 porta por vez (loop, nunca mult-porta); `doctor` curl `127.0.0.1:port` + `tailscale0` smoke
- [ ] qbit `ratio 0 pause` via API só após admin trocar `adminadmin` (auth); se auth falha = INFO manual, nunca reseta senha; FileBrowser v2 do zero com backup do `filebrowser.sqlite` v1; `hdparm-idle` já na 04
- [ ] binds de segurança: `nginx :80` só `127.0.0.1`, `:8080` só tailnet/wlan; `N8N_SECURE_COOKIE=false` + `ALLOW_IANA...=true` só aceitos com bind tailnet (nunca `0.0.0.0`); documenta que transporte é WireGuard; `/var/lib/*` `chown <user>` + `0700` onde tem token
- [ ] TDD RED: `TestServicesInstallNtfy` sem binário falha; GREEN instala + smoke `:8888`

## Critérios de aceite

- Dado `notebook-baixa --with-servicos --dry-run`, Quando executa, Então lista 8 units + portas sem escrever
- Dado serviço inativo, Quando `doctor`, Então WARN com `run services`; após run, `systemctl is-active` + `curl :port 200`
- Dado segredo presente no diff, Quando `go test/grep`, Então falha (zero PII)

## Verificação

```bash
go test ./internal/usecase/ -run TestServices -v
for p in 8888 8080 3001 8090 8091 5678 5000; do curl -s -o /dev/null -w "$p %{http_code}\n" --max-time 8 http://127.0.0.1:$p/; done
go build ./... && go vet ./...
```

## Rollback

`systemctl disable --now <unit>` por serviço; `/var/lib/*` preservado (dados nunca apagados); `rm` units/templates + `daemon-reload`; ufw rules deletadas por iface/porta. Binários GitHub removíveis. Rollback dados: backup `/var/lib` pré-run.

## Resultado esperado

`run desktop --profile notebook-baixa --with-servicos` reproduz fase 1; `doctor services` verde; WebUIs respondem na tailnet.
