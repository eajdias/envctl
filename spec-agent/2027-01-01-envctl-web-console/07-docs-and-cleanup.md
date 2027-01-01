# Task 07 — Documentação, gate final e limpeza dos protótipos

## Escopo
Sincronizar docs, registrar mudança no CHANGELOG, rodar o gate completo (Windows + VM Linux) e remover artefatos temporários. **Não entra:** código de produção novo nem alteração de bootstrap (Task 06).

## Arquivos
- modificar: `docs/architecture.md` (camada `internal/ui/web` + `internal/infra/uiweb` + `configs/web/`), `docs/os-and-agent-matrix.md` (linha UI: Windows desktop / Ubuntu Server headless / SSH), `docs/verification.md` (testes de segurança do servidor local e do Day-0), `CHANGELOG.md` (entrada sob `[Unreleased]`)
- remover: `docs/previews/design1-web-console.html`, `docs/previews/design1-web-console-v2.html`, `docs/previews/design1-web-console-v3.html` (incorporados em `configs/web/` na Task 03)
- remover após merge na `main`: `spec-agent/2027-01-01-envctl-web-console/` (conforme `AGENTS.md`: specs são temporárias, decisões vivem em ADR 0013, memória e CHANGELOG)

## Passos
- [ ] Atualizar `docs/architecture.md` sem inventar números de checks/pacotes (manifesto e código vencem a doc).
- [ ] Registrar em `docs/os-and-agent-matrix.md` o comportamento por OS: browser aberto em Win11/CachyOS desktop, `ssh -L` + link one-time em Ubuntu Server/SSH, `--ui` opt-in em todos; atualizar a linha de `run` se necessário.
- [ ] Adicionar em `docs/verification.md` os comandos de verificação da UI e o gate de segurança (`curl` com Origin/Host/CSRF inválidos → 403).
- [ ] Adicionar entrada em `CHANGELOG.md` sob `[Unreleased]` (não mover seções de versão; tags são do pipeline).
- [ ] Rodar o gate global e a prova viva de segurança + `doctor` em Windows e na VM Linux (skill `vm-validation`).
- [ ] Remover os 3 HTMLs de `docs/previews/` após confirmar que `configs/web/` os incorporou; remover a spec **somente após merge**.

## Critérios de aceite (Dado/Quando/Então)
- Dado `docs/verification.md`, Quando conferido contra o código, Então todos os comandos listados existem e refletem os gates reais do CI.
- Dado `envctl doctor --ui` rodando, Quando `curl -X POST -H "Origin: https://evil.test" http://127.0.0.1:<port>/api/approve` é enviado, Então **403**; Quando `Host: evil.test:<port>` → **403**; Quando sem `X-Envctl-CSRF` → **403**; Quando com cookie + CSRF válidos → **200**.
- Dado `envctl doctor` (sem `--ui`) no Windows e na VM Linux, Então 0 WARN/0 ERROR e comportamento idêntico ao da baseline.
- Dado `git status`, Então não há HTMLs de preview, spec pendente pós-merge, segredos ou arquivos gerados fora do escopo.

## Verificação
```bash
gofmt -l .
go build ./... && go vet ./... && go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/envctl
golangci-lint run --new-from-rev=origin/main
# na VM Linux (skill vm-validation): build cross, upload, doctor 100%, idempotência, smoke de LSPs/permissões
```
Evidência do `done`: colar saída dos comandos acima + saídas `curl` (403/200) + `doctor` Windows/VM na tabela de Status do `index.md`.

## Rollback
Docs e CHANGELOG são revertíveis por `git checkout HEAD -- <paths>`. Os protótipos removidos estão no histórico do commit anterior e podem ser recuperados por `git show <sha>:docs/previews/...` até o merge.

## Resultado esperado
Documentação e gates alinhados ao código, segurança provada ao vivo, e nenhum artefato temporário no repositório após merge.
