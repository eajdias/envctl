# Task 05 — Flag `--ui`, wiring em `doctor`/`run` e não-regressão

## Escopo
Conectar o servidor local e o `UIConsoleUseCase` aos comandos Cobra existentes, mantendo o caminho sem `--ui` **byte-idêntico**. **Não entra:** mudança de defaults, exit codes, manifests ou configs deployados.

## Arquivos
- modificar: `internal/ui/cli/root.go` (`--ui`, `--ui-no-open` persistentes; wiring de `UIConsoleUseCase` no `AppContext`), `internal/ui/cli/doctor.go`, `internal/ui/cli/run.go`
- criar: `internal/ui/cli/ui_console.go`, `internal/ui/cli/ui_console_test.go`
- modificar (se lista de flags for validada): `internal/ui/cli/run_help_test.go`

## Interfaces
```go
// internal/ui/cli/ui_console.go
func registerUIFlags(fs *pflag.FlagSet) // --ui, --ui-no-open (defaults false)
func uiRequested(flagUI, flagNoOpen bool, getenv func(string) string, headless bool) (enabled, noOpen bool)
//   flags vencem ENVCTL_UI=off; ENVCTL_UI=auto só liga com GUI (!headless); on liga sempre
type uiRuntime struct { assets fs.FS; out io.Writer; open func(string) error; headless func() bool;
    newSrv func(uiweb.Policy, fs.FS) (*uiweb.Server, error); audit usecase.AuditExecutor;
    repairs map[string]func(context.Context) error; onServer func(*uiweb.Server) }
func defaultUIRuntime() uiRuntime // fs.Sub(appCtx.EmbeddedFS,"configs/web"), uiweb.OpenBrowser/Headless, audit+repairs do AppContext
func startConsoleServer(ctx, rt, noOpen) (*consoleSession, error)
//   cria server, registra RegisterConsoleHandlers(uc), go srv.Serve(ctx), imprime ForwardHint/URL e chama rt.open
func runDoctorWithUI(ctx, rt, noOpen) error // servidor + uc.Audit(ctx) read-only + espera Ctrl-C/erro
func runMaybeUI(ctx, rt, target string, dry bool, fn func() error) error
//   sem UI: chama fn direto (saída byte-idêntica). Com UI: sobe servidor, publica EventStep, roda fn,
//   publica EventOutcome (changed|failed|skipped em dry-run) + EventDone e espera Ctrl-C.
func (a *AppContext) consoleRepairs() map[string]func(context.Context) error
//   códigos estáveis (shell.*, skills.frontmatter, providers.cli, packages.*) + aliases literais
//   "envctl run <subsystem>" -> mesma closure do usecase existente; sem entrada = manual
```
`UIConsoleUseCase.Audit` normaliza diagnósticos legados: deriva `Code` de `System+Target` quando vazio e extrai `PrimaryAction` de `FixHint` em prosa **somente** quando contém `envctl run <subsystem>` simples (sem flags); itens `INFO` e hints com flags (`envctl run desktop --profile ...`) permanecem manuais. `run` cobre `runTargets`, `all`, `windows`, `vps`, `cachyos`, `desktop`, `services`, `performance`; a granularidade de `ok` vs `changed` por subsistema fica para quando os wrappers retornarem convergência (hoje: `changed` em sucesso, `skipped` em `--dry-run`, `failed` em erro).
Flags persistentes em `rootCmd`: `--ui` (bool, default false) e `--ui-no-open` (bool, default false, útil para imprimir URL/forward sem abrir browser). Variável `ENVCTL_UI=auto|on|off` (default `off` no CLI) permite ao operador habilitar auto-detecção por máquina sem mudar o default do CLI; `--ui` força `on`, `--ui-no-open` força abertura apenas por URL.
- `uiweb.ShouldAutoOpen()` (Go, usado por `ENVCTL_UI=auto`; o bootstrap Day-0 da Task 06 aplica o equivalente em PowerShell/Bash): exige terminal interativo (`golang.org/x/term.IsTerminal`, já no `go.mod` como indireto) + não `CI` + não sessão de serviço; Linux também exige `$DISPLAY` ou `$WAYLAND_DISPLAY` e ausência de `SSH_CONNECTION`/`SSH_TTY`. Windows: sessão `UserInteractive` não-`Service` com console anexado. Em headless/SSH/CI retorna `false` e **nunca** abre browser nem imprime `ssh -L` sem `--ui` explícito.
- `doctor --ui`: roda `appCtx.UIConsoleUC.Audit(ctx)` com `ProgressReporter` ligado ao SSE; **não** chama `renderReport` (a UI renderiza o relatório); mantém `doctor` sem `--ui` exatamente como hoje.
- `run <perfil|subsistema> --ui`: envolve a execução existente com `ProgressReporter` emitindo `EventStep` e `EventOutcome` (`ok`/`changed`/`skipped`/`failed`), sem alterar a lógica dos usecases.

## Passos
- [ ] Escrever testes RED: `TestUIFlagDoesNotChangeDefaultOutput`, `TestUIFlagStartsLoopbackServerAndShutsDownOnCancel`, `TestHeadlessUIPrintsForwardCommand`, `TestUINoOpenPrintsURL`.
- [ ] Rodar RED e colar a falha.
- [ ] Adicionar `--ui`/`--ui-no-open` em `root.go` e `UIConsoleUC` no `AppContext` (construído com `DoctorAuditUC`, `FSManager`, mapa `code -> func(ctx) error` dos usecases existentes e `Logger`).
- [ ] Implementar `runWithUI` com `signal.NotifyContext` e shutdown determinístico (sem vazamento de listener/subscriber).
- [ ] Ligar `doctor.go` e `run.go` ao caminho `--ui` (cada um passando o `start` do seu usecase).
- [ ] Rodar GREEN + gate da task + diff manual da saída sem `--ui`.

## Critérios de aceite (Dado/Quando/Então)
- Dado `envctl doctor` **sem** `--ui`, Quando executa, Então stdout e exit code são byte-idênticos aos da `main` (comparar saída capturada antes/depois da mudança).
- Dado `envctl doctor --ui --ui-no-open` em host headless, Quando executa, Então imprime URL `http://127.0.0.1:<port>/login?code=...` e `ssh -L <port>:127.0.0.1:<port> <host>`, sem tentar `xdg-open`, e encerra limpo ao receber `SIGINT`.
- Dado `envctl run providers --ui`, Quando uma etapa já está convergida, Então `EventOutcome{Outcome:"ok"}` é publicado; quando há divergência, `Outcome:"changed"`.
- Dado `--ui` ativo, Então nenhuma porta é aberta em `0.0.0.0` e o code one-time aparece apenas no stdout do terminal, nunca em arquivo ou log versionado.

## Verificação
```bash
# RED
go test ./internal/ui/cli -run 'TestUIFlag|TestHeadlessUI' -v
# GREEN
go test ./internal/ui/cli -v && go vet ./... && go build ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/envctl
golangci-lint run --new-from-rev=origin/main
```
Expected RED: `undefined: runWithUI` / `unknown flag: --ui`. Expected GREEN: todos PASS; lint sem findings novos.

## Rollback
`git checkout HEAD -- internal/ui/cli/root.go internal/ui/cli/doctor.go internal/ui/cli/run.go internal/ui/cli/run_help_test.go` + remover `ui_console.go`/`ui_console_test.go`. O caminho default nunca muda, então rollback não afeta máquinas já provisionadas.

## Resultado esperado
`envctl <comando> --ui` abre a janela local e transmite o comando em tempo real; sem a flag, o envctl continua sendo exatamente o CLI de hoje.
