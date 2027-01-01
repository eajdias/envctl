# Task 02 — Segurança do servidor local (bloqueante)

## Escopo
Middleware HTTP de loopback **antes** de qualquer handler de mutação. **Não entra:** SSE, UI, handlers de negócio, abertura de browser. Nenhuma rota de escrita pode ser adicionada nas tasks seguintes sem passar por este middleware.

## Arquivos
- criar: `internal/infra/uiweb/security.go`, `internal/infra/uiweb/security_test.go`

## Interfaces
```go
package uiweb

type Policy struct {
    Port        int           // porta efêmera (>0) escolhida pelo listener
    CodeTTL     time.Duration // default 5 * time.Minute
    SessionName string        // "envctl_session_<port>"
    CSRFName    string        // "envctl_csrf_<port>"
}
func ListenLoopback() (net.Listener, int, error)         // "127.0.0.1:0"; nunca "localhost"/"0.0.0.0"
func NewSigninCode(p Policy) (string, error)              // 32 bytes crypto/rand, hex/base64url, uso único, TTL
func SecurityMiddleware(next http.Handler, p Policy) http.Handler
func IssueSession(w http.ResponseWriter, r *http.Request, p Policy) error // consome ?code=, 302 "/", HttpOnly+SameSite=Strict cookie
// variáveis de teste (package-internal): codeStore, sessionStore em memória
```
Regras do middleware:
1. `Host` deve ser exatamente `127.0.0.1:<port>` ou `[::1]:<port>` (rejeita `localhost`, hostname arbitrário e DNS rebinding → 403).
2. `Origin`, quando presente, deve ser igual ao origin do servidor; `Sec-Fetch-Site` deve ser `same-origin` ou `none` (rejeita `cross-site` e `same-site` → 403).
3. Requisições de estado (`POST`/`PUT`/`PATCH`/`DELETE`) exigem cookie de sessão válido **e** header `X-Envctl-CSRF` igual ao cookie legível `envctl_csrf_<port>` (comparação `subtle.ConstantTimeCompare`).
4. `GET /login?code=...` consome o código uma vez (TTL 5 min, máx. 10 tentativas/min por IP) e redireciona 302 para `/`, removendo o code da barra; sessões vivem só em memória (restart desloga).
5. Headers em toda resposta: `Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `X-Content-Type-Options: nosniff`.

## Passos
- [ ] Escrever testes RED: host rebinding, Origin cross-site, `Sec-Fetch-Site`, CSRF ausente/inválido, code reusado/expirado, rate-limit, CSP headers, `ListenLoopback` recusando bind não-loopback.
- [ ] Rodar RED e registrar a falha.
- [ ] Implementar `ListenLoopback`, store em memória com mutex + expiração, `IssueSession` e `SecurityMiddleware`.
- [ ] Rodar GREEN + `go vet` + `go build` + `gofmt`.

## Critérios de aceite (Dado/Quando/Então)
- Dado `POST /api/approve` com `Origin: https://evil.test` ou `Host: evil.test:<port>` ou `Sec-Fetch-Site: cross-site`, Quando o middleware recebe, Então responde **403** e o handler `next` **não é chamado** (mesmo com cookie+CSRF válidos).
- Dado cookie de sessão válido mas sem `X-Envctl-CSRF` (ou divergente), Quando `POST`, Então **403**.
- Dado `?code=` válido, Quando aberto 1x → **302 /** + `Set-Cookie` HttpOnly/SameSite=Strict; Quando reaberto → **401/403**; após TTL → **401/403**.
- Dado `GET /` sem sessão, Então **401** (ou página `/login` estática sem dados/rotas de mutação).
- Dada chamada a `ListenLoopback`, Então o endereço é `127.0.0.1:<porta>` efêmera (nunca `localhost`, nunca `0.0.0.0`).

## Verificação
```bash
# RED
go test ./internal/infra/uiweb -run 'TestSecurity|TestListenLoopback|TestSignin' -v
# GREEN
go test ./internal/infra/uiweb -race -v && go vet ./internal/infra/uiweb && go build ./...
gofmt -l internal/infra/uiweb
```
Expected RED: `undefined: ListenLoopback` / `undefined: SecurityMiddleware`. Expected GREEN: todos PASS, inclusive sob `-race`.

## Rollback
Remover `internal/infra/uiweb/`. Nenhum arquivo existente é modificado.

## Resultado esperado
Nenhuma rota de mutação pode ser alcançada por página cross-origin, DNS rebinding ou CSRF; gate de segurança documentado e testado antes de existir qualquer handler de negócio.
