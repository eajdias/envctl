# Matriz OS × Provedor (o que é provisionado onde)

Documento de referência para **validação** (bater o que está em disco contra o manifesto),
**organização** (onde cada coisa mora) e **adições novas** (o que precisa ser tocado em cada
camada). Todos os números vêm dos manifestos e do código — se divergirem, um dos dois mudou.

---

## 0. Escopo dos ambientes

| Ambiente | Papel | Particularidades |
| :--- | :--- | :--- |
| **Windows 11** (workstations/notebooks) | Trabalho — apps de cliente exigem o OS | WSL é usado para containers Docker; PowerShell 7 como shell |
| **Arch / CachyOS** (desktops/notebooks) | Pessoal | fish como shell; jogos (stack `gaming`); Cursor como IDE |
| **Ubuntu Server** (VPS/VM) | Administração, sem GUI | Sem Cursor/IDE (servidor, sem GUI); alvo de trabalho remoto por SSH |
| **Termux (Android)** | Celulares | Ainda **não padronizado** no repo; planejado controle via SSH |

---

## 1. Por Sistema Operacional

| Dimensão | Windows 11 | Ubuntu/Debian | Arch/CachyOS |
| :--- | :--- | :--- | :--- |
| Gerenciadores | winget · **npm** (globals do Node de sistema) · mise (só por projeto) | apt · **npm** (globals) · mise (só por projeto) | **pacman · paru (AUR)** · npm · mise (só por projeto) |
| Pacotes declarados (aplicáveis) | ver `manifests/packages.yaml` (fonte; filtrado por OS/distro via `os`) | ver `manifests/packages.yaml` | ver `manifests/packages.yaml` |
| **Fase 0: provedores (`run providers`)** | instalador oficial V2 PowerShell (`~/.local/bin`), atualizado quando o canal permite | instalador oficial V2 (`~/.opencode/bin`) | pacman (`opencode`, `paru`); no Arch o mise é ignorado (pacman é dono de Node/Go, Python via uv) |
| Bootstrap de toolchain (`run bootstrap`) | não usa (winget + npm cobrem; mise só por projeto) | passos: mise (binário, por projeto) + Node latest (tarball) + pnpm/npm (não-Arch), opencode CLI, gh, delta, yq, uv (+python latest), ruff, golangci-lint, fd, **paru**, Go (tarball), PATH | idem, mas OpenCode usa o mesmo `pacman` injetado; **fd via pacman** e **paru via repo do CachyOS** (Arch puro: AUR) |
| Shell alvo da persistência | PowerShell 7 (perfil) + WSL | `.profile` + `.bashrc` | `.profile` + `.bashrc` + **fish (`set -gx`)** |
| Variáveis de ambiente | 2 | 2 | 2 |
| Configs aplicáveis | ver `manifests/shell.yaml` (fonte; `MatchesOS` por distro) | ver `manifests/shell.yaml` | ver `manifests/shell.yaml` |
| Diretórios | 15 (12 + 3 só-Windows) | 13 (12 + 1 só-Linux) | 13 |
| Git global | 6 (4 + 2 win-only) | 4 | 4 |
| Skills por agente | **10** (portáteis) | **10** (portáteis) | **10** (portáteis) |
| Editor/IDE | — (Cursor removido do Windows em 2027-01-01) | — (servidor, sem GUI) | **Cursor** (`cursor-bin` via paru; CachyOS já traz o Chaotic-AUR) |
| Tweaks de registro / módulos | **8** (6 DWord: `long-paths`, `developer-mode`, `explorer-show-ext`, `explorer-show-hidden`, `dark-mode-apps`, `dark-mode-system`; 2 `PSModule`: `PSScriptAnalyzer`, `Pester`) + debloat no perfil **`run windows`** (100 em `debloat_windows.yaml`: 12 telemetria + 12 privacidade + 14 gaming-win + 34 Appx + 10 serviços `Disabled` + 11 serviços `Manual` + 4 startup entries + OneDrive + Teredo + 2 power + Binary UserPreferencesMask; tipos `Command`/`Onedrive`/`Binary` no automático) | — | — |
| Extras (`run extras` / `--with-extras`) | 15 opcionais winget (Brave, Obsidian, Steam, Tailscale, VLC, ONLYOFFICE, Syncthing, Moonlight, WinSCP, Wireshark, Nmap, Termius, TreeSize, BCUninstaller, LockHunter) | — | 13 opcionais Arch (9 pacman: brave-origin-bin, obsidian, onlyoffice-bin, vlc, transmission-qt, picard, tailscale, alacritty, mpv; 4 paru AUR-only: rustdesk-bin, anydesk-bin, boosteroid, vacuumtube-bin) |
| Gaming (`run gaming`) | — | — | pacman + paru (40 pkgs: `cachyos-settings` + ruleset do ananicy, Steam, Proton CachyOS, gamescope, MangoHud, emuladores, scx_lavd direto) + presets seed + doctor Gaming |
| Temp padrão (ENVCTL_TEMP) | `C:\temp` | `/temp` | `/temp` |
| Atualização de toolchain (`envctl update`) | `npm` (globals `@latest`) · `uv tool` (Python) · `winget` (só com `--only winget`, por ID declarado) — **aplica sem perguntar**, `--dry-run` faz o preview | `uv tool` (Python) · `npm` | idem desktop |
| — | **Gerenciadores de SO nunca automatizados**: atualizar subconjunto via `pacman -S` é *partial upgrade*, que o Arch proíbe; `apt`/`winget` seguem o update do SO |
| Verificação (comandos do projeto + CI, sem verificador universal) | ✓ | ✓ | ✓ |

**Escopo por subsistema:** `run winget`/`run tweaks`/`run debloat` são Windows-only; `run apt` é
Debian/Ubuntu; `run pacman`/`run paru`/`run gaming` são Arch; `run bootstrap` é Linux
(Windows usa winget + npm; Linux usa apt/bootstrap + npm). `run providers` é portável e roda **antes de tudo** dentro de
perfis `run windows`/`run vps`/`run cachyos` (fase 0). `run all` detecta o OS e despacha para o perfil da máquina.

### UI local (`--ui`, ADR 0013)

