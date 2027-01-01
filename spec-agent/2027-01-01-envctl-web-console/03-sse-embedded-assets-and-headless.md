# Task 03 — Servidor SSE, assets embutidos e detecção headless/SSH

## Escopo
Transporte de eventos, front-end embutido e abertura de janela com fallback para ambientes sem GUI. **Não entra:** lógica de aprovação/undo nem chamada a usecases de reparo (Task 04). Nenhuma dependência Go nova (`CGO_ENABLED=0`, stdlib + `repository.ProgressReporter`).

## Arquivos
- criar: `internal/infra/uiweb/server.go`, `opener.go`, `server_test.go`, `opener_test.go`
- criar: `configs/web/index.html`, `configs/web/app.css`, `configs/web/app.js` (base: `docs/previews/design1-web-console-v3.html`, adaptado para SSE real; dark default, tema claro, erros→avisos→manuais, `Ctrl+K`, `aria-live`, `prefers-reduced-motion`, "aplicar por parte" com `ok/changed/skipped/failed`, "Copiar diagnóstico")
- modificar: nenhum em `assets.go` (`//go:embed all:configs` já cobre `configs/web/`)

## Interfaces
```go
package uiweb

type Server struct { /* listener, Policy, reporters, assets, history, ctx */ }
func NewServer(p Policy, assets fs.FS) (*Server, error)        // usa ListenLoopback(); gera code one-time
func (s *Server) Port() int                                   // porta efêmera em uso
func (s *Server) SigninURL() string                           // http://127.0.0.1:<port>/login?code=<one-time>
func (s *Server) Close() error                                // libera o listener
func (s *Server) Subscribe() <-chan repository.ProgressEvent  // fan-out thread-safe, buffer 64 + drop-oldest
func (s *Server) Publish(repository.ProgressEvent)            // histórico limitado a 200 + fan-out
func (s *Server) Handler() http.Handler                       // Security.Middleware + rotas abaixo
func (s *Server) Serve(ctx context.Context) error             // desliga no cancel
// Rotas: GET /login (Security), GET /{$} (index.html), GET /app.css, GET /app.js,
//        GET /events (text/event-stream, JSON de ProgressEvent + heartbeat 15s),
//        GET /api/state ({"events": [...]} snapshot para reconexão)
func OpenBrowser(url string) error
func Headless() bool                                          // runtime.GOOS + TTY + DISPLAY/WAYLAND_DISPLAY/SSH/CI/SESSIONNAME
func ForwardHint(url string) string                           // "ssh -L <port>:127.0.0.1:<port> <host>" + url + nota one-time
```
`assets` é `fs.Sub(appCtx.EmbeddedFS, "configs/web")` (Task 05); `configs/web` respeita a CSP `script-src 'self'; style-src 'self'` — sem `<script>`/`<style>` inline nem `style="..."` no HTML/JS. `ProgressEvent` e `Diagnostic` ganharam tags JSON (`type`, `backup_path`, `primary_action`, …).
`configs/web/` é servido por `fs.Sub(appCtx.EmbeddedFS, "configs/web")` — **nunca** deployado no home do usuário (`manifests/shell.yaml` não o declara).

## Passos
- [ ] Escrever testes RED: `/events` recebe eventos publicados, `/` e `/app.*` servidos do `EmbeddedFS`, `OpenBrowser` não é chamado em headless, `ForwardHint` contém `ssh -L` e a porta correta, `Serve` encerra no cancel do context.
- [ ] Rodar RED e colar a falha.
- [ ] Implementar `Server` com fan-out por subscriber, `text/event-stream` (`Cache-Control: no-cache`, `X-Accel-Buffering: no`, heartbeat 15s) e limpeza de subscribers no disconnect/cancel.
- [ ] Implementar `opener.go`: Windows `cmd /c start "" <url>`, Linux `xdg-open`, macOS `open`; quando `Headless()`, retornar nil e imprimir `ForwardHint` no stdout.
- [ ] Criar `configs/web/` a partir do protótipo aprovado, ligando renderização ao snapshot `/api/state` + stream `/events` (sem stills simulados).
- [ ] Rodar GREEN + `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/envctl` + `gofmt`.

## Critérios de aceite (Dado/Quando/Então)
- Dado um subscriber conectado em `GET /events`, Quando `Publish(ProgressEvent{Type: EventDiagnostic})`, Então o cliente recebe o JSON do evento em `data:` antes de 1s.
- Dado `appCtx.EmbeddedFS`, Quando `GET /`, `/app.css`, `/app.js`, Então responde 200 com os assets do binário, offline, sem requisição externa (CSP já bloqueia externos na Task 02).
- Dado `Headless() == true` (sem display), Quando `OpenBrowser` é chamado, Então não executa subprocesso e retorna nil; `ForwardHint` contém `ssh -L <port>:127.0.0.1:<port>` e o `SigninURL`.
- Dado `ctx` cancelado, Quando `Serve` está ativo, Então todos os subscribers são fechados e o listener é liberado.

## Verificação
```bash
# RED
go test ./internal/infra/uiweb -run 'TestSSE|TestEmbeddedAssets|TestHeadless|TestForwardHint|TestServeShutdown' -v
# GREEN
go test ./internal/infra/uiweb -race -v && go vet ./internal/infra/uiweb && go build ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/envctl
gofmt -l internal/infra/uiweb
```
Expected RED: `undefined: NewServer` / `undefined: Headless`. Expected GREEN: todos PASS; binário Windows compila com `CGO_ENABLED=0`.

## Rollback
Remover `internal/infra/uiweb/server.go`, `opener.go`, testes e `configs/web/`. Nenhum arquivo pré-existente é alterado.

## Resultado esperado
Servidor local funcional, offline, com SSE e UI embutida no mesmo binário; falha graciosa e instrução de port-forward em Ubuntu Server/SSH.
