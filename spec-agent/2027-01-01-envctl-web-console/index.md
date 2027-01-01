# Plano: Web Console local (`--ui`) para o envctl (`spec-agent/2027-01-01-envctl-web-console/`)

> Fonte da verdade. Coordenador lê SÓ este arquivo; worker abre 1 task por vez.
> Constituição: `AGENTS.md` + `configs/REFERENCE.md`. Aprovado pelo usuário em: 2027-01-01.
> Referência visual aprovada: `docs/previews/design1-web-console-v3.html` (descartável — incorporada em `configs/web/` na Task 03 e removida na Task 07).
> Pesquisa de benchmark: [`findings.md`](findings.md).

## Objetivo

Rodar `envctl <comando> --ui` no terminal e abrir uma **janela UI interativa local** para aquele comando, sem quebrar o binário único `CGO_ENABLED=0`, o funcionamento headless/SSH (Ubuntu Server) nem os princípios de auditoria read-only e idempotência. A UI **não inventa um quarto canal de reparo**: ela consome os mesmos usecases do CLI e mostra o comando exato que será executado.

**Requisito Day-0 (usuário novo, direto do GitHub):** quem nunca instalou o envctl executa **apenas** `irm https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.ps1 | iex` (Windows) ou `curl -fsSL .../bootstrap.sh | bash` (Linux) — **sem clonar, sem abrir a página de releases e sem baixar nada manualmente** — e já recebe a UI no PC **automaticamente quando há ambiente gráfico interativo**, ficando headless em servidor/SSH/CI. A UI viaja embutida no próprio binário via `//go:embed all:configs` (`assets.go:12` → `configs/web/`), inclusive no fallback `git clone --depth 1 && go build ./cmd/envctl` dos bootstraps quando o download do release falha.

**Detecção de UI (decisão):** opt-in automático no **bootstrap Day-0** (`-NoUI` para desligar); no **CLI `envctl`**, `--ui` continua opt-in explícito (ou `ENVCTL_UI=auto|on|off`) para não abrir browser a partir de agentes, scripts ou CI que chamam `envctl doctor` e consomem o stdout.

## Decisões ratificadas (Design 1, v3 calmo)

| Decisão | Detalhe |
|---|---|
| Transporte | `net/http` em loopback literal + SSE (`/events`) + assets embutidos via `//go:embed all:configs` (`configs/web/`) |
| Janela | Browser do sistema (`cmd /c start` / `xdg-open` / `open`); em headless imprime `ssh -L <porta>:127.0.0.1:<porta> <host>` + link one-time, sem falhar |
| Segurança (bloqueante) | Bind literal `127.0.0.1`/`[::1]`, validação de `Host`/`Origin`/`Sec-Fetch-Site`, código one-time de 256 bits (5 min) → cookie `HttpOnly; SameSite=Strict` por porta + `X-Envctl-CSRF` em mutações, CSP rígida, sessão só em memória |
| Contrato de mutação | `modo inspeção · read-only` até `check-mode` explícito com os comandos reais listados; **undo window de 3s** antes de escrever; backups `.bak.*` listados e restauráveis |
| Vocabulário | Erros → Avisos → INFO/manual (nunca auto-fix); `ok / changed / skipped / failed` no provisionamento; "0 changed" como sucesso de primeira classe |
| Estética | Dark calmo default (`#0e100f`, âmbar único), uma ação primária por tela, progressive disclosure, `Ctrl+K`, `aria-live`, `prefers-reduced-motion`; toggle tema claro |
| Escopo fora do v1 | Frota multi-OS, persistência de histórico entre processos (roadmap §5), janela nativa (Wails/WebView — ADR futuro) |

## Ordem e dependências

1. `01-adr-and-event-contract.md` — ADR 0013 + campos estruturados de `Diagnostic` + `repository.ProgressReporter` (sem deps)
2. `02-local-server-security.md` — middleware de segurança do servidor local (depois da 01)
3. `03-sse-embedded-assets-and-headless.md` — servidor SSE, `configs/web/` e opener/headless (depois da 02)
4. `04-check-mode-undo-and-backups.md` — `UIConsoleUseCase`, check-mode, undo window e restauração de backups (depois da 01 e 03)
5. `05-cli-flag-and-wiring.md` — `--ui` / `--ui-no-open` e ligação com `doctor`/`run`, sem regressão (depois da 04)
6. `06-day0-github-bootstrap.md` — Day-0 direto do GitHub: `-UI` no `bootstrap.ps1`, quickstart e prova de clone fresco (depois da 05)
7. `07-docs-and-cleanup.md` — docs, CHANGELOG, verificação final e remoção da spec/protótipos (depois da 06)

