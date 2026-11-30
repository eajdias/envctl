# Task 03 — Performance tuning desktop + notebook-baixa (kernel/zram/tmp/sysctl/limine/scX/BD-PROCHOT)

## Escopo

Entra: `02-kernel-energia` do kit como perfil `desktop-*`: `linux-cachyos` (+ LTS fallback INFO), governor `performance` via `cpupower.service`, `power-profiles-daemon performance` + fix shebang `/usr/bin/python3`, `irqbalance/thermald`, `zram 12G lz4` + override udev `30-zram.rules 150→20` + `vm.swappiness=20 vfs_cache_pressure=50 dirty_*` em `99-cachyos-perf.conf`, `/tmp tmpfs 8G`, `MAKEFLAGS=-j8 mold ccache 20G ParallelDownloads=10`, `98-bbr.conf`, PipeWire quantum 512 (user), `99-hdd-perf.rules` (rotacional `mq-deadline`+`hdparm`, SSD `none`), THP `madvise` + `pcie_aspm performance usbcore.autosuspend=-1 nowatchdog` + `ppfeaturemask` via `/etc/default/limine` + `limine-update`, `scx_lavd` (teste 1 semana, reversível em segundos), `ananicy-cpp` instalado mas desabilitado neste hardware, `preload/grub-btrfs` removidos.
Entra notebook-baixa (note-server real): governor `schedutil` intel_cpufreq (performance NÃO destrava EC), `linux-cachyos-lts 6.18` + fallback, `msr-tools` + `disable-bd-prochot.sh` + `msr.conf` + 3 units (`disable-bd-prochot.service` boot + `-resume.service` 4 sleep targets + `-monitor.timer` 30s `OnBootSec=1min`), `wrmsr 0x1FC bit0=0` idempotente com log `CORRIGIDO/CORRECAO FALHOU`, `ignore_ppc=0`, lockdown `[none]` auditado (wrmsr bloqueado se `integrity`), `bfq` no HDD giratório (não `mq-deadline`/`none`), zram Calamares 7.2G mantido (não 12G), `preload+prelockd` presentes (NÃO remover), `logind ignore` tampa fechada (task 04), sem `scx/mold/ccache-20G/ppfeaturemask/mitigations`.
NÃO entra sem `--with-tuning-arriscado`: `mitigations=off` (decisão 30/11 opt-in com confirmação), OC `mclk 1750→1900` (só script `testar/reverter-mclk.sh` versionado, nunca auto-aplicado). `ppfeaturemask=0xffffffff` também atrás da mesma flag.

## Arquivos

- modificar: `manifests/performance_cachyos.yaml` (packages + `sysctls` + `tiers` por RAM + `zram` policy), `internal/usecase/provision_performance.go` (`validatePerformanceSpec` — aceitar sysctls só com perfil desktop), `internal/infra/performance/{sysctl_manager,zram_manager,dropin,limine_tmp_udev}.go` (novo `limine_manager` + `tmpfs_manager` se não existir), `internal/usecase/doctor_linux_performance.go` (audita override udev, `/tmp` cap, `sched_ext`, governor)
- testar: `performance_options_test.go`, `sysctl_intent_audit_test.go`, `zram_swappiness_test.go`, `doctor_linux_performance_test.go`

## Passos

- [ ] estender `PerformanceSpec` com `tmpfs/udev/limine` ou reusar `sysctls` + managers; manter `performanceSysctlIntent` fonte única (run e audit usam mesma função)
- [ ] implementar `Ensure` idempotente: `zram-generator.conf lz4`, override udev, `sysctl.d/99-*.conf`, `fstab /tmp`, `udev 99-hdd-perf.rules`, `makepkg.conf.d/cachyos-perf.conf`, `limine` merge via `applyLimineCmdline` (reuso `gaming.go`)
- [ ] `scx_lavd enable --now` só com `--with-performance` desktop (nunca notebook-baixa); documentar protocolo reversão 1 semana
- [ ] notebook-baixa: `msr-tools` + units BD-PROCHOT via `RunPrivileged` + `SudoPreflight` + precondição `lockdown=[none]` e `SecureBoot off` (se `integrity`, aborta com INFO, nunca `wrmsr`); `bfq` = não fazer nada (preserva default; NÃO força `mq-deadline`); zram Calamares intacto; `preload` NUNCA removido neste perfil (guard por perfil); `lockdown` auditado em INFO
- [ ] escala por hardware (anti-OOM/anti-disco-cheio): `/tmp` = `min(8G, 25% RAM)` (notebook 8GB → 2G, não 8G); `MAKEFLAGS=-j$(nproc)` (B800 2C → `-j3`, não `-j8`); `ccache` 5G notebook vs 20G desktop; `ParallelDownloads=10` só desktop SSD
- [ ] bootloader guard: só edita `/etc/default/limine` se arquivo existe + `limine-update` presente; backup `.envctl-bak`; notebook ext4 sem btrfs → skip `limine-snapper-sync` com INFO
- [ ] TDD RED: `TestCachyOSAcceptsSysctlWithDesktopProfile` falha na trava atual; GREEN libera condicional + `TestNotebookLowKeepsPreloadAndSchedutil`

## Critérios de aceite

- Dado CachyOS sem flag desktop, Quando `run performance`, Então só `zram-generator` (comportamento atual preservado)
- Dado `--profile desktop-atual --dry-run`, Quando executa, Então lista drop-ins sem escrever
- Dado `swappiness=150` (culpado zram-generator), Quando `doctor`, Então WARN com hint do override (não verde falso)

## Verificação

```bash
go test ./internal/usecase/ -run TestPerformance -v
go test ./internal/infra/performance/ -v
go build ./... && go vet ./... && golangci-lint run --new-from-rev=origin/main
```

## Rollback

Drop-ins em `/etc/sysctl.d/90-envctl*`, `/etc/udev/rules.d/30-zram.rules`, `/etc/systemd/zram-generator.conf` têm backup `.bak`; `limine` backup `.envctl-bak` + `limine-update` reverso; `scx_lavd disable --now` em segundos. Irreversível sem aprovação: `mitigations=off`, formatação — ficam fora do auto-apply.

## Nota de implementação (desvio seguro da spec original)

A spec previa estender `performance_cachyos.yaml` com sysctls + relaxar
`validatePerformanceSpec` (breaking change no `run performance`/`run cachyos`).
Implementado o equivalente mais seguro: **nenhuma mudança no manifesto nem no
validador** — o tuning vive em código versionado + testes (`desktop_tuning.go`,
padrão `gaming.go`: `scxLoaderConfig`/`lactConfigFor` já moram em código) e o
`doctor` audita pelo gate de adoção (sem marcadores = INFO, nunca WARN).
`run performance`/`run cachyos` continuam idênticos (só `zram-generator`).
Motivo: `performanceSysctlIntent` é fonte única de run+audit; dividi-la por
perfil criaria duas verdades e um WARN falso em toda máquina CachyOS stock.

## Resultado esperado

`run desktop --profile desktop-atual --with-performance` reproduz tuning 02 (dry-run lista 11 intents; sem `--with-tuning-arriscado` os 2 flags de risco ficam de fora); `run desktop --profile notebook-baixa --with-performance` instala só BD-PROCHOT + /tmp dimensionado; `doctor Performance` OK em máquina adotada e INFO em stock; reboot + `health-check.sh` do kit sem FAILs.
