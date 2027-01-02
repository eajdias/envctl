# Changelog

Todas as alterações notáveis no projeto **`envctl`** serão documentadas neste arquivo.

O formato é baseado no [Keep a Changelog](https://keepachangelog.com/pt-BR/1.0.0/),
e este projeto adere ao [Versionamento Semântico](https://semver.org/lang/pt-BR/).

> Releases são manuais (sem bot desde 2026-10-06): some entradas em
> `[Unreleased]` e mova-as para a seção da versão **antes** de disparar o
> Release Pipeline (Actions → `version: vX.Y.Z`) — o tag precisa conter a seção.

---

## [Unreleased]

## [2.6.1](https://github.com/eajdias/envctl/compare/v2.6.0...v2.6.1) (2027-01-02)

### Fixed

- **Windows: filhos `powershell.exe` herdam `PSModulePath` do pwsh 7:** ao rodar
  o `envctl` a partir do shell do OpenCode (PowerShell 7), o Windows PowerShell
  5.1 herdava o module path do pwsh 7 (sem
  `Documents\WindowsPowerShell\Modules`), quebrando o `Expand-Archive` do
  instalador do OpenCode CLI e o `Import-Module` do PSScriptAnalyzer. Todas as
  invocações de `powershell.exe` agora usam `executil.PowerShellCmd`/`PowerShellEnv`,
  que removem `PSModulePath` do ambiente filho para o PowerShell 5.1 montar o
  próprio path.
- **Deteção de Node/Python no Windows não confunde mais shims do mise com o
  pacote winget:** `OpenJS.NodeJS` e `Python.Python.3.15` não usam mais
  `check_command` (`node -v`/`python --version`); a presença vem do banco do
  winget. `ensureSystemNodeRuntime` garante o pacote `OpenJS.NodeJS` em vez de
  aceitar qualquer `node` no PATH — evita que `node` do mise esconda o Node de
  sistema e mande os globals npm para o prefixo do mise em vez de
  `%APPDATA%\npm`.
- **winget em shell elevado:** o `Install` passa `--scope machine` quando o
  processo está elevado, evitando o erro `0x8a15007d` em pacotes portable/user
  scope (Bun, dust, hyperfine, shellcheck, shfmt, hadolint, golangci-lint).
- **`run windows`/`run all` provisiona o Chromium do Playwright:** novo passo
  após o `shell` chama `EnsurePlaywrightBrowser`; no Windows ele usa
  `playwright-cli` nativo (sem `bash -lc`) com `RefreshWindowsPath`, e o
  `playwright-cli install-browser chromium` deixa o browser próprio em
  `%LOCALAPPDATA%\ms-playwright`.
- **`PipManager.IsInstalled` no fallback `python -m pip show`:** comparação de
  nome ficou case-insensitive (`pyyaml` vs `Name: PyYAML`), evitando WARN falso
  de PyYAML já instalado.
- **Libs `pip` do Windows instalam no Python do sistema:** as entradas `pyyaml`,
  `requests`, `openpyxl`, `beautifulsoup4`, `pypdf` e `lxml` foram movidas para
  depois de `Python.Python.3.15` no manifesto; antes rodavam antes do runtime
  winget e o `uv pip install --system` caía no Python do mise/uv.
- **`npmGlobalInstalled` aceita a árvore ASCII do npm 11 (`\`--`):** o trim
  agora remove também `-`, corrigindo o WARN falso de `@taplo/cli` instalado.

## [2.6.0](https://github.com/eajdias/envctl/compare/v2.5.1...v2.6.0) (2027-01-02)

### Removed

- **Wrapper `pw` removido (`configs/bin/pw*`, `pw_wrapper*` no `shell.yaml`):**
  o hang do `playwright-cli` no Windows era causado por handles de pipe herdados
  no shell, e o OpenCode corrigiu o lado dele com drain limitado pós-exit
  (`anomalyco/opencode#46085`, mergeado em 2026-08-31, fechando `#20902`/`#24731`);
  o upstream `microsoft/playwright#41530` segue `not planned` e o spawn do
  daemon em `@playwright/cli` 0.1.27 não mudou. `playwright-cli` agora roda
  direto no shell (com output real também no Windows), sem wrapper. Limpeza
  adicionada para `~/.local/bin/pw{,.cjs,.cmd}` (`stale_pw_wrapper`,
  `stale_pw_launcher`/`stale_pw_launcher_cmd`), auditoria `Browser/pw wrapper`
  e fallback `pw.cmd` do PATH removidos do `doctor`; docs, skills e memória
  atualizados. Em shells/CI fora do OpenCode que ainda esperem EOF de pipes
  herdados, o hang pode persistir.

## [2.5.1](https://github.com/eajdias/envctl/compare/v2.5.0...v2.5.1) (2027-01-02)

### Fixed

- **Node Linux (`run providers`/`run bootstrap`) não instala mais pré-release:** o
  `nodeLinuxTarballInstaller` pegava a primeira entrada do
  `nodejs.org/dist/index.json`, que lista os pré-releases primeiro (ex.:
  `v27.0.0-alpha.0.6.0` antes da linha LTS `v26.x`). Agora filtra versões com
  `-` (semver pré-release) e escolhe o estável mais recente.
- **`NpmManager.IsInstalled` no Linux consulta o prefixo `~/.local`:** o probe
  rodava `npm list -g` sem `--prefix` (árvore `/usr/lib`, root-owned) enquanto o
  install fixa `--prefix ~/.local`; pacotes instalados como `@taplo/cli` (cujo
  `taplo --version` imprime a versão mas sai com código 1) apareciam como
  ausentes no `doctor`.
- **Playwright Chromium provisionado com dependências de sistema (`run vps`):**
  novo passo após os pacotes instala `playwright-cli install-browser chromium
  --with-deps` em Debian/Ubuntu quando o Chromium está ausente **ou** quando o
  `ldd` acusa bibliotecas de sistema faltando (libatk, libgbm, libcups,
  libasound, libcairo, libpango, libX*…). O `doctor` agora valida a
  carregabilidade via `ldd` (não só a pasta em `~/.cache/ms-playwright`) e o
  hint de correção passou a ser `playwright-cli install-browser chromium
  --with-deps` (sem `bunx`).
- **`pw` (`configs/bin/pw.cjs`) no Linux/macOS repassa o output real:** em
  POSIX o wrapper agora executa `playwright-cli` de forma síncrona e herda
  stdin/stdout/stderr (snapshots, `eval`, erros), em vez de destacar em
  background e imprimir apenas `playwright-cli list`; o caminho
  detached+poll continua exclusivo do Windows (Job Object).

## [2.5.0](https://github.com/eajdias/envctl/compare/v2.4.0...v2.5.0) (2027-01-01)

### Added

- **Aba "debloat & otimizações" na UI (`--ui`):** novo espaço com catálogo
  **detectado automaticamente pelo OS** (backend `GET /api/optimizations` /
  `optimizations`+`platform` em `/api/console`, sem hardcode no JS) e execução
  via `POST /api/optimizations/run` com check-mode (comando exato, risco,
  Administrador, external/sem undo) e eventos SSE; um por vez. Windows:
  debloat nativo, tweaks, extra WinUtil e cleanup; Linux: perfil de performance
  (Ubuntu Server ≥ piso do manifesto ou CachyOS), debloat opt-in de pacotes
  (Ubuntu/Debian) e cleanup; indisponível mostra o motivo (ex.: mínimo de
  release).
- **Extra debloat Chris Titus Tech WinUtil (MIT):** card na UI com crédito e
  link a `https://github.com/ChrisTitusTech/winutil` executando o preset
  Standard (`& ([ScriptBlock]::Create((irm https://christitus.com/win))) -Preset Standard`),
  e novo comando **`envctl run winutil`** (Windows-only; imprime crédito/fonte/
  comando; `-DryRun` só mostra o comando). ADR 0015.

## [2.4.0](https://github.com/eajdias/envctl/compare/v2.3.0...v2.4.0) (2027-01-01)

### Added

- **Snapshot persistente da auditoria + `doctor --last`:** toda auditoria
  concluída (CLI, UI ou `--fix`) grava
  `~/.envctl/audits/audit-YYYYMMDD-HHMMSS.json` e atualiza `latest.json` com
  schema versionado (`schema`, `generated_at`, `envctl_version`, `report` com
  diagnósticos e `diffs` do `--diff`); `envctl doctor --last` reexibe o último
  snapshot sem re-auditar. Histórico fica disponível para consultas futuras;
  falha de escrita é WARN de log e não derruba a auditoria. ADR 0014.

### Changed

- **Breaking (Day-0 somente leitura, ADR 0014):** `irm .../bootstrap.ps1 | iex`
  e `curl .../bootstrap.sh | bash` sem argumentos agora **instalam o envctl,
  rodam `doctor --diff` read-only, salvam o snapshot em `~/.envctl/audits/` e
  abrem a UI em modo inspeção em desktop**; **não executam mais `run all`**
  automaticamente. Provisionar passou a ser explícito: pela UI (check-mode +
  undo) ou por `envctl run ...` / bootstrap com `-Command run`/`run ...`
  (Linux). `-NoUI`/`--no-ui`, `-UINoOpen`/`--ui-no-open`, `-DryRun` (só em
  `run`) preservados; em headless o bootstrap roda o texto read-only e encerra.

## [2.3.0](https://github.com/eajdias/envctl/compare/v2.2.0...v2.3.0) (2027-01-01)

### Added

- **UI local (`envctl <comando> --ui`, ADR 0013):** o binário agora embute um
  console web em `configs/web/` (`//go:embed all:configs`, segue
  `CGO_ENABLED=0` e offline). `doctor --ui` abre a auditoria em modo inspeção
  (read-only) com **progresso ao vivo durante o audit** (cada check aparece via
  SSE conforme termina, com barra indeterminada e tempo decorrido; `audit.done`
  encerra a fase), erros antes de avisos, diffs, check-mode com os comandos
  exatos, janela de undo de 3 s antes de escrever, e lista de backups `.bak.*`
  restauráveis; `run <perfil|subsistema> --ui` transmite eventos SSE
  (`run.step`, `run.outcome` changed/skipped/failed, `run.done`). Sem `--ui`
  (ou `ENVCTL_UI=auto|on|off`) o CLI continua byte-idêntico.
- **Segurança do servidor local:** bind literal `127.0.0.1`, porta efêmera,
  validação de `Host`/`Origin`/`Sec-Fetch-Site`, código one-time de 256 bits
  (5 min) → cookies `HttpOnly`/`SameSite=Strict` por porta + header
  `X-Envctl-CSRF` em mutações, CSP `default-src 'none'`, sessão apenas em
  memória; em headless/SSH imprime `ssh -L <porta>:127.0.0.1:<porta> <host>` +
  link one-time em vez de falhar.
- **Day-0 com UI automática:** `bootstrap.ps1`/`bootstrap.sh` detectam sessão
  gráfica interativa e passam `--ui` ao envctl (opt-out `-NoUI`/`--no-ui`;
  `-UI`/`--ui` forçam; `-UINoOpen`/`--ui-no-open` só imprimem o link). Usuário
  novo roda o one-liner do GitHub e já vê a UI sem clonar nem baixar nada à mão.
- **`entity.Diagnostic` estruturado:** campos opcionais `code`, `depends_on` e
  `primary_action` + `SuppressDependents`; `repository.ProgressReporter` e
  `ProgressEvent` como contrato de progresso; diagnósticos legados têm `Code`
  derivado e `PrimaryAction` extraído de `FixHint` simples (`envctl run <sub>`).

### Changed

- **Provisioning enxuto (2027-01-01):** `Anysphere.Cursor` (Windows; o
  `cursor-bin` do Arch permanece) e `Google.Chrome` saíram de
  `manifests/packages.yaml`; o check `Browser / Google Chrome` do `doctor` foi
  removido (o MCP `chrome-devtools` não é mais usado — navegação pontual via
  ferramentas nativas do OpenCode; automação determinística segue com `pw` +
  Playwright Chromium, cujo check próprio continua).
- **Windows: Node latest via winget + globals npm fora do mise (ADR 0011):**
  o Node global passa a ser `OpenJS.NodeJS` (canal latest, sem LTS pinado) e
  o Python sobe para o minor mais novo do winget (`Python.Python.3.15`).
  pnpm, `@playwright/cli`, typescript, prettier e `@taplo/cli` viram o novo
  tipo `npm` (`npm install -g`, prefixo default `%APPDATA%\npm`), renovados
  em `@latest` pelo `envctl update` (grupo `npm`). Atualizar o Node não apaga
  mais os pacotes globais, que antes moravam no prefixo da versão do mise.
- **mise só por projeto, em todo OS (ADR 0011 + 0012):** a Fase 0 não roda
  mais `mise use -g` de Node em plataforma nenhuma. No Linux, Node e Go
  globais passam a ser tarball oficial **latest** (`~/.local` e
  `~/.local/go`, no bootstrap e na Fase 0) e os globals viram `type: npm`
  também no Debian/Ubuntu.
- **`envctl update --only winget`:** opt-in para manter a camada latest do
  Windows — upgrade dos pacotes winget declarados no manifesto, um `--id` por
  vez (nunca `--all`); o update default continua sem tocar gerenciador de SO.
- **Primeiro uso:** `--dry-run` nos perfis (`run all/windows/vps/cachyos`) e
  nos subcomandos de pacotes/extras (steps de escrita sem preview são listados
  e pulados); debloat do perfil Windows vira opt-in (`--with-debloat`);
  subcomando de pacotes sem nada aplicável ao OS avisa em vez de "0 pacotes"
  seco; fechamento de perfil orienta terminal novo e restart do OpenCode.
- **PATH pós-winget vale na mesma execução:** `RefreshWindowsPath` recarrega
  o PATH do processo do registry após installs via winget, e `run shell`
  garante `%APPDATA%\npm` no PATH do usuário (auditado pelo doctor).

### Removed

- **Código morto dos providers:** o campo `npmPkg` (sempre vazio — os dois
  providers têm instalador próprio) e os ramos de install/update via mise que
  ele alimentava saem do `provision_providers.go`, sem camada de compatibilidade.
- **Fim do caminho mise-global no Linux:** `MiseManager`, o `legacy_sweep` de
  shims pré-mise, o grupo `mise` do `envctl update`, o tipo `mise` e o
  subcomando `run mise` são removidos — nenhum manifesto provisiona runtime
  global via mise mais.

## [2.2.0](https://github.com/eajdias/envctl/compare/v2.1.5...v2.2.0) (2026-12-11)

### Changed

- **Doctor não exige binário deployado em execução de fonte:** os
  checks `Envctl / PATH` e `Envctl / Binary freshness` viram `INFO`
  para build `dev`/`go run` (checkout + toolchain são o caminho de
  invocação; nenhum binário permanente é esperado). Binário
  versionado em uso fora do PATH ou atrás do checkout segue `WARN`.
- **Sem diagnóstico duplicado para o AGENTS.md global:** arquivo
  ausente é reportado uma só vez (ERROR do audit `ConfigFile`); o
  audit de regras do OpenCode só confirma o caminho de carregamento
  quando o arquivo está presente.
- **Doctor audita VA-API:** `libva-utils` entra no `gaming.yaml` e o
  doctor verifica `vainfo` reportando `radeonsi` (espelha o check
  RADV/`vulkaninfo` existente) — a verificação que a wiki do Arch
  prescreve para hardware video decode em Polaris.

### Fixed

- **Bootstrap resolve o `uv` via PATH:** no Arch o uv é do pacman
  (`/usr/bin/uv`), não o `~/.local/bin/uv` do instalador oficial —
  os passos de Python latest e `ruff` falhavam com exit 127 quando
  a cópia local não existia. Os scripts agora prependem
  `~/.local/bin` ao PATH e chamam `uv` bare.
- **Panic no fallback de diretórios restritos (Windows):** os
  índices `[4]`/`[5]` sobre uma slice de 5 entradas derrubavam o
  `run shell` no Windows quando o manifesto vinha vazio; corrigido
  para `[3]`/`[4]`. Os hints do doctor (`bootstrap.ps1`,
  `-o envctl.exe`) agora só aparecem no Windows (GOOS-aware).

### Removed

- **envctl-verify removido:** o verificador local universal
  (`configs/bin/envctl-verify`, entrada de deploy no `shell.yaml`,
  check de presença no doctor e `verify_script_test.go`) saiu do
  projeto por simplificação — duplicava o CI e seu verde local não é
  autoritativo (ferramenta ausente = skip). A verificação passa a ser
  os comandos do próprio projeto localmente (o subagente `verifier`
  roda build/vet/test/lint direto) com o CI como gate autoritativo;
  um `.envctl/verify.sh` de projeto é executado diretamente, sem
  runner universal. Ver ADR 0010 e `docs/verification.md`.
- **Contexto pessoal de máquina fora do envctl:** entrada
  `dev_machine_context` do `shell.yaml` e o template
  `configs/Dev-AGENTS.md` removidos — `~/Dev/AGENTS.md` é contexto
  pessoal deste ambiente, não material de provisionamento; o envctl
  não o semeia mais nem o audita.
- **Paridade Windows/Ubuntu:** browse MCP ganha instalador no
  Windows (`providerCLIs`: npm `--prefix ~/.local` no Linux,
  PowerShell no Windows) e o cleanup do shell remove órfãos
  `envctl-verify`/`~/.commandcode` em máquinas já provisionadas;
  docs current-state param de afirmar suporte ao CommandCode
  (histórico datado preservado).

### Added

- **desktop/notebook:** `envctl run desktop --profile X --with-*` replica os
  três kits de forma adaptativa (`desktop-atual/generico`, `notebook-alta/
  baixa`, `windows-dev`) com seleção por categoria (`--with-games --with-dev
  --with-performance --with-media --with-browser --with-rede --with-emuladores
  --with-servicos`, `--with-tuning-arriscado`, `--with-agentes-completos`,
  `--dry-run`): tuning desktop (governor/zram lz4/tmp 8G/sysctl/limine/scx) e
  notebook (BD-PROCHOT unlock, schedutil/bfq preservados), rede+iwd/sshd/ufw/
  snapper/health-checks, 2 seeds de emulador (snes9x/rmg), Brave policies,
  fish kit merge, opencode mínimo zero-fricção, 8 serviços headless
  (manifesto `services.yaml`, provisionador, auditoria) e guia Windows DEV.
  Skills: `syncthing-ops` + `termux-phone` absorvidas (catálogo 12→14).
  Alinhamento inverso (30/11, decisão do dono): o envctl passa a espelhar o
  ambiente atual — cmdline real do kit (sem `preempt/split_lock/zswap` e sem
  `gpu_recovery=0`), `scx_lavd` direto no lugar de `scx_loader`/bpfland, sem
  LACT (mclk manual), `ananicy-cpp` desligado por desenho; gaming perde
  `sunshine/lact/mednafen/assets/skyscraper/snes9x-gtk/flycast/vita3k` e os
  emus `-bin` viram os nomes AUR reais (`pcsx2/azahar/melonds/cemu`); core
  enxuto sem `stylelint/pyright/pytest/sqlfluff`, toolbox homelab, libs
  Python via pacman (padrão passa a ser `uv --with`/venv) e MCPs
  descontinuados; `tmux`/`mosh` ficam. Catálogo volta a 10 skills
  (saem `envctl`, `git-workflow`, `syncthing-ops`, `termux-phone`).
- **cleanup:** CommandCode removido por completo (CLI `envctl commandcode`,
  configs `configs/commandcode/`, auditoria/agentes, deploy de skills,
  modo `permissions_union`, overlay de shims MCP e o override
  `.commandcode/verify.sh` do gate — renomeado p/ `.envctl/verify.sh`);
  no Arch o mise é ignorado (pacman dono de Node/Go/pnpm, Python via uv
  `latest`); skills de supervisão/watchdog/routing só-OpenCode.
- **self-update:** `envctl self-update` (opt-in, sem sudo) — resolve a última
  release via API, baixa o asset loose + `SHA256SUMS.txt`, verifica o hash e
  instala por cima do binário com `.bak.YYYYMMDD-HHMMSS` ao lado (rename antes
  de mover: no Windows o exe em execução não pode ser sobrescrito, mas pode
  ser renomeado; falha restaura o backup em vez de brickar). `--check` só
  imprime atual → última + asset + caminho do backup. `doctor --check-updates`
  compara com a release (WARN + hint de self-update quando atrás, OK quando
  igual, silêncio com erro de rede); build `dev` fora de checkout vira INFO.
  `VersionLess` numérico (nunca lexicográfico, `dev` sempre perde).
- **changelog/ci:** single `[Unreleased]` again — the two stray narrative blocks
  moved into `1.11.0` (CachyOS gaming full restore) and `1.10.0` (ubuntu-server
  baseline); new `changelog_test.go` pins one Unreleased + strictly descending
  versions, and `ci.yml` lost its `paths-ignore` so doc PRs run the gate where
  the drift is born. Release pipeline now refuses to tag without the
  `## [X.Y.Z]` section (ritual documented in `docs/guides/provisioning.md`).
- **doctor/config:** overwrite-mode files are gone for user-edited configs —
  every managed `.md` (`AGENTS.md` x3, `SKILL-INDEX.md` x2, `REFERENCE.md`,
  CommandCode agents) merges via `markdown_sections`, the PowerShell profile
  via `script_sections`, `opencode.json`/`mcp.json`/Terminal settings via
  `json_deep` (live wins conflicts), `package.json` via `json_deps`, and
  CommandCode `settings.json` via `permissions_union` (agent approvals unioned,
  no more wholesale realign). Legacy unmarked files migrate clean when
  identical or subtractable, otherwise preserved whole for a one-time manual
  trim surfaced by `--diff`. `run shell` skips proven operator customization
  (diagnostic "Skipped") unless `--force`; backups are still kept on every
  overwrite.
- **doctor/config:** overwrite-mode config drift is now a three-way check
  (template vs live vs last deploy recorded in `~/.envctl/deploys.json`) —
  operator customization reports `INFO` instead of a restore order, genuine
  template drift stays `WARN`, and `doctor --diff` previews the difference
  per file (read-only). Deploys pin their bytes: every `run shell` records
  what it wrote, so the next doctor knows what changed where.
- **hardware/specs:** o `doctor` passa a coletar o inventário de hardware do host
  (Windows) — sistema (hostname, fabricante/modelo, BIOS, OS, uptime, timezone),
  CPU, RAM (total/livre + módulos físicos), discos com a física mapeada
  (SSD/NVMe/HD), GPU, rede + IP, USB, ativação do Windows e antivírus. Tudo
  `INFO` (`System: Hardware`) — "inventário sem julgamento": ausência é contexto
  e falha do probe é `INFO`, nunca `WARN`. O probe é fail-closed em protocolo
  `SPECS|||field|||value` (mesma regra do startup probe: campo desconhecido,
  duplicado ou ausente é erro, nunca "absente"). Coleta absorvida do utilitário
  legado `windows_util` (`coletas/specs.ps1`), limpa dos blocos de negócio; teste
  vivo opt-in via `SPECS_LIVE_PROBE=1`.

## [2.1.5](https://github.com/eajdias/envctl/compare/v2.1.4...v2.1.5) (2026-11-01)

### Removed

- **gaming:** o stack deixa de provisionar a sessão X11 (`plasma-x11-session`,
  `xorg-server`, `xf86-input-libinput`, `xf86-video-amdgpu`). O ambiente-alvo é
  Wayland e o XWayland cobre apps legados; numa máquina Wayland o quarteto só
  ocupava espaço e o `plasma-x11-session` nunca instalado virava WARN
  permanente. O `doctor` perde o check `X11 session` (`/usr/bin/X`) pelo mesmo
  motivo, e o guia documenta a instalação manual para quem ainda precisar.

## [2.1.4](https://github.com/eajdias/envctl/compare/v2.1.3...v2.1.4) (2026-11-01)

### Fixed

- **shell/PATH:** persistência e auditoria de entradas de `PATH` passaram a ser
  line-aware. O guard era `strings.Contains` no arquivo inteiro, o que (a)
  duplicava a entrada quando o startup file já a declarava na forma portável
  (`$HOME/...`, `${HOME}/...`, `~/...` — o formato que todo instalador escreve) e
  (b) pulava a escrita, reportando "already present", quando o caminho aparecia
  num comentário, em outra variável (`NODE_PATH`) ou num dir irmão de mesmo
  prefixo. O `doctor` agora audita `.profile`, `.bashrc` **e** fish
  (`fish_add_path` incluído), em vez de procurar substring só nos dois primeiros.

## [2.1.3](https://github.com/eajdias/envctl/compare/v2.1.2...v2.1.3) (2026-10-29)

### Fixed

- **providers:** o update do OpenCode no Windows não falha mais quando há
  sessão antiga rodando — o instalador PowerShell para o processo `opencode`
  antes de extrair e retria a troca do binário (antes, `Expand-Archive -Force`
  sobre o `.exe` travado abortava com acesso negado). O processo morto é o
  binário antigo sendo substituído; sessões novas sobem na versão nova.
- **bootstrap:** removido o BOM UTF-8 do `bootstrap.ps1` — `irm ... | iex`
  falhava no parse (`The 'from' keyword is not supported...`); travado por
  teste de regressão.

## [2.1.2](https://github.com/eajdias/envctl/compare/v2.1.1...v2.1.2) (2026-10-15)

### Fixed

- **git:** removido `core.hooksPath` global do manifesto — o v2 não instala hooks
  e o wiring legado sobrepunha o `.git/hooks` de todos os repositórios da
  máquina, podendo barrar pushes com o verifier em projetos alheios (#117).

## [2.1.1](https://github.com/eajdias/envctl/compare/v2.1.0...v2.1.1) (2026-10-10)

### Changed

- **writing-plans:** regra de local de plano com precedência explícita — convenção
  declarada do projeto vence o default (`spec-agent/`), e o formato segue o tamanho:
  plano curto (≤3 tasks) em arquivo único monolítico, 4+ tasks em subpasta com
  `index.md` + um arquivo por task. Contrato travado em
  `TestWritingPlansDeclaresLocationPrecedence` (regressão observada em 2026-10-10:
  plano de 11 tasks caiu como arquivo único enquanto o repo usava `plans/`).

## [2.1.0](https://github.com/eajdias/envctl/compare/v2.0.0...v2.1.0) (2026-10-10)

### Added

- **verify:** fixture de regressão que trava a seleção de arquivos do advisory do
  prettier (só arquivos de código/estilo alterados; docs nunca vazam) — a anomalia
  histórica (advisory listando `.md`) não tem como voltar em silêncio.

### Changed

- **verify:** o modo `--hook` passa a se chamar `--static` (alias legado `--hook`
  continua aceito); o parse do payload do CommandCode Stop (stdin JSON,
  `stop_hook_active`) saiu junto com os hooks — `envctl-verify` não lê mais stdin.
- **test:** os fixtures POSIX do verifier agora rodam no Windows via o bash do Git
  for Windows, em vez de serem pulados — o skip escondia quebra real do run local
  (descoberta só na CI).
- **doctor:** o WARN de wiring legado aponta para `envctl doctor --fix`; o cleanup de
  shell desarma um `core.hooksPath` global que aponte para o diretório removido
  (nunca toca em hooksPath de propriedade do usuário apontando para outro lugar).
- **ci:** `fail-fast: false` na matriz de testes — cada OS reporta o próprio resultado.

### Removed

- **manifest:** o entry de `directories:` que criava `~/.config/git/hooks` saiu (a v2
  não instala hooks nem o diretório deles).

## [2.0.0](https://github.com/eajdias/envctl/compare/v1.16.0...v2.0.0) (2026-10-10)

### Removed

- **hooks (BREAKING):** o envctl **não instala mais hooks nem gates globais** —
  removidos o `pre-push` global, o delegator e os shims de git
  (`core.hooksPath` sobrepunha o `.git/hooks` de todos os repositórios da
  máquina: o `pre-commit`/`commit-msg` de outros projetos eram silenciados), e o
  hook `Stop` global do CommandCode (`envctl-verify --hook` em toda sessão, em
  qualquer repositório). O verificador `envctl-verify` **permanece**, agora como
  ferramenta de invocação explícita por projeto (`--hook`/`--git-push`/
  `--dry-run`); gate automático é opt-in do próprio projeto (hook local chamando
  `envctl-verify --git-push`). Ver ADR 0009.
- **cleanup:** `envctl run shell` remove `~/.config/git/hooks` (wiring legado).
  Em máquinas já provisionadas, rode também
  `git config --global --unset core.hooksPath` (o `doctor` avisa se encontrar
  resquício).
- **manifest:** removido o mecanismo `instances:` de expansão de entradas do
  manifesto — ficou sem nenhum usuário com a saída dos hooks (código morto).

### Changed

- **doctor:** a auditoria `Verify` agora valida o verificador deployado e a
  **ausência** do wiring global legado (WARN + instrução de limpeza), em vez de
  esperar o hook `pre-push`.

## [1.16.0](https://github.com/eajdias/envctl/compare/v1.15.3...v1.16.0) (2026-10-10)

### Added

- **planning:** specs with 4+ tasks now use a subfolder layout —
  `spec-agent/YYYY-MM-DD-<slug>/` with an `index.md` (objective, order, task table with
  `pending|doing|done` status, global verification) plus one `NN-<slug>.md` per task
  (scope, exact files, steps, Dado/Quando/Então acceptance criteria, verification,
  rollback). The coordinator reads only the index; workers open one task at a time.
  Smaller plans keep the single-file format.

### Removed

- **lsp:** removed the entire LSP subsystem — `envctl run lsp`, `manifests/lsp.yaml`, the
  `entity.LSP` type, `LoadLSPs`/`ProvisionLSPsUseCase`, the doctor LSP presence + stdio
  handshake checks and `envctl update` LSP inventory. **BREAKING:** the `run lsp` subcommand
  is gone. The OpenCode V2 runtime ignores LSP, so these language servers were non-functional
  tooling. `pyright` (Python type checker) and `taplo` (TOML formatter) are kept as plain
  tools in `manifests/packages.yaml`; `sqllens-language-server` was removed outright.

### Fixed

- **verify-gate:** the verification gate no longer hangs. (1) Every check runs under a
  per-check timeout (`ENVCTL_VERIFY_TIMEOUT`, 120s hook / 600s push) — a hung check fails
  fast as `TIMED OUT` instead of blocking a turn or push forever. (2) The global `pre-push`
  hook, when the verifier is missing, now **warns and allows** the push by default instead
  of aborting every push in every repo; set `ENVCTL_REQUIRE_GATE=1` to fail closed. (3) The
  hook delegator resolves the repo's own hook via `--git-common-dir`, so linked worktrees run
  their local hooks again. (4) The Stop-hook payload read is bounded, so a manual/empty
  invocation cannot block on stdin.

## [1.15.3](https://github.com/eajdias/envctl/compare/v1.15.2...v1.15.3) (2026-10-09)

### Bug Fixes

- **toolchain:** `brave` and `chrome-devtools` MCP servers are now pinned mise
  packages (`npm:@brave/brave-search-mcp-server@2.1.4`,
  `npm:chrome-devtools-mcp@1.8.0`, matching the template pins) instead of
  on-demand `bunx`/`npx` launches.
- **opencode/commandcode:** local MCP server commands (`ssh-manager`, `brave`,
  `chrome-devtools`) deploy with absolute mise-shim paths
  (`withMCPShimOverlay`, forward-slash, all three config IDs) — bare launcher
  fragments only resolve in interactive-session PATH, so a background service
  started before the shims hit PATH failed MCP spawn with a green doctor
  (`Connection closed ... not recognized`, 2026-10-09). Templates stay
  portable; `disabled` defaults untouched. The `ConfigFile` drift comparison
  mirrors the overlay, else every machine would warn forever.

## [1.15.2](https://github.com/eajdias/envctl/compare/v1.15.1...v1.15.2) (2026-10-08)

### Bug Fixes

- **doctor:** new `Skills content` check audits every embedded skill source file
  byte-for-byte against the deployed trees (both agents) — frontmatter-valid
  content drift (stale deploy, hand edit) warns naming the file instead of
  passing silently; unmanaged files (backups, local additions) are ignored.

## [1.15.1](https://github.com/eajdias/envctl/compare/v1.15.0...v1.15.1) (2026-10-08)


### Bug Fixes

- **toolchain:** `MiseManager.Install` pins every tool with `mise use -g <id>`
  after install — `mise install` alone leaves the record `installed` but not
  `active` (orphan shim, off PATH), which broke the `ssh-manager` MCP
  (`mcp connect failed`, 2026-10-08). Unversioned IDs pin `latest`, same as the
  install already resolved (e.g. `command-code` 1.74.3 → 1.77.0 on converge).
- **doctor:** mise-backend entries require `installed && active` in `mise ls`
  (orphan shims now WARN with `run 'envctl run mise'` instead of reporting OK),
  and a new `PATH (mise shims)` check (1.5b) warns when the shims dir is off the
  user PATH (`run 'envctl run shell'`).
- **update:** `applyUpdate` runs `mise install --yes <target>@latest` followed by
  `mise use -g <target>` (mirroring `MiseManager.Install`) instead of a bare
  install that recreated orphan shims; the planned-command display says what runs.
- **providers:** manual mise hints point at `mise use -g` (installs when missing
  and pins in one command) instead of bare `mise install`.
- **doctor:** new Windows-only `py launcher default` check (1.5c) warns when the
  `py` default is a free-threaded build (shared site-packages, C-extension import
  crashes with green pip metadata), hinting the `%LOCALAPPDATA%\py.ini` pin.

## [1.15.0](https://github.com/eajdias/envctl/compare/v1.14.1...v1.15.0) (2026-10-08)


### Features

- **packages:** complete the Ubuntu agent-library parity with `python3-pypdf`,
  `python3-docx` and `python3-lxml` (apt) — the CachyOS (pacman) and Windows
  (pip via uv) sets already carried all seven PyPI libraries; Ubuntu had four.

## [1.14.1](https://github.com/eajdias/envctl/compare/v1.14.0...v1.14.1) (2026-10-07)


### Refactors

- **toolchain:** `PipManager` is uv-only — tools via isolated `uv tool install`,
  importable libraries via `uv pip install --system`; the raw-pip fallback and
  its `--break-system-packages` override are gone (uv itself refuses on PEP 668
  hosts, so the risk is closed instead of overridden).

## [1.14.0](https://github.com/eajdias/envctl/compare/v1.13.1...v1.14.0) (2026-10-07)


### Features

- **doctor:** audit that `envctl` resolves on PATH and warn when the running binary
  predates the repo checkout ("Binary freshness" — embedded templates go stale).
- **providers:** update OpenCode within its major when the official channel moves on
  (2.0.15 → 2.0.23), never downgrading and never via npm.
- **commandcode:** merge local content into `~/.commandcode/AGENTS.md` with
  `merge: markdown_sections` (managed block + preserved user block) instead of
  overwriting, so agent-memory lessons survive provisioning.
- **bootstrap:** persist the envctl install dir on the user PATH on Windows.
- **temp:** classify third-party installer/updater caches and attribute the
  TempFolder warning by dominant owner (scratch = WARN, third-party = INFO).

### Refactors

- **toolchain:** absorb npm into mise (`mise install npm:<pkg>`, `--yes` past
  the aube reputation gate) and drop the go manager with the `gopls` LSP:
  `NpmManager`/`GoManager`, `PackageTypeNpm`/`PackageTypeGo` and
  `GroupNpm`/`GroupGo` deleted; `run mise`/`run lsp` archive stale
  npm-prefix/Volta shims once the mise shim exists, and `run shell`
  persists the mise shims dir ahead of `~/.local/bin` on PATH.

## [1.13.1](https://github.com/eajdias/envctl/compare/v1.13.0...v1.13.1) (2026-10-05)


### Bug Fixes

* gofmt the pre-existing unformatted files ([999b73a](https://github.com/eajdias/envctl/commit/999b73ab8bad8da438b90a01ddaf999eec961add))
* gofmt the pre-existing unformatted files ([b75377b](https://github.com/eajdias/envctl/commit/b75377b6812c381172855a3e8954826a351c6b38))

## [1.13.0](https://github.com/eajdias/envctl/compare/v1.12.0...v1.13.0) (2026-10-05)


### Features

* bootstrap freshness, PATH audit and non-destructive CommandCode AGENTS.md ([8f42461](https://github.com/eajdias/envctl/commit/8f42461f7043f075c3e30d71d0f8bcc5ba73337c))
* **commandcode:** merge local sections into AGENTS.md instead of overwriting ([8b85e9a](https://github.com/eajdias/envctl/commit/8b85e9ac879f8e4795c75236f4a928e0365d587e))
* **doctor:** audit envctl PATH and binary freshness ([6376e64](https://github.com/eajdias/envctl/commit/6376e64793a432dc92294e922983262ef4f20fb2))
* **providers:** update OpenCode within its major ([8c2f5a8](https://github.com/eajdias/envctl/commit/8c2f5a8de6faf46da772be84d82119b4c426bdc3))
* **temp:** classify third-party caches and attribute TempFolder by owner ([4567885](https://github.com/eajdias/envctl/commit/4567885c15622f52a7d26d71a96f854752df278e))

## [1.12.0](https://github.com/eajdias/envctl/compare/v1.11.0...v1.12.0) (2026-10-01)


### Features

* **mcp:** brave and exa web search with a native fallback order ([ed63acf](https://github.com/eajdias/envctl/commit/ed63acf4fe1f0979860ab8c464592b35fab64c76))
* **mcp:** ship brave and exa web search and steer the fallback order ([da27a68](https://github.com/eajdias/envctl/commit/da27a685e9b1a52beb41e25792d14946a580d34b))

## [1.11.0](https://github.com/eajdias/envctl/compare/v1.10.1...v1.11.0) (2026-09-30)


### Features

* **debloat:** absorb windows11-clean Tier 3 ([768bdb7](https://github.com/eajdias/envctl/commit/768bdb79ba65dbe6d0554d5771f1aec4ce31b1fc))
* **debloat:** absorb windows11-clean Tier 3 — OneDrive, Teredo, power, hibernation, UserPreferencesMask ([f28ab68](https://github.com/eajdias/envctl/commit/f28ab68b905bb024c2f9d90fa34c1d43e2d421b6))
* **doctor:** audit emulator configs as info ([18a489f](https://github.com/eajdias/envctl/commit/18a489f6436ecd62446620230b7f0cc210bc2273))
* **doctor:** audit LACT, scx_loader and kwinrc as info ([c2085bc](https://github.com/eajdias/envctl/commit/c2085bc6d6dbca8b1f619dd0632749c69bd50e37))
* **doctor:** report CPU capability as gaming context ([2833344](https://github.com/eajdias/envctl/commit/283334496d179301c2f2ad94936826057475bdcd))
* **extras:** add the optional apps manifest and loader ([8928cd3](https://github.com/eajdias/envctl/commit/8928cd3d7e8856b842655b9b36da63e4451f6be6))
* **extras:** optional apps profile — 15 winget + 12 pacman, zero PII ([10e7e5e](https://github.com/eajdias/envctl/commit/10e7e5e6f5f115687159aad731e161fe1d7ce45b))
* **extras:** provision the optional apps manifest ([43f78bc](https://github.com/eajdias/envctl/commit/43f78bc041551a9fcaec00745809498db8a90156))
* **extras:** wire run extras and the --with-extras flag ([c9548d8](https://github.com/eajdias/envctl/commit/c9548d8b7e8b6c274bd4acff877f0211a2653945))
* **gaming:** add sudo scaffolding for privileged tuning steps ([2833344](https://github.com/eajdias/envctl/commit/283334496d179301c2f2ad94936826057475bdcd))
* **gaming:** detect CPU AVX2 and AMD GPU capability ([c77a797](https://github.com/eajdias/envctl/commit/c77a797267c23a330d1ce76ad44352b7b41673eb))
* **gaming:** full restore — AVX2 detection, privileged tuning, emulator configs, Eden ([123eec2](https://github.com/eajdias/envctl/commit/123eec22511a1f5d447ca85d454956ade29f7084))
* **gaming:** provision privileged tuning and Eden download ([574fea6](https://github.com/eajdias/envctl/commit/574fea6d87056d378fbf3eec7aa9c7b43f54f6db))
* **gaming:** seed emulator configs as user templates ([c9701c6](https://github.com/eajdias/envctl/commit/c9701c62b64c944b30c6f1cfca2a5fdaf224bcb0))
* **gaming:** wire the full restore profile into run gaming ([723153f](https://github.com/eajdias/envctl/commit/723153fd30272bd9e24e698519e3843906ca121a))

### Adicionado

- CachyOS gaming **full restore**: `run gaming` agora provisiona o tuning
  manual (antes só auditado) — kernel cmdline via sudo (`/etc/default/limine`
  + `limine-update`), LACT fan curve (GPU AMD detectada via sysfs, curve
  conservadora embutida), `scx_loader` (bpfland/Auto), kwinrc compositing
  bypass (merge de seção) e download do Eden AppImage pinnado (build legacy ou
  standard conforme AVX2, smoke test SIGILL, `.desktop`).
- CachyOS gaming: configs dos 9 emuladores seedadas de `configs/emulators/`
  via `run shell` (`seed_if_missing` — ajustes manuais vencem), com teste de
  paridade contra a auditoria do doctor.
- CachyOS gaming: detecção de capacidade — `cpu-capability` INFO no doctor
  reporta AVX2 (teto de emulação + build do Eden); passo AMD gated por sysfs.
- CachyOS gaming: auditoria da camada de tuning privilegiado como `INFO` (nunca
  `WARN`, nunca `--fix`): `/etc/lact/config.yaml`, `/etc/scx_loader/config.toml`
  e o bypass de compositing no kwinrc (`[Compositing]` com
  `AllowBlockCompositing` + `UnredirectFullscreen`).
- CachyOS gaming: auditoria das configs de emuladores como `INFO` — os 9
  emuladores do host validado com renderer Vulkan (Dolphin, RetroArch, PPSSPP,
  PCSX2, DuckStation, Azahar, Eden, Vita3K, Cemu). Ausência é contexto, não
  drift.
- CachyOS gaming: guia documenta as limitações de hardware do host validado
  (x86-64-v2 sem AVX2, ReBAR/PCIe 2.0, teto de emulação) e a seção de
  Verificação cobre os checks novos.
- Debloat Tier 3: absorve o restante do `windows11-clean` — OneDrive (scripts
  fixos idempotentes, pasta do usuário nunca tocada), Teredo, plano de energia
  High Performance e hibernação (novo tipo `Command`: pares check/apply num
  conjunto fechado, idempotentes e locale-independentes) e
  `UserPreferencesMask` (novo suporte `Binary` a registry, valor declarado como
  lista de bytes). `debloat.yaml` vai de 94 para 99 tweaks; caminhos Binary e
  Command validados ao vivo num Windows 11 real (corromper → drift → apply →
  convergido).
- Extras opt-in: `manifests/extras.yaml` (15 winget no Windows + 12 pacman no
  Arch/CachyOS) provisão de apps opcionais preferidos do dono via `envctl run
  extras` ou `run all --with-extras` — nunca no perfil default (repo público,
  zero PII; apps de negócio/contas ficam fora).
- Debloat Tier 2: fecha o gap do `windows11-clean` — 3 Appx (`MSTeams`,
  `OutlookForWindows`, provider do Windows AI), 11 serviços em `Manual`
  (`WSearch`, `SysMain`, `NgcSvc`, `wbengine`, `OneSyncSvc`, `Dell*`, `fb*`) e
  4 startup entries. `debloat.yaml` vai de 76 para 94 tweaks.
- Novo tipo de tweak `StartupItem`, sondado e removido contra um conjunto
  fechado (2 Run keys + 2 pastas `Startup`) em vez de `Win32_StartupCommand`:
  essa classe é uma `CIM_Setting` cujo MOF lista só properties (o `Delete()` do
  `windows11-clean` não existe) e o `Location` dela é inconsistente entre
  formatos, o que fazia um classificador sobre ele casar com a forma errada e o
  doctor reportar convergência inexistente. A sonda emite tokens (nunca paths),
  recusa token desconhecido, escapa o nome para `-Name` (que é wildcard no
  provider de registro) e trata sonda parcial como erro.
- `envctl update`: mantém o toolchain global atual (globals `volta`/`npm`, `uv tool` de
  Python, `go install`), aplicando sem perguntar — nada disso pede sudo e cada update é
  reversível. `--dry-run` faz o preview, `--only` filtra por grupo e `--list` mostra o
  inventário sem tocar a rede. Gerenciadores de SO (`pacman`/`apt`/`winget`) nunca são
  automatizados: atualizar um subconjunto via `pacman -S` é *partial upgrade*, que o Arch
  proíbe. Spec em `spec-agent/2026-09-26-envctl-update.md`.

### Corrigido

- Paridade do perfil CachyOS com o ambiente real: `gaming.yaml` vai de 38 para
  44 pacotes. Faltavam `cachyos-settings` (que traz `/usr/bin/game-performance`,
  o wrapper que o próprio guia manda usar nos launch options do Steam, e os
  defaults em `modprobe.d`/`sysctl.d`/`modules-load.d`), `cachyos-ananicy-rules`
  (dono de `/etc/ananicy.d` — o daemon `ananicy-cpp` sobe com zero regras sem
  ele), `xf86-video-amdgpu` (driver do quarteto X11), os assets de menu do
  RetroArch e `protontricks`. `steam-devices` foi avaliado e descartado: `steam`
  já o puxa.
- `doctor` acusava o stack de jogos como saudável com o ananicy inerte: a
  auditoria checava `is-active` e não a existência de regras. Passa a checar um
  arquivo que só o ruleset possui, o que também pega o caso de pacote
  instalado com as regras removidas.
- `doctor` auditava 3 dos 10 parâmetros de kernel que a workstation usa. Os 4 da
  GPU AMD (`amdgpu.runpm=0`, `amdgpu.aspm=0`, `pcie_aspm=off`,
  `amdgpu.gpu_recovery=0`) passam a ser exigidos **apenas** com `amdgpu`
  carregado, e `oops=panic`/`panic=10` saem em `INFO` — são escolha de
  estabilidade, não pré-requisito de performance. `mitigations=off` segue fora
  de propósito.
- O check do preset `gaming.conf` aceitava qualquer arquivo que mencionasse
  `MESA_SHADER_CACHE_MAX_SIZE`, então remover `RADV_PERFTEST` passava
  despercebido; linha comentada agora conta como ausente. O preset
  `MangoHud.conf`, que o `run shell` também planta, não era auditado.
- Guia de gaming com 3 contradições: `amdgpu.ppfeaturemask=0xffffffff`
  documentado e ausente do `/proc/cmdline` real; "10 perfis X360 embutidos na
  skill" quando não existe `profiles/` no repo (a skill foi removida em
  2026-09-26 e a máquina tem 2 perfis feitos à mão); e `game-performance` /
  `ananicy-cpp` citados sem os pacotes que os fornecem.
- `.pacnew` pendentes visíveis no `doctor` (seção Performance, em `INFO` — não é
  defeito e cada um merece um julgamento; esta workstation tinha
  `limine-snapper-sync.conf.pacnew` invisível).
- As duas regras de worktree e de sessão paralela já presentes no manifesto
  global foram sincronizadas para `configs/AGENTS.arch.md`, a fonte. Era o único
  WARNING do `doctor`; a fonte ficou igual à máquina em vez de o deploy ser
  sobrescrito.

## [1.10.1](https://github.com/eajdias/envctl/compare/v1.10.0...v1.10.1) (2026-09-27)


### Bug Fixes

* **bootstrap:** honest idempotency labels, plus the roadmap resync and the service spec ([dda1674](https://github.com/eajdias/envctl/commit/dda1674f03c6caa6406546aad2f8e46a8eada912))
* **bootstrap:** let the exit status alone decide the configStep label ([b719ff4](https://github.com/eajdias/envctl/commit/b719ff4853c72876ee9149b6da2727b1f4b190d6))
* **bootstrap:** make the Go PATH check a real negation of its installer ([dd96895](https://github.com/eajdias/envctl/commit/dd968950a1e02aec55e03c9f993dc73635d5dde7))
* **bootstrap:** stop reporting "installed" when the write was a no-op ([7b4ca41](https://github.com/eajdias/envctl/commit/7b4ca41bc48d9d000fbfc03d789857823edc0122))
* **bootstrap:** the configStep label was decided by stdout, not by the check ([067f426](https://github.com/eajdias/envctl/commit/067f4261a7e668cf66b5a7336b6d580653c06b6a))

## [1.10.0](https://github.com/eajdias/envctl/compare/v1.9.0...v1.10.0) (2026-09-27)


### Features

* **linux:** add declarative RAM tiers with hardware-validated boundaries ([ea88fe8](https://github.com/eajdias/envctl/commit/ea88fe84e05c33930b698a83cb63a6d6909c14db))
* **linux:** add opt-in package removal with a needrestart guard ([90743ac](https://github.com/eajdias/envctl/commit/90743aca7649bf1fbae9dce1dd3c983e84555c7b))
* **linux:** add the performance flag surface and the reboot precondition ([357dcb2](https://github.com/eajdias/envctl/commit/357dcb270872009fb90d91a252234cd58f503b16))
* **linux:** add the read-only hardware probe for tier resolution ([2b4ea93](https://github.com/eajdias/envctl/commit/2b4ea939760815dc0f54310e413912f3f793c728))
* **linux:** add the Ubuntu Server baseline with hardware-detected optimization ([c07717d](https://github.com/eajdias/envctl/commit/c07717d42786c6133fed8278d55d1a76ba49f24c))
* **linux:** add timezone verification with opt-in enforcement ([befaec5](https://github.com/eajdias/envctl/commit/befaec58b86c5530cfb7c8eef617a6d63db897bd))
* **linux:** adopt an existing swapfile or create a clamped one ([c2e3104](https://github.com/eajdias/envctl/commit/c2e31044d2362cbff5a2e462d24f9d0f7bf5afac))
* **linux:** cap journald with a keep-free floor and restart, never stop ([f43813d](https://github.com/eajdias/envctl/commit/f43813dc86e897ad8fb279c78fa2130e8d04b050))
* **linux:** gate zram on the memory tier and derive swappiness from the host ([0e44a5b](https://github.com/eajdias/envctl/commit/0e44a5b81a8096530066081bc3bca350d29fc189))
* **linux:** move the performance release floor out of the Go constant ([80a751a](https://github.com/eajdias/envctl/commit/80a751ac22a106878cf01d9b75eec147a6bace31))
* **linux:** raise the soft descriptor limit without touching the host hard limit ([32ad3db](https://github.com/eajdias/envctl/commit/32ad3db427f4426d228a139d74eef48e6a2ef93d))
* **linux:** share the drop-in writer and add the min sysctl policy ([daba01d](https://github.com/eajdias/envctl/commit/daba01db14ab138920e95aa0920d66ee1f041555))
* **update:** add envctl update for the global toolchain ([477023d](https://github.com/eajdias/envctl/commit/477023d817f494d01a499d3ed8c6c3f4e7e7b0ce))


### Bug Fixes

* **cleanup:** also remove the python-lsp-server uv tool env ([f1faccf](https://github.com/eajdias/envctl/commit/f1faccfe009727eadba09d9bae2f7865c420ac16))
* **cli:** keep the swapfile and debloat managers wired after the rebase on main ([7ce485a](https://github.com/eajdias/envctl/commit/7ce485ac6b298627b8e363dcb34ff8310e1a749f))
* **linux:** a pending reboot must not abort a whole-profile run ([e29e7b3](https://github.com/eajdias/envctl/commit/e29e7b3db55e90e4c00c110f08d85fbf71364f5b))
* **linux:** keep the drop-in scratch file out of the privileged directory ([cc4cbc6](https://github.com/eajdias/envctl/commit/cc4cbc6582cd16fb7605e6d5f662ca37f1162b0a))
* **linux:** make the swapfile priority activated, verified and achievable ([b2cfd74](https://github.com/eajdias/envctl/commit/b2cfd7476e19bd593d824801202e9c0081fa6340))
* **linux:** report a sysctl key another drop-in decides instead of silently losing it at boot ([d5a248f](https://github.com/eajdias/envctl/commit/d5a248f463762d3ff129e20cd395c015be940bc2))
* **linux:** resolve PATH entries with the platform-aware executable check ([b5eec61](https://github.com/eajdias/envctl/commit/b5eec61065c0ae43e553e017dbc0a6cfdef4be12))
* **linux:** resolve toolchain binaries against the toolchain PATH before running ([73fd818](https://github.com/eajdias/envctl/commit/73fd81889f0c6e5dea5530aa24fe1102896da636))
* **linux:** satisfy the linter across the new performance adapters ([750dbf3](https://github.com/eajdias/envctl/commit/750dbf365e9e3f03e7d0ca07f71c4d06f7c5c50c))
* **linux:** split the statfs call so the Windows release still builds ([9101877](https://github.com/eajdias/envctl/commit/910187713d69e712e7c7eb8ffb4f721430c6bba1))
### Features

* **linux:** add the `ubuntu-server` performance baseline with hardware-detected
  optimization. The profile identity no longer encodes a version (the fleet runs
  26.04, so `ubuntu-server` with `min_distro_version: "24.04"` in the manifest
  replaces `ubuntu-24.04`), a read-only hardware probe feeds declarative memory
  tiers, and the profile now converges a host on swap, journald, file-descriptor
  limits and the timezone. Package removal is opt-in via `--allow-debloat`.
* **linux:** an umbrella run (`run all`, `run vps`, `run cachyos`) now reports a
  pending reboot and continues, instead of aborting. A pending kernel update is
  the norm on a long-lived server, and the phases after the performance one are
  valid regardless; aborting made those servers impossible to bootstrap. The
  dedicated `run performance` command still refuses, and `--force-reboot-pending`
  still overrides. Found by running `run all` on a host with three pending kernel
  images: the run died at the performance phase and phases 5-7 never ran.
* **linux:** the swapfile priority is now activated, verified and achievable.
  Three defects, all invisible until the creation path ran on a real host
  (`vps_oracle_2`), which it had never done because every fleet box already had a
  swapfile to adopt: (1) `swapon` was called without `-p`, so the live device sat
  at the kernel default of -1 while fstab said -2; (2) the profile's own file was
  adopted with the reason "not created by envctl, so it is left untouched", which
  is false for a file envctl created, and its priority was never reconciled;
  (3) the manifest declared `priority: -2`, and measured on Ubuntu 26.04 with
  util-linux 2.41.3 the kernel's floor is -1 — 0, -1, 1 and 100 are stored as
  asked, -2 and -5 both come back as -1, and `swapon` exits 0 when it clamps. The
  manifest now declares the floor, the activation passes `-p`, the profile's own
  unused file is re-activated when its priority drifts, and every activation reads
  the priority back from `/proc/swaps` and reports a mismatch instead of claiming
  success. A device holding pages is reported rather than deactivated, because
  swapping 100 MiB into 600 MiB of RAM to fix a number is a bad trade.
* **linux:** a sysctl key another drop-in decides is reported, not overwritten,
  and the audit now verifies the keys the profile pins. Rebooting a real host
  showed `vm.swappiness` silently reverting from the derived 150 to 10: the fleet
  ships `/etc/sysctl.d/99-swappiness.conf`, written by the cloud agent, and
  `systemd-sysctl` sorts every file by basename in lexicographic order, so a
  `99-` file wins over the profile's `90-`. The profile wrote its own value, set
  it live, and the next boot restored the host's with nothing reported anywhere.
  The run now yields the key, names the file, and stops claiming the value in its
  own drop-in; the audit compares the profile's intent against the resolved
  drop-ins, so a key that satisfies the running kernel but not the next boot is
  reported. Found by rebooting `vps_oracle_2`, whose doctor reported zero
  warnings while the derived value was not in effect.
* **linux:** resolve a toolchain binary against the toolchain PATH before
  running it. `exec.Command` resolves against the PROCESS PATH when the command
  is constructed, so assigning `cmd.Env` afterwards never affected which
  executable ran. On a non-login shell (ssh, systemd, an agent) that PATH is
  minimal, so the Node runtime and the CommandCode CLI were reported as
  "executable file not found in $PATH" on a freshly provisioned VPS even though
  the same run had just installed Volta into `~/.volta/bin`. A greenfield
  `run all` now converges in one pass instead of two.
* **linux:** raise the soft file-descriptor limit without pinning the host's hard
  limit. The systemd drop-in writes `DefaultLimitNOFILE=65536:`, a form verified
  to parse cleanly and to leave each host's own ceiling intact; the Oracle hosts
  report 524288 and the AWS host 1048576.
* **linux:** cap journald with a `SystemKeepFree` floor and restart the service
  rather than stopping it, which `man 8 systemd-journald` documents as the only
  safe verb.

### Bug fixes

* **linux:** stop deriving `vm.swappiness` from a pinned manifest value. The
  profile installed `systemd-zram-generator` while declaring `10`, telling the
  kernel not to use the device it had just created. The value is now derived from
  the measured swap topology: 150 with compressed RAM swap active, 10 when the
  only swap is on disk.
* **linux:** add a `min` sysctl policy so a declared value can act as a floor.
  `fs.file-max` is now `policy: min`, because both clouds ship it at the int64
  ceiling and the previous manifest wrote `2097152` over it while reporting
  success.

### Breaking changes

* `run all` on a Linux host that is not Ubuntu Server `>= 24.04` now exits
  non-zero instead of warning and continuing. The owner declared Ubuntu Server 24+
  as the only server target.
* `ManifestRepository` gains `ListPerformanceProfiles` and
  `LoadLinuxDebloatSpec`; the compiler enumerates every implementation and test
  double that needs updating.
* `run performance` gains `--no-daemon-reexec`, `--timezone`, `--allow-debloat`,
  `--debloat-only` and `--force-reboot-pending`. No existing flag changed.


- **Changed**: the release PR no longer waits for a maintainer to click "approve workflow". GitHub treats the release-please bot as an outside collaborator, so its `pull_request` run sat at `action_required` and every release needed a human. The CI pipeline now also runs on `push` to `release-please--**` — a push run needs no approval, and branch protection only requires that the checks reported on the head SHA — while the bot's `pull_request` run is not created at all, via `paths-ignore` on the two files it generates. Verified empirically on a throwaway `release-please--*` branch: Lint + Test on ubuntu and windows all green, no approval step.
- **Removed**: the release pipeline no longer builds or ships darwin binaries. `release.yml` had a
  `# 3. Darwin amd64 & arm64` section feeding `envctl-darwin-amd64`, `envctl-darwin-arm64` and their tarballs into
  `SHA256SUMS.txt` and the release upload, so every release advertised macOS artifacts for a platform whose manifest,
  bootstrap and lint all reject it. Build, checksum and upload entries are gone; the workflow builds Windows and Linux
  only, and its header now states the scope so the next reader does not re-derive it.

- **Changed**: the agent skill catalog is now **12 entries instead of 50**, chosen by a measured rule: a skill earns a catalog slot only when it holds something the model would not do by itself (user preference, non-obvious procedure, or a trap already paid for). Language, framework, tool and domain knowledge moved to `code-playbooks/references/*.md` (loaded on demand behind one index entry); mandatory behavior moved to the `AGENTS.md` manifests; envctl product knowledge left the global tier and stays in the repo. Measured with `cmdc -p`: 50 skills cost ~6.4k tokens per turn and, at the CommandCode default catalog budget, the runtime degrades to names-only and **auto-activation stops happening**; 12 entries fit the default, so descriptions reach the model with no environment variable. `clarify-before-acting` merges `grill-me` + `ask-questions-if-underspecified` + `grilling`, and `systematic-debugging` absorbs `variant-analysis` as its last phase.
- **Added**: `envctl` skill (operate/audit/provision the machine, product internals stay in the repo) and a doctor check that projects the catalog size against the CommandCode budget, so a silent fall back to names-only is reported instead of discovered later.
- **Fixed**: the skill catalog restructure had silently dropped the `variant-analysis` content — `docs/` and the spec claimed it was absorbed as the last phase of `systematic-debugging` while the skill still had only four phases. The phase is now really there (root-cause family search: exact match first, one generalization step at a time, edge cases, severity triage), and the nine references to removed skills that were left inside the surviving skills (`context7-auto`, `vps-agent-dispatch`, `aur-headless-install`, `api-contract-design`, `docs-sync`, `universal-test-runner`, `verification-before-completion`) now point at the MCP server, the SSH path, `code-playbooks/references/*.md` or the `AGENTS.md` rule.
- **Fixed**: the stale-skill quarantine had no retention, so it grew by one directory per removed skill forever (39 per runtime on the machine where the catalog went from 50 to 12). Quarantined entries now expire after a 30-day recovery window on the next deploy, the count is reported per runtime, and non-directory entries in the trash tree are left alone since that tree is not exclusively ours.
- **Fixed**: CI only ran on `push` to `main` and pull requests targeting `main`, so a feature-branch PR — where review actually happens — got no check at all. That gap is how a docs/impl drift reached `main` unverified in the first place. The `pull_request` trigger now covers every branch.
- **Fixed**: two product-knowledge sets were lost when their skills left the global catalog. `cachyos-gaming-setup` (Limine kernel cmdline, scx_bpfland scheduler, AMD/RADV tuning, MangoHud preset, Steam/Proton, emulator renderer table) and `windows-debloat` (the eight destructive Tier 3 PowerShell blocks) were deleted with no destination, while `docs/os-and-agent-matrix.md` still claimed the gaming tuning was "documented in the repo". Both are now repo guides — `docs/guides/cachyos-gaming.md` and `docs/guides/windows-debloat-tier3.md` — indexed from the README.
- **Fixed**: `envctl doctor` pointed users at two skills that no longer exist. A CachyOS box missing kernel parameters or the RADV driver was told to "see skill cachyos-gaming-setup", and no test asserted the string, so nothing caught it. The hints now reference the repo guides, and the other dangling references in code, manifests and docs (`lsp-smoke-test`, `ssh-vps`, `windows-debloat`) were re-pointed or removed.
- **Fixed**: six documents still claimed "50 skills" after the catalog cut (principles, architecture, manifests, both OS guides, ADR 0001) — the counting mistake `docs-sync.md` warns about, committed by the same change that introduced it.
- **Fixed**: provisioning backups accumulated one file per redeploy forever, because `pruneTimestampedBackups` skipped directories and therefore never reached the nested `skills/<name>/SKILL.md` tree. The prune is now recursive and groups by the original file's path, so two `SKILL.md` files in different directories do not compete for the same `keep_newest` slot. Measured on the machine: 41 backups pruned per runtime.
- **Fixed**: the reverse `snapshot` copied accumulated `.bak` files from a deployed skill tree into `configs/skills/`, which would have committed stale skill text (the old 50-skill `agent-memory` description) and shipped it to every machine on the next deploy. `copyDir` now skips provisioning backups in both directions.
- **Removed**: any macOS/darwin support or mention. `bootstrap.sh` now accepts Linux only, the `os:` lint rejects
  the darwin token, `DistroDarwin` and the doctor branches that only served it are gone, and the README section plus
  `docs/guides/macos.md` were removed.
  - **Correction (found while publishing this release):** the claim originally recorded here — that "the release never
    built darwin binaries" — was **false**. `release.yml` had a `# 3. Darwin amd64 & arm64` build section feeding
    `envctl-darwin-amd64`, `envctl-darwin-arm64` and their tarballs into `SHA256SUMS.txt` and the release upload, so this
    very release shipped darwin assets. The claim came from grepping the workflow with `head -12`, which truncated the
    evidence before that section. The build, checksum and upload entries are removed in the next patch; v1.7.0 itself
    still carries the darwin assets, because a published release's assets are immutable.

- **Added**: `envctl doctor` now validates the documented CommandCode agent frontmatter schema (`tools`/`disallowedTools`, `permissionMode`, `maxTurns`, `background`, `showOutput`, `model`, `reasoningEffort`) on top of the existing `name == filename` check, and names the offending field: a wrong value is ignored by the runtime in silence, so the agent used to load with fewer capabilities than its frontmatter asked for while the doctor stayed green. An unknown tool id is informational so a CommandCode upgrade cannot keep the doctor red; `agent`/`agent_output` in `tools` is a warning, since delegation is one level deep.
- **Added**: dispatchable `planner` subagent (`mode: subagent`, read-only, `spec-agent/**` only) in both OpenCode config templates, keeping the built-in `plan` as the primary Tab agent; `.opencode/opencode.json` standardizes project worktrees in `.worktrees/<type>-<slug>`.
- **Added**: `envctl doctor` audits the native OpenCode V2 config shape (`Config shape`) and reports worktree hygiene from `git worktree list --porcelain` (`prunable` → warning, `locked` → info, never auto-pruned).
- **Changed**: agent instructions now require proactive skill loading when a description matches the task, `subagent-routing` documents inline-first execution, and `subagent-supervision`/`task-hang-watchdog` use the real OpenCode V2 lifecycle (`sessionID`, `opencode api post /api/session/<id>/interrupt`) instead of nonexistent tools.

- **Fixed**: `envctl-verify` now treats inferred lint and formatting findings as non-blocking advisories, excludes all flat ESLint config variants from its fallback file selection, honors an explicit `package.json` `lint` script as the project's blocking authority, and invalidates hook caching when tools, comparison refs, overrides, or oversized untracked content change; the global pre-push also fails closed when its verifier is missing.

- **Added**: baseline de performance Linux separado por SO — `run performance` para Ubuntu Server 24.04+ (toolbox headless, `systemd-zram-generator` e drop-in sysctl com backup) e CachyOS (garantia de `zram-generator` sem sobrescrever o tuning existente); `doctor` agora reporta swap/zram/governor/scheduler/journald/fstrim/serviços como auditoria read-only. Swapfile, journald, governors, schedulers, serviços e kernel cmdline permanecem manuais/benchmark-gated.

- **Added**: cinco skills portáteis de engenharia — `go-development`, `python-development`, `mcp-tool-design`, `technical-research` e `frontend-markup` — catálogo 45→50 (46 Win / 46 Ubuntu / 48 CachyOS / 44 macOS).

- **Added**: 21 pacotes pacman (`os: arch,cachyos`) absorvidos do inventário CachyOS —
  `eza`, `zoxide`, `direnv`, `lazygit`, `lazydocker`, `tmux`, `sqlite`, `restic`, `rclone`,
  `rsync`, `btop`, `duf`, `glances`, `fastfetch`, `micro`, `meld`, `cmake`, `ninja`, `mosh`,
  `android-tools`, `unzip` (nomes/`check_command` verificados com `pacman -Si` no CachyOS) +
  `yt-dlp` via `uv tool` (portátil) — matriz §1: Arch 48→70 aplicáveis.
- **Added**: `gaming.yaml` 33→38 pkgs — `heroic-games-launcher`, `lutris`, `sunshine`
  (pacman) + `skyscraper-git`, `hactool` (paru/AUR).
- **Added**: skills portáteis `tailscale` (roadmap item 3, parcial) e `syncthing-ops`
  (via REST API, nunca `config.xml` na mão) — com `windows-debloat` (main), catálogo 41→45
  (Win 41, Ubuntu 41, CachyOS 43).
- **Added**: debloat opt-in do Windows 11 absorvido do `windows11-clean` — `envctl run debloat`
  (76 tweaks em `manifests/debloat.yaml`: 12 telemetria + 12 privacidade + 12 gaming-win +
  31 Appx + 9 serviços safe-only; tipos novos `Appx`/`Service` no TweaksManager com check
  idempotente; Xbox/Teams/Outlook, serviços de máquina e `Spooler`/`WSearch`/`NgcSvc`
  excluídos) + `doctor` com 5 linhas agregadas por categoria (`INFO` em drift, nunca
  `--fix`) + skill `windows-debloat` (`os: windows`; Tier 3 manual: OneDrive, hibernação,
  power plan, Teredo, `.wslconfig`, Copilot/Recall). Checks em batch (`CheckBatch`:
  1 spawn PowerShell por família em vez de 1 por tweak). `run all`/`run windows` intocados.
- **Fixed**: `run providers` e `run bootstrap` no Ubuntu/Debian passam a instalar e convergir
  OpenCode pelo canal oficial V2 (`https://opencode.ai/v2/install`, `~/.opencode/bin`), validar
  o major instalado e persistir o PATH em shells POSIX/fish. Instalações v1 user-local são
  atualizadas; no Arch, a propriedade é consultada no banco do pacman, cópias envctl locais
  são arquivadas com backup e o pacote do sistema continua sendo a autoridade.

## [1.9.0](https://github.com/eajdias/envctl/compare/v1.8.1...v1.9.0) (2026-09-26)


### Features

* **agents:** add reviewer, verifier, docs-writer and memory-keeper subagents ([ffa78cd](https://github.com/eajdias/envctl/commit/ffa78cd56b3d24686ef71f85c0328f10882fba96))
* **doctor:** audit RADV_PERFTEST and the MangoHud preset ([1af5d08](https://github.com/eajdias/envctl/commit/1af5d087d097c349db61e8b0aaab4880faa3890c))
* **doctor:** audit the AMD GPU and panic-stability kernel params ([d619662](https://github.com/eajdias/envctl/commit/d619662b7aa795e762ecbfc9cb1574fad446a62a))
* **doctor:** report pending .pacnew files as info ([2807d77](https://github.com/eajdias/envctl/commit/2807d775b6ae9edae3574503cea601011abcf477))
* **doctor:** warn when ananicy runs without a ruleset ([e79b294](https://github.com/eajdias/envctl/commit/e79b29469525ab690cdf3f644ec7ff97f82f7c4c))
* **gaming:** declare the 6 runtime packages the real stack needs ([108fa8a](https://github.com/eajdias/envctl/commit/108fa8af66b3f32522b2517f3b6207f533680f01))


### Bug Fixes

* **arch:** restore the worktree and parallel-session rules in the source ([95423d7](https://github.com/eajdias/envctl/commit/95423d7abf2a38936adfad201236be6b97cb2189))
* **doctor:** reject legacy V1 agent fields in the OpenCode config shape ([e2ed67e](https://github.com/eajdias/envctl/commit/e2ed67eab718932ad8c7a5b3545e77c363283d25))
* **skills:** route review and the new subagents per runtime ([9365d74](https://github.com/eajdias/envctl/commit/9365d74549d6d7c9eb08aa86e6f4c0972ab8a61c))

## [1.8.1](https://github.com/eajdias/envctl/compare/v1.8.0...v1.8.1) (2026-09-26)


### Bug Fixes

* **docs:** point contributing setup at the per-machine run profiles ([a2a2379](https://github.com/eajdias/envctl/commit/a2a237997eda16874f7764ef334f7a7586bbe99c))

## [1.8.0](https://github.com/eajdias/envctl/compare/v1.7.0...v1.8.0) (2026-09-26)


### Features

* **cli:** add windows, vps and cachyos full machine profiles ([6953f1e](https://github.com/eajdias/envctl/commit/6953f1e580e2714a6d7c45b65bfda7884a0dda12))


### Bug Fixes

* **release:** stop building and shipping darwin binaries ([#33](https://github.com/eajdias/envctl/issues/33)) ([47c691a](https://github.com/eajdias/envctl/commit/47c691a0f869dfd17684c064a61540242982c631))
* **skills:** stamp the quarantine mtime so the recovery window is real ([#36](https://github.com/eajdias/envctl/issues/36)) ([d5143fb](https://github.com/eajdias/envctl/commit/d5143fb128a21f592efee29893f8599c20935555))

## [1.7.0](https://github.com/eajdias/envctl/compare/v1.6.0...v1.7.0) (2026-09-26)


### Features

* **linux:** add OS-specific performance baseline ([#27](https://github.com/eajdias/envctl/issues/27)) ([786296e](https://github.com/eajdias/envctl/commit/786296ec22842d80267ca56e58ec8030d820c945))
* **opencode:** add dispatchable planner subagent and worktree safety checks ([8a80924](https://github.com/eajdias/envctl/commit/8a80924304186eb40f494d5f3b5f0739aace8246))
* **opencode:** dispatchable planner subagent, runtime-aware supervision, and a 12-skill catalog ([01b0ed0](https://github.com/eajdias/envctl/commit/01b0ed07998aa76d16ce631cbfb236c9e0cafca6))
* **skills:** expand engineering playbooks ([#30](https://github.com/eajdias/envctl/issues/30)) ([3f68d21](https://github.com/eajdias/envctl/commit/3f68d21f6cba8b746ca68823082fd3b9c2d0e976))


### Bug Fixes

* **backup:** prune nested backups recursively and keep them out of the snapshot ([f4f0f0f](https://github.com/eajdias/envctl/commit/f4f0f0ff553d6888072fe900a29ba91fcc388a30))
* **docs:** recover the gaming and debloat knowledge the catalog cut dropped ([2ec12d9](https://github.com/eajdias/envctl/commit/2ec12d9bdc473d38a2b685169cbf0581c9f26b2c))
* **skills:** bound the stale-skill quarantine with a recovery window ([e5f37be](https://github.com/eajdias/envctl/commit/e5f37be5ad46761d8f9d3cdf1190e3e311db88a4))
* **skills:** make supervision guidance runtime-aware per agent ([30b6edb](https://github.com/eajdias/envctl/commit/30b6edbe49e55ef784b56b552d91687156ceeee1))
* **skills:** restore the variant-analysis phase and re-point removed skills ([8e06582](https://github.com/eajdias/envctl/commit/8e0658282682addbd476d707e4d54da08cc5a709))
* **verify:** make inferred checks advisory ([#29](https://github.com/eajdias/envctl/issues/29)) ([c34613a](https://github.com/eajdias/envctl/commit/c34613a486ccd50ae0a24bd14c11762e6335af94))

## [1.6.0](https://github.com/eajdias/envctl/compare/v1.5.0...v1.6.0) (2026-09-24)


### Features

* **debloat:** absorb windows11-clean as opt-in run debloat ([#24](https://github.com/eajdias/envctl/issues/24)) ([9f8c80f](https://github.com/eajdias/envctl/commit/9f8c80f6631bafc3676fb07fabe283cb8c623cc3))
* **platform:** absorb CachyOS toolbox and default OpenCode v2 ([b7d12bc](https://github.com/eajdias/envctl/commit/b7d12bc3c6ec7619a37f763a52ee7f1a5beda23c))

## [1.5.0](https://github.com/eajdias/envctl/compare/v1.4.0...v1.5.0) (2026-09-24)


### Features

* **opencode:** install v2 on Windows via official installer ([1b628e1](https://github.com/eajdias/envctl/commit/1b628e1a4856642c248eb735caa5350aa26ccfe6))

## [1.4.0](https://github.com/eajdias/envctl/compare/v1.3.0...v1.4.0) (2026-09-24)


### Features

* **gaming:** absorb cachyos-init tuning into manifests, doctor and skill ([2663fc9](https://github.com/eajdias/envctl/commit/2663fc9aae59908fe35d6b96f4dea0aae55615af))


### Bug Fixes

* lsp-smoke-test wording, lsp-return monitor, windows CI skips ([#21](https://github.com/eajdias/envctl/issues/21)) ([d8592ea](https://github.com/eajdias/envctl/commit/d8592eabdcac95e5bbc92182543bd5f584e37183))

## [v1.3.0] - 2026-09-22

### 🧹 OpenCode configs em formato nativo V2 + plan built-in (sem `lsp`, sem `dcp.jsonc`)

- **Removed**: bloco `lsp` de `configs/opencode.json` + `configs/opencode.linux.json` — o runtime do opencode v2 aceita e ignora (nenhum servidor inicia; sidebar nunca lista). Binários seguem provisionados (`manifests/lsp.yaml`, `run lsp`, bootstrap) para shell/IDE (`/ide` + `get_diagnostics`, modelo do CommandCode) e o `doctor` continua auditando presença + handshake stdio como toolchain.
- **Added**: `experimental.subagent_depth: 2` nos dois configs — o subagent tool lê `experimental.subagent_depth` (`??1`, erro orienta aumentar; verificado por strings no binário v2.0.8). Profundidade 2 cobre a topologia real (`primary → review/plan → explore/general`, folhas terminais); default 1 desabilitaria o dispatch aninhado.
- **Added**: `instructions` (URL `shell_strategy.md`) de volta nos dois configs — `Config.Instructions` ("Additional instruction files or patterns to include") é campo suportado no binário v2.0.8 (o guia oficial lista `instructions` como "require no migration"); o "nunca carregado" anterior era leitura de log de terceiro, nunca confirmada no `debug config` desta máquina.
- **Removed**: `configs/dcp.jsonc` + entrada `opencode_dcp` do `manifests/shell.yaml` (YAGNI: plugin V1 quebra o boot do v2 desde 2026-09-19, config sem consumidor) + cleanup `stale_opencode_dcp` que remove o órfão `~/.config/opencode/dcp.jsonc` nas máquinas.
- **Changed**: os dois configs reescritos no formato nativo V2 (`agents` com `system`, `permissions[]` com `shell`/`subagent`, `request.body.temperature`; `skills[]`; `mcp.servers` com `disabled` + `timeout:{catalog,execution}`; `plugins`) — `review` (custom novo) com `mode: primary` explícito; `plan` SEM `mode` (preserva o built-in — customs nunca sobrescrevem IDs pre-existentes; efetivo `primary` por merge). `opencode debug config` carrega com zero diagnostics.
- **Docs**: matriz §1–§2 (configs 27 Win / 25 Ubuntu / 25 Arch; LSP/binários + pruning nativo; assimetria #16), checklist LSP (só `lsp.yaml`, sem espelho no JSON), `skills.md`, `principles.md`, `manifests.md`, `README.md`, `SKILL-INDEX.md`, `REFERENCE.md` (seção `cli.json`/sidebar fora do envctl), seeds `configs/memory/` e linha `agent/LSP` do `envctl opencode --help` sincronizados.
- **Changed**: `agents.plan` reduzido à exceção mínima (`permissions: [{edit spec-agent/** allow}]`) nos dois configs — `description`/`request`/`steps`/`system` (~170 linhas) deletados, built-in `opencode.plan` cobre mode/questions/read-only por merge; `debug agents` prova: mode `primary`, 45 perms, `* deny` + `~/.opencode/plan/* allow` + `spec-agent/** allow`. Shell allowlist mantida no nível do agente (top-level `permissions` com `shell * ask` represaria o `build` — verify-then-global decidiu NÃO mover). Ensino de convenções movido p/ seção `## Planejamento` nos 3 `AGENTS.md`.

### 🛠️ OpenCode usability no CachyOS (ssh MCP, sem zscan, LSP com handshake, memória obrigatória, identidade arch)

- **Added**: MCP `ssh-manager` no `configs/opencode.linux.json` (espelho do Windows + `timeout: 30000`, `enabled: false` — liga por sessão via `/mcp`).
- **Removed**: blocos `zscan` (`@eajdias/zscan-run`) de `configs/opencode.json` + `configs/commandcode/mcp.json`; descrições sincronizadas (`shell.yaml`, matriz §2).
- **Added**: `doctor` acusa `Removed MCP entries` (warning nomeando o servidor) em `opencode.json`/`mcp.json` deployados e `AGENTS.md (identity coverage)` quando nenhuma variante de AGENTS casa com o host — 7 testes novos em `internal/usecase/doctor_audit_test.go`.
- **Added**: `doctor` valida handshake stdio de cada LSP provisionado (stdin fechado + ausência de erro de conexão, padrão da skill `lsp-smoke-test`; exit code mente — node servers saem 1 com EOF saudável, calibrado nos 14 ao vivo).
- **Fixed**: chave `yaml` → `yaml-ls` nos dois configs do opencode (+ `id: yaml-ls` no `lsp.yaml`) — a chave custom disparava um SEGUNDO servidor junto do builtin em `.yaml/.yml` (merge upstream + ids provados no binário `/usr/bin/opencode`).
- **Added**: `configs/AGENTS.arch.md` + `configs/commandcode/AGENTS.arch.md` (`os: arch,cachyos`: fish, paru, gaming, Cursor, sem usuário hardcoded); `AGENTS.linux.md` volta a ser só `debian,ubuntu`; contagem LSP corrigida (14, não 17).
- **Changed**: bullet de memória obrigatório nos 6 AGENTS (LOAD 1x projeto→global, SAVE ao errar/aprender via `memory-promotion`, REFLECT ao fechar).
- **Removed**: `pylsp` do `lsp` dos dois configs do opencode (13 entradas no Linux / 14 no Windows) — consenso 2026: servidor de tipos (`pyright`, Pylance backend, rápido e mantido) + `ruff` p/ lint/format; `pylsp` (comunitário, lento, era plugin) duplicava diagnósticos em `.py`. Binário segue provisionado (`lsp.yaml`, doctor, bootstrap) p/ IDE/shell.
- **Added**: regra `Nunca deduza, nunca insista` nos 6 AGENTS (todos os OS, dois agentes) — relato do usuário sobre estado local observável é evidência de primeira classe: re-testar na hora, hipótese como hipótese, sem repetir prescrição sem evidência nova.

### 🔒 Distro-strict OS scope + phase-0 and safety fixes (review 2026-09-22)

- **Changed**: bare `os: linux` banned from manifests — explicit `arch,cachyos` (CachyOS desktop) · `debian,ubuntu` (Ubuntu Server VPS) · shared-POSIX 4-list `arch,cachyos,debian,ubuntu` · portable omits `os:`; lint test `TestManifestOSLint` fails on bare-`linux`/quoted-`check_command`/unknown tokens (Policy 0).
- **Fixed**: phase 0 probes resolve on the toolchain PATH (`resolveOnToolchainPath`; `installedVersion` executes the resolved absolute path since `cmd.Env` never affects `LookPath` — non-login shells no longer reinstall Volta/Node/CLIs every run); `installStandaloneProvider` prefers pacman `extra` on Arch (no more curl shadow); `vps-agent-dispatch` drops the `npm install -g opencode-ai` fallback (per-distro channels).
- **Fixed**: `gaming.yaml` is Arch-only (19 entries `arch,cachyos`) + runtime refusal off-Arch; apt↔pacman cross-distro warning spam gone; AUR/gaming skills no longer deploy to Ubuntu (38 Win / 38 Ubuntu / 40 CachyOS); 11 quoted `check_command`s removed (ID fallback owns those checks).
- **Fixed**: Windows tweaks PS-quote `Name/Path` + typed `Value` (`psQuote`/`psValue`); `WriteWithBackup` tmp+rename with unique same-second suffixes; `CopyEmbeddedTree` diff-gated with `.bak` + exec-bit preservation.
- **Docs**: matrix/README/doctor-doc numbers recounted from manifests (configs 28 Win / 26 Ubuntu / 26 Arch via `MatchesOS`; skills 38/38/40; git 6/4/4; env 2/2/2; LSP 15 manifesto); Ubuntu row clarified (no Cursor/IDE, agent LSPs apply headless); `taplo` dual-channel documented as intentional exception (#15).

### 🐛 Plugins quebrados no opencode v2 removidos do config

- **Removed**: `@tarquinen/opencode-dcp@latest` e `@dietrichgebert/ponytail` de `configs/opencode.json` + `configs/opencode.linux.json` (resta só `@prevalentware/opencode-goal-plugin`) — ambos falham em todo boot no opencode v2.0.8 com `PluginModule.LoadError: Plugin must export a default definition with an id and an effect or setup function (cause: SchemaError(Expected object at ["default"]))` (export V1 `async (ctx) => {...}` em vez de `Plugin.define({id, setup})`; latest já é o quebrado: dcp 3.1.15, ponytail 4.10.0). `dcp.jsonc` segue provisionado para o retorno; re-adicionar após migração upstream (`https://opencode.ai/v2/docs/build/plugins/migrate-v1`).
- **Docs**: `configs/REFERENCE.md`, `configs/AGENTS.md`, `configs/AGENTS.linux.md` e seed `configs/memory/patterns.md` sincronizados (manifest vence doc).
- **Fixed**: `VoltaManager.IsInstalled` false-positive para pacotes scoped (`@playwright/cli`): `strings.Split(id, "@")[0]` é `""` para scoped, e qualquer linha do `volta list` com token isolado `"@"` (aparece quando há `~/package.json` com pin — `(current @ /path/package.json)`) casava via `HasPrefix(t, "@")`, então o `run volta` pulava a instalação enquanto o doctor acusava ausente. Matcher extraído para `voltaListContains` (escopo preservado, versão ignorada, guarda contra vazio) + `TestVoltaListContains` (7 casos).
- **Note**: pós-`v1.2.144`, este release `v1.3.0` consolida 4 commits da branch (`5f17887` usability CachyOS, `9a10a1a` spec, `8f332ef` distro-strict, `da5ab9d` docs sync) + o trabalho não-commitado de migração V2 acima — o workflow gera a tag automaticamente no merge (`v1.2.<commit-count>`, publicado como `v1.2.148`); `v1.3.0` é o número semântico pretendido (minor: remoção de comportamento `lsp`/`dcp` + plan built-in) — criar a tag manual no commit do merge se desejado.

## [v1.2.144] - 2026-09-18

### 🚀 Fase 0: os provedores prontos antes de tudo

- **Added**: `envctl run providers` — preflight que roda como **passo 0 do `run all`** (ou sozinho, quando for só isso): garante Volta (instala se faltar — instalador oficial no Linux, `Volta.Volta` via winget no Windows), um runtime Node default (usando o **mesmo spec do manifesto**, para os dois não divergirem) e os dois CLIs de agente. O `command-code` é atualizado via Volta quando o npm tem versão nova — Volta resolve o `latest`, então "faltando" e "desatualizado" são o mesmo comando. Validado rebaixando o pacote de propósito: a fase 0 reportou `1.55.1 -> 1.56.0` e, na execução seguinte, `1.56.0 (Volta, current)`.
- **Fixed**: o bootstrap instalava o opencode **por npm** e só usava o instalador oficial como fallback. O pacote npm `opencode-ai` está na linha **1.18.x** (14/09) enquanto as tags do upstream — `anomalyco/opencode`, ex-`sst/opencode` — já estão em **v2.0.7** (17/09), e é essa linha que o pacote do Arch (`extra`, 2.0.5) empacota: o caminho npm **rebaixaria** a máquina, e a cópia em `~/.local/bin` ainda venceria no PATH o binário mais novo. O bootstrap passou a usar o instalador oficial.
- **Added**: `opencode` declarado no manifesto nas plataformas em que existe como pacote (`pacman` no Arch/CachyOS, `SST.opencode` no winget). No Debian/Ubuntu segue o instalador oficial. Antes, o Windows não tinha **nenhum** caminho provisionado para o opencode.
- **Changed**: a fase 0 nunca sombreia binário que não é dela. Se o `opencode` vem de pacote do SO, ela **reporta** versão e origem em vez de instalar uma segunda cópia — mesma lição do `fzf`.
- **Added**: `paru` declarado no bloco pacman (`[cachyos]`), junto com `base-devel` e `git`. O `run paru` e os pacotes `type: paru` (ex.: `cursor-bin`) dependiam de um AUR helper que o CachyOS **não** traz por padrão; no Arch puro, onde paru não está em repo nenhum, o bootstrap constrói `paru-bin` do AUR.
- **Tests**: cinco testes em `internal/usecase/provision_providers_test.go` — token de versão, comparação de versões, classificação da origem do binário e um que trava a regressão que deixou o `cmdc` sem atualizar (a origem era `"Volta"` para exibição enquanto o `switch` comparava `"volta"`).
- **Changed**: `errcheck` não acusa mais `pterm.DefaultSpinner.Start` (`.golangci.yml`, `exclude-functions`): a função só inicia uma goroutine e sempre retorna erro nil, e spinner é cosmético — nenhum subsistema deve falhar por causa dele.
- **Docs**: `docs/os-and-agent-matrix.md` ganhou a seção da fase 0, as assimetrias **#9** (canais de versão do `opencode`) e **#10** (paru no Arch) e o checklist de "CLI de agente"; manifesto Arch foi de 25 para 29 pacotes e o `doctor` de 124 para 128 checks.
- **Docs**: `docs/roadmap.md` — os objetivos acordados para depois (Termux/Android como OS, validação de compatibilidade e o que migrar para lá, skills de Tailscale/Cloudflared, verificação profunda de SSH entre os OS, provedor local controlando provedor remoto por SSH, rename do projeto e instalação como serviço de background), cada um com o contexto já levantado para a próxima sessão não recomeçar. `AGENTS.md` e `README.md` apontam para ele.

## [v1.2.142] - 2026-09-18

### 🐛 Cache do verificador não mascarava mais edição em arquivo untracked

- **Fixed**: o cache por estado da árvore (introduzido em v1.2.140) cobria `HEAD`, `git status` e `git diff HEAD` — mas o `status` lista arquivo untracked **só pelo caminho**, então editar um arquivo que ainda não foi adicionado (o estado normal enquanto se escreve algo novo) parecia "nada mudou", e o hook repetia o veredito verde anterior sem rodar nada. O hash agora inclui o **conteúdo** dos untracked, com teto de 1 MiB por arquivo para não pesar.
- **Added**: `TestVerifyScriptHookModeReRunsAfterUntrackedEdit` — quebra o build num arquivo untracked depois de um run verde e exige que o gate volte a falar (é o guarda contra essa regressão).

## [v1.2.140] - 2026-09-18

### 🪝 Todos os hooks encadeados, e o gate endurecido

- **Fixed**: `core.hooksPath` faz o git ignorar o `.git/hooks` de **todo** repositório, e até aqui só o `pre-push` era encadeado — ou seja, repositórios com `pre-commit`/`commit-msg` próprios (hook local, framework pre-commit, lefthook) tinham esses hooks **silenciosamente desativados**. Um delegator compartilhado + um shim por hook (`pre-commit`, `prepare-commit-msg`, `commit-msg`, `post-commit`, `post-checkout`, `pre-rebase`) devolvem o controle ao hook do projeto, resolvido ao lado do próprio shim para não apontar para caminho inexistente. Repositórios husky nunca foram afetados: definem `core.hooksPath` **local**, que vence o global.
- **Added**: o verificador tem testes próprios (`internal/usecase/verify_script_test.go`) que constroem repositórios descartáveis e rodam o script real — sem stack, fora de repositório, com override do projeto, escape hatch, retry do hook, dry-run, teste Go quebrado no push e o mesmo fixture no modo hook. `go test ./...` (logo, o CI) passa a cobrir o gate que bloqueia pushes.
- **Changed**: escopo por modo — `--hook` roda **só os checks estáticos** (o passe de editor) e a suíte de testes fica no gate de push, então um turno nunca espera por ela.
- **Added**: **cache por estado da árvore** no modo hook: um turno que não mudou nada sai em ~20ms em vez de repetir checks cujo veredito não mudaria (carimbo em `.git/envctl-verify.stamp`).
- **Added**: `--dry-run` imprime as stacks detectadas e os checks que seriam executados; e falhas/skips são registrados em `~/.envctl/verify.log`, o que responde "esse gate já pegou algo?" e denuncia check que vive sendo pulado.
- **Docs**: `AGENTS.md` e `README.md` passam a apontar para a matriz OS × agente e para a doc da verificação, para uma sessão nova começar pelo estado do projeto em vez de redescobri-lo.

## [v1.2.138] - 2026-09-18

### 🧪 Verify stack-aware e o tooling das stacks

- **Added**: o `envctl-verify` detecta a stack pelo repositório e roda **só as presentes** — Node/TS (`tsc --noEmit`, `eslint`, `prettier --check`), Python (`ruff check`, `mypy .`, `pytest -q`), SQL (`sqlfluff lint`), shell (`shellcheck`, `shfmt -d`), Docker (`hadolint`) e PowerShell (`Invoke-ScriptAnalyzer`, `Invoke-Pester -CI`) — além da suíte Go que já existia.
- **Changed**: duas regras de escopo para não virar ruído: **linters só nos arquivos alterados** (mesmo princípio do `--new-from-rev` do CI) e **type checks/testes no repo inteiro**. A ferramenta resolve projeto-primeiro (`node_modules/.bin`, `.venv/bin`, `uv run --no-sync`), e o que não consegue rodar naquele projeto (shim do Volta sem dep local, `uv run` sem virtualenv) vira **skip nomeado**, nunca falha.
- **Added**: tooling provisionado — `typescript` e `prettier` (volta); `pytest`, `mypy`, `sqlfluff` (uv tool); `shfmt` (apt/pacman/winget); `hadolint` (binário de release no Linux + winget); `PSScriptAnalyzer` e `Pester` como novo tipo de tweak `PSModule` no `windows.yaml` (instalação e verificação idempotentes, escopo CurrentUser).
- **Fixed**: `PipManager.IsAvailable` também considera o `uv` — o Arch não embarca `python3 -m pip`, então todo o tooling Python era silenciosamente pulado ali.
- **Fixed**: o check de shell casa por **shebang** além de extensão, porque helpers em `bin/`/`hooks/` não têm extensão — foi assim que o próprio `envctl-verify` passou a ser lintado pelo gate.
- **Docs**: `docs/verification.md` com a tabela por stack e as regras de escopo; `docs/os-and-agent-matrix.md` (matriz OS × agente, assimetrias resolvidas e checklist de adições).
- **Nota**: clients de banco (`sqlite3`, `psql`, `mysql`, `redis-cli`) foram **cancelados** por decisão — virão por skills específicas.

## [v1.2.135] - 2026-09-18

### 🔎 OpenCode ganha a mesma validação de skills do CommandCode

- **Fixed**: a auditoria do OpenCode parava em `Exists(skillsDir)` e reportava "Active and deployed" — mas uma skill com frontmatter inválido é **ignorada pelo loader em runtime**, então o doctor dava OK num estado quebrado (falso OK em 40 skills). Os dois agentes agora compartilham `auditSkillTree`: presença, parse e validação de cada `SKILL.md` (o `name` precisa bater com o diretório, `description` não pode ser vazia) e comparação da contagem com o manifesto filtrado por OS.
- **Changed**: os achados agregam em **uma linha por agente** em vez de uma por skill — a contagem de checks cai de 149 para 110 sem perder sinal (o warning nomeia as skills afetadas e o motivo).
- **Evidência**: quebrando o `name` de uma skill real → `1 of 40 deployed skills will not load: docker (frontmatter 'name' … does not match directory 'docker')`; restaurando → EXCELLENT novamente.

## [v1.2.133] - 2026-09-18

### 🔍 Config escrito pelo agente deixa de ser reportado como drift

- **Fixed**: `~/.commandcode/settings.json` divergia da fonte em **toda** execução, porque o runtime do CommandCode anexa uma entrada de permissão a cada comando aprovado (gravando linhas de comando inteiras). O warning permanente escondia achados reais e sugeria defeito onde não havia. Agora o arquivo declara `runtime_managed: true`: o provisioning continua realinhando ao template (esse é o cleanup, com backup timestamped) e a auditoria reporta OK **explicando** que o agente escreve nele em runtime. A comparação byte-a-byte permanece para todo arquivo de que o envctl é autor único — unir as entradas ao template foi descartado justamente porque o runtime grava comandos inteiros, o que só faria o arquivo crescer com lixo.
- **Nota**: `doctor` volta a **149/149 (EXCELLENT)** com zero warnings.

## [v1.2.131] - 2026-09-18

### 🧭 fzf com walker nativo e remoção de shims mortos

- **Changed**: `FZF_DEFAULT_COMMAND` saiu do manifesto. O fzf 0.47 substituiu o fallback `find` por um walker embutido (`file,follow,hidden`, pulando `.git,node_modules`) — o mesmo motor que o comando `fd` usava —, então a variável só criava diferença de comportamento entre as máquinas.
- **Added**: o bootstrap instala a release atual do fzf **somente quando** a versão instalada é anterior ao walker (o Ubuntu 24.04 traz 0.44.1; Arch e Windows já vêm com versões novas, e o pacote da distro permanece, pois é ele que fornece os bindings de shell). O `doctor` passa a auditar a **versão**, não só a presença.
- **Fixed**: os probes de versão leem apenas stdout — o `runShell` mescla stderr, e o ruído de um profile quebrado entrava no valor parseado, o que fazia o gate de versão falhar e instalar um fzf sobre outro já adequado.
- **Fixed**: linhas de rc que carregavam o shim `~/.local/bin/env` do uv — que o uv só escreve quando `~/.local/bin` **não** está no PATH, e o envctl garante esse PATH — deixavam **todo login shell** imprimindo erro no stderr. O `run shell` remove a referência morta, inclusive em `~/.bash_profile`, mas apenas quando ele já existe (criá-lo faria o bash parar de ler `~/.profile`).

## [v1.2.129] - 2026-09-18

### 🧭 Stack enxuta: Cursor padronizado, .NET/VS Code/clientes GUI fora

- **Added**: **Cursor** como editor padronizado — `Anysphere.Cursor` (winget, Windows) e `cursor-bin` (paru, `os: arch`): primeira entrada AUR fora do `gaming` e primeiro uso real do filtro por família de distro. É o que habilita `/ide` + `get_diagnostics` nas máquinas com GUI; Ubuntu Server segue sem editor.
- **Removed**: `.NET SDK 8`, `csharp-ls` (+ LSP `csharp`, entradas nos configs do opencode e o `DotnetToolManager`), Visual Studio Code (+ o template `vscode_settings`), Termius, WinSCP e GitHub Desktop — nada disso está nas stacks usadas. Junto: `"dotnet*"`/`"cargo test*"` saíram das permissões dos agentes do opencode e `Shell(cargo test:*)`/`Shell(dotnet test:*)` do `settings.json` do CommandCode.
- **Fixed**: `docker` não existia no bloco pacman (o Ubuntu já tinha `docker.io`) — agora entram `docker`, `docker-compose` e `docker-buildx`.
- **Fixed**: `golangci-lint` não era provisionado, mas é exigido pelo `envctl-verify` e pelo CI — sem ele o check de lint era pulado em silêncio numa máquina nova. Entra no bootstrap Linux (install.sh) e no winget (`GolangCI.golangci-lint`), com auditoria no `doctor`.
- **Fixed**: `csharp` era declarado no `configs/opencode.linux.json` para um LSP que só existe no Windows; `stale_pw_ps1` estava duplicado no `cleanup`.
- **Changed**: `python-pipx` sai do bloco pacman — CLIs isoladas têm um único dono (`uv tool install`).
- Contagem de LSPs: 16 → 15.

## [v1.2.127] - 2026-09-18

### ⏱️ Verificação sem timeout (fail-fast)

- **Changed**: o verificador não impõe mais timeout por check. O conjunto completo roda em ~2,3s com cache quente (gofmt 21ms, build 478ms, vet 133ms, testes 299ms, cross-compile Windows 638ms, lint 0,7s quente / 3,2s frio); esperar minutos por um check travado é desperdício em automação — ou funciona, ou não funciona e reporta. O hook de turno fica apenas com o teto do próprio engine e o pre-push roda sem teto.
- **Docs**: `docs/verification.md` ganha a seção "Sem Timeout — Fail-Fast" com a medição por check.
- **Changed**: notas já lançadas saem de `[Unreleased]` — esta leva em `v1.2.126`, a anterior em `v1.2.115`.

## [v1.2.126] - 2026-09-18

### ✅ Quality Gates locais (hook Stop do CommandCode + pre-push do git)

- **Added**: `~/.local/bin/envctl-verify` — verificador único com detecção de stack (Go, ou `.commandcode/verify.sh` do projeto como override): `gofmt -l`, `go build`, `go vet`, `go test`, `GOOS=windows go build/vet` (quebra de plataforma aparece localmente, não num runner) e `golangci-lint --new-from-rev` com o mesmo gate de "somente findings novos" do CI — dívida legada nunca bloqueia, finding novo sempre bloqueia.
- **Added**: hook `Stop` do CommandCode (`~/.commandcode/settings.json`) rodando o verificador no fim de cada turno: em falha, `exit 2` devolve o stderr com o diagnóstico ao modelo, que corrige no mesmo turno. Anti-loop via `stop_hook_active`; escotilha `ENVCTL_SKIP_VERIFY=1`.
- **Added**: pre-push global do git (`core.hooksPath` → `~/.config/git/hooks/pre-push`): nenhum push sai sem verificação, de qualquer agente ou do terminal. Como `core.hooksPath` sobrepõe `.git/hooks` de todos os repositórios, o hook deployado **encadeia primeiro o pre-push local do repositório** (husky e afins seguem funcionando).
- **Added**: auditoria `Verify` no `doctor` (script e hook presentes e executáveis) — drift do wiring vira `WARN`.
- **Docs**: `docs/verification.md` (camadas, checks, encadeamento de hooks e variáveis de controle), link no README e no `doctor-and-idempotency.md`.

### 🧹 Higiene do store do OpenCode (`run cleanup`)

- **Added**: leitura do header SQLite (`page size`/`page count`/`freelist`) em Go puro — sem dependência nova — com `VACUUM` **somente quando há páginas livres**: dado vivo nunca é reescrito por trás do usuário. Store travado por um opencode em execução é reportado, não repetido. O `doctor` reusa o mesmo helper, então threshold, caminho (respeitando `XDG_DATA_HOME`) e medição não divergem.
- **Fixed**: `opencode.db` de 946 MB → 134 MB no host de referência (811 MB eram páginas livres), com `integrity_check: ok` e as 19 sessões preservadas.

### 🛡️ Config não-destrutivo e poda com quarentena

- **Added**: `merge:` em `ConfigFile` com dois modos — `ssh_hosts` preserva as stanzas `Host` do usuário que o template não define (inseridas **antes** do `Host *`, para manter a precedência do OpenSSH) e `json_deps` faz união de `dependencies`/`devDependencies` mantendo o template autoritativo. Ambos idempotentes; arquivo ilegível é preservado com `WARN` em vez de sobrescrito.
- **Fixed**: `~/.ssh/config` e `~/package.json` deixam de ser sobrescritos pelo template — o primeiro apagava hosts do usuário silenciosamente.
- **Changed**: skills obsoletas vão para `<dir do agente>/.envctl-trash/skills/<nome>-<timestamp>` em vez de `os.RemoveAll`, permanecendo recuperáveis.
- **Fixed**: arquivo recém-criado era rotulado "Already up to date"; agora `Created` / `Updated` / `Already up to date`.

### 🐧 Arch/CachyOS (distro-aware) e fish

- **Added**: detecção de distribuição via `/etc/os-release` (`entity.DetectedDistro`, cacheada com `sync.Once`) e `entity.MatchOS`, que resolve tanto os nomes de plataforma (`windows`, `linux`, `darwin`) quanto as famílias de distro (`arch`, `cachyos`, `debian`, `ubuntu`, incluindo listas `arch,cachyos`). Todos os filtros `os:` passam a usá-lo (`provision_packages`, `provision_lsp`, `provision_shell`, `provision_skills`, `doctor_audit`, `snapshot_sync`), então `os: arch` deixa de ser ignorado em silêncio.
- **Added**: fish como alvo de primeira classe na persistência de ambiente (`set -gx` em `~/.config/fish/config.fish`, além de `~/.profile` e `~/.bashrc`) — em hosts cujo shell de login é fish (CachyOS, Arch) as variáveis (`ENVCTL_TEMP`, PATH) não chegavam ao shell interativo. `EnsureEnvVars` agora exige a declaração em **todos** os arquivos de shell, não em um só, e `withinHome` impede escrita fora do HOME.
- **Fixed**: 8 entradas do bloco `pacman` apontavam para pacotes inexistentes (`fd-pacman`, `fzf-pacman`, `bat-pacman`, `ripgrep-pacman`, `tree-pacman`, `shellcheck-pacman`, `python-requests-pacman`, `python-openpyxl-pacman`), fazendo `pacman -S` falhar em qualquer host sem a ferramenta; nomes reais confirmados com `pacman -Si`.
- **Fixed**: `npm install -g` fixa o prefixo em `~/.local` (o npm da distro escreveria em `/usr/lib/node_modules`, exigindo root), o pip prefere `uv tool install` e só usa `--break-system-packages` quando o interpretador se declara PEP 668 "externally managed", e o fallback do `fd` usa pacman ou apt conforme a distro.

### 🗑️ Ferramentas fora do stack

- **Removed**: rustup/cargo/rust-analyzer, intelephense (PHP LSP) e Oh-My-Posh saíram de ponta a ponta (bootstrap, `RustupManager`, PATH do cargo, `lsp.yaml`, winget, tema e `~/.poshthemes`, init do perfil PowerShell e o tweak de Nerd Font que passava por `oh-my-posh font install`). Máquinas que já rodaram o bootstrap antigo convergem via novas entradas de `cleanup`. LSPs: 18 → 16.
- **Changed**: Windows Terminal aponta para `Cascadia Mono`, fonte que acompanha o Windows Terminal.

### 🔧 Lint do gate de CI

- **Fixed**: 7 findings introduzidos pelas mudanças acima (errcheck, G301, G703, G204) — erro de `ExpandUserPath` tratado, diretórios criados com 0750 e supressões inline justificadas nos dois `exec` cujo argv nunca passa por shell.

## [v1.2.115] - 2026-09-17

### 🧪 3 skills novas: TDD, docs-sync, variant-analysis (38 → 41)

- **Added**: **`test-driven-development`** — ciclo red-green-refactor em TS/Node (vitest), Python (pytest) e Go (`go test`): teste falhando primeiro, código mínimo depois. Ideia de obra/superpowers (MIT), ciclo e exemplos escritos do zero para as 3 linguagens, com wiring para `universal-test-runner` (execução/cobertura) + `verification-before-completion` (gate final). Uma skill única, não três especializadas: o núcleo (lei de ferro, racionalizações, red flags, checklist) é idêntico e só os comandos de ciclo mudam.
- **Added**: **`docs-sync`** — auditoria/atualização da documentação contra a implementação real (doc-first/code-first, missing/incorrect/structural), com Apêndice A de docstrings TS (TSDoc) / PY (Google style) / GO (godoc). Ideia de openai/openai-agents-python (MIT), workflow escrito do zero para a estrutura real (README/CHANGELOG/docs/manifests/configs), audit-only por default (reporta, não edita sem autorização).
- **Added**: **`variant-analysis`** — original, sem upstream (licença do trailofbits é CC-BY-SA, incompatível): caça às outras instâncias de um bug já encontrado em 5 passos (causa raiz → match exato com `rg`/`fd` → generalizar um elemento por vez → triage com severidade → relatório). Entrada típica: Fase 4 do `systematic-debugging`; saída: correções via TDD + gate de verificação.
- **Changed**: contagens normalizadas (38→41) em `README.md`, `AGENTS.md`, índices, `docs/skills.md`, attribution e documentos afetados; teste de manifesto (`expectedSkills`) acompanha.

### 🌐 Browser em dois trilhos (chrome-devtools MCP + playwright-cli)

- **Removed**: MCP `@playwright/mcp` dos 3 configs (opencode.json, opencode.linux.json, commandcode mcp.json) — duplicava o chrome-devtools no interativo e é token-heavy frente ao CLI nos fluxos repetíveis.
- **Added**: `pw` — wrapper node versionado (`configs/bin/pw.cjs` + shims `pw.cmd`/`pw`, provisionado em `~/.local/bin` via `shell.yaml`) que elimina o hang do Windows: spawn DETACHED + unref ele mesmo e espera pela sessão via `list` (matriz empírica: direto/execFileSync/attached travam, detached+unref retorna em ~2s, inclusive dentro de `opencode run`); `doctor` audita o wrapper (`Browser/pw wrapper`) e o bundle Chromium em ambos OS (Windows: `%LOCALAPPDATA%\ms-playwright`).
- **Changed**: skills `web-dashboard-automation` e `playwright-prod-regression` orientam a escolha (MCP interativo vs `pw` determinístico); AGENTS.md, SKILL-INDEX.md, README, guides, `docs/skills.md` e memória refletem os dois trilhos.

### 🩺 Doctor por-OS + browser headless no Linux

- **Fixed**: `doctor` não avisa mais de pacotes cujo gerenciador não existe na máquina (ex.: 22 warnings `pacman` em Ubuntu/Debian) — entradas de gerenciador ausente são puladas silenciosamente; volta/npm/apt/winget universais seguem auditados normalmente.
- **Added**: `doctor` valida referências `{file:...}` do `opencode.json` (ERROR se ausente — antes um `context7.key` faltante quebrava todo `opencode` com doctor verde).
- **Changed**: context7 remoto sem header de key (free quota funciona — verificado live: initialize + tools/list + resolve-library-id sem auth).

### 🧹 Consolidação do catálogo (41 → 38 skills) + 2 skills novas

- **Removed / merged** (redundâncias eliminadas): `dispatching-parallel-agents` + `parallel-agent-orchestration` foram absorvidas por `subagent-routing` (agora cobre roteamento, dispatch paralelo e orquestração no mesmo repo numa skill única de ~60 ln); `docker-build-local-vps-deploy` + `docker-desktop-wsl-restart` foram absorvidas por `docker` (agora cobre local/VPS/build-transport/restart WSL2 em ~50 ln); `using-git-worktrees` foi dobrado dentro de `git-workflow` (worktree é workflow git).
- **Added**: **`task-hang-watchdog`** — previne e recupera terminais travados e tarefas autônomas presas (background, timeout, classificar read-only vs interativos, matar processos hungidos via `kill_shell`, `monitor_command` para saídas longas); **`subagent-supervision`** — o coordenador vigia subagentes paralelos e, se um alucina/loopa/trava, mata via `agent_output(action: "kill")` e decide retry refinado ou escala ao usuário (sem retry infinito).
- **Trim**: `systematic-debugging` (278→~80 ln) e `verification-before-completion` (115→~50 ln) — mantidas apenas as mecânicas essenciais.
- **Changed**: contagens normalizadas (41→38) em `README.md`, `docs/skills.md` e documentos afetados; catálogo reescrito sem redundâncias.

### © Créditos de terceiros, caminhos próprios e `grill-me`

- **Added**: **atribuição de autoria** nas skills adotadas de terceiros. Cada uma agora traz `metadata.author`, `metadata.source` e `metadata.adapted`, com o repositório de origem: [obra/superpowers](https://github.com/obra/superpowers) (MIT) em `dispatching-parallel-agents`, `receiving-code-review`, `systematic-debugging`, `using-git-worktrees`, `verification-before-completion`, `writing-plans`; [mattpocock/skills](https://github.com/mattpocock/skills) (MIT) em `grill-me`, `grilling`, `handoff`; [hqhq1025/skill-optimizer](https://github.com/hqhq1025/skill-optimizer) (MIT) em `skill-miner`, `skill-personalizer`, `skill-generalizer`. `stop-slop` já creditava Hardik Pandya (hvpandya.com).
- **Added**: `LICENSE` (MIT) na raiz e `license: MIT` nas 41 skills — antes só 13 declaravam licença e o repo não tinha arquivo de licença, o que deixava as outras 28 implicitamente "todos os direitos reservados".
- **Added**: `docs/skills-attribution.md` — tabela de atribuição, o que foi adaptado em cada cópia, a pendência declarada (`ask-questions-if-underspecified` e `context7-auto` têm origem não confirmada) e o checklist para adotar skill de terceiro (verificar licença via `gh api`, preencher metadata, registrar na tabela).
- **Changed**: `memory-promotion` ganhou a regra de atribuição obrigatória ao criar/adotar skill; `docs/skills.md` e `README.md` linkam a tabela.
- **Fixed**: caminhos da skill upstream dentro do nosso projeto — o agente `plan` e `writing-plans` salvavam em `docs/superpowers/plans/` (pasta do projeto de origem); agora os planos vão para **`spec-agent/`** na raiz, e a permissão de escrita do agente `plan` acompanha (`opencode.json`, `opencode.linux.json`, `REFERENCE.md`, `writing-plans`).
- **Added**: **`grill-me`** reescrita como **porteiro de ambiguidade**: rubrica de 0 a 100 (alvo, ação, critério de pronto, escopo, restrições, referentes soltos), limiares (≤20 executa, 21–50 pergunta só os bloqueadores, ≥51 não executa) e limiar de risco — operação irreversível com ambiguidade > 0 bloqueia. As quatro variantes de AGENTS.md ganharam uma regra explícita: ambiguidade alta → perguntar antes de agir. Fronteira documentada com `ask-questions-if-underspecified` (mecânica de perguntar) e `grilling` (arguição de plano existente).
- **Changed**: `docs/skills-attribution.md` reenquadrado — a mensagem central agora é que **não há obrigação de fidelidade 1:1 com nenhum upstream**; toda skill do repositório é sua para adaptar ao seu estilo. O crédito ao upstream (no `metadata`) já cumpre o papel de reconhecer a ideia original. A tabela foi reescrita com "Como foi adaptado (medido)" em vez de categorizar como cópia.
- **Changed**: catálogo 40 → **41 skills** (Windows deploya 38, Linux 39).
- **Fixed**: o `metadata.adapted` de cada skill derivada foi corrigido para descrever **o que de fato foi feito**, medido contra o upstream em vez de estimado — 8 têm corpo **idêntico** ao upstream (só a descrição/triggers em PT-BR mudou), 2 têm uma edição pontual (`writing-plans` e `handoff`), `grilling` foi **ampliado** (+3 parágrafos) e `grill-me` foi **reescrito**. Importa para o crédito ser honesto: a rubrica de ambiguidade 0–100, os limiares e a cláusula de risco da `grill-me` são **originais daqui** — o upstream são 2 linhas que só mandam invocar `/grilling`.

### 🧩 OpenCode: AGENTS.md compacto + REFERENCE.md sob demanda

- **Changed**: `configs/AGENTS.md` (OpenCode Windows) reescrito compacto — **20,1 KB → 4,4 KB** (variante Linux: 13,4 KB → 4,6 KB), na mesma estrutura do CommandCode: **Ambiente · Regras · OpenCode · Referências (leia só se precisar)**.
- **Added**: `configs/REFERENCE.md` → `~/.config/opencode/REFERENCE.md` (categoria `opencode`): plugins, DCP (bandas, `compress`, protegidos), agentes (`review`/`plan`), memória (paths + promoção a skill), infra VPS, snippets (serviços, SSH, Docker, privilegiado) e higiene de scratch/encoding. **Consultado sob demanda — não é auto-carregado.**
- **Changed**: a diretiva "Agent Memory (OBRIGATÓRIO — ativo em TODA tarefa)" virou uma regra enxuta por demanda ("consulte `agent-memory` quando a tarefa parecer repetir algo já resolvido; registre quando aprender"). O mandato de carregar antecipadamente contrariava a economia de contexto; a mecânica completa (paths, classificação, promoção a skill) foi para o `REFERENCE.md`.

### ⚡ AGENTS.md compacto, skills sob demanda e provisionamento por agente

- **Changed (preferência corrigida)**: as skills voltam a ser **carregadas sob demanda**. Removido o mandato "carregue a skill ANTES de agir" dos 4 manifestos: a economia de contexto é justamente o motivo de usar skill em vez de MCP — o que entra no prompt a cada turno é apenas *nome + descrição*, e o corpo do `SKILL.md` só é lido quando a tarefa casa.
- **Added**: **`envctl commandcode`** e **`envctl opencode`** — cada agente tem seu próprio comando e provisiona **só o que é dele**. `ProvisionShellUseCase.Execute(ctx, categories...)` filtra diretórios, arquivos de config e itens de cleanup por `category` (campo novo também em `RestrictedDir`), e as etapas machine-level (variáveis de ambiente, git config, npm do `~/package.json`) são puladas quando há filtro. Verificado nos dois sentidos: `envctl commandcode` não altera nenhum arquivo do opencode, e vice-versa.
- **Added**: **`SKILL-INDEX.md` por agente** (`configs/commandcode/SKILL-INDEX.md` → `~/.commandcode/SKILL-INDEX.md`; `configs/SKILL-INDEX.md` → `~/.config/opencode/SKILL-INDEX.md`). A tabela *situação → skill* saiu do AGENTS.md e virou um arquivo **consultado sob demanda** — o agente só o abre quando precisa escolher entre skills.
- **Changed**: `configs/commandcode/AGENTS.md` reescrito compacto — **12,3 KB → 3,7 KB** (a variante Linux: 11,3 KB → 4,2 KB), agora com: Ambiente, Regras, uma seção curta do CommandCode (config, agentes, MCP, skills on-demand, taste, hot reload) e **"Referências (leia só se precisar)"** apontando os arquivos externos. Os manifestos do opencode perderam o bloco/tabela de skills (−3,7 KB cada).
- **Changed**: `docs/skills.md` documenta a carga sob demanda, o índice externo e o deploy por agente; `README.md` ganhou os dois comandos novos; `docs/manifests.md` idem.

### 🎯 Skills auto-invocáveis, escopo por ambiente e AGENTS.md como roteador

- **Fixed**: `handoff` carregava `disable-model-invocation: true` — era a **única skill impossível de ser auto-invocada** (nunca entra no catálogo do modelo). Flag removida e a descrição agora diz quando usar.
- **Changed**: 12 descrições reescritas no padrão "Use quando… Triggers: …" com gatilhos em PT-BR (o usuário escreve em português): `ask-questions-if-underspecified`, `writing-plans`, `systematic-debugging`, `dispatching-parallel-agents`, `grilling`, `stop-slop`, `using-git-worktrees`, `verification-before-completion`, `receiving-code-review`, `skill-miner`, `skill-personalizer`, `skill-generalizer`. Antes eram frases curtas em inglês (72–252 chars) sem vocabulário de gatilho, justamente as que dirigem o matching automático. Hoje **40/40** skills têm gatilho explícito; o catálogo sobe de ~3.0k para ~3.9k tokens.
- **Added**: **escopo por ambiente** nas skills — campo `os` no `Skill` (manifesto), `Skill.AppliesToOS()` e filtro no `ProvisionSkillsUseCase`. `windows-admin` e `docker-desktop-wsl-restart` só vão para Windows; `cachyos-gaming-setup`, `aur-headless-install` e `headless-gui-probe` só para Linux. Uma instalação Windows deploya **37** skills (antes 40) e as 3 linux-only são **podadas** (deixam de existir no catálogo) — sem skill irrelevante consumindo contexto nem disparando na máquina errada.
- **Fixed**: o check por skill do `doctor` exigia o manifesto inteiro mesmo no OS errado (e incluía skills desabilitadas) — agora aplica o mesmo filtro de ambiente/habilitação. `doctor` volta a **152/152, 0 warnings** após a mudança.
- **Changed**: `configs/skills/docker` deixou de ser Windows-cêntrico no corpo (a skill é deployada também em VPS Linux): agora detecta o ambiente — Docker Desktop/WSL2 no Windows, daemon systemd no Linux — antes de agir.
- **Changed**: os 4 manifestos (`configs/AGENTS.md`, `configs/AGENTS.linux.md`, `configs/commandcode/AGENTS.md`, `configs/commandcode/AGENTS.linux.md`) trocaram o **catálogo por nome** por uma **tabela situação → skill** com mandato explícito ("as skills são o método padrão; carregue ANTES de agir; não pergunte 'quer que eu use a skill X?'"). Uma lista de nomes não dá ao modelo nada para casar com a tarefa; a tabela roteia por intenção, que é o que efetivamente dispara a invocação automática. Bloco idêntico nos 4 arquivos (mesma padronização cross-agente/ambiente), com marcadores `[win]`/`[linux]` para as skills escopadas. (**Revertido logo em seguida**: o mandato proativo contraria a economia de contexto — a tabela foi movida para `SKILL-INDEX.md`, consultado sob demanda; ver a entrada acima.)

### 🧹 Poda de skills estrangeiras/obsoletas + paridade de plataforma no CommandCode

- **Removed**: 3 skills — `implementation-strategy` e `docs-sync` (conteúdo do projeto **openai-agents-python**: `mkdocs.yml`, `docs/ja|ko|zh`, `src/agents/`, `$openai-knowledge`/OpenAI Docs MCP, e um script `find_latest_release_tag.sh` que não existe neste repo) e `grill-me` (corpo de 2 linhas que só re-invocava `grilling`, via nome de tool do opencode). Catálogo: 43 → **40 skills provisionadas** (+1 built-in do opencode).
- **Fixed**: skills com referências mortas — `docker` (seção do MCP `docker-hub`, removido do repo há versões, virou uma nota de que o MCP não existe), `vps-agent-dispatch` (`npm install -g @opencode-ai/cli` → `opencode-ai`, pacote correto; scratch `/tmp` → `/temp`), `memory-promotion` (banda DCP obsoleta 85/75 e menção a DCP), `handoff` e `lsp-smoke-test` (nome de tool/config parametrizados por agente).
- **Fixed**: seeds de memória — removida a entrada DCP 85/75 (superada pela 90/80), corrigido o valor no registro de plugins, removido o módulo Node `playwright` da lista de libs globais (browser automation é MCP-only), numeração do `doctor` corrigida (12.6/12.6.1 → 11.6/11.6.1) e movidas para fora do seed global **11 entradas de DOMÍNIO** (projeto/fornecedor), que por regra pertencem à memória do projeto. As cópias por máquina não são afetadas (`seed_if_missing`).
- **Added**: `configs/commandcode/AGENTS.linux.md` + filtro `os:` em `manifests/shell.yaml` — a VPS Linux recebia o manifesto **Windows** do CommandCode (PowerShell 7.6.5, `C:\temp`), enquanto o opencode já tinha variante Linux.
- **Changed**: `docs/skills.md` reescrito como catálogo completo das 40 skills (antes listava ~20) + tabela de paridade OpenCode ↔ CommandCode (skills, memória, LSP, context pruning, regras globais).
- **Changed**: `manifests/packages.yaml` — adicionadas `pypdf`, `python-docx` e `lxml` ao provisionamento pip do Windows; os docs (`AGENTS.md` e memória) já as listavam como disponíveis.
- **Changed**: `configs/AGENTS.md` — removidas as linhas das 3 skills e contagem ajustada (41 ativas = 40 provisionadas + 1 built-in).
- **Changed**: removido o número hardcoded de verificações do `doctor` dos docs ("160+") — a contagem é dinâmica (155 nesta máquina Windows, menor no Linux), então os docs passam a descrever o escopo em vez de um número que não se sustenta.
- **Changed**: o teste do manifesto agora exige que `manifests/skills.yaml` e os diretórios embutidos de `configs/skills/` batam exatamente (skill embutida e não declarada nunca é deployada; declarada sem diretório quebra o provisionamento).

### 🧩 Paridade CommandCode: config, metadata e validação no doctor

- **Fixed**: `configs/commandcode/settings.json` — removido o `$schema` (`https://commandcode.ai/schema/settings.json` responde **404** e não é chave do registry de settings); removidas as entradas de permissão mortas herdadas do opencode (`todowrite`, `todoread`, `task`, `skill` — no CommandCode as tools são `todo_write`, `task_create/update/list/get/stop` e `activate_skill`) e as no-op (`Read`, `WebFetch`, `WebSearch`, `Shell(go test:*)`, `Shell(go vet:*)`); adicionadas regras `deny` (`Shell(git push --force*)`, `Shell(git reset --hard*)`, `Shell(git clean -*)`, `Edit(.git/**)`) e `ask` para segredos (`Read(.env*)`, `Read(~/.commandcode/auth.json)`).
- **Fixed**: `configs/commandcode/AGENTS.md` — a afirmação "Config is NOT hot-reloaded: restart CommandCode after changes" era falsa (agents, skills e memória são re-lidos a cada turno; `settings.json` vale no próximo round; só um update staged exige `/reload`); catálogo de skills corrigido — faltavam `aur-headless-install`, `cachyos-gaming-setup` e `headless-gui-probe` (a contagem final do ciclo está na entrada de poda acima); adicionados `.agents/skills/` (compat), escopo local de MCP, precedência de MCP e o conjunto completo de campos do frontmatter de agente.
- **Fixed**: agente `code-reviewer` — removido o `maxTurns: 40` (o default documentado do CommandCode é 100; o cap interrompia revisões longas).
- **Fixed**: `manifests/shell.yaml` — novo cleanup `stale_commandcode_memory_dir` remove `~/.commandcode/memory` (sobra do provisionamento antigo; o CommandCode não tem memory-dir); descrição do `commandcode_mcp` atualizada para os 5 servidores reais.
- **Fixed**: skills que referenciam caminhos exclusivos do opencode (`~/.config/opencode/memory/`, `.opencode/memory/`, `opencode.json`) foram neutralizadas/parametrizadas por agente — `agent-memory`, `memory-promotion`, `ssh-vps`, `docker`, `lsp-smoke-test`, `windows-admin`, `subagent-routing` (corrigido também `plan`/`goal` como agentes do CommandCode — `goal` não existe) e `skill-generalizer/references/platform-compatibility.md` (nova linha do Command Code).
- **Changed**: removido `compatibility: opencode` de 13 `SKILL.md` — no CommandCode o campo significa **requisitos de ambiente**, então o valor era metadado enganoso (e a rubrica de portabilidade do projeto pede frontmatter conservador).
- **Changed**: `manifests/skills.yaml` — as 25 descrições placeholder `"OpenCode agent skill <name>"` viraram descrições reais; `snapshot_sync.go` passa a derivar a descrição do frontmatter do `SKILL.md` em vez de gerar o placeholder.
- **Added**: `internal/usecase/skill_frontmatter.go` — parser/validador de frontmatter (Agent Skills) compartilhado; o `doctor` agora valida o JSON de `settings.json`/`mcp.json`, o frontmatter de cada agente custom (nome == arquivo, nomes reservados ignorados) e o das skills implantadas (nome == diretório, descrição não vazia), além de comparar a contagem implantada com o manifesto.
- **Changed**: contagens normalizadas em `README.md` e `docs/principles.md`.
- **Changed**: `.gitignore` — o escopo de projeto do CommandCode passa a versionar os artefatos autorais (`skills/`, `commands/`, `agents/`); `settings.json`, `settings.local.json` e `taste/` seguem locais por máquina.

### 🔥 Trim do firecrawl + browser automation MCP-only (43 skills)

- **Removed**: suite firecrawl completa — 5 skills (`firecrawl`, `firecrawl-crawl`, `firecrawl-map`, `firecrawl-scrape`, `firecrawl-search`), pacote volta `firecrawl-cli`, step de bootstrap Linux e check do `doctor`.
- **Removed**: via CLI de browser — skill `playwright-cli`, pacote volta `@playwright/cli`, scripts `pw-screenshot`/`pw-eval` (+ wrappers, entradas no `shell.yaml`, auditorias `CLI-Scripts`/`Chromium`/`Playwright` no `doctor`, bloco de instalação do Chromium no `run shell`, bloco `references` no `opencode.json`/`opencode.linux.json`, dep `playwright` no `user-package.json`). Browser automation é exclusivamente via MCPs `playwright` + `chrome-devtools` (com o bundle do Chrome deles).
- **Changed**: contagens sincronizadas (43 provisionadas + 1 built-in) em `AGENTS.md`, `README.md`, `docs/skills.md`, `docs/principles.md`, `docs/doctor-and-idempotency.md` e teste de manifesto.
- **Changed**: skill `git-workflow` — em divergência com `origin`, o upstream prevalece (rebase + resolver a favor do remoto; nunca force-push de intent local).

### 🔗 Referências do repo apontam para o remoto público

- **Fixed**: `configs/AGENTS.md`, `configs/commandcode/AGENTS.md` e `configs/skills/vps-provisioning/SKILL.md` referenciavam o checkout local (`C:\projetos\git-privado\envctl`); a fonte da verdade agora é o remoto https://github.com/eajdias/envctl — as cópias locais são gerenciadas e edição direta nelas é sobrescrita pelo `envctl run shell`.
- **Changed**: `.gitignore` passa a ignorar `.commandcode/` (scratch local do agente CommandCode — permissões de sessão e paths absolutos da máquina, não versionável).

### 🧭 Agentes opencode: `plan` volta ao default (built-in) e agente `goal` removido

- **Changed**: agente `plan` — removido o `"mode": "all"` de `opencode.json`/`opencode.linux.json`; volta ao default do opencode (**primary built-in**, não dispatchável via task tool). Prompt ajustado.
- **Removed**: agente `goal` (autônomo YOLO) de `opencode.json`/`opencode.linux.json` e `configs/commandcode/agents/goal.md` (+ entrada `commandcode_agent_goal` em `manifests/shell.yaml`) — o agente `build` cobre o fluxo. O plugin `@prevalentware/opencode-goal-plugin` **permanece** (o `/goal` funciona a partir de qualquer agente, inclusive `build`).

### 🧭 Dispatch de subagentes: diretiva proativa + skill `subagent-routing`

- **Added**: skill `subagent-routing` — roteamento de subagentes (quando delegar, `explore` vs `general`, paralelo vs sequencial, quando NÃO delegar).
- **Changed**: `configs/AGENTS.md`, `configs/AGENTS.linux.md` e `configs/commandcode/AGENTS.md` ganharam as seções **"Uso Proativo de SSH, Context7 e Busca Web (OBRIGATÓRIO)"** e **"Delegação a Subagentes (uso proativo)"**, e o `Tone`/`Zero Tolerância` passam a exigir sinalizar defaults subótimos com trade-offs e fechar tarefas com evidência fresca.
- **Changed**: prompts dos agentes `review`/`plan` (`opencode.json`/`opencode.linux.json`) reforçados para dispatch proativo de `explore`/`general`, paralelizando domínios independentes na mesma resposta.

### 🧠 DCP (context pruning) priorizando cache-hit + compressão manual

- **Changed**: `configs/dcp.jsonc` — `experimental.allowSubAgents: true`; banda de compressão automática **90%/80%** e `nudgeFrequency: 10` / `iterationNudgeThreshold: 30` (menos compressões e menos injeções de nudge = **cache-hit melhor**); `manualMode` segue **desligado** (ligá-lo desativa a compressão autônoma).
- **Changed**: `configs/AGENTS.md` e `configs/AGENTS.linux.md` — diretiva para chamar a tool `compress` **proativamente** (troca brusca de assunto / fim de sub-tarefa).

### 🔌 Paridade opencode ↔ CommandCode (agentes + MCP + memory)

- **Fixed**: agentes custom do CommandCode — `review.md`/`plan.md` usavam **nomes reservados** (`explore`/`plan`/`review`/`general`) e eram **ignorados** pelo CommandCode; o frontmatter ainda usava tool ids inválidos (`read`/`webfetch`/`websearch`). Substituídos por **`code-reviewer.md`** (nome válido; tools `read_file`, `read_directory`, `grep`, `glob`, `web_search`, `web_fetch`, `shell_command`) — read-only, evidência `file:line`, severidades + veredito. `plan.md` removido (o built-in **Plan** do CommandCode cobre). O cleanup passa a remover os `.md` stale (`review`/`plan`/`goal`).
- **Removed**: diretório vestigial `~/.commandcode/memory` do `shell.yaml` (a memória do CommandCode é o `AGENTS.md`).
- **Changed**: `configs/commandcode/mcp.json` — adicionados `ssh-manager` e `zscan` (`enabled: false`) para paridade com o opencode; `configs/commandcode/AGENTS.md` documenta built-ins/nomes reservados, memory = `AGENTS.md` e ganha o catálogo de skills.

### 🧹 Poda de skills fora do manifesto + bun no bootstrap Linux

- **Added**: `ProvisionSkillsUseCase.Execute` agora **poda** diretórios de skill que saíram do manifesto (guarda contra manifesto vazio; ignora dot-dirs; retorna os nomes removidos, exibidos pelo CLI). Coberto por `provision_skills_test.go`.
- **Added**: `bun`/`bunx` no bootstrap Linux (`provision_bootstrap.go`) + auditoria no `doctor` — necessário para os MCPs `bunx` nas VPSs.
- **Changed**: MCPs de browser (`playwright`, `chrome-devtools`) padronizados em `bunx` com versão pinada e `enabled: false` nos 3 configs; `docs/`, `README.md` e a memória global (`configs/memory/*.md`) sincronizados (7 lições novas de ambiente).

---

## [v1.2.0] - 2026-09-06

### 🆕 CommandCode: provisionamento equivalente ao OpenCode

- **Added**: Suporte completo a CommandCode — o `envctl` agora provisiona **OpenCode E CommandCode** simultaneamente, com mesmas skills, MCPs equivalentes e configuração de agentes traduzida.
- **Added**: Config templates em `configs/commandcode/` — `settings.json`, `AGENTS.md`, `mcp.json`, e agentes (`review.md`, `plan.md`, `goal.md`).
- **Added**: Skills são deployadas para **ambos** `~/.config/opencode/skills/` e `~/.commandcode/skills/` (mesmo formato SKILL.md).
- **Added**: Entradas em `manifests/shell.yaml` — config files, diretórios e cleanup entries para CommandCode.
- **Added**: Instalação do CommandCode CLI no bootstrap Linux (`provision_bootstrap.go`).
- **Added**: Health checks do `doctor` para CommandCode.
- **Changed**: `configs/commandcode/AGENTS.md` — shell atualizado para PowerShell 7.6.5 (`pwsh.exe`) com regras nativas PowerShell.
- **Changed**: `configs/skills/firecrawl-monitor/SKILL.md` — descrição simplificada (remoção de formatação e termos redundantes).
- **Motivo**: CommandCode é um agente LLM alternativo ao OpenCode; o envctl agora provisiona ambos, permitindo ao usuário escolher qual usar.

---

## [v1.1.49] - 2026-09-06

### ⚡ Provisionamento CommandCode + correções menores

- **Added**: Provisionamento inicial do CommandCode (configs, agents, MCP) — precede a release v1.2.0 que consolida o suporte.
- **Fixed**: `configs/commandcode/AGENTS.md` — shell corrigido de `cmd.exe` para PowerShell 7.6.5.
- **Changed**: `configs/skills/firecrawl-monitor/SKILL.md` — descrição simplificada (remoção de formatação e termos redundantes).
- **Motivo**: relato de caracteres `�` no terminal/console do opencode e ambiente Windows; fix anterior (profile + chcp) não alcança processos spawnados sem profile.

---

## [v1.1.47] - 2026-09-03

### ⚡ Agentes sem "tool negada" + correções da auditoria (ARM64, snapshot, doctor)

- **Changed**: `configs/opencode.json`/`opencode.linux.json` — agentes `plan`/`review`:
  - `bash`: `"*": "deny"` → `"*": "ask"` (read-only auto; demais comandos — firecrawl CLI, node, python, docker — pedem aprovação em vez de erro duro "tool negada").
  - `task: "allow"` (dispatch de explore/general) + `"subagent_depth": 2` global (subagent pode despachar sub-subagentes).
  - Removido `permission.skill.firecrawl-*: deny` global e `references.envctl` (path local versionado).
- **Fixed** `bootstrap.sh:83`: `${AUTH_HEADER[@]}` vazio + `set -u` quebrava no bash 3.2 (macOS) → `${AUTH_HEADER[@]+"${AUTH_HEADER[@]}"}`.
- **Fixed** `provision_bootstrap.go`: installers de gh/delta/yq/Go agora detectam `uname -m` (amd64/arm64) — VPS ARM64 suportada; versão do Node derivada do `packages.yaml` (sem drift).
- **Fixed** `snapshot_sync.go`: git.yaml preserva keys curadas ausentes na máquina; configs só reescritos quando o conteúdo difere; symlinks de skills seguem o alvo; erros de escrita logados.
- **Fixed** `doctor_audit.go`: check de git worktree detecta git ausente (sem falso DiagOK); config files auditam conteúdo (drift vs fonte provisionada), exceto seeds locais.
- **Fixed** `run cleanup` agora executa o `TempHygieneUseCase` (dead code eliminado; FixHint corrigido); `envctl run <desconhecido>` sai com exit 1.
- **Fixed** `tweaks_manager.go`: comparação numérica robusta de DWORD (YAML int/float vs registry); `packages.yaml`: check_command pip usa `py -m pip show` (evita o stub do Microsoft Store).
- **Changed** `manifests/shell.yaml`: dir `~/.config/opencode/secrets` (strict_acl, context7.key por máquina — nunca versionado). `configs/AGENTS.md`: catálogo de skills corrigido (74).
- **Motivo**: falha reportada no modo Review ("task general está negado... não tenho bash para o firecrawl CLI") + auditoria do projeto contra docs oficiais do opencode.

---

## [v1.1.46] - 2026-09-03

### 🐛 Fix: pipes bloqueados no bash read-only dos agentes `plan`/`review`

- **Fixed**: `configs/opencode.json` e `configs/opencode.linux.json` — allow list bash dos agentes `plan`/`review` ampliada. O opencode valida **cada segmento** de pipe/`&&` separadamente e o pattern casa com o resource = prefixo de arity do comando (`permission/arity.ts`): `rg x | head -5` exigia `head*` na lista; `dotnet test*` nunca casava porque `dotnet` não está no dict de arity (resource = `dotnet`). Adicionados: `git grep*`, `grep*`, `head*`, `tail*`, `wc*`, `sort*`, `uniq*`, `awk*`, `sed*`, `dotnet*` (substitui `dotnet test*`) e filtros PowerShell `Select-Object*`, `Where-Object*`, `Select-String*`, `Measure-Object*`, `Sort-Object*`, `Group-Object*`, `Out-String*`, `Format-Table*`. Prompts atualizados (pipes/`&&` permitidos desde que cada segmento seja read-only).
- **Motivo**: falha reportada no modo Review — "O pipe não é permitido. Vou usar rg puro."

---

## [v1.1.45] - 2026-09-03

### 🐛 Fix: agente `review` anulado por `review.md` stale + seeds de memória sincronizados

- **Fixed**: `~/.config/opencode/agents/review.md` (criado em 2026-08-24, pré-v1.1.39) **sobrescrevia** a definição JSON do agente `review` — `bash: deny` total anulava o bash granular do v1.1.44 (validado via `opencode debug config`). Correções:
  - Prompt do `review` no `opencode.json`/`opencode.linux.json` enriquecido com a metodologia que vivia no `.md` (severidades BLOCKER/MAJOR/MINOR/NIT, formato de achado, VERDICT, lente de segurança obrigatória, YAGNI check, sem linguagem performativa) — nada se perde com a remoção do arquivo.
  - `CleanupItem` ganhou `recursive` (`models.go` + `provision_shell.go` com `os.RemoveAll`) e `manifests/shell.yaml` passou a remover `~/.config/opencode/agents` inteiro no provisioning (fonte única de agentes = `opencode.json`).
- **Changed**: seeds de memória (`configs/memory/lessons.md`, `patterns.md`) sincronizados com a memória global — 7 lições novas (09-02: sudo no MCP ssh-manager, heredoc PHP, timeout não mata script; 09-03: mode built-in primary, defaults permissivos, refs superpowers, `.md` sobrescreve JSON) + pattern de agente read-only; entrada do `review` atualizada (agora em `opencode.json`, sem `agents/*.md`).
- **Motivo**: questionamento do usuário sobre utilidade das memórias globais para o projeto revelou o seed defasado e o `review.md` stale conflitante.

---

## [v1.1.44] - 2026-09-03

### ⚡ Agentes `plan` e `review`: bash read-only granular + escrita de planos

- **Changed**: `configs/opencode.json` e `configs/opencode.linux.json` — agentes `plan` e `review`:
  - `plan` agora `mode: all` (primary via Tab E subagent dispatchável via task tool — antes era primary-only por herdar o built-in).
  - `bash` trocado de `deny` total para granular read-only: `git log/status/diff/show`, `rg`, `go test/vet`, `pytest`, `npm test`, `dotnet test`, `cargo test` liberados; resto negado (`"*": "deny"`).
  - `plan`: `edit` liberado apenas em `docs/superpowers/plans/**` (salvar o plano); `review`: `edit` segue negado.
  - `task` restrito a `explore`; `todowrite` e `skill` liberados; `temperature: 0.1`; `steps: 25`.
  - Prompts: carregam `agent-memory` e (plan) `writing-plans`; instruem uso de context7/webfetch; wording corrigido (permission error, não "tool inválida").
- **Changed**: `configs/skills/writing-plans/SKILL.md` — removidas referências a skills inexistentes do pacote superpowers (`subagent-driven-development`, `executing-plans`, `superpowers:using-git-worktrees`); handoff adaptado ao fluxo local (task tool com subagent `general` por tarefa ou execução inline com checkpoints).
- **Changed**: `configs/AGENTS.md` — documentados os 3 agentes customizados (review/plan/goal).
- **Motivo**: falhas no agente `plan` — bash negado impedia coleta de evidências (estado do repo, baseline de testes), edit negado impedia salvar o plano, e o handoff da skill apontava para skills não instaladas. Fontes: docs oficiais opencode (agents/permissions/tools/mcp-servers) + obra/superpowers.

---

## [v1.1.43] - 2026-08-29

### 🔧 MCP (playwright, chrome-devtools): bunx + versão pinada

- **Changed**: comandos dos MCPs locais trocados de `npx -y @latest` para `bunx <pkg>@<versão>` (`@playwright/mcp@0.0.79`, `chrome-devtools-mcp@1.8.0`).
- **Motivo**: (1) `@latest` re-resolve o pacote a cada spawn (start lento/instável); (2) npx roda em processo `node` — se o agente der `Stop-Process node` (ex.: liberar porta), os MCPs caem no meio da sessão e o opencode **não reconecta** (status `failed`, tools somem do toolset); (3) bunx roda em `bun.exe` — sobrevive a kill de node e sobe mais rápido. Validado com handshake MCP (initialize + tools/list) sob bun: 24 tools (playwright), 29 tools (chrome-devtools).

---

## [v1.1.42] - 2026-08-29

### 🐛 Fix: 20 skills invisíveis para o opencode (frontmatter YAML inválido)

- **Fixed**: 20 skills (`agent-memory`, `git-workflow`, `database-ops`, `docker`, `windows-admin`, `vps-provisioning`, etc.) tinham `description` como scalar pleno com `: ` (ex.: `Triggers: git, ...`) — YAML interpreta `: ` como separador de mapping → erro de parse → o opencode **descarta a skill silenciosamente**. Todas convertidas para block scalar (`description: >-`), texto preservado.
- **Impacto**: `agent-memory` (obrigatória pelo AGENTS.md) e outras nunca carregavam; agora as 73 skills são descobertas. Requer reiniciar o opencode.

---

## [v1.1.41] - 2026-08-29

### 🐛 Fix: Windows Terminal fechando instantaneamente (commandline UTF-8)

- **Fixed**: o `commandline` do perfil PowerShell no Windows Terminal (`pwsh -Command "chcp 65001 > $null; $env:PATH = $env:PATH"`) executava o comando e saía sem `-NoExit`, fechando a aba/janela na hora. Removido de `configs/terminal-settings.json` — o encoding UTF-8 já é garantido pelo profile PowerShell (`[Console]::OutputEncoding/InputEncoding = UTF8` + `chcp 65001`), única camada necessária no launch.
- **Nota**: a validação do v1.1.40 (doctor 181/181) não cobriu a abertura real de um novo terminal via Windows Terminal — o profile é carregado só após o launch, e o `pwsh -Command` sem `-NoExit` encerra o processo antes disso.

---

## [v1.1.40] - 2026-08-29

### 🌐 Console UTF-8: correção do encoding Unicode (U+FFFD) no Windows

- **Fixed**: Console Windows com code page OEM 850 renderizava caracteres Unicode (🚀 ✔ ✘ ⚠ 🎉 e glyphs Nerd Font) como `�` (U+FFFD) — corrigido em 3 camadas:
  - Profile PowerShell (`configs/Microsoft.PowerShell_profile.ps1`) agora define `[Console]::OutputEncoding/InputEncoding = UTF8` + `chcp 65001` no início.
  - Windows Terminal (`configs/terminal-settings.json`): perfil PowerShell com `commandline: pwsh -Command "chcp 65001 > $null; $env:PATH = $env:PATH"`.
  - Bootstrap Windows (`bootstrap.ps1`) força UTF-8 antes do banner.
- **Added**: `envctl doctor` ganhou o check 12.6 *Console Code Page* — alerta WARN se `chcp != 65001` (com fix hint: reiniciar o Windows Terminal / `envctl run shell`).
- **Validado**: `doctor` 181/181, 0 WARN, 0 ERRO com o profile ativo (antes: 1 WARN Code Page 850).

---

## [v1.1.39] - 2026-08-28

### 🤖 Agentes OpenCode: review read-only sem erros de tool + modo goal (YOLO)

- **Fixed**: Agente `review` e `plan` agora bloqueiam `bash`/`edit` via `permission` (deny) em vez de remoção do toolset — modelos menores paravam de gerar erros "unavailable tool" e recebem negação limpa que sabem interpretar.
- **Added**: Agente primário `goal` (modo autônomo YOLO) — executa spec/objetivo até a conclusão sem pedir permissão, rastreia via goal tools (set_goal/create_goal/update_goal/get_goal), verifica com evidências antes de concluir (ponytail + verification-before-completion + agent-memory).
- **Changed**: `configs/opencode.json` e `configs/opencode.linux.json` ganharam seção `agent` (review, plan, goal) — distribuída a todas as VPSs via provisioning.

---

## [v1.1.38] - 2026-08-28

### 🆕 Day-0: provisionamento de VPS fresca (validado em zscanchatbot)

- **Fixed**: `apt-get update` roda antes do primeiro `apt-get install` (uma vez por processo) — VPS novas têm listas apt vazias e todo install falhava com `Unable to locate package` (`internal/infra/apt/apt_manager.go`).
- **Fixed**: No Linux, o passo *bootstrap* (Volta/Node/OpenCode/Go/Rust) roda ANTES de *packages* — pacotes gerenciados via Volta eram pulados como "manager not available" em VPS fresca (`internal/ui/cli/run.go`).
- **Fixed**: Bootstrap instala `fd-find` via apt (fallback) quando ausente, para o symlink `fd` convergir mesmo com o bootstrap antes do passo apt (`internal/usecase/provision_bootstrap.go`).
- **Fixed**: Managers de toolchain (volta, npm, dotnet, go, rustup) resolvem binários no PATH de toolchain (`~/.volta/bin`, `~/.local/bin`, `~/.cargo/bin`, `/usr/local/go/bin`, `~/go/bin`) — elimina falsos positivos do `doctor` em shells não-login (ssh/systemd) (`internal/infra/toolchain/*`).
- **Validado**: VPS nova `zscanchatbot` (AWS Ubuntu) — bootstrap → `run all` → `doctor` = **167/167, 0 WARN, 0 ERRO** (antes: 26 WARN).

---

## [v1.1.0] - 2026-08-28

### 🤖 Integração envctl ↔ OpenCode (controle autônomo de VPS/VM)

- **Added**: Seção `VPS Infrastructure (envctl)` no AGENTS.md global — provisioner, bootstrap de 1 linha, comandos, inventário via `ssh-manager server list`, regra "NOVAS VM/VPS — SEMPRE usar envctl" (nunca configurar VPS manualmente).
- **Added**: Skill `vps-provisioning` (workflow Day-0/Day-2 de provisionamento remoto idempotente) — catálogo de skills 72→73.
- **Added**: Protocolo "Limites Free & Fallback de Token" na skill `vps-agent-dispatch` — limite Free estourado na VPS → perguntar TOKEN ao usuário; recusou → agente executa os comandos via SSH.
- **Added**: Passo 4 no cadastro de VPS da skill `ssh-vps` — provisionar a VPS com envctl logo após o registro (VPS vira agente OpenCode orquestrável).
- **Added**: Seção `Provisioning (envctl)` no `AGENTS.linux.md` (auto-manutenção nas VPSs provisionadas) e referência `envctl` no `opencode.json`.
- **Added**: Seção "Workflow Inteligente Multi-VPS (OpenCode)" no README.
- **Fixed**: Contador de progresso do `envctl run all` no Windows mostrava "6/5" — total agora é incondicional (6 seções).
- **Changed**: Documentação alinhada ao estado real — contagem de skills 59→73, LSPs 16→18, remoção de referências a `tui.json` (arquivo removido do provisioning).
- **Changed**: Versionamento de release promovido de `v1.0.<n>` para `v1.1.<n>`.

---

## [v1.0.33] - 2026-08-27

### 🔐 Segredos e PII fora do versionamento

- **Fixed**: `CONTEXT7_API_KEY` removida dos configs versionados — agora referenciada via `{file:~/.config/opencode/secrets/context7.key}` (variável de arquivo do opencode); chave antiga deve ser rotacionada no dashboard do Context7 (esteve no histórico do repo).
- **Fixed**: MCP `docker-hub` com caminho absoluto do usuário removido do config versionado.
- **Fixed**: Perfil PowerShell aponta para o tema Oh-My-Posh provisionado (`~/.poshthemes/`) via `$HOME` em vez de caminho absoluto com username.
- **Fixed**: Fixture de teste de higiene temp sem username real.

### 🛡️ Revisão multiplataforma: doctor 100% + hardening de provisionamento Linux

- **Fixed**: `$HOME/go/bin` incluído no PATH do toolchain Linux (`linuxToolchainEnv`/`ensureProcessToolchainPath`) — `go install` (ex.: `gopls`) agora resolve em processo, sem depender de novo shell.
- **Fixed**: Instalação do Go SDK remove `/usr/local/go` antes de extrair (guia oficial — evita stdlib órfã corrompendo builds).
- **Fixed**: Diretórios na raiz do Linux (ex.: `/temp`) criados via `sudo` com sticky `1777` em vez de falhar com `permission denied`.
- **Fixed**: Leitura de env vars POSIX prioriza rc files (fonte de verdade literal `$HOME`) sobre o processo (valor expandido pelo shell) — elimina WARN falso de `NODE_PATH` e torna `run shell` verdadeiramente idempotente.
- **Fixed**: `csharp`/`csharp-ls` restritos a Windows (dotnet-tool não provisionado no Linux).
- **Added**: LSP `toml` (Taplo via `@taplo/cli`) no `manifests/lsp.yaml` — era configurado no opencode.json mas nunca provisionado/auditado.
- **Added**: Auditoria do `doctor` para `go`, `rustup`, `cargo` e `rust-analyzer` (seção Linux Bootstrap).
- **Changed**: Hint de sudo NOPASSWD usa o usuário real (`$USER`) em vez de hardcoded `ubuntu`.
- **Resultado**: `envctl doctor` = **166/166 (Linux VM)** e **179/179 (Windows)** — 0 WARN, 0 ERRO; idempotência validada (2ª execução sem reinstalações).

---

## [v1.0.23] - 2026-08-26

### 🛡️ Otimização de Contexto e Conformidade de Skills (Context7 Analysis)

- **Changed**: Otimização de contexto via `permission.skill` com `firecrawl-*: deny` no `opencode.json` e `opencode.linux.json` — reduz ~2.5k tokens de listagem de descrições por prompt mantendo ferramentas disponíveis via CLI e AGENTS.md.
- **Added**: Metadados de portabilidade `license: MIT` e `compatibility: opencode` no frontmatter de todas as 12 skills nativas do `envctl`.
- **Fixed**: `go.mod` sanitizado via `go mod tidy` — `pterm`, `cobra` e `yaml.v3` devidamente promovidos a dependências diretas.

---

## [v1.0.22] - 2026-08-26

### 🧠 Pipeline Memória → Skill (autônomo) + 11 Skills Promovidas + Arsenal de Agentes

- **Added**: Skill `memory-promotion` — classificação obrigatória de memórias (processo reutilizável → skill; lição/preferência → memória), criação de `SKILL.md` no local certo, **remoção da entrada da memória após promoção** (sem redundância), registro via `envctl snapshot`.
- **Added**: Parâmetro OBRIGATÓRIO `Skill Promotion` no `AGENTS.md` global — classificar a cada gravação de memória; skills globais novas sem dados pessoais são implementadas no envctl.
- **Added**: 11 skills promovidas da memória global: `phone-e164-normalization`, `bulk-postgres-import`, `parallel-agent-orchestration`, `web-dashboard-automation`, `docker-build-local-vps-deploy`, `nextjs-standalone-deploy`, `docker-desktop-wsl-restart`, `jwt-hs256-node`, `simple-feature-flag`, `playwright-prod-regression`, `lsp-smoke-test` (72 skills totais).
- **Added**: Memória global (sem PII — auditada) versionada como templates seed `configs/memory/*.md` com novo campo `ConfigFile.SeedIfMissing` — máquinas novas nascem com a baseline; adições locais nunca sobrescritas nem reverse-sync.
- **Added**: Arsenal global de agentes (complemento do v1.0.21): `jq`, `dust`, `hyperfine`, `shellcheck` (winget), `pyyaml`, `requests`, `openpyxl`, `beautifulsoup4` (pip), `axios`, `cheerio`, `papaparse` (node via NODE_PATH); comando `envctl run pip`; reinstalação automática de deps do `~/package.json` por mtime.

---

## [v1.0.21] - 2026-08-26

### ⚡ Overhaul de Performance do OpenCode + Stack PWSH/WSL + Arsenal Global de Agentes

- **Removed**: MSYS2 completamente do ambiente Windows (manifestos, configs, `PacmanManager`, comando `run pacman`, terminal-settings, docs, skills, CHANGELOG) — stack padronizada: **PowerShell 7 (primário) + WSL Ubuntu (secundário)**.
- **Changed**: Config do OpenCode unificada em `opencode.json` (fonte única JSON) — merge de plugins/LSPs/MCPs/instructions; `shell: "pwsh"` (resolução via PATH, suporta MSI e Store); `opencode.jsonc` e `tui.json` (plugin TUI não-funcional) removidos com auto-cleanup no provisioning.
- **Changed**: DCP configurado para compressão auto **85% max / 75% min**.
- **Removed**: Plugins sem função comprovada — `opencode-visual-cache` (TUI cosmético), `@vymalo/opencode-models-info` (inerte: nenhum provider com `modelsInfoUrl`), `opencode-thinking-fix` (no-op: 300+ inspects com `isReasoningModel:false`). Restam 3: dcp, ponytail, goal-plugin (verificados funcionais).
- **Fixed**: Duplicidade de skills — `~/.agents/skills` removido (eram symlinks pendentes após deleção), fonte única `~/.config/opencode/skills`.
- **Added**: `envctl run cleanup` (configs legados, tool-output >10MB, scratch `C:\temp`/`/temp` >24h) + auditoria no `doctor` (DB, tool-output, legacy config, TempFolder `ENVCTL_TEMP`, WSL Ubuntu).
- **Added**: Pasta de scratch padronizada para agentes LLM — `C:\temp` (Windows) / `/temp` (Linux), env var `ENVCTL_TEMP`; `pw-screenshot` salva lá por padrão.
- **Added**: Arsenal global de agentes — `bun` (winget), `jq`, `dust`, `hyperfine`, `shellcheck`; pip global `pyyaml`, `requests`, `openpyxl`, `beautifulsoup4`; node `axios`, `cheerio`, `papaparse`; comando `envctl run pip`; reinstalação automática de deps do `~/package.json` por mtime.

---

## [v1.0.19] - 2026-08-21

### 🔒 Segurança: PII removida de skills + memórias individuais por máquina

- **Fixed**: Removida tabela de servidores (IPs, usuários, caminhos de chaves) e exemplos com IP real da skill `ssh-vps` — dados reais agora ficam APENAS em `~/.config/opencode/extras/ssh_servers.md` (inventário local por máquina, nunca versionado). A skill consulta dinamicamente (`ssh-manager server list` / MCP `ssh_list_servers`).
- **Changed**: Memórias globais do agente (`~/.config/opencode/memory/`) deixam de ser provisionadas via `manifests/shell.yaml` e não são mais reverse-syncadas no `envctl snapshot` — são individuais por PC/VPS (exclusão defensiva para `memory/` e `extras/` no `snapshot_sync.go`).
- **Added**: Diretório `~/.config/opencode/extras` no manifest (extras locais por máquina, ex: `ssh_servers.md`).
- **Changed**: Reforço do uso ativo da skill `agent-memory` no `AGENTS.md` (Windows/Linux) — LOAD obrigatório no início de toda tarefa para todos os agentes/subagentes; SAVE imediato ao aprender.
- **Removed**: `configs/memory/*.md` (templates de memória global) do repositório.

---

## [v1.0.18] - 2026-08-20

### 🧹 Higiene de Temp & Scratch (Windows/Linux)

- **Added**: Regra obrigatória de higiene de temp no `AGENTS.md` (Windows e Linux) — todo scratch/download/build/cópia de banco criado em `/tmp` deve ser removido antes do fim da sessão, com comando de limpeza documentado e recomendação de subdir dedicado por sessão.
- **Added**: Novo `TempHygieneUseCase` (`internal/usecase/temp_hygiene.go`) — auditoria do diretório temp (`C:\temp` no Windows, `/tmp` no Linux) e poda de artefatos obsoletos: extrações de módulos nativos do runtime Bun (`.bdef*.dll`/`.feef*.node`), `node-compile-cache`, `tsx-*`, scratch de sessões de agentes (`opencode/` com idade > 6h), downloads de ferramentas (`zscan-*`, `Meslo.zip`), caches regeneráveis (WinGet/NuGet/MSBuild/VS Code), logs de instaladores e arquivos soltos de sessões. Arquivos travados por processos em execução são pulados com aviso.
- **Added**: `envctl doctor` ganhou a checagem `TempHygiene` no relatório e `envctl doctor --fix` uma 6ª etapa de limpeza automática de temp (com resumo de artefatos removidos/liberados/pulados).
- **Fixed**: Alinhamento `gofmt` em `models.go`, `manifest_repo.go`, `env_manager.go` e `root.go` (pré-existente).

---

## [v1.0.17] - 2026-08-20

### 🐛 Correção de Bug
- **Fixed**: Comando `version` exibia versão hardcoded `v1.0.0` (em `internal/ui/cli/root.go`). O `-ldflags "-X main.Version=$VERSION"` apontava para uma variável que não existia, fazendo todos os releases reportarem `v1.0.0`.
- **Changed**: `main.Version` agora é uma variável injetável em `cmd/envctl/main.go` (default `dev`) e propagada ao CLI via `InitApp(embeddedFS, version)`; o comando `version` imprime a versão real do build. Validado: `-X main.Version=v1.0.16` → `envctl v1.0.16`; build sem ldflags → `envctl dev`.

---

## [v1.0.16] - 2026-08-20

### 🐛 Correções de Bugs (Auditoria Profunda do Codebase)
- **Fixed**: `AGENTS.md` global passou a ser implantado em `~/.config/opencode/AGENTS.md` (antes `~/AGENTS.md`, caminho que o opencode nunca lê); regra **Zero Tolerância** promovida para o global + checagem explícita no `doctor`.
- **Fixed**: Seção `directories:` do `shell.yaml` agora é funcional (`LoadDirectories`) — pastas `~/.ssh/sockets`, `~/.local/bin`, `~/.poshthemes` passaram a ser provisionadas; paths `C:/projetos/*` corrigidos.
- **Fixed**: Filtros `os:` em `shell.yaml` (env vars/config files/dirs), `git.yaml` (`core.fscache`/`core.longpaths` → windows), `lsp.yaml` (powershell/gopls/rust/csharp → windows) e `packages.yaml` (~35 pacotes winget/volta/dotnet-tool → windows) — elimina falsos warnings no Linux.
- **Fixed**: `doctor` git worktree não gera mais falso warning fora de repositório (`rev-parse --is-inside-work-tree`).
- **Fixed**: Variáveis de ambiente agora persistem no Linux (`~/.profile`/`~/.bashrc`) + escape de aspas em comandos PowerShell.
- **Fixed**: `GoManager.IsInstalled` usa `exec.LookPath` no POSIX (não `where.exe`); `NpmManager.ListInstalled` lista pacotes reais; `VoltaManager.IsInstalled` match exato por token.
- **Fixed**: Snapshot preserva metadados — `os:` do `git.yaml`, e merge das skills (target_dir/os/enabled/files/description); não exporta `~/.ssh/config`; guarda "nothing to commit".
- **Fixed**: Panic por `nil` em `tweaks_manager` (`cmd.ProcessState.ExitCode()`); backup/perms honram `StrictACL` (0600 + ACL); `%VAR%` indefinida mantém literal; `file_logger` reporta `GOOS/GOARCH` reais.

### 🧱 Replicação Cross-Platform nas VPS Ubuntu (validação em produção)
- **Added**: Novo `ProvisionBootstrapUseCase` (`envctl run bootstrap`) — instala Volta + Node 24 LTS + pnpm, OpenCode CLI (npm com fallback curl), `gh`, `delta`, `yq`, `uv`, `ruff`, `oh-my-posh`, `fd` (symlink `fdfind`), `pylsp` (via uv, contornando PEP 668), `firecrawl-cli` e `stylelint`; integração do Volta no PATH de shells de login.
- **Added**: Configs Linux dedicados — `configs/opencode.linux.jsonc` (sem shell/MCPs Windows), `configs/AGENTS.linux.md`, `configs/ssh-config.linux`; entradas condicionais por OS no `shell.yaml`.
- **Added**: `apt_manager` com `sudo -n` quando não-root; `playwright install-deps chromium` no Linux; seção 12 do `doctor` (toolchain Linux) + resolução de PATH de toolchain nos LSPs.
- **Changed**: `packages.yaml` ganhou `sshpass` (apt) e `user-package.json`/`.skill-lock.json` normalizados.
- **Validado**: ambiente opencode global replicado e verificado na VPS `<SERVER>` (doctor 124/124 no Linux).

### ⚙️ DCP — Limites Adaptativos
- **Changed**: `dcp.jsonc` usa limites percentuais `"90%"/"80%"` da janela do modelo (adaptativo a modelos de contexto grande, ex. 1M) em vez de valores fixos.

### 🧠 Nova Skill `agent-memory` (Memória de Lições & Padrões)
- **Added**: Skill `agent-memory` com fluxo LOAD → ACT → SAVE → REFLECT — o agente lê a memória antes de cada tarefa e grava lições/patterns ao aprender ou ser corrigido (estilo "Taste" do Command Code).
- **Added**: Arquivos de memória globais (`~/.config/opencode/memory/{lessons,patterns}.md`) e por projeto (`.opencode/memory/*.md`, versionáveis em PR) + regra obrigatória de leitura no `AGENTS.md` (Windows/Linux).

### 🔌 Skills & Integrações
- **Added**: Regra de ativação do MCP `ssh-manager` na skill `ssh-vps` — o agente pede ao usuário ativar via `/mcp` ou `Ctrl+P` (hot-reload) quando perceber que é ideal.
- **Fixed**: Skill `vps-agent-dispatch` usa o pacote npm correto `opencode-ai` (era `@opencode-ai/cli`).

---

## [v1.0.13] - 2026-08-18

### 📚 Documentação & Guias Multi-OS
- **Added**: Suíte completa de documentação modular sob `docs/`:
  - `docs/architecture.md`: Clean Architecture, camadas internas, abstração de I/O e binário standalone (`//go:embed`).
  - `docs/manifests.md`: Especificação declarativa dos arquivos YAML (`packages.yaml`, `shell.yaml`, `git.yaml`, `lsp.yaml`, `windows.yaml`).
  - `docs/skills.md`: Catálogo das 59 skills de IA, orquestração remota (`vps-agent-dispatch`) e automação Playwright.
  - `docs/doctor-and-idempotency.md`: 160+ checagens diagnósticas, flag `--fix`, backups atômicos (`.bak.timestamp`) e trilha de auditoria.
  - `docs/guides/windows.md`: Guia de provisionamento para Windows 11 PRO / Server.
  - `docs/guides/linux.md`: Guia de provisionamento para Ubuntu / Debian / VPS (AWS & Oracle).
  - `docs/guides/macos.md`: Guia de provisionamento para macOS Apple Silicon e Intel.
- **Changed**: `README.md` reescrito para ser enxuto, moderno, direto ao ponto, com quickstart de 1 linha e links diretos para a documentação técnica.

---

## [v1.0.12] - 2026-08-18

### 🌍 Expansão Cross-Platform & Orquestração de Subagentes
- **Added**: Renomeação do projeto de `win11-new` para `envctl` (`github.com/eajdias/envctl`).
- **Added**: `AptPackageManager` (`internal/infra/apt/`) com suporte a instalações não-interativas no Debian/Ubuntu Linux.
- **Added**: `bootstrap.sh` para instalação de 1 linha em sistemas Unix/Linux/macOS.
- **Added**: `vps-agent-dispatch` Agent Skill para orquestração de subagentes remotos via SSH, executando tarefas pesadas em servidores VPS (AWS/Oracle) e retornando sumários cristalizados.
- **Added**: Matrix multiplataforma no GitHub Actions (`.github/workflows/ci.yml` e `.github/workflows/release.yml`) compilando binários para Windows (amd64/arm64), Linux (amd64/arm64) e macOS (amd64/arm64).
- **Added**: ADR `0001-cross-platform-architecture.md` documentando a arquitetura multiplataforma.
- **Fixed**: Guards condicionais em `tweaks_manager.go` e `tweaks_manager_test.go` para evitar chamadas ao PowerShell no Linux durante testes de CI.
- **Fixed**: Padrões ancorados no `.gitignore` para não colidir com `cmd/envctl/main.go` ou `configs/bin/`.

---

## [v1.0.11] - 2026-08-18

### 🛠️ Auto-Remediação do Doctor & Ferramentas de Build
- **Added**: Flag `--fix` no comando `envctl doctor` para auto-remediação automática de qualquer inconsistência detectada nos 160+ pontos de checagem.
- **Added**: `Makefile` e `Taskfile.yml` com alvos padronizados (`build`, `test`, `doctor`, `doctor-fix`, `snapshot`, `install`).
- **Added**: Suporte a autocompletar shell gerado pelo Cobra (`envctl completion [bash|zsh|fish|powershell]`).

---

## [v1.0.10] - 2026-08-18

### 🎭 Utilitários Playwright & Resolução de Módulos
- **Added**: Variável `NODE_PATH` apontando para `%USERPROFILE%\node_modules` para garantir resolução global de módulos Node no Windows.
- **Added**: `configs/bin/pw-screenshot` e `configs/bin/pw-screenshot.cmd` para captura instantânea de telas headless em alta resolução.
- **Added**: `configs/bin/pw-eval` e `configs/bin/pw-eval.cmd` para avaliação rápida de DOM e scripts via Playwright Node.js API em < 1s.
- **Added**: Aliases de `git worktree` (`gwc`, `gwl`, `gwr`) e auditoria de integridade de worktrees no `doctor`.
- **Added**: Template robusto de `~/.ssh/config` com multiplexação de sockets (`ControlMaster auto`, `ControlPath ~/.ssh/sockets/%r@%h:%p`) e keepalive.

---

## [v1.0.7] - [v1.0.9] - 2026-08-18

### 🌐 Playwright Node API Migration
- **Changed**: Substituição da CLI instável `@playwright/cli` pela arquitetura estável Node.js API (`const { chromium } = require('playwright')`).
- **Added**: Resolução dinâmica de `NODE_PATH` no perfil do PowerShell e no shell WSL Ubuntu (`cygpath -m`).
- **Added**: `configs/user-package.json` gerenciando a dependência do `playwright` na raiz do usuário (`~`).
- **Added**: Aliases Docker preservando volumes e caminhos de containers sem conversão de caminhos POSIX.

---

## [v1.0.4] - [v1.0.6] - 2026-08-18

### 🪟 Windows 11 PRO Registry Tweaks & LSPs Nativos
- **Added**: `WindowsTweaksManager` (`internal/infra/windows/`) gerenciando Win32 Long Paths (`LongPathsEnabled = 1`), Developer Mode (`AllowDevelopmentWithoutDevLicense = 1`), Explorer show extensions (`HideFileExt = 0`), Explorer show hidden files (`Hidden = 1`) e Dark Theme.
- **Added**: Instalação e verificação automática da fonte `MesloLGM Nerd Font`.
- **Added**: `GoManager` (`go install ...@latest`) e `RustupManager` (`rustup component add ...`) gerenciando `gopls` e `rust-analyzer`.
- **Added**: `csharp-ls` via `.NET global tools` e `marksman` via Winget.
- **Added**: Templates de configuração de Terminal (`terminal-settings.json`), perfil do PowerShell (`Microsoft.PowerShell_profile.ps1`) com Oh-My-Posh e VSCode User Settings.

---

## [v1.0.1] - [v1.0.3] - 2026-08-18

### 📜 Logging Persistente & Gerenciador Volta
- **Added**: `FileLogger` (`internal/infra/logger/`) gravando sessões estruturadas em `~/.envctl/logs/envctl-YYYYMMDD-HHMMSS.log` com sanitização de null bytes de consoles UTF-16.
- **Added**: `VoltaPackageManager` (`internal/infra/toolchain/`) para gerenciamento declarativo de Node.js LTS e CLIs globais (`firecrawl-cli`, `pnpm`, `stylelint`, `sqllens-language-server`).
- **Added**: Expansão de `manifests/packages.yaml` incluindo ferramentas de produtividade (VSCode, Windows Terminal, Oh-My-Posh, Termius, WinSCP, 7-Zip, Everything, Brave Nightly, GitHub Desktop, WSL).

---

## [v1.0.0] - 2026-08-18

### 🚀 Lançamento Inicial (Protótipo win11-new)
- **Added**: Arquitetura base em Go (Clean Architecture) com camadas `domain`, `usecase`, `infra` e `ui`.
- **Added**: Binário 100% standalone via `//go:embed` embutindo manifestos declarativos YAML e templates de configuração.
- **Added**: Gerenciadores de infraestrutura para `Winget`, `Dotnet Tool`, `Git` e `FileSystem`.
- **Added**: Backup atômico com timestamp (`.bak.YYYYMMDD-HHMMSS`) para alterações em arquivos de configuração existentes.
- **Added**: Catálogo inicial de 57 skills de agentes de IA para o OpenCode.
- **Added**: Comandos CLI Cobra com interface ANSI via PTerm (`run`, `doctor`, `snapshot`, `version`).