## Status

| Task | Status | Evidência do `done` |
|---|---|---|
| 01 | done | `go test ./internal/domain/entity ./internal/domain/repository -run 'TestDiagnosticStructured\|TestDiagnosticBuilders\|TestSuppressDependents\|TestNoopReporter\|TestEventTypeWireNames' -v` PASS (RED observado antes) + `go vet ./internal/domain/... && go build ./... && gofmt -l` limpos |
| 02 | done | `go test ./internal/infra/uiweb -v` PASS (RED observado antes: `undefined: Security/NewSecurity/Policy/listenLoopbackAddr`); `go vet ./internal/infra/uiweb && go build ./... && gofmt -l` limpos; `-race` indisponível local (CGO_ENABLED=0), coberto no CI |
| 03 | done | `go test ./internal/infra/uiweb -v` PASS (RED observado antes: `undefined: Server/NewServer/detectHeadless/openCommand/forwardHintFor`); `go vet ./... && go build ./...`; `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/envctl` OK; `gofmt -l` limpo |
| 04 | done | `go test ./internal/usecase -run TestUIConsole -v` e `go test ./internal/infra/uiweb -run TestConsoleHandlers -v` PASS (RED observado antes: `undefined: UIConsoleUseCase/NewUIConsoleUseCase/ErrApplyCancelled/RegisterConsoleHandlers`); `go test ./...` verde; `go vet ./... && go build ./... && gofmt -l` limpos |
| 05 | done | `go test ./internal/ui/cli -run 'TestUIRequested\|TestRegisterUIFlags\|TestStartConsole\|TestRunDoctorWithUI\|TestRunMaybeUI' -v` PASS + `go test ./internal/usecase -run 'TestNormalize\|TestUIConsoleAuditNormalizes' -v` PASS; `go test ./...`, `go vet ./...`, `go build ./...`, cross-compile `GOOS=windows CGO_ENABLED=0` e `gofmt -l` limpos |
| 06 | done | `bootstrap.ps1 -PrintArgs` default=`run all`, `-UI`=`run all --ui`, `-UINoOpen`=`run all --ui --ui-no-open`, `-NoUI`=`run all`, `-Command doctor -UI`=`doctor --ui`; `bootstrap.sh` `ENVCTL_BOOTSTRAP_PRINT_ARGS=1` idem + `bash -n bootstrap.sh` OK; parse PowerShell `0` erros; `Invoke-ScriptAnalyzer`/`shellcheck`/`shfmt` **NOT RUN** (não instalados localmente) |
| 07 | done | docs sincronizados (`architecture`, `os-and-agent-matrix`, `verification`, `getting-started`, `README`), CHANGELOG `[Unreleased]`, previews removidos; gate: `gofmt -l .` limpo, `go build ./...`, `go vet ./...`, `go test ./...` verde, cross-compile `GOOS=windows CGO_ENABLED=0` OK; prova viva `curl` 200/403/401 registrada em `verification.md`; `golangci-lint` **NOT RUN** (não instalado local) — CI cobre; remover esta pasta após merge |

## Verificação global

```bash
gofmt -l .
go build ./... && go vet ./... && go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/envctl
golangci-lint run --new-from-rev=origin/main
Invoke-ScriptAnalyzer -Path bootstrap.ps1   # alterado na Task 06
shellcheck bootstrap.sh && shfmt -d bootstrap.sh
```
- Gate multiplataforma: Linux VM (skill `vm-validation`) + Windows host; `envctl doctor` com 0 WARN/0 ERROR em ambos.
- Prova viva do servidor local: `curl` com `Origin`/`Host`/CSRF inválidos → 403; com cookie + CSRF válidos → 200; sem `--ui`, stdout byte-idêntico ao atual.
- Prova Day-0 (Task 06): clone fresco do GitHub → `go run ./cmd/envctl doctor --ui` sem `npm install`/build frontend; one-liner Windows/Linux **sem flag** abrindo UI em desktop, e headless em `CI`/SSH/sem `DISPLAY`; opt-out `-NoUI`/`--no-ui`.

## Riscos, unknowns e breaking changes

