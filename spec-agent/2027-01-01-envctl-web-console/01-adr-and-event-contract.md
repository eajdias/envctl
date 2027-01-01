# Task 01 — ADR 0013 + contrato de diagnóstico estruturado e eventos

## Escopo
Registra a decisão arquitetural do Web Console local e prepara os contratos de domínio/repositório consumidos pelas tasks 02–05. **Não entra:** HTTP, HTML, flags CLI, mudança de comportamento do `doctor`.

## Arquivos
- criar: `docs/adr/0013-local-web-console.md`
- modificar: `internal/domain/entity/models.go` (`Diagnostic`), `internal/domain/entity/diagnostic.go`, `internal/domain/repository/interfaces.go`
- criar: `internal/domain/entity/diagnostic_structured_test.go`, `internal/domain/repository/progress_test.go`

## Interfaces
```go
// entity/models.go — campos opcionais; zero value preserva os 5 campos atuais
type Diagnostic struct {
    Category      DiagnosticStatus `yaml:"status"`
    System        string           `yaml:"system"`
    Target        string           `yaml:"target"`
    Details       string           `yaml:"details"`
    FixHint       string           `yaml:"fix_hint,omitempty"`
    Code          string           `yaml:"code,omitempty"`           // id estável (ex.: "opencode.skills.frontmatter")
    DependsOn     []string         `yaml:"depends_on,omitempty"`     // códigos que, se presentes, suprimem este
    PrimaryAction string           `yaml:"primary_action,omitempty"` // comando exato, ou "" = manual
}
func (d Diagnostic) WithCode(code string) Diagnostic
func (d Diagnostic) WithDependsOn(codes ...string) Diagnostic
func (d Diagnostic) WithPrimaryAction(cmd string) Diagnostic
// SuppressDependents remove diagnósticos cujos DependsOn aparecem no conjunto de códigos ativos.
func SuppressDependents(diags []Diagnostic) []Diagnostic

// domain/repository/interfaces.go
type EventType string
const (
    EventAuditStart  EventType = "audit.start"
    EventDiagnostic  EventType = "audit.diagnostic"
    EventAuditDone   EventType = "audit.done"
    EventStep        EventType = "run.step"
    EventOutcome     EventType = "run.outcome"   // ok | changed | skipped | failed
    EventBackup      EventType = "run.backup"
    EventDone        EventType = "session.done"
)
type ProgressEvent struct {
    Type       EventType
    Command    string
    Step       string
    Current    int
    Total      int
    Outcome    string // "ok" | "changed" | "skipped" | "failed" (EventOutcome)
    Diagnostic *entity.Diagnostic
    BackupPath string
    Message    string
    At         time.Time
}
type ProgressReporter interface { Report(ProgressEvent) }
type NoopReporter struct{}
```
`OK`/`Info`/`Warn`/`Error` mantêm assinatura idêntica; campos novos são preenchidos só por `With*` (migração incremental, sem churn nos 100+ call sites).

## Passos
- [ ] Escrever os testes RED de `WithCode`/`WithDependsOn`/`WithPrimaryAction`, `SuppressDependents` e `NoopReporter`.
- [ ] Rodar o comando RED e colar a falha de compilação como evidência.
- [ ] Adicionar os 3 campos + os 3 métodos + `SuppressDependents` em `entity`.
- [ ] Adicionar `ProgressEvent`, `EventType`, `ProgressReporter` e `NoopReporter` em `repository`.
- [ ] Escrever `docs/adr/0013-local-web-console.md` (Status/Contexto/Decisão/Consequências, no padrão do ADR 0012) registrando: servidor loopback + SSE, `CGO_ENABLED=0`, read-only até check-mode, assets em `configs/web/`, nenhum canal paralelo de reparo, e segurança como requisito bloqueante.
- [ ] Rodar GREEN + gate da task.

## Critérios de aceite (Dado/Quando/Então)
- Dado um `Diagnostic` criado por `entity.Warn("X","Y","Z")`, Quando não aplico `With*`, Então `Code == ""`, `DependsOn == nil`, `PrimaryAction == ""` e os 5 campos antigos são idênticos.
- Dados `A` (`Code: "providers.cli"`) e `B` (`DependsOn: ["providers.cli"]`), Quando `SuppressDependents` roda, Então só `A` permanece na ordem original.
- Dado `NoopReporter`, Quando `Report` recebe cada `EventType`, Então não panica nem retorna erro.

## Verificação
```bash
# RED (antes de editar produção): falha de compilação nos símbolos novos
go test ./internal/domain/entity ./internal/domain/repository -run 'TestDiagnosticStructured|TestSuppressDependents|TestNoopReporter' -v
# GREEN
go test ./internal/domain/entity ./internal/domain/repository -v && go vet ./internal/domain/... && go build ./...
gofmt -l internal/domain/entity internal/domain/repository
```
Expected RED: `undefined: Diagnostic.WithCode` / `undefined: ProgressReporter`. Expected GREEN: todos PASS, `gofmt -l` vazio.

## Rollback
`git checkout HEAD -- internal/domain/entity/models.go internal/domain/entity/diagnostic.go internal/domain/repository/interfaces.go` + remover os 3 arquivos novos. Nenhum dado em disco é tocado.

## Resultado esperado
Contratos estáveis e documentados em ADR 0013; `go build ./...` e `go test ./...` verdes sem nenhuma mudança de comportamento observável no CLI.
