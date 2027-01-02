# Arquitetura de Software do envctl

O `envctl` foi projetado utilizando os preceitos fundamentais da **Clean Architecture** (Arquitetura Limpa), visando desacoplamento total entre regras de negócio/domínio e as complexidades específicas de cada sistema operacional (Windows, Linux) e gerenciadores de pacotes.

---

## 🏛️ Visão Estrutural das Camadas

```
envctl/
├── cmd/
│   └── envctl/                         # Entrypoint da aplicação (main.go, injeção de dependências)
├── internal/
│   ├── domain/                         # Camada de Domínio (Entidades e Interfaces/Contratos)
│   │   ├── entity/                     # Modelos puros: Package, ConfigFile, Skill, WindowsTweak, Diagnostic
│   │   └── repository/                 # Interfaces: PackageManager, FileSystemManager, WindowsTweaksManager, Logger
│   ├── usecase/                        # Casos de Uso da Aplicação
│   │   ├── provision_packages.go       # Instalador multi-gerenciador de pacotes
│   │   ├── provision_performance.go    # Perfil opt-in Ubuntu/CachyOS + sysctl
│   │   ├── provision_shell.go          # Provisionador de shell, variáveis e configs com backup atômico
│   │   ├── provision_skills.go         # Extração e atualização das 10 skills
│   │   ├── provision_tweaks.go         # Núcleo único Windows11/Debloat (CheckBatch no debloat)
│   │   ├── doctor_audit.go             # Auditoria diagnóstica de conformidade
│   │   ├── doctor_linux_performance.go # Auditoria read-only de performance Linux
│   │   ├── doctor_specs.go             # Inventário de hardware Windows (INFO-only)
│   │   └── update.go                   # Inventário e atualização de toolchains (mise/uv)
│   ├── infra/                          # Camada de Infraestrutura (Implementações concretas)
│   │   ├── winget/                     # Adaptador para Windows Package Manager
│   │   ├── apt/                        # Adaptador para APT (Debian/Ubuntu)
│   │   ├── performance/                # Sysctl, zram e inspeção read-only de performance Linux
│   │   ├── toolchain/                  # Adaptadores para mise, UV/Pip
│   │   ├── windows/                    # Adaptador Windows: Registro, Fontes, Debloat e specs de hardware
│   │   ├── git/                        # Adaptador Git e GitHub CLI
│   │   ├── filesystem/                 # Operações de I/O, backup atômico (.bak.timestamp) e ACLs
│   │   ├── logger/                     # Logger persistente com dump em disco (~/.envctl/logs/)
│   │   ├── uiweb/                      # Web console local: HTTP loopback, segurança, SSE e handlers
│   │   └── embedded/                   # Sistema de arquivos embutido no binário (//go:embed)
│   └── ui/                             # Interface com o Usuário
│       └── cli/                        # Comandos Cobra, PTerm e ponte do console web (ui_console.go)
├── manifests/                          # Manifestos declarativos YAML
├── configs/                            # Templates de configuração embutidos
└── docs/                               # Documentação técnica e Guias por OS
```

---

## 🧩 Detalhamento das Camadas

### 1. Camada de Domínio (`internal/domain`)
- **Entidades (`entity/models.go`)**: Modelos puros sem dependências externas.
  - `Package`: Representa um pacote a ser instalado, seu tipo (`winget`, `apt`, `pacman`, `paru`, `mise`, `pip`), binário esperado, filtro de OS e constraints opcionais de distro/versão.
  - `PerformanceSpec`/`SysctlSetting`: Perfil de performance separado por SO e ajustes sysctl revisáveis.
  - `ConfigFile`: Arquivo de configuração gerenciado, permissões esperadas e caminho expandido.
  - `Skill`: Skill de agente de IA (OpenCode), metadados e arquivos de referência associados.
  - `WindowsTweak`: Chave de registro, recurso opcional ou fonte de sistema.
  - `Diagnostic`: Item de auditoria do subsistema `doctor` com severidade (`OK`, `WARN`, `ERROR`) e campos estruturados opcionais (`code`, `depends_on`, `primary_action`) para a UI; `SuppressDependents` aplica dedup de causa raiz.
- **Repositórios e Contratos (`repository/interfaces.go`)**:
  - `PackageManager`: Interface universal com `Type`, `IsAvailable`, `IsInstalled`, `Install` e `ListInstalled`.
  - `FileSystemManager`: Operações com caminho dinâmico (`~`, `%VAR%`, `$VAR`), backup atômico e restrição de permissões (Windows ACLs via `icacls` ou POSIX `chmod`).
  - `WindowsTweaksManager`: Gestão de tweaks de registro e instalação de fontes.
  - `ManifestRepository`: Carga e persistência dos manifestos declarativos, incluindo specs de performance por perfil.
  - `SysctlManager`/`PerformanceInspector`: escrita idempotente com backup e leitura de estado Linux.
  - `Logger`: Gravação assíncrona/síncrona de eventos com trilha de auditoria em arquivo.
  - `ProgressReporter`/`ProgressEvent`: eventos UI-agnósticos (`audit.*`, `run.step`, `run.outcome` com `ok|changed|skipped|failed`, `run.backup`, `session.done`) consumidos pelo console web via SSE.

