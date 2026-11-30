# Task 05 — Gaming + emus (snes9x/rmg seeds) — IMPLEMENTADO 30/11 (desvio seguro)

## Desvio registrado (menor escopo, zero regressão)

- X11: a spec previa remover/gatear `plasma-x11-session`, mas o main já removeu o quarteto (`gaming.yaml` + doctor sem `/usr/bin/X`; ver CHANGELOG) — nada a fazer.
- Split `gaming core vs extra`: NÃO feito (quebraria `run gaming` atual; default mantido). MANGOHUD global e libraryfolders ficam no `desktop-health-check` portado (task 04), sem WARN no doctor.
- DuckStation AppImage SSE2: NÃO migrado (live `duckstation-qt-bin` funciona aqui; AUR→AppImage quebraria updater de quem usa; documentar no guia, não no código).
- mGBA/melonDS: sem seed (kit não gerencia esses configs; ficam default). Seeds adicionados só onde o kit gerencia arquivo com chaves provadas: `snes9x` (destino XDG provado no upstream `gtk_config.cpp:get_config_dir`), `rmg` (destino provado ao vivo `~/.config/RMG/mupen64plus.cfg` + kit `.bak`).

## Escopo original (referência)

## Escopo

Entra: `07-jogos` enxuto do kit (`steam protonup-qt mangohud lib32-mangohud gamemode lib32-gamemode gamescope wine winetricks vulkan-tools`, `proton-cachyos` padrão via ProtonUp-Qt + GE-Proton, runtimes EAC/BattlEye via UI — steamcmd anônimo bloqueado, library `/mnt/games/SteamLibrary` via `libraryfolders.vdf` + `steamapps/` pré-criado, `gamemoderun %command%`, `MANGOHUD=1` + `MangoHud.conf`) + `08-emuladores` 12 (`retroarch dolphin-emu ppsspp snes9x-gtk mgba-qt` repo + `pcsx2 cemu melonds azahar rmg` AUR + `libretro-nestopia` + DuckStation **SSE2 AppImage oficial** `~/Applications/` com updater, nunca AUR; saves `~/Emuladores/saves` SSD, BIOS `~/Emuladores/bios`, ROMs `/mnt/ROMS`; Vulkan exceto melonDS OpenGL, PGXP off; `apontar-configs.sh` portado como `merge:` + `test-open-emulators.sh` como `desktop-test-emulators`).
Adaptação: sem AVX2 → `pcsx2` (não `-latest-bin`), DuckStation SSE2, sem `eden/vita3k/eden standard/proton _v3` (skip + INFO); com AVX2 → permite `pcsx2-latest-bin duckstation-qt-bin eden-legacy/standard` via `edenURL(avx2)` + smoke SIGILL já existente. `heroic/lutris/sunshine/umu/skyscraper/hactool/plasma-x11` do `gaming.yaml` viram `--with-gaming-extra` opt-in (kit não usa).
NÃO entra: BIOS/keys/ROMs (legal, manual), 19 `MANTER_WINDOWS*` (nunca instalar).

## Arquivos

- modificar: `manifests/gaming.yaml` (split `gaming` vs `gaming-extra`, `os: arch,cachyos`, `paru` para AUR), `manifests/shell.yaml` (`gaming.conf` + `MangoHud.conf` já seed + 9→12 `emulator_*` seeds: adicionar `mgba snes9x melonds rmg nestopia`, corrigir `duckstation` para AppImage path), `configs/emulators/*` (+ novos `.ini/.cfg`), `configs/gaming.conf` (`MESA_SHADER_CACHE_MAX_SIZE=12G RADV_PERFTEST=gpl` já existe — conferir `MANGOHUD=1` em `/etc/environment` como `type: Command` auditável)
- modificar: `internal/usecase/gaming.go` (`applyLimineCmdline` reuso, `cpuHasAVX2`, `provisionEden` gate, novo `provisionDuckStationSSE2` + `seedEmulatorConfigs`), `internal/usecase/doctor_gaming.go` (`emulator-config *` 12 + `cpu-capability` + `/mnt/games` + `libraryfolders.vdf`)
- testar: `gaming_test.go`, `internal/infra/embedded/emulator_configs_test.go` (`TestShellManifestDeclaresEmulatorConfigs` trava paridade), `doctor_audit_test.go`

