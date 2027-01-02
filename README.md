# envctl

> **Cross-Platform Environment Provisioner & Autonomous State Replicator**  
> Provisionador determinístico, idempotente e auditável em **Go** para replicação 1:1 de ambientes de desenvolvimento e servidores.

O projeto evoluiu de um script inicial de prototipagem focado exclusivamente em Windows 11 (`win11-new`) para um **ecossistema de provisionamento declarativo e orquestrador de subagentes autônomos multiplataforma em Go (`envctl`)**, cobrindo estações de trabalho e servidores remotos (Windows 11 PRO e Ubuntu / Debian Linux na AWS e Oracle Cloud).  Ele transforma qualquer VPS remota em um trabalhador autônomo de IA, com OpenCode e as mesmas skills do ambiente local.

---

## ⚡ Início Rápido (Comando de 1 Linha)

### 🪟 Windows 11 (PowerShell)
```powershell
irm https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.ps1 | iex
```

> **Rodando a partir de um checkout do repo?** Rebuild antes do `run all`, porque os
> templates são embutidos no binário (`//go:embed`):
> `go build -ldflags "-X main.Version=$(git describe --tags --always)" -o envctl.exe ./cmd/envctl`
> — o `doctor` acusa binário defasado como "Binary freshness".

### 🐧 Linux (Ubuntu / Debian / Servidores VPS)
```bash
curl -fsSL https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.sh | bash
```

