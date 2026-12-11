<!-- envctl:managed:start -->
# OpenCode — referência operacional

**Consulte sob demanda.** Aqui fica o detalhe que **não** precisa estar no prompt a cada turno. Abra este arquivo quando for mexer em plugin, DCP, agentes, memória, VPS, ou quando precisar dos snippets operacionais.

## Plugins (1)

- `@prevalentware/opencode-goal-plugin` — modo goal: tools `get_goal`/`set_goal`/`update_goal` + slash `/goal`. Não cria toggle no Tab.
- REMOVED (2026-09-19, opencode v2): `@tarquinen/opencode-dcp@latest` and `@dietrichgebert/ponytail` fail to load (`PluginModule.LoadError: Expected object at ["default"]` — both export a V1 async function instead of `Plugin.define({id, setup})`; only the goal-plugin exports the V2 object shape). Re-add after upstream migrates per https://opencode.ai/v2/docs/build/plugins/migrate-v1. `dcp.jsonc` REMOVED from provisioning on 2026-09-22 (YAGNI: no consumer left — re-add config + plugin together on return).
- O array `plugins` vive **somente** em `opencode.json` (arrays não mesclam entre arquivos de config).
- Ao sugerir plugin novo: valide com `npm view <pkg>` antes de gravar (a maioria não é oficial/maduro) e só mantenha com evidência de funcionamento.

## Context pruning (nativo)

DCP removido em 2026-09-22 (plugin V1 quebra o boot do v2; `dcp.jsonc` era config sem consumidor — YAGNI). Pruning agora é o compaction nativo (`compaction.keep.tokens` + checkpoints). Chame `compress` proativamente ao trocar de assunto bruscamente ou ao concluir uma sub-tarefa cujo contexto verbatim não será mais usado.

## Canal do opencode (pacman)

- Update: `paru -Syu opencode` (nunca `opencode update`). O AUR `opencode-beta` remove o pacote do repo ao instalar; config/DB são XDG, então trocar de canal não migra nada. Reversão: `pacman -S opencode`.

## Busca na web (browse)

- Único MCP provisionado: **`browse`** (`command: ["browse", "mcp"]`, local, habilitado). Os demais MCPs de busca (`exa`, `brave`, `context7`, `chrome-devtools`, `ssh-manager`) foram descontinuados pelo dono em 30/11/2026 e saíram dos templates.
- Verificação: `opencode mcp list` (ou `/mcp`). A config **não** é hot-reload — reinicie o opencode e confirme com `opencode debug config`.
- Nunca versione chaves (`secrets/` é por máquina, 0600).

## Agentes customizados

Definidos no `opencode.json` — **não** existe mais `~/.config/opencode/agents/` (o provisioning remove o diretório; um `.md` lá sobrescreveria o JSON silenciosamente).

