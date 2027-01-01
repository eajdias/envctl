# Verificação (comandos do projeto + CI)

Não há verificador local universal neste projeto (removido — ADR
[0010](adr/0010-sem-verificador-local-universal.md)). A verificação é:

1. **Localmente, os comandos do próprio projeto** — rápidos, com o
   toolchain que o projeto já fixou. É o feedback do dia a dia e a
   evidência que o subagente `verifier` coleta.
2. **O CI do repositório é o gate autoritativo** — ambiente limpo,
   reproduzível, impossível trocar por skip local. Verde local não
   substitui CI verde.

## Comandos por stack

| Stack | Local (escopo) |
| :--- | :--- |
| Go | `gofmt -l .` · `go build ./...` · `go vet ./...` · `go test ./...` · `GOOS=windows go build/vet ./...` (cross-compile) · `golangci-lint run --new-from-rev=origin/main` (só findings novos nos arquivos tocados) |
| Node/TS | o script `lint` declarado em `package.json` (via `packageManager`/lockfile) · `tsc --noEmit` (com `tsconfig.json`) · ESLint/Prettier locais nos arquivos alterados |
| Python | `ruff check` nos alterados · `mypy .` se o projeto configurou · `pytest -q` (exit 5 = sem testes, não é falha) |
| Shell | `shellcheck` e `shfmt -d` nos `*.sh` alterados |
| SQL | `sqlfluff lint` nos `*.sql` alterados, com dialeto configurado no projeto |
| Docker | `hadolint` se `Dockerfile*` mudou |
| PowerShell | `Invoke-ScriptAnalyzer` nos alterados · `Invoke-Pester -CI` se há `*.Tests.ps1` |

### Gate da UI local (`--ui`, ADR 0013)

Além do gate Go acima, mudanças no console web (`internal/infra/uiweb`,
`internal/usecase/ui_console.go`, `internal/ui/cli/ui_console.go`,
`configs/web/`) exigem:

```bash
go test ./internal/domain/... ./internal/infra/uiweb ./internal/usecase ./internal/ui/cli -v
go test ./internal/usecase -run 'TestSaveAudit|TestLoadLatest|TestDoctorAuditUseCaseHistory' -v
go test ./internal/usecase -run 'TestUIConsoleRunOptimization' -v
go test ./internal/ui/cli -run 'TestBuildOptimizationOptions|TestWinUtil|TestRunCommandRegistersWinUtil' -v
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/envctl
# prova viva do servidor local (binário real em headless):
# 1. envctl doctor --ui --ui-no-open  -> imprime ssh -L <porta>:127.0.0.1:<porta> + link one-time
# 2. curl -s -c cookies.txt -L "<link>"                      -> 200 (index.html)
# 3. curl -s -b cookies.txt http://127.0.0.1:<porta>/app.js  -> 200
# 4. POST /api/audit sem header X-Envctl-CSRF                 -> 403
# 5. POST /api/audit com cookie + X-Envctl-CSRF               -> 200
# 6. mesmo POST com Origin: https://evil.test                -> 403
# 7. GET /api/console com Host: evil.test                     -> 403
# 8. reutilizar o mesmo ?code=                                -> 401
```
Os testes de `configs/web` também travam CSP: `index.html`/`app.js` não podem
conter `<style>`/`<script>` inline nem `style="..."` (CSP `script-src 'self'`,
`style-src 'self'`).

Regras de escopo (o que o antigo verificador automatizava, agora
explícito):

- **Linters/formatadores**: só nos arquivos que a mudança toca
  (committed-não-pushed + working tree) — `gofmt -l .` é a exceção
  por ser operação de módulo.
- **Type checks e testes**: repo inteiro — é onde está o sinal.
- **Script `lint` declarado no `package.json` é a autoridade do
  projeto** e pode derrubar o gate; lint inferido sem script explícito
  é advisory local.
- Ferramenta resolve do projeto primeiro (`node_modules/.bin`,
  `.venv/bin`), depois `uv run`, depois o PATH; ferramenta ausente é
  skip nomeado no relatório, nunca pass silencioso.

## Papéis

- **Subagente `verifier`**: roda os comandos acima, devolve saída
  real (`GATE GREEN | GATE RED | GATE NOT RUN`), nunca edita código
  para fazer check passar. Check que não rodou é `NOT RUN`, não pass.
- **Projeto com definição própria de "pronto"**: um
  `.envctl/verify.sh` executável no projeto é o gate dele — rode-o
  diretamente (`./.envctl/verify.sh`); o envctl não fornece runner.
- **Automação é do projeto**: hook local do repositório, script, CI
  ou task runner chamam os comandos acima. O envctl não instala hooks
  nem gates globais (v2 — ADR 0009): um `core.hooksPath` global
  sobrepunha o `.git/hooks` de todo repositório e silenciava os hooks
  dos outros projetos. O `doctor` audita a ausência desse wiring
  legado (`~/.config/git/hooks`).
