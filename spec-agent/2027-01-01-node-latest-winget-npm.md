# Spec — Node latest via winget + npm globals no Windows (mise só por projeto)

**Data:** 2027-01-01
**Status:** em implementação (branch `feat/node-latest-winget`)
**Origem:** Windows provisionado pelo envctl prendia os globals npm ao prefixo da
versão do Node gerenciada pelo mise (`mise use -g`): trocar o Node perdia os
pacotes globais já provado na máquina do operador (`npm ls -g` vazio após update
do runtime mise).

## 0. Problema e evidência

| # | Gap | Evidência | Impacto |
|---|---|---|---|
| 1 | Node global via mise (`node@24.19.0`, `type: mise`, `os: windows,...`) | `manifests/packages.yaml:230`; `MiseManager.Install` faz `mise install --yes` + `mise use -g` | O prefixo npm global é o diretório da versão do Node do mise; update do runtime esvazia os globals |
| 2 | Globals npm via backend `npm:` do mise | `packages.yaml:237-269`; `mise_manager.go` | Mesmo acoplamento para pnpm/typescript/prettier/playwright/taplo |
| 3 | Fase 0 força `mise use -g node@…` no Windows | `provision_providers.go` (`ensureNodeRuntime`/`manifestNodeSpec` sem filtro de plataforma) | O pin global renasce a cada `run providers`, mesmo removendo do manifesto |
| 4 | Código morto | `providerCLI.npmPkg` sempre vazio (os dois providers têm instalador próprio); ramos de update via mise em `ensureProviderCLI` inalcançáveis | Superfície morta que toda leitura paga |
| 5 | PATH pós-winget não vale na mesma execução | Managers usam `exec.LookPath` sobre o PATH do processo; `SetEnvVar`/`EnsurePathEntry` no Windows só escrevem no registry | Instalar Node/uv via winget e usá-los em seguida na mesma run falha com "not found" |
| 6 | `%APPDATA%\npm` fora do PATH por garantia do envctl | `provision_shell.go` só garante `~/.local/bin` e shims do mise | Globals npm do Node de sistema dependem do instalador lembrar de adicionar o dir |

## 1. Objetivo

No Windows, a camada global é do sistema e **latest** (sem canal LTS pinado):

- Node: winget `OpenJS.NodeJS` (canal current/latest), nunca via mise;
- Python: winget no minor mais novo disponível (`Python.Python.3.15`);
- pacotes npm globais: tipo `npm` novo (`npm install -g <pkg>@latest` no update),
  prefixo default do Node de sistema (`%APPDATA%\npm`) — sobrevivem a updates do Node;
- mise: instalado (winget `jdx.mise`) **apenas para pinagem por projeto**
  (`.mise.toml`); envctl não roda `mise use -g` de Node/Python no Windows.

Sem camada de compatibilidade para máquinas migradas/antigas: instalação limpa
(Win11 alvo) é o contrato. Código que esta mudança torna morto é removido.

Fora de escopo: Debian/Ubuntu e Arch. Lá o mise (Debian/Ubuntu, via bootstrap
da VPS) e o pacman (Arch) continuam donos dos runtimes — são caminhos ativos,
não compatibilidade morta; o Node do apt é antigo demais para os agentes.

## 2. Decisões de desenho

