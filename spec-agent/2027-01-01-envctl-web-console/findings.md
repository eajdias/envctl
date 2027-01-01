# Findings — benchmark de UI para Web Console local

> Pesquisa realizada em 2027-01-01 via `websearch` (Exa) + leitura das docs oficiais.
> Só entra no plano o que muda decisão de arquitetura ou UX; o resto fica como contexto.

## 1. Prior art direto (CLIs com companion UI / doctor / provisionadores)

| Produto | Prática relevante | Decisão no envctl |
|---|---|---|
| [OpenCode Web](https://opencode.ai/docs/web/) | `opencode pair`: link one-time expira em 5 min, senha, bind localhost (49374 Linux / 28894 Windows), `ssh -L` documentado, faixas reservadas no Windows (`netsh interface ipv4 show excludedportrange`) | Task 02 (one-time + expiração) e Task 03 (porta `0` com retry + `ssh -L` headless) |
| [Tailscale device web interface](https://tailscale.com/docs/features/client/device-web-interface) | Abre **read-only**; mutação exige *check-mode* + sign-in; GUI nunca roda como root | Task 04 (`modo inspeção` → `check-mode` explícito) |
| [Quietdeck — localhost isn't safe by itself](https://quietdeck.ai/docs/guides/localhost-web-app) | CSRF (`fetch no-cors` dispara ação), DNS rebinding (burla `SameSite`), `SameSite` não isola portas; middleware único de Host/Origin | Task 02 (bloqueante) |
| [Quietdeck — propose/approve](https://quietdeck.ai/docs/guides/propose-approve) | Undo window de 3s antes de executar aprovação; `Approve All` editável; histórico de decisões | Task 04 (undo window + backups listados) |
| [Neural Inverse — CLI web](https://neuralinverse.io/docs/cli/web) | Cookie `HttpOnly; SameSite=Strict` com nome por porta, `Sec-Fetch-Site`, header `X-*-CSRF`, CSP `default-src 'none'`, sessão em memória, redirect fora de `/login?code=` | Task 02 (contrato completo de headers/cookie) |
| [Yerd Diagnostics](https://yerd.app/guide/diagnostics) | `Problems / Warnings / Info`, comando copiável por finding, `Re-check`, `Fix all` só para seguros, "Copy diagnostics" (log + hints) | Task 01 (`PrimaryAction`) e Task 04/05 (prioridade + copiar diagnóstico) |
| [Ansible idempotency](https://sysadmin.lk/blog/devops/ansible-idempotency-and-check-mode) | `ok / changed / skipped / failed`; `changed=0` na segunda execução é sucesso de primeira classe | Task 03/05 (vocabulário de outcomes no SSE e na aba "aplicar por parte") |
| [Tailscale Warnables](https://pkg.go.dev/tailscale.com/health) | `Code`, `Title`, `Severity`, `DependsOn` (dedup de causa raiz), `TimeToVisible`, `PrimaryAction`, `BrokenSince` | Task 01 (campos estruturados em `entity.Diagnostic` + `SuppressDependents`) |
| [Self-healing CLI repair UX](https://github.com/LH8PPL/core-memory-kit/blob/main/docs/research/2026-07-29-self-healing-cli-repair-ux.md) | `brew`/`flutter`/`npm`/`pnpm`/`claude doctor` são read-only; reparo em verbos explícitos (`dart fix --dry-run → --apply`, `flutter doctor --android-licenses`, `npm cache verify`); split (a) silencioso / (b) 1 confirmação / (c) advisory | Task 04: UI mostra `$ envctl run <subsistema>` e chama o usecase existente; INFO/manual nunca entra na fila de aprovação |
| [Wails v3](https://wails.io/whats-new/) / [Fyne](https://docs.fyne.io/started/cross-compiling) / [Gio](https://gioui.org/doc/install) | Wails v3.0 estável (26/10/2026, Go ≥1.26, WebView2/GTK4+WebKitGTK6, `purego` experimental); Fyne exige CGO+OpenGL; Gio sem CGO no Windows | **Rejeitado para o v1**: quebra `CGO_ENABLED=0`/binário único e não existe no Ubuntu Server headless |
| [Calm UI](https://itsmarta.co/magazine/calm-ui-for-complex-products), [Linear design reference](https://ping.design/inspo/linear/design.md), [OpenCode DESIGN.md](https://getdesign.md/opencode.ai/design-md) | Hierarquia, não densidade; uma ação primária; progressive disclosure; dark quiet / papel creme; hairlines; sem gradiente/sombra/ícones decorativos | Estética do `docs/previews/design1-web-console-v3.html` (aprovada) |

## 2. Por que a UI do v3 não basta sozinha

O protótipo valida a **interação** (erros → avisos → manuais, check-mode, undo, `Ctrl+K`, `ok/changed/skipped/failed`), mas não implementa:
1. Camada de segurança HTTP (CSRF/DNS rebinding/cookie/Origin) — sem isso, qualquer página aberta no browser pode disparar `--fix` no loopback.
2. Eventos estruturados do domínio (`Code`/`DependsOn`/`PrimaryAction`) — hoje `entity.Diagnostic` tem só `Category/System/Target/Details/FixHint`.
3. Transporte SSE, assets embutidos e detecção de headless/SSH.
4. Wiring dos usecases de reparo existentes, undo window e restauração de `.bak.*`.
5. `--ui` no CLI sem alterar o caminho default.

## 3. Restrições do repo confirmadas no código

- `.goreleaser.yml:14` → `CGO_ENABLED=0`, `goos: [linux, windows]`, `goarch: [amd64, arm64]`, binário + bootstrap scripts.
- `assets.go:12` → `//go:embed all:manifests all:configs`; arquivos em `configs/web/` entram no binário **sem alterar `assets.go`** e **não** são deployados para o home do usuário (deploy é guiado por `manifests/shell.yaml`).
- `internal/usecase/` não usa `pterm` (verificado por grep) — reporting passa por `repository.Logger` (`internal/domain/repository/interfaces.go`), o que permite adicionar `ProgressReporter` sem acoplar usecases a HTTP.
- `internal/domain/entity/models.go:243` → `Diagnostic` com 5 campos; `internal/domain/entity/diagnostic.go` centraliza os construtores `OK`/`Info`/`Warn`/`Error`.
- `internal/infra/filesystem/fs_manager.go:117` → `BackupPathFor` gera `<path>.bak.YYYYMMDD-HHMMSS` (com sufixo `-N` em colisão) e `WriteWithBackup` é a primitiva de escrita atômica.
- `docs/verification.md:17` → gate Go: `gofmt -l .`, `go build ./...`, `go vet ./...`, `go test ./...`, cross-compile Windows, `golangci-lint run --new-from-rev=origin/main`; CI em `ubuntu-latest` + `windows-latest`.
- **Day-0 a partir do GitHub (verificado nos bootstraps):**
  - `bootstrap.ps1:7` → `irm https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.ps1 | iex`; `bootstrap.sh:4` → `curl -fsSL .../bootstrap.sh | bash`.
  - `assets.go:12` (`//go:embed all:manifests all:configs`) garante que **tanto** o release baixado do GitHub **quanto** o fallback `git clone --depth 1 ... && go build ./cmd/envctl` (presente nos dois bootstraps) já embutem `configs/web/` — sem npm, CDN ou artefato extra.
  - `bootstrap.sh:5` e `:final` repassam `"$@"` → `curl ... | bash -s -- doctor --ui` já funciona sem alterar o script.
  - `bootstrap.ps1:final` monta `$ArgsList` só com `$Command`, `$Subsystem` (quando `$Command -eq "run"`) e `$DryRun` → **não repassa `--ui`**; exige detecção de GUI + switches (Task 06) para o one-liner do Windows abrir a UI automaticamente ao usuário novo.
  - O one-liner lê `main/bootstrap.ps1`, mas o binário vem de `releases/latest/download/...` → **a UI só chega ao Day-0 depois de cortar um release** que contenha `configs/web/` e `--ui` (Release Pipeline manual; nunca tag local).
  - Decisão de facilidade: **auto-UI no bootstrap Day-0** (com `-NoUI`/`--no-ui`), **CLI `--ui` opt-in** (com `ENVCTL_UI=auto`), para não abrir browser a partir dos agentes/CI que invocam `envctl doctor` e consomem stdout.