> **Day-0 é somente leitura.** O one-liner instala o `envctl`, roda a auditoria
> (`doctor --diff`, sem alterar o SO), salva o resultado em `~/.envctl/audits/`
> (último snapshot consultável por `envctl doctor --last`) e, em desktop com
> ambiente gráfico, abre a UI já em modo inspeção. **Nada é provisionado
> automaticamente** — para aplicar use a própria UI (check-mode + undo) ou
> `envctl run windows` / `envctl run all` explícitos. Em servidor/SSH o
> bootstrap permanece headless; `-NoUI`/`--no-ui`, `-UINoOpen`/`--ui-no-open`
> ajustam a UI. Clone direto com Go também funciona sem instalar nada extra:
> `git clone --depth 1 https://github.com/eajdias/envctl.git && cd envctl && go run ./cmd/envctl doctor --ui`.
>
> **Debloat & otimizações na UI:** a aba **debloat & otimizações** detecta o OS
> e lista só as opções aplicáveis — Windows: debloat nativo, tweaks e o extra
> **Chris Titus Tech WinUtil** (preset Standard, MIT —
> [ChrisTitusTech/winutil](https://github.com/ChrisTitusTech/winutil)); Linux:
> perfil de performance e, em Ubuntu/Debian, remoção opt-in de pacotes; todos:
> limpeza. Nada executa sem confirmação de check-mode.


---

## 🎯 O que o `envctl` Configura Automaticamente?

- **Shell & Utilitários de Alta Performance**: PowerShell 7 (primário) + WSL Ubuntu (secundário) com `ripgrep`, `fd`, `fzf`, `bat`, `delta`, `tree`, `yq`, `jq`, `rsync`.
- **Toolchains Completas**: Node.js latest (via winget no Windows — globals npm em `%APPDATA%\npm`; mise só por projeto), Python latest (`uv` + `ruff`), Go (`golangci-lint` incluso), Docker CLI, Cursor IDE (Arch/CachyOS via paru; removido do Windows em 2027-01-01).
- **Ecossistema OpenCode com 10 Skills**: `opencode.json`, plugins e **10 skills curadas** — só entra no catálogo o que o modelo não faria sozinho; o conhecimento por stack/tool fica em `code-playbooks/references/`.
- **Automação Web**: `pw` (wrapper versionado de `playwright-cli`, via npm) para automação determinística e token-efficient no shell, sem travar o agente, com Chromium próprio do Playwright em `ms-playwright`. No perfil `run vps` o Chromium é instalado com `playwright-cli install-browser chromium --with-deps` (inclui as bibliotecas de sistema; Ubuntu Server mínimo não abre o browser sem elas) e o `pw` no Linux/macOS repassa o output real do `playwright-cli` (o workaround detached+poll é só no Windows). Navegação/interação pontual usa as ferramentas nativas do OpenCode (o MCP `chrome-devtools` e o Chrome do sistema não são mais provisionados).
- **Temp Hygiene & Cleanup Subsystem**: Gerenciamento de diretórios temporários (`C:\temp`, `/temp`), rotação de logs e limpeza de cache/DB/tool-output do OpenCode via `envctl run cleanup`.
- **CI como gate**: não há verificador local universal — rode os comandos do próprio projeto (`build/vet/test`, script `lint` declarado) e deixe o CI ser a autoridade. Nada é plugado em hooks globais (eles interferiam nos hooks dos outros repositórios). Veja [docs/verification.md](docs/verification.md).
- **Worktree por padrão**: worktrees em `.worktrees/<type>-<slug>` e `doctor` reportando `prunable`/`locked`.

---

## 🤖 Workflow Inteligente Multi-VPS (OpenCode)

O envctl transforma o OpenCode local num **orquestrador de frotas**: cada VPS/VM nova vira um agente autônomo, sem configuração manual.

**Fluxo completo (o agente LLM local já sabe fazer):**

1. **Instalação no Windows (recomendado):** `irm https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.ps1 | iex` (instala + auditoria read-only com snapshot + UI no desktop) → para aplicar, `envctl run windows` (ou `run all`, que detecta o OS) ou pela UI → `envctl doctor` / `doctor --last`.
2. **Adicionar VPS/VM nova:** peça ao agente para cadastrar a conexão SSH — ele registra seguindo os padrões (ssh-manager + inventário local `~/.config/opencode/extras/ssh_servers.md`, referência `code-playbooks/references/infra.md`) e **roda o envctl na VPS** (`curl -fsSL .../bootstrap.sh | bash` → `envctl run vps`).
3. **Desktop CachyOS:** `envctl run cachyos` (ou `run all`, que detecta o OS) — perfil completo com gaming + performance.
4. **Controle:** a VPS passa a ter o próprio OpenCode (plano **Free**) + as mesmas skills; tarefas pesadas podem ser despachadas do local por SSH, mantendo o contexto local enxuto.
5. **Limite Free estourado na VPS:** o orquestrador **PERGUNTA** se você quer registrar um TOKEN (`opencode auth login` na VPS). **Se você não quiser, ele executa os comandos por conta própria via SSH** — a orquestração nunca fica bloqueada.

---

## 💻 Comandos Principais

```bash
# Perfis completos por máquina (Day-0) — `run all` detecta o OS e despacha
envctl run all          # windows | vps | cachyos, conforme o host
envctl run windows      # Workstation Windows 11: tweaks + debloat + tudo
envctl run vps          # Servidor Ubuntu/Debian: apt + performance + tudo
envctl run cachyos      # Desktop CachyOS: pacman/paru + gaming + performance + tudo

# Agente — provisiona só o que é dele
envctl opencode         # OpenCode: opencode.json, plugins, memory seeds, SKILL-INDEX e skills

# Auditoria e diagnóstico de saúde de todo o ecossistema (read-only; salva snapshot em ~/.envctl/audits/)
envctl doctor
envctl doctor --diff     # inclui diffs template↔disco (o bootstrap Day-0 usa isto)
envctl doctor --last     # reexibe o último snapshot salvo, sem re-auditar
envctl doctor --ui       # mesma auditoria + janela local (check-mode antes de escrever; Ctrl-C encerra)
envctl doctor --ui --ui-no-open  # só imprime o link one-time / ssh -L (SSH, servidor)

# Auto-remediação automática de qualquer divergência
envctl doctor --fix

# Atualiza o toolchain global (npm, uv tool; winget só com --only winget)
envctl update            # aplica direto; --dry-run faz o preview, --list só inventaria

# Debloat & otimizações (ou pela aba "debloat & otimizações" da UI, detectada por OS)
envctl run debloat      # Debloat nativo Windows 11 (opt-in; como Administrador)
envctl run winutil      # Extra: Chris Titus Tech WinUtil Standard (MIT — github.com/ChrisTitusTech/winutil)
envctl run performance  # Otimizações de performance (Ubuntu Server 24.04+ / CachyOS)
envctl run performance --debloat-only  # Remoção opt-in de pacotes (Ubuntu/Debian; destrutivo)
envctl run cleanup      # Limpeza de temporários e storage dos agentes

# Provisionamento granular por subsistema
envctl run providers    # Fase 0: Node latest (winget), mise por projeto e o CLI OpenCode pronto e atual
envctl run winget       # Pacotes Winget (Windows)
envctl run apt          # Pacotes APT (Debian/Ubuntu)
envctl run pacman       # Pacotes pacman (Arch/CachyOS)
envctl run paru         # Pacotes AUR via paru (Arch/CachyOS)
envctl run gaming       # Stack gaming standalone (Arch/CachyOS)
envctl run performance  # Perfil de performance standalone (Ubuntu 24.04+ ou CachyOS)
envctl run tweaks       # Só tweaks de registro, Developer Mode e fontes (Windows)
envctl run debloat      # Só debloat standalone (Windows)
envctl run npm           # Pacotes npm globais (latest; %APPDATA%\npm no Windows)
envctl run shell        # Variáveis de ambiente, perfis e configs
envctl run skills       # Extração e sincronização das skills
envctl run cleanup      # Limpeza de cache/DB/tool-output do OpenCode
```

---

## 📚 Documentação Técnica Completa

Para guias passo a passo detalhados, arquitetura e especificações:

### 📖 Guias de Execução por Sistema Operacional:
- 🌟 [**Primeiros Passos (para quem nunca usou)**](docs/guides/getting-started.md) — instalação em 1 comando, verificação e uso básico, sem jargão.
- 🚀 [**Guia de Provisionamento (qualquer OS)**](docs/guides/provisioning.md) — Instalação em uma passada (1-liner, binário ou fonte) com blocos por OS.
- 🪟 [**Guia Windows 11 PRO**](docs/guides/windows.md) — Subcomandos, shell stack, ajustes de registro, PowerShell 7 + WSL Ubuntu.
- 🐧 [**Guia Linux (Ubuntu/Debian/VPS)**](docs/guides/linux.md) — Subcomandos, performance, execução em servidores remotos, instâncias AWS/Oracle, orquestração de subagentes e WSL2.
- 🎮 [**Guia CachyOS Gaming**](docs/guides/cachyos-gaming.md) — Kernel cmdline, scheduler, GPU/AMD, MangoHud, Proton e emuladores (o que o `run gaming` provisiona e o que é manual).
- 🧹 [**Guia Windows Debloat Tier 3**](docs/guides/windows-debloat-tier3.md) — OneDrive, energia, Teredo, Docker/WSL: o que é destrutivo e por isso manual.

### 🏛️ Engenharia & Especificações:
- 📌 [**Visão**](docs/vision.md) — o modelo do projeto: por que existe, princípios inegociáveis, fluxo de mudança e mapa da documentação.
- 🏗️ [**Arquitetura de Software**](docs/architecture.md) — Clean Architecture, camadas internas, abstração de I/O e binário standalone (`//go:embed`).
- 📋 [**Manifestos Declarativos**](docs/manifests.md) — Estrutura e customização dos schemas YAML (`packages.yaml`, `shell.yaml`, `git.yaml`, `performance_*.yaml`, `windows.yaml`).
- 🤖 [**Catálogo de Skills & Subagentes**](docs/skills.md) — As 10 skills, o critério de entrada no catálogo, roteamento de subagentes e convenção de worktree.
- ©️ [**Atribuição de Skills**](docs/skills-attribution.md) — De onde veio cada skill adotada de terceiros (autor + repositório), o que foi adaptado e como creditar skill nova.
- 🩺 [**Doctor, Idempotência & Logs**](docs/doctor-and-idempotency.md) — diagnóstico de todo o ecossistema (pacotes, configs, skills, agentes, ambiente), flag `--fix`, backups atômicos (`.bak.timestamp`) e trilha de auditoria em `~/.envctl/logs/`.
- ✅ [**Verificação**](docs/verification.md) — comandos do projeto localmente + CI como gate autoritativo; nada é plugado em hooks globais.
- 🧭 [**Matriz de OS**](docs/os-and-agent-matrix.md) — o que é provisionado em cada OS (Windows/Ubuntu/Arch), assimetrias conhecidas e checklist para adições novas.
- 🗺️ [**Roadmap**](docs/roadmap.md) — os objetivos acordados para o futuro (Termux/Android, skills de Tailscale/Cloudflared, SSH entre os OS, dispatch remoto, rename do projeto, envctl como serviço de background), cada um com o contexto já levantado.
- 📐 [**Princípios & Decisões Arquiteturais (ADRs)**](docs/principles.md) — Diretrizes de idempotência, isolamento e contratos de repositório.

---

## 💎 Princípios Fundamentais
1. **100% Standalone via `//go:embed`**: Todas as skills e templates residem dentro do próprio binário executável compilado.
2. **Idempotência Estrita**: Executar 1 ou 100 vezes produz o mesmo estado final estável sem reinstalações redundantes.
3. **Backup Atômico com Timestamp**: Arquivos modificados sofrem backup automático (`.bak.YYYYMMDD-HHMMSS`) caso haja divergência de hash.
4. **Logging Persistente Estruturado**: Trilha de auditoria completa gerada em `~/.envctl/logs/envctl-YYYYMMDD-HHMMSS.log`.
5. **Zero Segredos**: Chaves e credenciais nunca residem no repositório; permissões seguras são aplicadas via ACLs e POSIX permissions.