| Dimensão | Windows 11 | Ubuntu/Debian (inclui Server) | Arch/CachyOS |
| :--- | :--- | :--- | :--- |
| Ativação no CLI | `--ui` opt-in (`ENVCTL_UI=auto\|on\|off`) | idem | idem |
| Day-0 (bootstrap) | instala + `doctor --diff` read-only + snapshot; gráfico abre a UI em inspeção (`-NoUI` desliga, `-UINoOpen` imprime URL); provisionar só explícito (`-Command run`/UI) | headless/SSH → texto e encerra; `--no-ui` desliga, `--ui` força; idem read-only | gráfico → UI em inspeção; `--no-ui` desliga; provisionar só explícito (`run ...`/UI) |
| Snapshot da auditoria | `~/.envctl/audits/audit-<ts>.json` + `latest.json`; `doctor --last` relê sem re-auditar (ADR 0014) | idem | idem |
| Sem display / SSH | `ssh -L <porta>:127.0.0.1:<porta> <host>` + link one-time (5 min) | idem (Ubuntu Server sempre headless) | idem |
| Segurança | loopback literal `127.0.0.1`, check-mode + CSRF, undo 3 s, backups `.bak.*` restauráveis | idem | idem |
| Binário | assets `configs/web/` via `//go:embed all:configs`, `CGO_ENABLED=0` | idem | idem |
| Debloat & otimizações (aba UI) | detecta Windows: debloat nativo (`run debloat`), tweaks (`run tweaks`), extra WinUtil (`run winutil`, preset Standard, crédito Chris Titus Tech MIT) e cleanup | detecta Linux: perfil de performance (`run performance`; Ubuntu Server ≥ piso do manifesto ou CachyOS), debloat opt-in de pacotes (`--debloat-only`, só Ubuntu/Debian) e cleanup; indisponível mostra motivo | idem Linux (CachyOS: performance + cleanup; debloat apt aparece indisponível com motivo) |

### Fase 0 — `run providers`

Garante que os CLIs dos agentes existam e estejam atualizados **antes** de qualquer
provisionamento, para uma máquina nova chegar aos agentes sem passo manual (e para o
`doctor` de uma máquina recém-instalada não começar com pendências).

| Etapa | O que faz | Detalhe |
| :--- | :--- | :--- |
| mise | instala se faltar (não-Arch) | Linux não-Arch: `https://mise.run` · Windows: `winget` `jdx.mise`. No Arch é ignorado (pacman dono). Sem `mise self-upgrade` no fluxo: atualizar = rodar o instalador. O binário serve só à pinagem por projeto — nenhum runtime global passa pelo mise em OS algum |
| Runtime Node | garante um default **antes dos providers** (o `browse` precisa de npm) | Windows: Node **latest via winget** (`OpenJS.NodeJS`) se nenhum `node` resolver — nunca via mise. Linux não-Arch: **tarball oficial latest** em `~/.local` (mesmo script do bootstrap) se nenhum `node` resolver — nunca via mise. Arch: pacman é dono (fase 0 não instala Node) |
| `opencode` | instala/atualiza para **v2** se faltar ou se encontrar um v1 user-local; **nunca** por npm; atualiza **dentro do major** quando o canal oficial avança (2.0.15 → 2.0.23) | Arch: pacote `extra` (binário do sistema não é sombreado) · Windows: instalador oficial V2 PowerShell (zip → `~/.local/bin`) · demais: instalador oficial V2 (`~/.opencode/bin`). No Windows o caminho de upgrade é **o instalador PS** — `opencode upgrade --method curl` quebra (bash path mangling) |

**Regra que a fase 0 respeita:** o envctl substitui binários que são dele
(`~/.local/bin`, `~/.opencode/bin`) ou do mise. Binários de pacote do SO são
consultados pelo banco do gerenciador e permanecem autoritativos: no Arch, uma
cópia envctl user-local é arquivada antes de usar `pacman`; no Ubuntu/Debian, um
v1 legado em `/usr/bin` é substituído pelo v2 user-local, porque a configuração
V2 não funciona com v1. Uma cópia local nunca deve vencer o pacote do Arch.

**Famílias de distro:** o campo `os:` aceita, além de `windows`/`linux`, as famílias
`arch`/`cachyos` e `debian`/`ubuntu` (via `entity.MatchOS`). Perfis novos usam
`target_distro` + `min_distro_version` para separar Ubuntu 24.04+ de Debian/Ubuntu
antigos e CachyOS de Arch genérico. Exemplo real: `cursor-bin` é `os: arch` com
`type: paru`, então só é tocado em Arch — em Ubuntu o gerenciador paru nem é consultado.
O comando `run performance` é aplicado pelos perfis `run vps`/`run cachyos` (standalone continua disponível): Ubuntu 24.04+ pode instalar zram e aplicar o
sysctl drop-in; CachyOS apenas garante `zram-generator` sem sobrescrever o tuning existente.
O comando `run desktop --profile X --with-*` (ver `guides/cachyos-desktop.md`) é o plano adaptativo dos 3 kits
(desktop-atual/generico, notebook-alta/baixa, windows-dev): sem flag ele só valida e relata (nunca provisiona);
cada categoria (`games/dev/performance/media/browser/rede/emuladores/servicos`) é opt-in com `--dry-run`.

---

## 2. Por Provedor de Agente

> O CommandCode foi removido do envctl em 30/11/2026 por decisão do dono
> (uso descontinuado): sem CLI, sem configs em `~/.commandcode`, sem doctor
> dedicado. As assimetrias históricas da §3 que o mencionam ficam como
> registro do passado.