| Ponto | Decisão | Motivo |
|---|---|---|
| Tipo `npm` real | `PackageTypeNpm` + `NpmManager` (restaurar o desenho pré-`ac4c1a8`, adaptado) | Desacopla globals npm do runtime; `doctor`/`run` ganham o tipo sem caso especial |
| Prefixo no Windows | Nenhum `--prefix` (default `%APPDATA%\npm`) | É o dir que o instalador do Node mantém entre updates; `--prefix ~/.local` foi o desenho antigo p/ npm de distro |
| Prefixo no Linux | `--prefix ~/.local` quando o manager for usado lá | Prefixo default de npm de distro é root-owned |
| Node latest | `OpenJS.NodeJS` (winget), não `.LTS` | Preferência explícita: latest > LTS; `envctl update` não automatiza winget (SO se atualiza pelo canal dele) |
| Python latest | `Python.Python.3.15` no manifesto | Winget não tem ID rolling p/ Python; o minor no manifesto é o "latest disponível" e sobe em review |
| Fase 0 Windows | `ensureNodeRuntime` instala o Node via winget se `node` não resolver, **antes** dos providers (o `browse` precisa de npm) | A ordem atual (providers antes de pacotes) quebraria numa máquina limpa |
| `manifestNodeSpec` | Só retorna spec `type: mise` aplicável à plataforma corrente (`PackageMatchesPlatform`) | A entrada Linux não pode vazar para o Windows |
| PATH pós-install | `executil.RefreshWindowsPath` (registry Machine+User → `os.Setenv`) chamado pelo `wingetManager.Install` e como fallback nos managers `npm`/`pip` | Resolve o gap 5 sem reordenar os perfis |
| `%APPDATA%\npm` no PATH | `run shell` garante no Windows; doctor audita (novo check, Windows-only) | Globals resolvem por nome bare independente do instalador |
| `envctl update` | Grupo `npm`: `npm install -g <alvo>@latest`; latest via `npmLatest` existente | Mesmo contrato dos grupos mise/uv |
| Código morto removido | Campo `npmPkg` + ramos inalcançáveis em `ensureProviderCLI`/`Execute`; texto stale do `MiseManager` | Gap 4; sem shim de compatibilidade |
| Manifesto | Entradas `npm:`/Node do mise viram `os: debian,ubuntu` (playwright ganha `arch,cachyos` explícito); duplicatas Windows `type: npm` | Escopos disjuntos; o `provisionList` filtra por OS antes de despachar |

## 3. Tarefas

1. `models.go` + `NpmManager` + wiring (`root.go`, `run.go` subcomando `npm`).
2. `manifests/packages.yaml`: Node winget latest, Python 3.15, split por OS das entradas mise/npm.
3. `provision_providers.go`: Node Windows via winget na Fase 0, filtro de plataforma no spec, remoção do `npmPkg` morto.
4. `executil.RefreshWindowsPath` + chamadas (winget manager; fallback npm/pip).
5. `provision_shell.go`: `%APPDATA%\npm` no PATH (Windows). `doctor_system.go`: audit do dir + texto do audit de shims.
6. `update.go` + CLI: grupo `npm`.
7. Testes: `npm_manager_test` (args/parse), `update_test` (grupo npm), `provision_providers_test` (spec por plataforma), manifesto (nenhum `type: mise` aplicável ao Windows; Node/npm presentes).
8. Docs: ADR 0011 (supersede parcial do 0002 só no Windows), matriz, `windows.md`, `manifests.md`, `doctor-and-idempotency.md`, README, AGENTS.md (bullet da Fase 0), CHANGELOG `[Unreleased]`.
9. Gates: `gofmt -l .` · `go build/vet/test ./...` · cross-compile windows · `golangci-lint run --new-from-rev=origin/main`. Nada de provisionar a máquina atual — prova é instalação limpa.

## 4. Follow-ups aprovados (mesma branch)

Aprovados na revisão do plano inicial; completam o princípio nos demais OS e
no primeiro uso. O "fora de escopo" da §1 valeu só para a fatia Windows.

10. **Linux sem mise global (ADR 0012):** Node latest via tarball oficial em
    `~/.local` (Fase 0 + bootstrap, mesmo script) e Go idem em `~/.local/go`;
    globals viram `type: npm` também no Debian/Ubuntu. Morrem juntos, como
    código morto: `MiseManager` (backend `npm:`), `legacy_sweep`, o grupo
    `mise` do update, o tipo `mise` e o subcomando `run mise`.
11. **`envctl update --only winget`:** upgrade por ID declarado no manifesto
    (opt-in; default continua sem tocar gerenciador de SO), com parse do
    `Available` do `winget upgrade` e refresh de PATH pós-upgrade.
12. **Primeiro uso:** `--dry-run` nos perfis e subcomandos de pacotes/extras
    (steps de escrita sem preview são listados/pulados, nunca executados);
    debloat do perfil Windows opt-in (`--with-debloat`); hint quando um
    subcomando de pacotes não tem nada aplicável ao OS; guidance final de
    perfil (terminal novo + restart do OpenCode).