- **`review`** (primary): revisão read-only — bash granular read-only para evidências, `edit` negado, `subagent: allow`. Severidades BLOCKER/MAJOR/MINOR/NIT (nit só se pedido), evidência obrigatória `file:line`, YAGNI check contra callers reais, veredito APPROVE/REQUEST-CHANGES.
- **`plan`** (built-in + 1 regra: `edit spec-agent/** allow` por merge — efetivo primary; **não** dispatchável via tool de subagente): planejamento read-only interativo; escrita em `spec-agent/` na raiz do projeto — arquivo único `YYYY-MM-DD-<feature>.md`, ou subpasta `YYYY-MM-DD-<slug>/` com `index.md` + uma task por arquivo quando o plano tem 4+ tasks (convenção do envctl — nada de pastas da skill upstream); carrega `writing-plans`, `agent-memory` e context7.
- **`planner`** (`mode: subagent`): variante **dispatchável** do planejamento, para isolar pesquisa/plano volumoso sem gastar contexto do coordenador. Mesmo boundary read-only (`edit` negado fora de `spec-agent/**`, sem subagentes aninhados), retorna só caminho do plano + resumo/risks/rollback/verificação. Regra de ouro: execução é **inline** por padrão; `planner` só quando o contexto bruto é volumoso e o retorno é compactável.
- **`reviewer`** (`mode: subagent`): o `review` **dispatchável**. Como `review` é primary, ele não aparece no catálogo de subagentes — este é o par do `\"Use the reviewer subagent to review my current changes\"`. Mesmo contrato de severidades e veredito, `edit`/`subagent` negados, bash read-only..
- **`verifier`** (`mode: subagent`): roda o gate (`envctl-verify --git-push`, `go build/vet/test`, `golangci-lint`) e devolve **saída real**. Proibido consertar código, afrouxar threshold, pular teste ou adicionar ignore para fazer o gate passar; check que não rodou é reportado NOT RUN, nunca como pass. Fecha com `GATE GREEN | GATE RED | GATE NOT RUN`.
- **`docs-writer`** (`mode: subagent`): confere doc contra manifesto/código e corrige o drift. `edit * deny` + `docs/**` e `README.md` em allow, com `CHANGELOG.md` em deny explícito (changelog é manual). Manifesto vence a doc; afirmação não verificada não entra.
- **`memory-keeper`** (`mode: subagent`): fecha a tarefa gravando lições/patterns. `edit * deny` + `**/memory/**` em allow. Classifica antes de gravar (lição vs pattern), projeto antes de global, dedupe, e nunca grava segredo.
- O agente `goal` foi removido (o `build` cobre o fluxo); `/goal` continua funcionando pelo plugin.
- `envctl doctor` audita o shape do `opencode.json` (V1 `agent`/`permission` na raiz, ações `bash`/`task`, subagent sem `description`, mode inválido, **campos legacy V1 por agente** — `prompt`/`permission`/`tools`/`temperature`/`top_p`/`disable`/`maxSteps`) — o problema aparece como `Config shape` em vez de config ignorada em silêncio. Os templates embarcados são travados por `TestShippedOpenCodeTemplatesHaveNativeShape`.

## Skills: ativação proativa

O catálogo (nome + `description`) já vem no prompt a cada turno; o corpo é lido só quando a description casa. Por isso as descriptions carregam gatilhos explícitos (`Triggers:`) e os `AGENTS.md` mandam carregar a skill **antes de agir** quando ela casa. `SKILL-INDEX.md` é só desempate — não cole o índice no prompt. Critério de edição de description: gatilho em PT-BR **e** EN quando o termo técnico é em inglês, sem inflar o texto.

**Visibilidade de skills (OpenCode):** `metadata.opencode/autoinvoke: false` esconde do modelo (não autoinvoca); `slash: false` (ou `metadata.opencode/slash`) esconde do menu de comandos. O modelo lê `name` + `description` inteira; limites: `name` ≤64 kebab-case (igual ao diretório), `description` ≤1024 não-vazia, chaves estranhas ignoradas.

**Regra do catálogo do envctl:** `description + 2 + when_to_use ≤ 247` caracteres (runes) nas skills de roteamento. O resumo curto fica na description (primeira frase = quando usar), o gatilho em linguagem natural vai no `when_to_use`, e a lista estendida de gatilhos vive no corpo (`## Triggers`), lida só depois que a skill carrega. Travado por `TestWhenToUseFitsCatalogBudget`.

## Worktrees (convenção do repositório)

- Path: `.worktrees/<type>-<slug>` (ex.: `.worktrees/feat-agent-skills`); config de projeto `.opencode/opencode.json` (`worktree.directory`) + `watcher.ignore` para `.worktrees/**`; `/.worktrees/` no `.gitignore`.
- Um branch por worktree; dois agentes nunca dividem a mesma árvore. Criar a partir de base explícita (`origin/main`), com consentimento, e passar o path no prompt.
- Detecção antes de criar: `git worktree list --porcelain` + `git rev-parse --git-dir` vs `--git-common-dir`.
- `envctl doctor` reporta entrada `prunable` como **WARNING** e `locked` como **INFO** (nunca auto-poda/auto-destrai). `git worktree prune` só depois de revisar cada entrada.
- Worktree isola arquivos, não containers/portas/volumes/serviços — recursos concorrentes precisam de nome próprio.

## Supervisão de subagentes (OpenCode V2)