| Dimensão | OpenCode |
| :--- | :--- |
| Diretório | `~/.config/opencode` |
| Arquivos declarados | **7** por host em `~/.config/opencode` (8 linhas em `shell.yaml`; variantes por OS colapsam em 1 arquivo) |
| Config principal | `opencode.json` (base única; `shell: pwsh` injetado no deploy Windows) |
| Regras globais | `AGENTS.md` (win/linux/arch) |
| Índice de consulta | `SKILL-INDEX.md` + `REFERENCE.md` |
| MCP | seção `mcp` no `opencode.json` (único provisionado: `browse` local; demais MCPs de busca descontinuados em 30/11/2026) |
| Plugins | 1 (goal-plugin only; `dcp.jsonc` removido do provisioning em 2026-09-22 — YAGNI) |
| Contexto / pruning | nativo (`compaction` do v2; DCP removido) |
| Memória | seeds `lessons.md` + `patterns.md`, dir `memory` |
| Agentes custom | `review` (primary) + `planner`, `reviewer`, `verifier`, `docs-writer`, `memory-keeper` (subagent dispatchable, read-only por design) + `plan` (regra de `spec-agent/**` no built-in) |
| Permissões | no `opencode.json` |
| Hooks | — |
| Skills (destino) | `~/.config/opencode/skills` |
| Validação de skill no doctor | **frontmatter + contagem vs manifesto** |
| Validação de agente no doctor | **Config shape**: raiz `agent`/`permission`, mode, `description` em dispatchable, actions `bash`/`task`, campos legacy V1 por agente |
| Diretórios criados | 4 (skills, memory, secrets 0700, extras) |
| Cleanup dedicado | 4 entradas |
| IDE integration | — (diagnósticos via lint/typecheck no v2) |

### Checks do `doctor` do OpenCode

`AGENTS.md (global rules)` · `Config file references` (refs `{file:...}` do `opencode.json`) · `Config shape` (V2: sem `agent`/`permission` legacy, sem ações `bash`/`task`, subagent com `description`) · `Database` (tamanho + páginas livres do `opencode.db`) · `Tool Output` (diretório) · `Skills` (frontmatter + contagem) · `Verify` (verificador deployado + ausência de hooks globais legados) · `Git` · `git worktree` (parse de `--porcelain`: `prunable` = WARN, `locked` = INFO, nunca auto-poda) · `TempFolder`

---

## 3. Assimetrias Conhecidas