**Riscos**
- **Segurança (alta, bloqueante):** web app em loopback não é seguro por si só (CSRF via `fetch no-cors`, DNS rebinding, `SameSite` não isola portas) — mitigado na Task 02 com testes RED antes de qualquer handler de mutação existir.
- **Portabilidade (média):** faixas de portas reservadas no Windows e ausência de display no Ubuntu Server — porta `0` com retry + detecção de headless na Task 03.
- **Acoplamento indevido (média):** a UI virar canal paralelo de reparo e divergir do `doctor`/`run` — mitigado na Task 04: toda mutação chama usecase existente via `PrimaryAction`.
- **Regressão de CLI (baixa):** flag nova alterar saída/exit codes — mitigado na Task 05 com teste de byte-identidade do caminho default.
- **Day-0 (média):** `bootstrap.ps1` monta `$ArgsList` explicitamente e **não repassa flags arbitrárias**; a detecção de GUI + repasse de `--ui` entram na Task 06 (junto com o equivalente em `bootstrap.sh`). Também documentar o prompt do Firewall do Windows no primeiro bind loopback.

**Unknowns** (sem bloqueio para iniciar a Task 01; resolver antes da Task 04)
| Pergunta | Dono | Impacto se diferente |
|---|---|---|
| Nomes exatos dos comandos de reparo por `Diagnostic.Code` (ex.: `AGENTS.md (identity coverage)` não tem `run` correspondente) | mantenedor, revisão da Task 01 | itens sem `PrimaryAction` ficam INFO/manual, nunca auto-fix |
| `~/.envctl/logs/` já contém todo o texto do stdout para "Copiar diagnóstico" ou é necessário tee do reporter? | verificar `internal/infra/logger` na Task 03 | define se o botão anexa log do arquivo ou do buffer SSE |

**Breaking changes (declarados):**
- **CLI `envctl`:** nenhum. `--ui` e `--ui-no-open` são flags novas opt-in; sem elas, stdout, manifestos, exit codes e contrato de backup permanecem byte-idênticos. Verificado por `TestUIFlagDoesNotChangeDefaultOutput` (Task 05).
- **Bootstrap Day-0:** mudança deliberada de UX — `irm ... | iex` (e `curl ... | bash`) passa a abrir a UI automaticamente em sessão gráfica interativa, além de executar `run all`. Consumidores afetados: quem usa o one-liner em desktop e esperava só texto. Mitigação: `-NoUI` / `--no-ui` (ou `ENVCTL_UI=off`), detecção exclui `CI`/serviço/SSH/não-TTY, e o texto do terminal continua integralmente disponível (a UI espelha o stdout). Verificado na Task 06.
- **Dependência de release:** o one-liner aponta para `main/bootstrap.ps1` e baixa `releases/latest/download/...`; a UI só chega ao Day-0 **após** a implementação e um release cortado pelo Release Pipeline (nunca tag local). Até lá, `envctl doctor --ui` não existe no binário baixado.

## Rollback e reversibilidade

- Cada task adiciona arquivos novos ou estende structs com campos opcionais (zero value preserva comportamento anterior); rollback por task = `git checkout HEAD -- <paths>` / remover arquivos novos.
- Antes da Task 07 (limpeza), os protótipos `docs/previews/design1-web-console*.html` permanecem como referência visual; a spec só é removida após merge na `main`, conforme `AGENTS.md`.
- Nenhuma task altera dados do usuário nem configurações deployadas; restauração de backup na Task 04 usa `filesystem.WriteWithBackup` (backup do estado atual antes de restaurar).

## Definition of Done

- [ ] Todos os requisitos cobertos pelas 7 tasks, com RED observado antes do GREEN em cada uma.
- [ ] Day-0 provado: usuário novo, a partir do GitHub (bootstrap ou clone), roda o comando e recebe a UI no PC sem passo adicional nem artefato separado.
- [ ] `repository.ProgressReporter`, `entity.Diagnostic` (campos novos) e handlers usam os mesmos nomes/tipos em todas as tasks.
- [ ] Testes cobrem limites: `Origin`/`Host` inválidos, code one-time expirado/reusado, CSRF ausente, undo cancelado, item manual, headless sem display, flag default.
- [ ] Gate global (`gofmt`, `build`, `vet`, `test`, cross-compile Windows `CGO_ENABLED=0`, `golangci-lint --new-from-rev`) com evidência fresca + `doctor` 0 WARN/0 ERROR em Windows e VM Linux.
- [ ] Segurança validada ao vivo com `curl` (negativos 403 + positivo 200 com cookie/CSRF).
- [ ] Docs sincronizados (`architecture.md`, `os-and-agent-matrix.md`, `guides/getting-started.md`, `verification.md`, `CHANGELOG.md`) e ADR 0013 aceito.
- [ ] Diff sem segredos, sem arquivos gerados sem motivo, protótipos e spec removidos após merge.
