# Task 04 — Check-mode, undo window e backups restauráveis

## Escopo
Orquestração da sessão UI: executor `doctor` read-only, fila de aprovação com comandos reais, undo window de 3s antes de escrever, despacho para os **usecases existentes** e restauração de backups `.bak.*`. **Não entra:** flag CLI (Task 05), mudança de lógica dos usecases de provisionamento, frota/histórico persistente.

## Arquivos
- criar: `internal/usecase/ui_console.go`, `internal/usecase/ui_console_test.go`
- criar: `internal/infra/uiweb/handlers.go`, `handlers_test.go`
- modificar: `configs/web/app.js` (remover simulação, ligar aos endpoints reais), `configs/web/app.css` (sheet de check-mode, undo bar, lista de backups)

## Interfaces
```go
package usecase

type AuditExecutor interface {
    Execute(ctx context.Context) (*AuditReport, error) // *DoctorAuditUseCase satisfaz; fakes nos testes
}
type UIConsoleUseCase struct { /* executor de auditoria + repairs map[code]func + reporter + filesystem */ }

func NewUIConsoleUseCase(audit AuditExecutor, fs *filesystem.FileSystemManager,
    reporter repository.ProgressReporter, repairs map[string]func(context.Context) error) *UIConsoleUseCase

func (uc *UIConsoleUseCase) Audit(ctx context.Context) (*AuditReport, error) // EventAuditStart + EventDiagnostic (stream ao vivo via SetDiagnosticObserver quando o executor suporta; fallback after Execute) + EventAuditDone; SuppressDependents no final; read-only
func (uc *UIConsoleUseCase) Auditing() bool                                    // exposto em GET /api/console como campo "auditing"
func (uc *UIConsoleUseCase) Diagnostics() []entity.Diagnostic                 // cópia do último audit
func (uc *UIConsoleUseCase) PreviewCommands(codes []string) []string          // "$ envctl run ..." dedup; ignora manual/desconhecido
func (uc *UIConsoleUseCase) Apply(ctx context.Context, codes []string, undoWindow time.Duration) ([]repository.ProgressEvent, error)
// Apply: valida cada código (Code conhecido, PrimaryAction não-vazio, reparo registrado); aguarda undoWindow
// (cancelável por ctx ou Undo) antes de qualquer escrita; em seguida chama repairs[code](ctx), drena
// fs.DrainBackups() e publica EventBackup + EventOutcome(changed|failed); marcador de cancelado = skipped.
func (uc *UIConsoleUseCase) Undo() bool                                       // cancela Apply pendente na janela
func (uc *UIConsoleUseCase) Backups() []string                                // .bak.* criados nesta sessão (cópia)
func (uc *UIConsoleUseCase) RestoreBackup(ctx context.Context, backupPath string) error
// RestoreBackup: valida .bak.<YYYYMMDD-HHMMSS>(-N), lê o backup, escreve no caminho original via
// fs.WriteWithBackup (novo backup do estado atual) e publica EventBackup.
```
`filesystem.FileSystemManager` ganhou `recordBackup`/`DrainBackups() []string` (chamado em `WriteWithBackup` e `CopyEmbeddedTree`) para o usecase saber quais `.bak.*` nasceram durante cada reparo.

Endpoints HTTP em `handlers.go` (registrados via `Server.HandleFunc`, todos atrás do middleware da Task 02):
`GET /api/console` (diagnostics+backups) · `POST /api/audit` · `POST /api/preview` (`{codes}`→`{commands}`) ·
`POST /api/apply` (`{codes, undo_seconds}`→`{status: applied|undone|failed, events, backups, diagnostics}`) ·
`POST /api/undo` (`{undone}`) · `POST /api/backups/restore` (`{path}`).
`POST /api/part/{subsystem}`/`--dry-run` ficam para a Task 05 (eventos de `run --ui`).

**Contrato de não-regressão:** nenhum handler chama `winget`/`pacman`/`WriteFile` diretamente; toda mutação passa por `repairs[code]` (os mesmos usecases que `envctl run <subsistema>` usa) ou `fs.WriteWithBackup`. `INFO`/manual nunca entra em `repairs`; `Apply` recusa com erro se receber código sem `PrimaryAction`.

## Passos
- [ ] Escrever testes RED de `Apply` (undo cancela antes de chamar reparo; expiração chama exatamente 1x), `PreviewCommands`, recusa de código manual, `RestoreBackup` (cria backup do estado atual + conteúdo original restaurado), e handlers (mutação sem cookie/CSRF → 403 herdado da Task 02).
- [ ] Rodar RED e colar a falha.
- [ ] Implementar `UIConsoleUseCase` com fila de aprovação + `select { case <-ctx.Done(): case <-time.After(undoWindow): }` (sem goroutine sem dono; `context.Context` primeiro).
- [ ] Implementar `handlers.go` com decode/encode JSON, validação de `codes` contra o último `AuditReport`, e `EventOutcome`/`EventBackup` no SSE.
- [ ] Ligar `configs/web/app.js` ao fluxo real do protótipo v3: `modo inspeção` → sheet `Confirmar mutação (check-mode)` → `undo-bar` → `Backups criados nesta sessão` com `[Restaurar]`; `aplicar por parte` com `ok/changed/skipped/failed` e `--dry-run`.
- [ ] Rodar GREEN + gate da task.

## Critérios de aceite (Dado/Quando/Então)
- Dado `Apply(ctx, ["skills.frontmatter"], 3*time.Second)`, Quando `ctx` é cancelado em 500ms, Então `repairs` **não é chamado** e nenhum arquivo é escrito; evento `EventOutcome` reporta cancelamento.
- Dado o mesmo `Apply` sem cancelamento, Quando os 3s expiram, Então `repairs["skills.frontmatter"]` é chamado **exatamente uma vez** e `EventBackup` é publicado com o caminho `.bak.*`.
- Dado código com `PrimaryAction == ""` (INFO/manual, ex.: `git worktree prunable`), Quando `Apply` é chamado, Então retorna erro e nenhum reparo roda.
- Dado `~/.bashrc` com conteúdo A e `~/.bashrc.bak.20270101-143220` com conteúdo B, Quando `RestoreBackup` roda, Então `~/.bashrc` volta a B **e** um novo `.bak.*` contendo A é criado antes da escrita.
- Dada chamada `POST /api/undo` dentro da janela, Então cancela a aplicação pendente e nenhuma mutação ocorre.

## Verificação
```bash
# RED
go test ./internal/usecase ./internal/infra/uiweb -run 'TestUIConsole|TestUndoWindow|TestRestoreBackup|TestHandlers' -v
# GREEN
go test ./internal/usecase ./internal/infra/uiweb -race -v && go vet ./... && go build ./...
gofmt -l internal/usecase/ui_console.go internal/infra/uiweb/handlers.go
```
Expected RED: `undefined: NewUIConsoleUseCase` / `undefined: RestoreBackup`. Expected GREEN: todos PASS sob `-race`.

## Rollback
Remover os arquivos novos e revert `configs/web/app.js`/`app.css` para a Task 03. Nenhum dado do usuário é alterado pelos testes (usam `t.TempDir()` + fake `FileSystemManager`).

## Resultado esperado
A UI executa só o que o operador aprovou, mostra os comandos reais, dá 3s para desfazer e expõe os backups criados para restauração atômica — sem criar canal de reparo paralelo ao CLI.