### 2. Camada de Casos de Uso (`internal/usecase`)
Orquestra o fluxo de negócio do provisionador sem acoplamento a implementações concretas:
- **`ProvisionPackagesUseCase`**: Itera pelos manifestos, filtra pelo OS/distro/versão corrente e orquestra a instalação em lote chamando os adaptadores específicos.
- **`ProvisionPerformanceUseCase`**: Seleciona exatamente Ubuntu 24.04+ ou CachyOS, executa o perfil opt-in e impede que sysctl seja aplicado ao perfil errado.
- **`ProvisionShellUseCase`**: Configura variáveis de ambiente globais, copia arquivos com backup atômico, instala dependências e executa hooks pós-instalação (ex: download do Chromium para Playwright).
- **`ProvisionSkillsUseCase`**: Extrai as 10 skills do sistema embutido para o diretório local do OpenCode (`~/.config/opencode/skills/`).
- **`ProvisionTweaksUseCase`** (`provision_tweaks.go`): Núcleo único Windows11/Debloat — aplica tweaks de registro, Developer Mode e fontes no Windows (ignorado de forma segura em Linux); o stack Debloat usa `CheckBatch` e é opt-in via `run debloat`.
- **`DoctorAuditUseCase`**: Executa uma bateria de checagens diagnósticas cobrindo todo o ecossistema; a auditoria de performance Linux é somente leitura.
- **`UpdateUseCase`**: Inventário e atualização das ferramentas gerenciadas (winget/apt, npm, uv), com `--list` (sem rede) e `--dry-run`.
- **`UIConsoleUseCase`** (`ui_console.go`): sessão do console web — auditoria read-only, check-mode com comandos exatos, janela de undo de 3 s antes de qualquer escrita, restauração de `.bak.*` e despacho para os mesmos usecases de `run <subsistema>`.

### 3. Camada de Infraestrutura (`internal/infra`)
Implementa os adaptadores para os sistemas operacionais e ferramentas CLI:
- **Execução Segura de Subprocessos**: Utiliza timeouts contextuais, sanitização de saídas (remoção de null bytes de consoles UTF-16) e logging de stdout/stderr.
- **Gerenciadores de Pacotes Concretos**:
  - `WingetManager`: `winget.exe install --exact --id ... --silent --accept-package-agreements`
  - `AptManager`: `apt-get install -y --no-install-recommends ...`
  - `NpmManager`: `npm install -g --prefix ~/.local ...` no Linux (prefixo default da distro é root-owned) e prefixo padrão no Windows
  - `PipManager`: uv-only — `uv tool install ...` (ferramentas, env isolado) / `uv pip install --system ...` (bibliotecas; o próprio uv recusa em hosts PEP 668, sem override)
  - (não existe mais `MiseManager`: o `mise` é apenas binário para pinagem por projeto — `.mise.toml`; runtimes globais ficam com winget/pacman/tarball oficial/uv, ADR 0012)
- **Filesystem Atômico**: Cria backups com formato `.bak.YYYYMMDD-HHMMSS` antes de modificar qualquer arquivo existente em disco caso o hash SHA-256 do conteúdo tenha divergido.

### 4. Camada de Apresentação & UI (`internal/ui/cli` + `internal/infra/uiweb`)
- **CLI:** **Cobra** + **PTerm** (ANSI styling, spinners, tabelas, árvore diagnóstica, autocompletar Bash/Zsh/Fish/PowerShell).
- **Web console local (`--ui`):** servidor `net/http` em loopback literal (`127.0.0.1`, porta efêmera) com SSE em `/events`, assets embutidos em `configs/web/` (`//go:embed all:configs`) e segurança bloqueante — validação de `Host`/`Origin`/`Sec-Fetch-Site`, código one-time de 5 min → cookie `HttpOnly; SameSite=Strict` por porta + header `X-Envctl-CSRF`, CSP `default-src 'none'`, sessão só em memória. Sem `--ui`/`ENVCTL_UI`, o CLI continua byte-idêntico; em headless imprime `ssh -L` + link one-time. ADR 0013.
- **Aba debloat & otimizações:** catálogo `OptimizationOption` gerado no backend por `entity.DetectedPlatform()` (+ perfil de performance do manifesto) e exposto em `GET /api/optimizations` / `GET /api/console`; execução via `POST /api/optimizations/run` (`UIConsoleUseCase.RunOptimization`, eventos SSE, um por vez, check-mode); Windows inclui o extra WinUtil (Chris Titus Tech, MIT); CLI `run winutil` executa o mesmo comando externo. ADR 0015.

---

## 📦 Binário 100% Standalone (`//go:embed`)

Todo o ecossistema de manifestos (`manifests/*.yaml`) e templates de
configuração (`configs/**/*`) é compilado dentro do binário via `//go:embed`
— ver `assets.go` (fonte; não recopiar o bloco aqui).
