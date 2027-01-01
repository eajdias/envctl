# ADR 0013: Web Console local (`--ui`) — servidor loopback + SSE com assets embutidos

## Status
Aceito (Accepted) — 2027-01-01. Implementação rastreada na spec
`spec-agent/2027-01-01-envctl-web-console/` (temporária, removida no merge).

## Contexto
O envctl é um CLI (Cobra + PTerm) sem nenhuma janela: toda interação é stdout
ANSI e flags (`--fix`, `--diff`, `--dry-run`). O pedido é executar um comando no
terminal e abrir uma **janela UI interativa** para ele — inclusive para um
usuário novo, direto do GitHub, sem clonar nem baixar artefatos manualmente.

Restrições do projeto:
- release é **binário único** com `CGO_ENABLED=0` para `linux/windows × amd64/arm64`
  (`.goreleaser.yml`), assets embutidos via `//go:embed` (`assets.go`);
- Ubuntu Server **não tem ambiente gráfico** e é alvo de SSH (matriz §0);
- auditoria read-only por padrão, `--fix` opt-in, nenhum segredo no repo
  (`docs/vision.md` §5);
- usecases não dependem de `pterm` — reporting passa por `repository.Logger`.

Alternativas avaliadas:
- **Janela nativa (Wails v3 / Fyne / Gio / WebView):** quebra `CGO_ENABLED=0`
  ou exige runtime de desktop (WebView2 / GTK4+WebKitGTK6), não roda no Ubuntu
  Server e adiciona um segundo artefato de release. Rejeitada no v1.
- **PTY no browser (xterm.js):** preserva o ANSI, mas não dá ações semânticas
  (diff/apply por item) sem uma segunda camada e exige ConPTY no Windows.
- **TUI em nova janela de terminal:** mantém o DNA do CLI, mas não é janela
  gráfica e o spawn de terminal é frágil por OS.
- **Web local + SSE:** stdlib + `go:embed`, sem dependência nova, roda em
  qualquer host e o cliente (browser) fica na estação — inclusive via `ssh -L`.

## Decisão
1. **Transporte:** `net/http` em loopback literal (`127.0.0.1:0` / `[::1]`)
   com escuta efêmera, SSE em `/events` e assets em `configs/web/` embutidos por
   `//go:embed all:configs` (`assets.go`).
2. **Segurança é requisito bloqueante:** validação de `Host`, `Origin` e
   `Sec-Fetch-Site`; código one-time de 256 bits (TTL 5 min) trocado por cookie
   `HttpOnly; SameSite=Strict` com nome por porta e header `X-Envctl-CSRF` em
   mutações; CSP `default-src 'none'`; `X-Frame-Options: DENY`; sessão apenas em
   memória; nunca bind em `0.0.0.0` por default.
3. **Mutação só com check-mode:** `doctor --ui` abre em modo inspeção
   (read-only); aplicar exige confirmação com os comandos exatos, espera uma
   janela de undo de 3s e altera estado **apenas** chamando os usecases
   existentes via `Diagnostic.PrimaryAction` — a UI não cria canal de reparo
   paralelo. `INFO`/manual nunca é auto-fixável.
4. **Contratos de domínio:** `entity.Diagnostic` ganha `Code`, `DependsOn` e
   `PrimaryAction` (campos opcionais, zero value byte-idêntico ao atual);
   `repository.ProgressReporter`/`ProgressEvent` carregam eventos
   (`audit.*`, `run.step`, `run.outcome` com `ok|changed|skipped|failed`,
   `run.backup`, `session.done`).
5. **Ativação:** no CLI, `--ui` (e `--ui-no-open`) é opt-in explícito, com
   `ENVCTL_UI=auto|on|off` como preferência do operador, preservando stdout
   byte-idêntico para agentes/CI/scripts. No bootstrap Day-0
   (`bootstrap.ps1`/`bootstrap.sh`), a UI abre automaticamente em sessão
   gráfica interativa, com `-NoUI`/`--no-ui` para desligar; headless/SSH/CI
   permanece texto (e `--ui-no-open` imprime `ssh -L` + link one-time).
6. **Backups restauráveis:** os `.bak.YYYYMMDD-HHMMSS` existentes são listados e
   restauráveis pela UI via `filesystem.WriteWithBackup` (backup do estado atual
   antes de restaurar).

## Consequências
- O binário continua único e `CGO_ENABLED=0`; a UI chega em todos os canais
  (release, fallback `git clone && go build` do bootstrap, `go run` de clone
  fresco) sem npm, CDN ou artefato extra.
- O Day-0 via `irm .../bootstrap.ps1 | iex` só entrega a UI depois que um
  release cortado pelo Release Pipeline incluir `configs/web/` e `--ui`; o
  one-liner lê `main/bootstrap.ps1` mas o binário vem de `releases/latest`.
- Histórico persistente entre processos e visão de frota multi-OS ficam fora
  deste ADR (roadmap §5 e §4); reabrir a UI volta a auditar do zero.
- Mudança deliberada de UX no bootstrap (Day-0 abre browser em desktop);
  mitigada por `-NoUI`/`--no-ui`, detecção de interatividade e texto integral
  do terminal preservado.