| # | Assimetria | Estado |
| :-- | :--- | :--- |
| 1 | `csharp` era declarado no `configs/opencode.linux.json` sem o `csharp-ls` existir no Linux | **Resolvido** — .NET/C# fora da stack: pacote, language server e entradas nos configs removidos |
| 2 | `stale_pw_ps1` duplicado no `cleanup` | **Resolvido** — id único |
| 3 | `docker` não existia no bloco pacman (só apt `docker.io`) | **Resolvido** — `docker` + `docker-compose` + `docker-buildx` via pacman |
| 4 | `golangci-lint` não era provisionado, mas é exigido pelo `envctl-verify` e pelo CI | **Resolvido** — bootstrap Linux (install.sh) + winget `GolangCI.golangci-lint` |
| 5 | `python-pipx` existia no Arch e não no Ubuntu | **Resolvido** — removido (padrão único: `uv tool`) |
| 6 | `FZF_DEFAULT_COMMAND` só existia no Windows, embora `fzf` seja instalado nos três | **Resolvido** — a variável saiu do manifesto: fzf ≥ 0.47 traz walker nativo (`file,follow,hidden`, skip `.git,node_modules`), e o bootstrap instala a release atual quando a distro traz uma versão antiga (Ubuntu 24.04 traz 0.44.1, sem walker) |
| 7 | Rigor de auditoria de skills difere: CommandCode validava frontmatter e contagem, OpenCode só a existência do diretório | **Resolvido** — validador compartilhado (`auditSkillTree`) para os dois agentes: presença, frontmatter e contagem vs manifesto, agregados em uma linha por agente (110 checks após a agregação). Uma skill com frontmatter inválido era **ignorada em runtime** com o doctor verde |
| 8 | `~/.bash_profile`, `.bashrc` e `.profile` referenciavam o shim `~/.local/bin/env` do uv, que nada recriava (o uv só o escreve quando `~/.local/bin` não está no PATH) — todo login shell imprimia erro no stderr | **Resolvido** — `run shell` remove a referência morta; o PATH de `~/.local/bin` é garantido pelo próprio envctl |
| 9 | O `opencode` tem **dois canais de versão** e o npm não é o mais novo: o pacote npm `opencode-ai` (`latest`) ficou em **1.18.31** (14/09), enquanto as tags do upstream (`anomalyco/opencode`, ex-`sst/opencode`) já estão em **v2.0.7** (17/09) — e é essa linha 2.x que o pacote do Arch (`extra`, 2.0.5) empacota. Instalar por npm/Volta **rebaixaria** a máquina | **Resolvido, estendido 2026-09-24** — `opencode` é provisionado pelo instalador oficial V2 (`https://opencode.ai/v2/install`; PowerShell no Windows, `~/.opencode/bin` no Linux) ou por pacote do SO (`pacman` no Arch), nunca por npm/Volta nem pelo winget (congelado na linha 1.x — manifests bot-authored com delay); `run providers` e `run bootstrap` convergem instalações v1 user-local, validam o major instalado, consultam `pacman -Q` antes de decidir ownership e arquivam cópias locais quando o pacote Arch é autoritativo (ver §1) |
| 10 | `paru` não vinha por padrão no CachyOS e o manifesto Arch não o declarava, embora `run paru` e o `type: paru` (ex.: `cursor-bin`) dependam dele | **Resolvido** — `paru` declarado no bloco pacman (repo `[cachyos]`); no Arch puro, que não tem paru em repo nenhum, o bootstrap constrói do AUR (`base-devel` + `git` também declarados) |
| 11 | `ssh-manager` MCP existia no `configs/opencode.json` (Windows) mas nunca no `configs/opencode.linux.json` — no CachyOS o agente só alcançava VPS via CLI | **Resolvido** — entrada espelhada no linux (`command: [mcp-ssh-manager]`, `timeout: 30000`, `enabled: false`); timeout pina os 30s do `chrome-devtools` (default 5s estoura no handshake) |
| 12 | `zscan` (`@eajdias/zscan-run`) vinha desde o squash inicial em `configs/opencode.json` + `configs/commandcode/mcp.json`, sem dono nem uso | **Resolvido** — blocos deletados nos dois configs; `doctor` acusa `Removed MCP entries` (warning nomeando o servidor) quando o deployado ainda declara; CHANGELOG/lessons e o prefixo `zscan-` do `temp_hygiene` (limpeza, não instala nada) ficam |
| 13 | `configs/AGENTS.linux.md` dizia "Ubuntu Server, usuário `ubuntu`" até no desktop CachyOS (`os: linux` cobria tudo) | **Resolvido** — split `configs/AGENTS.arch.md` (`os: arch,cachyos`: fish, paru, gaming, Cursor) vs linux (`os: debian,ubuntu`); `doctor` avisa `AGENTS.md (identity coverage)` quando nenhuma variante casa com o host (ex.: distro desconhecida) |
| 14 | Chave `yaml` no `lsp` do opencode duplicava o builtin `yaml-ls` (ids provados no binário: merge `item.extensions ?? existing?.extensions` dispara os dois em `.yaml/.yml`); `pylsp` + `pyright` disparavam duplo em `.py` | **Resolvido** — `yaml` renomeado para `yaml-ls` nos dois configs (+ `id: yaml-ls` no `lsp.yaml`); `pylsp` removido dos dois configs (pesquisa 2026: consenso é servidor de tipos `pyright`/`ty` + `ruff` p/ lint — `pylsp` legado, mais lento). Requisitos de spawn (typescript/pyright/eslint exigem dep no projeto, gopls exige `go`) documentados como causa esperada de "não ativa" | **Alinhado 2026-09-26:** `pylsp` saiu também do `lsp.yaml` e do bootstrap (`uv tool install`), com entrada de cleanup pro binário, e `mypy` saiu do manifesto porque o type checker estrito é decisão do projeto (o `envctl-verify` só roda `mypy` onde há config `[mypy]` e binário). **Encerrado 2026-10-09:** o subsistema de language servers foi removido por inteiro (o runtime v2 ignora LSP); `pyright` permanece como type checker em `manifests/packages.yaml` |
| 15 | `taplo` (formatter/linter TOML) tem dois canais (`taplo-cli` via pacman + `@taplo/cli` via npm) e o provisioning preferia o mise (backend npm) mesmo no Arch | **Resolvido 2027-01-01** — com o fim do backend `npm:` do mise (#30/#31), `@taplo/cli` é `type: npm` (windows/debian/ubuntu, escopo preservado); no Arch segue sem canal npm neste manifesto (gap pré-existente, entrada pacman separada) |
| 16 | opencode v2 ignora runtime LSP (`lsp` aceito mas inerte) e o `subagent_depth` **top-level** (WARN `omitted unsupported legacy setting`) | **Resolvido 2026-09-22** — bloco `lsp` removido dos dois configs (formato nativo V2: `agents`/`permissions[]`/`plugins`/`skills[]`/`mcp.servers`); `review` com `mode: primary` explícito, `plan` sem `mode` (preserva o built-in — customs só com IDs novos). **Correção 2026-09-26**: o texto original afirmava também que `subagent_depth` e `instructions` tinham sido removidos, e isso nunca foi verdade — `experimental.subagent_depth` (chave aninhada, não a top-level) e `instructions` continuam nos dois configs porque o runtime V2 **os lê** (`Config.Instructions` + leitura pelo subagent tool, conferido no binário v2.0.8 e registrado em `configs/memory/patterns.md`). Só o `lsp` saiu |
| 17 | Retorno do runtime LSP no opencode v2 (hoje: config validada, nenhum servidor inicia, zero diagnósticos — [docs](https://dev.opencode.ai/v2/docs/lsp/)) passa batido sem monitoramento | **Monitoramento mensal** — conferir `pacman -Si opencode` (versão no `extra`) + changelog upstream; quando o runtime voltar, avaliar reintrodução como decisão nova (o provisioning de language servers foi removido — sem bloco `lsp` per-project, template em `patterns.md`; nada re-adiciona os binários automaticamente) |
| 18 | O `plan` do envctl é `primary`, portanto **não** aparece no catálogo de subagentes do OpenCode: a skill `subagent-routing` mandava despachar `plan` via task tool e o `review` só podia cair um nível (`review` → `explore`/`general`) | **Resolvido 2026-09-25** — novo custom `planner` com `mode: subagent` (ID novo, `description` obrigatória, boundary read-only igual ao `plan`, sem subagentes aninhados) nos dois configs; `plan` continua `primary` para o Tab. Contrato travado por `TestOpenCodeConfigTemplates` + `doctor` (`Config shape`) |
| 19 | O `doctor` rodava `git worktree list` e **descartava a saída**: worktree `prunable` (gitdir apagado) ou `locked` ficava invisível, e o `CHANGELOG` antigo prometia um "worktree integrity audit" que não existia no código | **Resolvido 2026-09-25** — parser puro de `git worktree list --porcelain` + findings (`prunable` = WARNING com hint de `git worktree prune`; `locked` = INFO preservado); nenhuma remoção/auto-fix. Convenção de path fixada em `.worktrees/<type>-<slug>` (`.opencode/opencode.json` + `.gitignore`) |
| 20 | A skill `subagent-supervision` orquestrava tools que não existem nos **dois** runtimes da forma que o texto afirmava, e a correção seguinte (2026-09-25) overcorrigiu: removeu `agent_output`/`agent_id`/`kill_shell` do arquivo inteiro, quebrando o CommandCode, que **tem** essas tools nativamente | **Resolvido 2026-09-25 (2 tempos)** — (1) o texto virou o lifecycle do OpenCode V2 (`sessionID` + `opencode api`), o que é correto só lá; (2) pesquisa na doc oficial do CommandCode (docs/agents, docs/background-tasks, docs/worktrees) + grep no bundle instalado 1.65.0 provou que o CommandCode tem `agent`+`run_in_background` → `agent_id`, `agent_output({action:"wait"|"status"|"kill"})`, `shell_output`/`task_output`/`kill_shell`/`monitor_command`, e **não** tem `mode` nem `sessionID`. Skill compartilhada passou a ter **uma seção por runtime** (`## OpenCode V2` e `## CommandCode`) e o teste de conteúdo valida cada coluna isoladamente (term exigida numa, termo proibido na outra) — `TestSubagentSupervisionIsRuntimeAware` / `TestTaskHangWatchdogIsRuntimeAware` |
| 21 | O `doctor` só checava `name == filename` nos agentes do CommandCode: um valor de schema errado (tool inexistente, `permissionMode` inválido, `maxTurns` não-numérico, `agent` em `tools`) é **ignorado em silêncio** pelo runtime, e o agent continuava "válido" no doctor com capacidades diferentes das pretendidas — o mesmo modo de falha que o check `Config shape` eliminou no lado OpenCode | **Resolvido 2026-09-26** — `validateCommandCodeAgentFrontmatter` valida o schema documentado (docs/agents, conferido no bundle 1.65.0) e reporta **o campo** no check `Agents`: `WARN` para valor que muda comportamento ou impede carga, `INFO` para id de tool fora do catálogo (para um upgrade do CommandCode não deixar o doctor vermelho para sempre), e nada para chave desconhecida (o runtime também ignora). `tools`/`disallowedTools` aceitam `"a, b"`, lista YAML e `"*"`; `agent`/`agent_output` são sempre `WARN` (delegação tem um nível) |
| 22 | Convenção de worktree do repo (`.worktrees/`) não é alcançável no CommandCode: lá não existe chave de diretório em `settings.json` e o default é `~/.commandcode/worktrees/<repo>-<hash>/<name>` (fora do repo) | **Documentado 2026-09-26, sem config nova** — as duas rotas são `git worktree` de verdade, então o check `git worktree` do `doctor` já enxerga ambas; a ponte para a convenção do projeto é `cmdc -w "$PWD/.worktrees/<slug>"` (path absoluto é usado verbatim), registrada na skill `git-workflow` e nos `AGENTS` do CommandCode. `/worktree` e `enter_worktree` continuam no dir gerenciado — não há como redirecioná-los, e fingir convergência seria errado |
| 23 | A doc do CommandCode anuncia `when_to_use` como gatilho extra p/ auto-invocação, e o bundle confirma que ele existe — mas o teste no runtime mostrou que ele **nunca chegava ao modelo**: o catálogo é `description + "\n\n" + when_to_use` cortado em **249 caracteres**, e sem `COMMANDCODE_SKILL_CATALOG_CHAR_BUDGET` o modelo recebe **só nome + location**, sem description nenhuma | **Resolvido 2026-09-26 por medição** — 5 probes `cmdc -p` (budget unset → nomes; 20000 → nomes; 60000 → description truncada, `when_to_use` fora do corte; redesenho → ambos completos). As 7 skills de roteamento foram **redesenhadas**: description curta (o quê + quando, 102–123 chars), `when_to_use` com o gatilho em linguagem natural (98–122 chars) e a lista extendida movida para o corpo (`## Triggers`, lida só depois do load). Contrato travado em `TestWhenToUseFitsCommandCodeCatalog`: `description + 2 + when_to_use ≤ 247` **caracteres** (runes, não bytes — `String.slice` do JS conta caracteres). Ganho de contexto no catálogo do OpenCode: −1.9k chars/turn |
| 24 | O OpenCode não tinha **nenhum reviewer dispatchável**: `review` é `mode: primary` e, por isso, não aparece no catálogo de subagentes (mesma semântica que excluiu o `plan` na #18), os built-ins V2 são só `build`/`plan`/`general`/`explore`, e o CommandCode tinha `code-reviewer` dispatchável — o orquestrador no OpenCode não conseguia pedir um segundo parecer read-only | **Resolvido 2026-09-26** — novo custom `reviewer` com `mode: subagent` nos dois configs (ID novo, `description` com gatilhos, `edit * deny` + `subagent * deny`, mesmo contrato de severidades BLOCKER/MAJOR/MINOR/NIT e linha `VERDICT` do `review`); a skill `subagent-routing` ganhou a linha de review nomeando **os dois** nomes por runtime, e `TestSubagentRoutingNamesEveryDispatchableAgent` trava a lista |
| 25 | `validateOpenCodeConfigShape` só checava a raiz `agent`/`permission` e as actions `bash`/`task`: um agente escrito no estilo V1 (`"permission": {"edit": "deny"}`, `"prompt"`, `"tools"`, `"temperature"`, `"top_p"`, `"disable"`, `"maxSteps`) é **ignorado em silêncio** pelo V2 — o agente carrega com o prompt base do provider e com as permissões default, ou seja, um "read-only" que edita freely. A doc V2 lista esses campos como legacy explicitamente | **Resolvido 2026-09-26** — `legacyAgentFields` (campo → substituto V2) entra no check `Config shape` como WARN por agente, com ordem estável; `request.body.temperature`/`top_p` (a forma V2 válida) e `disabled`/`hidden` **não** disparam, provado por caso no teste. Modo `all` também exige `description`, como `subagent` |
| 26 | Os templates de agente do CommandCode (`configs/commandcode/agents/*.md`) não tinham **nenhum teste**: o `doctor` só enxerga o que já está provisionado na máquina, então um template quebrado (nome ≠ filename, tool inexistente, `agent` concedido, description vazia, nome reservado) chegava intacto a todo mundo e só falharia depois do `envctl commandcode` — o lado OpenCode já tinha `TestShippedOpenCodeTemplatesHaveNativeShape` | **Resolvido 2026-09-26** — `TestShippedCommandCodeAgentTemplatesMatchSchema` valida cada template embutido contra `validateCommandCodeAgentFrontmatter` (WARN **e** INFO reprovam, porque quem manda é o repo), exige `name == filename`, `description` não vazia e nome fora do conjunto reservado (`explore`/`plan`/`review`/`general`, extraído para `commandCodeReservedAgentNames` e reaproveitado pelo check `Agents` do doctor), e fixa a lista de agentes embarcados. Guard provado por 5 mutações: nome≠filename, nome reservado, tool fora do catálogo, `agent`/`agent_output` concedidos e description vazia |
| 27 | O `websearch` nativo do opencode v2 exige provider próprio/API key e parou de funcionar nos planos free (whitelist por provider — #44307; rate limit do Exa keyless compartilhado — #15953), e não havia busca alternativa provisionada | **Resolvido 2026-10-01** — `"websearch": false` nos dois configs (nativo removido) + MCP remoto **keyless** `exa` (`https://mcp.exa.ai/mcp`, sem chave; `initialize` verificado ao vivo: `exa-search-server` 3.2.1) como caminho único no OpenCode (`headers.x-api-key: {env:EXA_API_KEY}` + `oauth: false` — keyless sem a variável, chave do usuário quando exportada; chave falsa/vazia não derruba a conexão, verificado ao vivo); CommandCode mantém o `web_search` nativo e ganha `exa` como fallback (`type: http`, `${EXA_API_KEY:-}`). Aceitação de `websearch:false` + `mcp.servers.exa` verificada no binário v2.0.20 (`opencode debug config`, zero warnings). **Estendido 2026-10-01:** `brave` (MCP local stdio, `@brave/brave-search-mcp-server@2.1.4`, `BRAVE_API_KEY` — chave testada ao vivo: REST 200 + stdio `initialize`/`tools/list`) vira o primário, ordem `brave` → `exa` → `websearch` nativo no OpenCode e `brave` → `exa` → `web_search` no CommandCode. **Revisão 2026-10-01:** o `websearch` nativo do opencode voltou a ficar **ligado** como último recurso (em plano pago ele funciona) em vez de `"websearch": false` — a precedência vive no `AGENTS`, igual ao CommandCode, e não é gate de runtime. **Revisão 2026-10-07:** `{env:BRAVE_API_KEY}`/`{env:EXA_API_KEY}` provado vazio no filho MCP (opencode monta env próprio sem mesclar o processo; probe ao vivo v2.0.23) — template migra para `{file:~/.config/opencode/secrets/*.key}`, ordem vira `exa` → `brave` (fallback, `disabled` por default) e o CommandCode segue intacto (`${...}` expande do processo) |
| 28 | `mise install` sem `mise use -g` deixava shims órfãos (`installed: true`, `active: false`, sem entrada no `config.toml`) e o doctor só checava `installed` — `run mise` reportava verde com binários inalcançáveis (`mcp-ssh-manager` não reconhecido; `ssh-manager` MCP com `mcp connect failed`, log 2026-10-08) | **Resolvido 2026-10-08** — `MiseManager.Install` pinna com `mise use -g <id>` após o install (mesmo padrão que a fase 0 já usava pro Node); `IsInstalled` exige `installed && active`; doctor ganha o check `PATH (mise shims)` (1.5b). `disabled: true` do `ssh-manager`/`chrome-devtools` é default intencional (liga por sessão via `/mcp`), não causa |
| 29 | MCPs locais declaravam launchers bare (`mcp-ssh-manager`, `bunx`, `npx`) que só resolvem no PATH da sessão interativa — o background service do opencode congela o env ao subir, então `ssh-manager` falhava com `Connection closed ... não é reconhecido` (2026-10-09) mesmo com doctor verde e binário saudável (37 tools via path absoluto) | **Resolvido 2026-10-09** — `brave`/`chrome-devtools` viram pacotes mise pinados (`npm:@brave/brave-search-mcp-server@2.1.4`, `npm:chrome-devtools-mcp@1.8.0`, mesma pinagem dos templates) e o provisioning injeta o caminho absoluto do shim em deploy (`withMCPShimOverlay`, forward-slash, nos 3 IDs: `opencode_config`, `opencode_config_linux`, `commandcode_mcp`); o `auditConfigFiles` do doctor espelha o overlay na comparação (sem isso, drift WARN permanente). Templates seguem portáteis (sem username no repo) e `disabled` continua default |
| 30 | No Windows, Node e os globals npm eram do mise (`node@…` + `npm:<pkg>` com `mise use -g`): o prefixo npm global é o dir da versão do Node do mise, então atualizar o runtime **apagava os pacotes globais** (`npm ls -g` vazio; pins globais `node`/`python`/`npm:prettier`/`npm:typescript` no `config.toml` do operador) | **Resolvido 2027-01-01** — ver ADR 0011: Windows usa Node **latest via winget** (`OpenJS.NodeJS`, sem canal LTS pinado) + Python no minor mais novo do winget; globals viram `type: npm` (`npm install -g`, prefixo default `%APPDATA%\npm`, renovados `@latest` pelo `envctl update`); mise fica **só por projeto** (`.mise.toml`), sem `mise use -g` de Node/Python em OS algum. O Linux seguia no mise global — removido no follow-up #31 (ADR 0012) |
| 31 | No Linux, o bootstrap ainda provisionava os runtimes globais pelo mise (`mise use -g node@24.19.0 pnpm`, `go@latest`): mesmo acoplamento da #30 — globals npm presos à versão pinada do mise e um segundo caminho de manutenção (backend `npm:`, sweep de shims legados, grupo `mise` do update) só para sustentá-lo | **Resolvido 2027-01-01** — ver ADR 0012: Node **latest via tarball oficial** em `~/.local` (bootstrap + Fase 0) e Go idem em `~/.local/go`; os globals viram `type: npm` também no Linux (manager pina `--prefix ~/.local`); `MiseManager`, `legacy_sweep`, grupo `mise` do update e o tipo `mise` são removidos como código morto. `envctl update` ganha o grupo `winget` opt-in (`--only winget`, por ID declarado) para manter a camada latest do Windows; perfis ganham `--dry-run` e o debloat do perfil Windows vira opt-in (`--with-debloat`) |

---

## 4. Cobertura por Stack

Levantamento do que o `envctl` provisiona hoje contra as stacks de uso real.
`—` = não provisionado.

| Stack | Provisionado | Lacuna |
| :--- | :--- | :--- |
| PowerShell / CMD | PowerShell 7 (winget) · **PSScriptAnalyzer + Pester** (módulos, `type: PSModule` no `windows.yaml`) | — |
| Bash | bash, `shellcheck`, **`shfmt`** | — |
| Fish | `fish` (pacman) | — (`fish_indent` vem com o fish) |
| Python | `uv`, **`ruff`** (lint+format), **`pyright`** (type checker), **`pytest`**, pip (fallback) | type checker estrito de CI é por projeto: rode `mypy` só onde o projeto tem config `[mypy]` e o binário (venv/`uv`/PATH); o CI confirma |
| Go | `go`, `gofmt`/`go vet`, `golangci-lint` | — |
| TS/JS (Nest/Next) | `node`, `pnpm`, `typescript` (**`tsc`**), `prettier` | — (eslint global não é provisionado de propósito: plugins resolvem do `node_modules` do projeto) |
| CSS/HTML | `stylelint` | — |
| SQL | **`sqlfluff`** | — |
| PostgreSQL (pgvector) | — | **cancelado** — virá por skill específica |
| MySQL | — | **cancelado** — virá por skill específica |
| Redis | — | **cancelado** — virá por skill específica |
| SQLite | `sqlite3` (CLI) | **cancelado** — virá por skill específica |
| Docker | Windows: Docker Desktop · Ubuntu: `docker.io` · Arch: docker trio · **`hadolint`** (bootstrap/release + winget) | — |
| Cursor IDE | Arch (paru) | — (editor padronizado no Arch; Windows não provisiona mais) |
| RAG / automações | libs de agente (`requests`, `bs4`, `pypdf`, `openpyxl`, `lxml`, `docx`, `yaml`) | libs de RAG pertencem ao venv do projeto (`uv`) |
| N8N | — | npm-based: pertence ao projeto (`bunx`/`npx`) |
| Gaming / debloat | perfil `run cachyos` inclui gaming (40 pkgs + Eden AppImage pinned download: `gaming.yaml` + `run gaming` baixa o build legacy/standard conforme AVX2; `cpu-capability` INFO no doctor) · presets `gaming.conf`/`MangoHud.conf` + configs dos 9 emuladores (`configs/emulators/`, seed `seed_if_missing`, paridade com a auditoria) · `run gaming` provisiona via sudo interativo: kernel cmdline (`/etc/default/limine`), kwinrc bypass (`scx_lavd` direto, sem `scx_loader`; sem LACT — ambos removidos) · `doctor` seção Gaming (opt-in via Steam: pacotes + regras do ananicy + 4 serviços + `sched_ext` + cmdline em 3 tiers — universal, AMD só com `amdgpu`, panic em `INFO` — + RADV + os 2 presets + multilib + tuning privilegiado em `INFO` (`lact-config`, `scx-loader-config`, `kwinrc-compositing`) + configs de emuladores em `INFO` (10: dolphin/retroarch/ppsspp/pcsx2/duckstation/azahar/eden/cemu/snes9x/rmg, renderer Vulkan)) · `doctor` seção Performance reporta `.pacnew` pendentes em `INFO` · manual restante: BIOS/keys dos emus (legal, dump do console) e ROMs · 8 tweaks Windows (6 DWord + 2 módulos PowerShell) + perfil `run windows` inclui debloat (99 tweaks Windows: telemetria/privacidade/gaming/Appx/serviços/startup/OneDrive/Teredo/power; `doctor` agrega por categoria em `INFO`, nunca `--fix`) · manual restante no Windows: `.wslconfig`, Copilot/Recall e Xbox suite documentados no repo | — |
| Specs de hardware | `doctor` seção `Hardware` (`INFO`-only): sistema (hostname/fabricante/modelo/BIOS/OS/uptime/timezone), CPU, RAM (total/livre + módulos), discos com física (SSD/NVMe/HD), GPU, rede + IP, USB, ativação e antivirus — probe CIM fail-closed (`SPECS|||field|||value`; falha é `INFO`) + teste vivo `SPECS_LIVE_PROBE=1` | — (só Windows; paridade Linux é tarefa futura e fica silenciosa em cada run) |

**Fora da stack (removidos):** `.NET SDK 8`, `csharp-ls` (+ LSP `csharp`), Visual Studio Code
(+ `vscode_settings`), Termius, WinSCP, GitHub Desktop, Rust/Oh-My-Posh (remoção anterior).

---

## 5. Checklist para Adições Novas

**Pacote de sistema** → `manifests/packages.yaml`
1. Um item por gerenciador (`winget`/`apt`/`pacman`/`paru`).
2. `os:` explícito por distro, NUNCA bare `linux` — `windows` · `arch,cachyos` (desktop CachyOS) · `debian,ubuntu` (VPS Ubuntu Server) · conteúdo POSIX idêntico nas duas distros usa a lista `arch,cachyos,debian,ubuntu` · portável de verdade omite `os:`. Conjunto fechado: nova distro só com pedido explícito do dono (o lint `manifest_os_lint_test.go` falha em `os: linux` e em tokens desconhecidos).
3. `check_command` **sem aspas** — o parse é por `strings.Fields` (aspas quebram o comando).
4. Id igual ao nome real do pacote em cada gerenciador (nada de sufixos como `-pacman`).

**Arquivo de config** → `manifests/shell.yaml`
1. Use a categoria `opencode` (agente único).
2. Variante por OS quando o conteúdo difere (`.linux.` no nome do arquivo em `configs/`).
3. Se o usuário edita o arquivo, declare `merge:` (`ssh_hosts`, `json_deps`,
   `markdown_sections`) — sobrescrever só é seguro para arquivos 100% gerenciados.
   `markdown_sections` é o padrão para `AGENTS.md`: bloco `envctl:managed` (template)
   + bloco `envctl:user` (preservado byte a byte).
4. `seed_if_missing: true` para baselines que não devem ser sobrescritas.
5. `executable: true` para scripts (o provisioning aplica 0755).

**Skill** → `configs/skills/<nome>/` + `manifests/skills.yaml`
1. `enabled: true` e `os:` só quando for específica de plataforma.
2. O diretório embutido e o manifesto precisam bater (o teste
   `TestLoadManifestsFromDiskOrEmbed` falha se divergirem).

**Agente custom** → `agents` no `configs/opencode*.json`
1. SEMPRE ID novo — nunca sobrescrever built-ins (`build`/`plan`/`general`/`explore`): única exceção documentada é o `plan` do envctl, reduzido a 1 regra (`edit spec-agent/** allow`) que estende o built-in por merge (efetivo `primary`).
2. `mode: primary` explícito no custom novo, `system` (nunca `prompt`), `permissions[]` nativas (`shell`/`subagent`, nunca `bash`/`task`).
3. Para ser **dispatchable**, `mode: subagent` + `description` não vazia (o pai escolhe pela description) + boundary read-only explícito; `planner` é o exemplo de referência e `TestOpenCodeConfigTemplates` + o check `Config shape` do `doctor` cobrem o contrato.
4. `description` com **gatilhos** no fim ("Triggers: ..."): é ela que o modelo lê para escolher o subagente, e o catálogo do runtime é truncado — descrição curta e densa, como as de `planner`/`reviewer`.
5. Nenhum campo legacy V1 por agente (`prompt`, `permission`, `tools`, `temperature`, `top_p`, `disable`, `maxSteps`): o V2 ignora em silêncio. `request.body.temperature` é a forma válida. O check `Config shape` reprova todos eles (assimetria #25).
6. `permissions[]` é lista ordenada e **a última regra que casa vence**: abra `*` antes das exceções. `edit * deny` + `edit <escopo> allow` é o padrão de escrita restrita (`planner` → `spec-agent/**`, `docs-writer` → `docs/**` + `README.md` com `CHANGELOG.md` em deny explícito, `memory-keeper` → `**/memory/**`).
7. Subagente que despacha subagente leva `subagent * deny`: a delegação tem um nível por convenção da família read-only, para o subagente não estourar o contexto do coordenador em cascata.

**Debloat (Windows)** → `manifests/debloat_windows.yaml` (perfil `run windows` + standalone `run debloat` + `doctor` seção Debloat)
1. Reusa o schema de `windows.yaml` (`id`, `description`, `path`/`name`/`value`/`type`, `category`); tipos novos: `Appx` (conforme = ausente, `path` vazio), `Service` (`value` = `Disabled`/`Manual`, conforme = `StartType`) e `StartupItem` (conforme = ausente, `path` e `value` vazios, `name` = nome do valor na Run key / do arquivo na pasta Startup).
2. Categorias fechadas: `telemetry`, `privacy`, `gaming`, `apps`, `services`, `startup` (o `doctor` agrega 1 linha por categoria, `INFO` em drift — nunca `WARN`, nunca `--fix`).
3. Listas curadas e conservadoras: só o Xbox suite fica FORA do Appx (gaming); `Spooler` (impressão), serviços de acesso remoto (`AnyDesk`, `Tailscale`, `sshd`), `StorSvc`, `gupdate*`, `EasyAntiCheat*`, `NgcRingFenceSvc` e todo o Tier 3 (OneDrive, hibernação, power plan, Teredo, `Binary`, `.wslconfig`) ficam de fora — manual em `docs/guides/windows-debloat-tier3.md`.
4. `WSearch`/`SysMain`/`NgcSvc`/`wbengine`/`OneSyncSvc`/`Dell*`/`fb*` vão a `Manual`, não `Disabled` (decisão do dono 2026-09-26): o serviço ainda sobe sob demanda e nada do que a máquina depende quebra. Virar `Disabled` é trocar `value` no manifest.
5. `StartupItem` sonda e remove contra um conjunto fechado (2 Run keys + 2 pastas `Startup`), **não** via `Win32_StartupCommand`: essa classe é uma `CIM_Setting` sem método `Delete` (o MOF lista só properties) e o `Location` dela é inconsistente — um classificador sobre ele casava com a forma errada e o doctor ficava verde sem remover nada. A sonda emite um **token** por alvo (nunca um path: code page do console corrompe path não ASCII, e `;` é legal em nome de pasta), `startupTargetForToken()` recusa token desconhecido, o nome da Run key é escapado com `[WildcardPattern]::Escape()` (pois `-Name` do provider de registro é sempre wildcard), e uma sonda parcial vira erro em vez de "ausente". Check/batch/apply passam todos por `probeStartup`. Serviços de áudio (`WavesSvc`, `RtkAuduService`) ficaram de fora de propósito.
6. `KeyboardDelay` e cia: conferir o tipo REG_* real no registro — o upstream declarava `DWord` para valor `REG_SZ` (o teste de manifesto trava `String`).

**CLI de agente (provedor)** → `manifests/packages.yaml` + `run providers` (fase 0)
1. Confirme o **canal de versão** antes de escolher o gerenciador: o mesmo produto costuma ter
   linhas diferentes por canal (pacote do SO ≠ npm ≠ instalador oficial). Foi assim que o
   `opencode` quase foi rebaixado (assimetria #9).
2. Se o CLI já existe na máquina mas não é do envctl nem do mise, **não instale** uma segunda
   cópia — reporte. Cópia em `~/.local/bin`/`~/.opencode/bin` vence no PATH e congela a versão
   ali instalada. A única exceção é o v1 legado no Ubuntu/Debian, que precisa convergir para
   v2; no Arch, um binário do pacman nunca é sombreado.
3. Um CLI que o próprio envctl garante entra em `providerCLIs()`
   (`internal/usecase/provision_providers.go`): com `npmPkg` ele é atualizável; com
   `windowsInstaller`/`installer` e `requiredMajor` ele instala, atualiza e valida a versão.
4. Declare o `check_command` no manifesto para o `doctor` auditar a presença naquela plataforma.

**Sempre**: `gofmt`/`go build`/`go vet`/`go test` + `golangci-lint run --new-from-rev=origin/main`
antes do push. O CI é o gate autoritativo com os mesmos checks; localmente rode os comandos da stack diretamente — lint nos arquivos tocados, type checks/testes no repo inteiro (ver [verification.md](verification.md)).


## Performance profile: `ubuntu-server`

The Ubuntu server profile is `ubuntu-server` and applies to Ubuntu Server
`VERSION_ID >= 24.04`. The release floor lives in the manifest as
`min_distro_version`, not in the profile name, because the fleet already runs
26.04 and a name that encoded a version would be a claim nobody could maintain.

| Layer | What the profile does |
| --- | --- |
| Packages | `systemd-zram-generator`, `tzdata` |
| Detection | `MemTotal`, CPU affinity, root filesystem type, free space, `/proc/swaps` |
| Tiers | `tiny` / `small` / `medium` / `large`, resolved from measured memory |
| Sysctls | Network settings; `fs.file-max` as a floor via `policy: min`; `vm.swappiness` derived |
| Swap | Adopts an existing swapfile, or creates a clamped one at `/swapfile.envctl` |
| zram | Enabled per tier, refused when a second device exists |
| journald | Capped with a `SystemKeepFree` floor, restarted not stopped |
| Limits | Soft descriptor limit raised; the host's hard limit preserved |
| Timezone | Verified by default; applied only with `--timezone` |
| Debloat | Opt-in, guarded by `NEEDRESTART_MODE=l`, list from the measured fleet |

Out of scope by decision, still benchmark-gated: CPU governor, I/O scheduler,
mitigations, kernel cmdline, `crashkernel`/`kdump`, hibernation.

Operating detail, measured evidence and per-item rollback:
[`guides/ubuntu-server-baseline.md`](guides/ubuntu-server-baseline.md).
