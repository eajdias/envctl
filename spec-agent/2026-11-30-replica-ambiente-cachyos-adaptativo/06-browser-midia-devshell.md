# Task 06 — Brave Origin + mídia + fish/mise/git shell

## Escopo

Entra: `06-navegadores` (`brave-origin-bin` AUR padrão via `extras`→core desktop? Proposta: `run desktop --with-browser` instala + `brave-policies.sh` → 3 dirs `/etc/brave*/policies/managed/00-cachyos.json`, `~/.config/brave-origin-flags.conf` com `--ozone-platform=x11 --enable-features=VaapiVideoDecoder`, cache SSD nunca `/tmp`, Widevine mantido, Shields off no Boosteroid documentado), `11-midia` (`vlc strawberry gwenview kdeconnect transmission-qt solaar` + AUR `vacuumtube-bin`, `xdg-mime` mp4/mkv→vlc, áudio→strawberry, img→gwenview), `09-dev` shell (`config.fish` preserva `source cachyos-config.fish` + bloco kit `EDITOR micro BAT_THEME FZF_DEFAULT_COMMAND=fd... abbrs es/dl/medir-banda mise activate`, `mise.toml node@26 go@1.26 python@3.12 + typescript/prettier`, `.gitconfig autocrlf=input delta zdiff3 histogram`, `fish_add_path ~/.local/bin ~/go/bin ~/.local/share/pnpm`, `MAKEFLAGS -j8 mold ccache` já na 03, `plocate/fsearch` indexados, `~/.ssh 700/600` preservado).
NÃO entra: Nightly/Chrome/Edge (removidos), AdGuard (não existe Linux), PowerShell `powershell-bin` além de opt-in.

## Arquivos

- criar: `configs/brave-flags.conf`, `configs/brave-policies/00-cachyos.json`, `configs/fish-config-kit.fish` (bloco para merge, nunca overwrite do `cachyos-config.fish`), `configs/mise-desktop.toml`, `configs/gitconfig-desktop`, `configs/mimeapps-desktop.list`
- modificar: `manifests/packages.yaml` (`brave-origin-bin` `os: arch,cachyos` core-desktop ou mantém `extras` + `--with-browser` puxa), `manifests/extras.yaml` (`vlc transmission-qt` já; adicionar `strawberry gwenview kdeconnect solaar vacuumtube-bin` ou mover para desktop), `manifests/shell.yaml` (`ssh_config_linux` já `merge: ssh_hosts`; adicionar `fish_kit_block merge:`, `brave_flags seed_if_missing`, `mimeapps seed_if_missing`)
- testar: `provision_shell_test.go`, `config_merge_test.go` (`markdown_sections`/`fish_block` merge), `doctor_audit_test.go`

## Passos

- [ ] fish: NOVO `merge: fish_block` exigido (só existem `ssh_hosts/json_deps/markdown_sections` em `entity/models.go` + `provision_shell.go` + `config_merge.go`); implementar `MergeFishBlock` + testes `TestMergeFishBlock*` antes de usar; preserva `source .../cachyos-config.fish` na 1ª linha — trava por teste de conteúdo; alternativa se recusado: `seed_if_missing` + doc manual (nunca overwrite)
- [ ] `mise-desktop.toml` → `~/.config/mise/config.toml`: sem merge TOML no código → `seed_if_missing` + doc; nunca overwrite (perderia `node@24` do usuário)
- [ ] Brave: resolver repo por probe (`pacman -Si brave-origin-bin` vs `paru -Si`); policies via `RunPrivileged tee` 3 dirs + `xdg-settings` só se `DBUS_SESSION_BUS_ADDRESS`/`DISPLAY|WAYLAND` presentes (headless = skip INFO)
- [ ] flags.conf `seed_if_missing` (usuário pode reverter Wayland nativo pós-update mesa/kwin); `doctor` checa `brave --version` + `WidevineCdm` + `brave://policy` via arquivo (não abre browser)
- [ ] mídia `xdg-mime default` idempotente; `kdeconnectd` user-service check; `solaar` sem residente
- [ ] fish: `chsh -s /usr/bin/fish` + `fisher + fzf.fish` (só se ausente) + `config.fish` merge (preserva `source .../cachyos-config.fish` na 1ª linha — trava por teste de conteúdo)
- [ ] `.gitconfig` via `git.yaml` (só `key/value/os` suportados — listar chaves exatas `merge.conflictStyle=zdiff3`, `diff.algorithm=histogram`, nunca arquivo livre); `~/.ssh 700/600` preservado, nunca copiado
- [ ] notebook `notebook-baixa --with-media/--with-browser`: SKIP com INFO explícito (headless, sem DE/i915 sem Vulkan); NÃO instala mesmos apps do desktop (task anterior estava errada)

## Critérios de aceite

- Dado `~/.config/brave-origin-flags.conf` ausente, Quando run, Então cria com 2 linhas; dado editado, Quando re-run, Então preserva
- Dado `config.fish` sem `source cachyos-config`, Quando `doctor`, Então WARN (nunca overwrite cego)
- Dado notebook-baixa, Quando `--with-media/--with-browser`, Então SKIP INFO (headless/i915 sem Vulkan) — nunca instala VLC/Brave aqui
- Dado notebook, Quando `--with-media`, Então mesmos apps (sem diferença perf)

## Verificação

```bash
go test ./internal/usecase/ -run TestProvisionShell -v
go test ./internal/usecase/ -run TestConfigMerge -v
xdg-settings get default-web-browser | grep -qi brave
```

## Rollback

Policies `/etc/brave*/policies` deletáveis; flags.conf deletável; `mimeapps.list` com backup; `config.fish` com `.bak`; `chsh -s /bin/bash` reverso. Nenhum dado apagado.

## Resultado esperado

`run desktop --with-browser --with-media` reproduz 06+11+09 shell; Brave padrão + VA-API + Widevine OK; `fish/mise/git` no PATH sem perfil quebrado.
