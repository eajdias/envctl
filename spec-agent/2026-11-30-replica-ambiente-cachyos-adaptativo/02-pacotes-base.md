# Task 02 — Pacotes base desktop (pacman/paru/mise/pip)

## Escopo

Entra: pacotes do `09-dev/dev-setup.sh` + `03-storage` base que faltam no envctl, com `os: arch,cachyos`: `fish fzf fd ripgrep bat jq yq git git-delta 7zip unzip unrar plocate fsearch aria2 base-devel mold ccache parallel reflector pacman-contrib kitty mise uv ruff nodejs npm pnpm go python` + `micro meld cmake ninja mosh eza zoxide direnv lazygit tmux sqlite restic rclone rsync btop duf glances fastfetch android-tools` (já existem alguns; só completar), `check_command` real (`pacman -Q`/`--version`), `paru` para `brave-origin-bin kitty?` onde repo não cobre. mise `node@26 go@1.26 python@3.12` vs atual `node@24.19.0` — decidir pin por perfil (U1).
NÃO entra: tuning privilegiado (03), gaming/emus (05).

## Arquivos

- modificar: `manifests/packages.yaml`, `manifests/extras.yaml` (se `kitty/solaar` for preferência), `internal/infra/arch/arch_manager.go` se novo `type`
- testar: `internal/infra/embedded/manifest_repo_test.go`, `internal/usecase/provision_packages_test.go`, `internal/usecase/doctor_packages_test.go` (se existir)

## Passos

- [ ] diff `dev-setup.sh` × `packages.yaml`: listar só ausentes e provar cada um com `LANG=C pacman -Si <id>` ao vivo (PROVADO 30/11: todos da base existem em extra/core — `7zip/unzip/unrar/plocate/fsearch/aria2/kitty/parallel/reflector/pacman-contrib/micro/meld/cmake/ninja/mosh/eza/zoxide/direnv/lazygit/lazydocker/tmux/sqlite/restic/rclone/rsync/btop/duf/glances/fastfetch/android-tools/mold/ccache/base-devel/fish/fzf/fd/ripgrep/bat/jq/yq/git/git-delta/shellcheck/shfmt/ruff/tree/dust/hyperfine/taplo-cli/python-*` todos OK; `mise/uv/nodejs/npm/pnpm/go/python` também em repo mas NÃO adicionar — shadowing; `mlocate` NÃO existe (só `plocate`) — nunca declarar `mlocate`)
- [ ] adicionar 1 item por gerenciador, `os: arch,cachyos`, `id` = nome real pacman, `check_command` sem aspas (lint `manifest_os_lint_test.go` quebra com `os: linux`)
- [ ] NÃO adicionar `nodejs/npm/pnpm/go/python` via pacman: conflitam com mise (shadowing `~/.local/share/mise/shims` vs `/usr/bin`); runtimes ficam só em `mise` (providers). `mise/uv` ficam no bootstrap/providers, não no pacman, salvo prova `pacman -Si`
- [ ] `brave-origin-bin`: PROVADO 30/11 `cachyos/brave-origin-bin 1:1.100.59-1` via `pacman` (NÃO `paru`); `brave-nightly-bin` só AUR; `extras.yaml` está correto como `pacman`
- [ ] emus PROVADO 30/11: repo `retroarch/dolphin-emu/ppsspp/snes9x-gtk/mgba-qt/mednafen/libretro-nestopia` OK; AUR `pcsx2/cemu/melonds/azahar/rmg/pcsx2-latest-bin/duckstation-qt-bin/azahar-appimage/melonds-bin/flycast-bin/vita3k-bin/cemu-bin/skyscraper-git/hactool` OK; `heroic-games-launcher` = `cachyos/heroic-games-launcher` (id correto no gaming.yaml); X11: RESOLVIDO no main (quarteto removido do gaming.yaml + doctor sem check /usr/bin/X; ver CHANGELOG) — nada a fazer
- [ ] `extras.yaml` CORRIGIR (PROVADO 30/11 AUR-only): `rustdesk-bin/anydesk-bin/boosteroid/vacuumtube-bin` são `aur/*` (NÃO `extra`); tipo deve virar `paru`, nunca `pacman` — hoje `run extras` quebra nesses 4; `vlc/strawberry/gwenview/kdeconnect/transmission-qt/solaar/mpv/obsidian/tailscale/alacritty` OK como `pacman`; `ntfy/filebrowser-quantum/n8n/changedetection/uptime-kuma` sem AUR válido para server (ntfy tem `aur/ntfy 2.7.1` mas kit usa bin GitHub 2.38.1; `filebrowser-quantum` sem AUR — só bin GitHub 2.0.2; `changedetection` sem AUR — só venv) — task 08 usa bin/venv, nunca AUR
- [ ] `mise node@26/go`: PROVADO `mise ls-remote node` tem `24.19.0` e `26.x`/`26.13.1`; pin por perfil sem mudar global
- [ ] `doctor` deve auditar novos pacotes (tabela toolchain); `run pacman/paru` idempotente

## Critérios de aceite

- Dado máquina sem `plocate`, Quando `run pacman --dry-run`, Então `would install plocate`
- Dado pacote já instalado, Quando segunda run, Então `[IDEMPOTENT-SKIP]`, sem reinstall
- Dado `os: linux` bare, Quando `go test`, Então lint falha (contrato preservado)

## Verificação

```bash
go test ./internal/infra/embedded/ -run TestLoadManifests -v
go test ./internal/usecase/ -run TestProvisionPackages -v
go build ./... && go vet ./...
```

## Rollback

Nunca `pacman -Rns` em rollback (22/11: orfana membros de meta-package `cachyos-*-applications` e remove steam/lutris/heroic/mangohud/gamescope/goverlay juntos). Rollback seguro: `sudo pacman -R <pkg>` unitário, sem `-n -s`, ou `git checkout HEAD -- manifests/packages.yaml` (só manifesto). `git checkout` nunca remove pacote já instalado — documentar reinstalação manual se preciso.

## Resultado esperado

`run desktop --profile desktop-atual` instala base dev; `doctor` lista novos pacotes OK; nada de tuning aplicado.