- Terminologia real: dispatch devolve `sessionID`; **não existe** `agent_output`/`agent_id` no toolset V2.
- Foreground: interromper a sessão pai cancela a filha; aguardar confirmação antes de retry.
- Background: `opencode api get /api/session/active` para status e `opencode api post /api/session/<sessionID>/interrupt` para interromper a sessão filha. Probe seguro de rota: ID inexistente devolve `SessionNotFoundError` (404) — não mata sessão viva.
- `sessionID` **não** é PID. Processo externo só é encerrado com PID rastreado + command line conferida: `SIGTERM` primeiro, `SIGKILL` só depois. Preservar worktree/logs (nada de `reset --hard`, `clean`, `worktree remove --force`).
- Regra de retry: no máximo **uma** repetição com escopo refinado; depois escalar.

## Memória do agente

Skill `agent-memory`:

- **Global:** `~/.config/opencode/memory/lessons.md` + `patterns.md` (seed do envctl; conteúdo por máquina é preservado — `seed_if_missing`).
- **Projeto:** `.opencode/memory/lessons.md` + `patterns.md` (versionável apenas SEM dados privados).
- Formato: lições `❌ não faça X → ✅ faça Y (porque Z)` + data; patterns `✅ quando <situação>, faça <o que funciona>`.
- Ao gravar, classifique com `code-playbooks/references/skill-authoring.md`: processo reutilizável multi-passos → **vira skill** (criar `SKILL.md`, registrar em `configs/skills/` + `manifests/skills.yaml` e **remover a entrada da memória**); lição/anti-padrão/preferência → permanece na memória. Nunca manter o mesmo conteúdo em memória E skill.
- Nunca versionar memória global; nunca gravar segredos nem dados de domínio/fornecedor na memória global.


## Ferramentas e padrões

- **Acesso a tools das skills:** `Bash(*)`, `Read`, `Write`, `Edit`, `Glob`, `Grep`.
- **Serviços:** systemd (`systemctl status <svc>`, `journalctl -u <svc> --no-pager -n 50`, `sudo systemctl restart <svc>`); Docker (`docker ps -a`, `docker logs --tail 50 <ctr>`, `docker restart <ctr>`); PM2 (`pm2 list`, `pm2 logs <id> --lines 50`, `pm2 restart <id>`).
- **Privilegiado (Linux, non-root com sudo sem senha):** `sudo -n apt-get update`, `sudo -n systemctl restart nginx`.
- **SSH em outra VPS:** `ssh <host> "uptime && df -h /"`; fallback por CLI: `ssh-manager exec <server> "..."`.
- **Docker:** `docker ps -a --format "table {{.Names}}\t{{.Status}}\t{{.Image}}"` e `docker exec -it <container> /bin/sh`. No Windows roda nativamente do PowerShell, sem workaround de conversão de caminho.

## TUI (cli.json — fora do envctl)

`~/.config/opencode/cli.json` é preferência de terminal do usuário (tema, tabs, sidebar) — o envctl **não** gerencia: `session.sidebar: "auto"` esconde a sidebar sozinha em terminal estreito (alargue a janela ou `Ctrl+P > Open settings`). Não versinar nem sobrescrever via provisioning.

## Higiene de scratch

- **Windows:** scratch em `C:\temp` — limpe ao fim da sessão com `Remove-Item -Recurse -Force C:\temp\<seu-scratch>` (prefira um subdiretório por sessão).
- **Linux:** scratch em `/temp` — limpe com `rm -rf /temp/<seu-scratch>`.
- `envctl doctor` reporta acúmulo em cache/DB/tool-output/temp; `envctl run cleanup` remove duplicatas de plugins, tool-output >10 MB e scratch com mais de 24h.
- **Encoding (Windows):** o opencode spawna `pwsh -NoLogo -NoProfile -NonInteractive -Command` e o profile **nunca** carrega no bash tool — com o beta UTF-8 do Windows desligado (ACP/OEMCP=850) acentos viram `�`. Se o `doctor` acusar *System Code Page* 850, ative "Beta: Use Unicode UTF-8 para todo o mundo" e reinicie (não é bug do projeto).
- Se o shell do agente mostrar "Windows PowerShell (5.1)", o config de shell foi ignorado (opencode #41426) — reinicie o opencode.
- Scripts: criar em `C:\temp`/`/temp` ou no home, nunca em pastas de sistema. Automação de browser determinística: `playwright-cli` no shell (browsers próprios em `~/.cache/ms-playwright`, via `install-browser chromium`).
<!-- envctl:managed:end -->
<!-- envctl:user:start -->
<!-- envctl:user:end -->
