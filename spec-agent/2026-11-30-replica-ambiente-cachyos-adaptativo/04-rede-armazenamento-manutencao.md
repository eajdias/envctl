# Task 04 — Rede + armazenamento + manutenção (desktop btrfs vs notebook ext4 headless)

## Escopo

Entra desktop: `05-rede` (NM DNS Cloudflare v4+v6, `chrony time.cloudflare+a.st1.ntp.br`, `ufw deny-in/allow-out + 22 só 192.168/16 + 1716 + 27031:27036`, `avahi+nss-mdns mdns_minimal`, `sshd key-only AllowUsers`, `geoclue` off, sem xrdp/samba), `03-armazenamento` (`btrfs-progs snapper snap-pac limine-snapper-sync btrfs-assistant smartmontools hdparm exfatprogs`, `fstrim.timer`, `snapper root 5d/3s/10`, `btrfs-scrub-monthly.timer`, fstab `/mnt/games ext4 noatime,nofail` + `/mnt/ROMS exfat uid/gid` como check+guia — **particionar `sda` NUNCA auto**, U5), `12-manutencao` (`health-check.sh` + `kit-check.sh` + `limpeza-caches.sh` portados para `configs/bin/desktop-health-check` executável, timers `paccache snapper-timeline btrfs-scrub plocate-updatedb cachyos-rate-mirrors`, sem auto-update: remove `pacman-syu-weekly`, `arch-update.timer Hidden=true`).
Entra notebook-baixa (note-server real): `logind 99-server.conf ignore` 3x tampa fechada, rede DHCP `wlan0 rtl8192ce` + `enp2s0f5` down (nada a aplicar além de audit), `systemd-timesyncd` padrão (NÃO `chrony`), `sshd 99-local.conf Password yes + Pubkey yes + Root no` (diverge do desktop key-only — por perfil), `ufw` só 22 + portas serviços só em `tailscale0`/`wlan0` (`allow in on <iface>` 1/porta, multiprotocolo falha mudo — task 08), `sudo NOPASSWD ALL` auditado, storage ext4 sem snapper/limine/scrub: `/` ext4 + `/boot` vfat + zram Calamares, `sdb1` 1TB ext4 `/dados nofail,automount` + `RequiresMountsFor`, `smartd DEVICESCAN -n standby` + backup `.bak`, `hdparm-idle.timer` 15min → `-y` após 1h sem I/O (ASM1051E ignora `-S`, `power/control=on`), `fstrim` semanal irrelevante, `plocate-updatedb` off, `health-check.sh` notebook (MSR par, `scaling_max 1500000`, 3 units, `--failed` vazio, `/<85%`, SMART, `AC0=1`, sem `BAT`, `opencode` presente) como `configs/bin/notebook-health-check`.
NÃO entra: particionamento/format (`particionar-sda.sh` vira doc + guard `só com backup`), RTC dual-boot além de `timedatectl set-local-rtc 0` auditado.

## Arquivos

- criar: `configs/bin/desktop-health-check` (+ `desktop-clean-caches`?), `configs/chrony.conf`, `configs/sshd-99-cachyos.conf`, `configs/ufw-rules.sh` (ou manager), `configs/snapper-limine/*`, `manifests/desktop_network.yaml` ou seção em `shell.yaml` (`merge: ssh_hosts` já existe; ufw/sshd como `type: Command` auditável)
- modificar: `internal/usecase/provision_shell.go` (rede/storage como categorias), `internal/usecase/doctor_audit.go` (checks `ufw/sshd/chrony/DNS/fstrim/snapper/limine-snapper`), `manifests/shell.yaml` (`envctl_verify` pattern para novos bins executáveis)
- testar: `provision_shell_*_test.go`, `doctor_audit_test.go`, `config_merge_test.go`

## Passos

- [ ] versionar templates sem segredo (`chrony.conf` desktop, `timesyncd` notebook = padrão auditado, `sshd_config.d/99` por perfil com `merge:` distinto, udev já na 03) com `seed_if_missing` onde usuário edita; `sshd` desktop (`key-only`) e notebook (`Password yes`) em arquivos diferentes (`99-cachyos.conf` vs `99-notebook.conf`) — nunca o mesmo arquivo, nunca downgrade cruzado
- [ ] `ufw`: PROIBIDO `ufw --force reset` no provisioning (apaga tailnet/ssh e trava remoto); só `allow` aditivo + `enable` se inativo; `ufw allow in on tailscale0/wlan0` 1 porta por vez (loop, nunca mult-porta); `RunPrivileged` + `SudoPreflight`
- [ ] `chrony` vs `timesyncd`: ao habilitar um, desabilita o outro (`systemctl disable --now`) — nunca os dois ativos; `nsswitch.conf` merge preservando resto (pattern `mergeKwinrcCompositing`) + backup + `getent hosts` pós-apply
- [ ] snapper desktop: só se `findmnt -n -o FSTYPE /` == `btrfs`; `create-config` se ausente + `set-config`; `limine-snapper-sync enable` só se `/etc/default/limine` existe; nunca tocar ESP Windows; notebook ext4: skip snapper/limine/scrub com INFO explícito (não WARN falso)
- [ ] fstab: `/mnt/games` e `/dados` sempre com `nofail,x-systemd.automount`; pré-checa `blkid UUID` existe; nunca escreve sem backup; `findmnt --verify` pós-apply; sem isso boot trava com USB desplugado
- [ ] health-checks como `config_file executable:true` → `~/.local/bin/` (`desktop-health-check` + `notebook-health-check` + `verificar-800mhz.sh` + `verificar-disco.sh` espelhos); `doctor` chama em INFO, não como gate bloqueante
- [ ] notebook: `smartd -n standby` + `hdparm-idle.timer` state em `/run` (tmpfs); `fstrim` mantém; swapfile só se OOM (INFO)

## Critérios de aceite

- Dado `ufw` inativo, Quando `doctor`, Então WARN com `run desktop --with-rede`; após run, `ufw status: active` + `22 só LAN` (desktop) ou `22 + tailnet` (notebook)
- Dado `/mnt/games` ausente (desktop) ou `/dados` ausente (notebook), Quando `doctor`, Então INFO com guia (nunca formata sozinho)
- Dado `baloo` reativado pós-update Plasma, Quando `doctor`, Então WARN (previsto no kit desktop); dado MSR ímpar, Quando `doctor notebook`, Então WARN com `journalctl -t disable-bd-prochot` (não verde falso)

## Verificação

```bash
go test ./internal/usecase/ -run TestDoctorAudit -v
go test ./internal/usecase/ -run TestProvisionShell -v
./configs/bin/desktop-health-check  # espelho do kit: 0 FAILs
```

## Rollback

`ufw --force reset` reverso via backup; `sshd_config.d/99` deletável; `sysctl --system` + `udevadm control --reload`; snapper configs removíveis; `Hidden=true` do tray revertível. `sda` sem rollback — por isso manual.

## Resultado esperado

`run desktop --with-rede` converge rede/storage/manut; `doctor` cobre DNS/NTP/ufw/sshd/fstrim/snapper; `health-check` verde.