## Passos

- [ ] NÃO quebrar `run gaming` atual: default mantém lista completa (heroic/lutris/sunshine/umu/etc); kit mínimo vira `--gaming-profile=kit` (ou `--with-games=min`); documenta migração + `doctor INFO` quando kit difere do full. Sem rename silencioso de comportamento.
- [ ] `MANGOHUD=1`: NUNCA edita `/etc/environment` direto (afeta todos, reboot, parse frágil); usa `/etc/environment.d/gaming.conf` (já existe como seed `gaming.conf`); `doctor` lê drop-in, não `/etc/environment`
- [ ] implementar seleção AVX2: `edenURL(hostHasAVX2())` + gate `if !hostHasAVX2 skip Eden standard/vita3k/proton _v3` + smoke `--version` com timeout (pattern `smokeEden`: 134/139/159 = crash, 124 = GUI-timeout OK); DuckStation SSE2 pinado por versão + `sha256` + `fuse2` dep + `chmod +x` + `.desktop` com quoting
- [ ] portar `apontar-configs.sh` como merges idempotentes (`linkdir` BIOS, `Dolphin.ini GFXBackend Vulkan`, `retroarch video_driver vulkan`, `ppsspp Backend 3`, `pcsx2 Renderer 14`, `duckstation Renderer Vulkan 5x`, `azahar api 2 4x async`, `cemu mlc/GamePaths`, `rmg/snes9x` paths) — nunca overwrite (`seed_if_missing` + merge); `pcsx2` vs `pcsx2-latest-bin` resolvido por probe (`paru -Si`), não chute
- [ ] `libraryfolders.vdf`: exige Steam fechado (`pgrep -x steam` vazio), backup `.bak`, pré-cria `steamapps/` antes de editar, valida balanceamento de chaves; sem Steam fechado = INFO, nunca escreve
- [ ] `MANGOHUD` drop-in + `MangoHud.conf` seed; `doctor` acusa drift em INFO (tunável)
- [ ] TDD RED: `TestEmulatorConfigParity12` falha com 9; GREEN com 12

## Critérios de aceite

- Dado i7-2600 sem AVX2, Quando `run desktop --with-emuladores`, Então instala `pcsx2` + DuckStation SSE2, skippa `eden standard/vita3k`, `doctor cpu-capability INFO x86-64-v2`
- Dado `~/.config/dolphin-emu/Dolphin.ini` editado, Quando re-run, Então preserva edição (só merge das 3 chaves)
- Dado Steam sem library, Quando `doctor Gaming`, Então INFO com guia `mkdir steamapps + libraryfolders.vdf` (nunca escreve sozinho sem Steam fechado)

## Verificação

```bash
go test ./internal/usecase/ -run TestGaming -v
go test ./internal/infra/embedded/ -run TestShellManifestDeclaresEmulatorConfigs -v
go test ./internal/usecase/ -run TestDoctorGaming -v
```

## Rollback

`pacman -R` unitário (nunca `-Rns` em gaming — orfana `cachyos-settings`); AppImages em `~/Applications` deletáveis; seeds `seed_if_missing` nunca apagam saves/BIOS; `.desktop` removível; `libraryfolders.vdf` restore do `.bak`. `MANGOHUD` drop-in deletável (não toca `/etc/environment`).

## Resultado esperado

`run desktop --profile desktop-atual --with-gaming --with-emuladores` reproduz 07+08; `desktop-test-emulators` OK/SKIP sem FAIL; `doctor Gaming` verde.
