# Task 07 — Agentes zero-fricção + skills úteis (manter/melhorar)

## Escopo

Entra: `10-opencode` mínimo do kit (`opencode + opencode-desktop` repo 2.3.x, `opencode.json` `{formatter, watcher.ignore, commands commit/review PT objeto com template, experimental.todo, mcp.servers.browse: ["browse","mcp"]}` sem `permissions`, `~/Dev/AGENTS.md` contexto máquina, autologin+NOPASSWD+kwallet-pam = zero-interrupção) como default `run desktop`; completo atual (5 subagentes `planner/reviewer/verifier/docs-writer/memory-keeper` + MCP `exa→brave→websearch` + secrets `{file:...}` + `SKILL-INDEX/REFERENCE/lessons/patterns`) como `--with-agentes-completos` opt-in. Análise skills 14: manter todas, melhorar 4 para este plano.
NÃO entra: mudar catálogo sem `TestWhenToUseFitsCommandCodeCatalog` (`description+2+when_to_use ≤247` runes) nem `manifest_os_lint`.

## Arquivos

- criar/modificar: `configs/opencode.desktop-min.json` (novo template mínimo) vs `configs/opencode.json` (completo), `configs/AGENTS.desktop.md` (contexto `~/Dev/AGENTS.md`: discos/toolchain/proton/regra /tmp), `manifests/shell.yaml` (`opencode_config_desktop` `seed_if_missing`? + `Dev-AGENTS` novo `id`), `docs/skills.md` (seção desktop)
- testar: `opencode_config_test.go` (`TestOpenCodeConfigTemplates`, `TestShippedOpenCodeTemplatesHaveNativeShape`), `opencode_config_shape_test.go` (`Config shape`), `skill_catalog_parity_test.go`, `manifest_repo_test.go`

## Passos

- [ ] adicionar `opencode_config_desktop` (`os: arch,cachyos`, `seed_if_missing`) + migração explícita: `--with-agentes-completos` força overwrite com backup (seed sozinho nunca atualiza existente); `doctor Agents` aceita ambos os shapes (mínimo sem `agents` = OK, completo com 5 subagentes = OK); `TestOpenCodeConfigTemplates` cobre os dois
- [ ] `Dev-AGENTS.md`: `seed_if_missing` (máquina edita; nunca `merge:` sem tipo novo); `autologin-plasmalogin.sh` + sudoers NOPASSWD = doc + check INFO (nunca auto-aplica sudoers)
- [ ] `cli.json autoaccept` (notebook): risco consciente (permite shell sem prompt) — default mínimo desktop usa `ask`, notebook documenta opt-in; `service.json` nunca templado (só check `600`, nunca conteúdo)
- [ ] `doctor Agents`: `browse` MCP `enabled:true`, sem `permissions` legado = OK (não WARN); completo só quando `--with-agentes-completos`
- [ ] revisar 14 skills (12 portáteis + `syncthing-ops`/`termux-phone` homelab) para desktop:
  - `agent-memory`: MANTER — gravar decisões 21-22/11 (swappiness 20, ananicy off, DuckStation SSE2, Shields off Boosteroid) como patterns
  - `clarify-before-acting`: MANTER + MELHORAR — medir ambiguidade perfil antes de tuning destrutivo (U1/U2/U5); default perguntar
  - `writing-plans`: MANTER — este plano é o exemplo
  - `systematic-debugging`: MANTER + MELHORAR — adicionar fase hardware (MangoHud frametime, `SIGILL Brave Wayland`, `swappiness 150`, `amdgpu reset`)
  - `git-workflow`: MANTER — branches/worktrees `.worktrees/<type>-<slug>`
  - `subagent-routing/supervision`: MANTER — delegar inventário volumoso (como feito aqui)
  - `task-hang-watchdog`: MANTER — `limine-update`, downloads Eden/Proton, `snapper`
  - `technical-research`: MANTER + MELHORAR — validar builds por AVX2 (Eden legacy vs standard, DuckStation SSE2, proton-cachyos-slr nunca `_v3`)
  - `test-driven-development`: MANTER — RED→GREEN por task
  - `code-playbooks`: MANTER — `references/shell.md + docs-sync.md` para portar scripts kit
  - `envctl`: MANTER + MELHORAR — documentar `run desktop --profile/--with-*/--dry-run` + `doctor` desktop
- [ ] `autologin-plasmalogin.sh` + sudoers NOPASSWD como doc + check (nunca auto-aplicar sudoers sem confirmação — irreversível parcial)

## Critérios de aceite

- Dado default sem flag, Quando `run desktop`, Então `opencode.json` mínimo + `Dev-AGENTS.md`, `doctor` verde sem exigir 5 subagentes
- Dado `--with-agentes-completos`, Quando run, Então config completa + 14 skills + `Config shape` OK
- Dado `description` editada, Quando `go test`, Então `TestWhenToUseFitsCommandCodeCatalog` ainda passa (≤247)

## Verificação

```bash
go test ./internal/infra/embedded/ -run TestOpenCodeConfig -v
go test ./internal/usecase/ -run TestOpenCodeConfigShape -v
go test ./internal/infra/embedded/ -run TestSkillCatalog -v
opencode debug config  # 0 warnings no host real
```

## Rollback

Templates com backup `.bak`; skills com quarentena 30d `.envctl-trash/skills/<nome>-<stamp>`; `opencode.json` restore do backup. Nenhuma skill deletada sem quarentena.

## Resultado esperado

Formatação → `run desktop --profile desktop-atual` = zero-fricção do kit; `--with-agentes-completos` = poder total envctl; skills documentadas como aliadas do desktop, não overhead.
