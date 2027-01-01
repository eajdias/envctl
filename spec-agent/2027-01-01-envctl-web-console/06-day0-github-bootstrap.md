# Task 06 — Day-0 direto do GitHub (bootstrap + clone fresco)

## Escopo
Garantir que um **usuário novo**, executando **literalmente** `irm https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.ps1 | iex` (ou o equivalente Linux), já tenha acesso à UI no PC — sem clonar, sem visitar a página de releases, sem instalar frontend/npm/WebView e sem flag obrigatória. **UI automática em sessão gráfica interativa; headless em servidor/SSH/CI.** **Não entra:** mudança no `.goreleaser.yml` (o release já carrega `configs/web/` via `//go:embed all:configs`).

## Arquivos
- modificar: `bootstrap.ps1` (detecção de GUI interativa; `[switch]$NoUI`, `[switch]$UI`, `[switch]$UINoOpen`; repasse em `$ArgsList`; manter parâmetros existentes idênticos)
- modificar: `bootstrap.sh` (mesma detecção + `--no-ui`/`--ui`/`--ui-no-open` encaminhados ao binário, preservando `"$@"` e o default `run all`)
- modificar: `docs/guides/getting-started.md` (Day-0 com UI automática, opt-out, `--ui-no-open`/SSH, prompt do Firewall do Windows no primeiro bind loopback)
- modificar: `README.md` (comando único de UI no topo, sem duplicar o guia)
- testar: `bootstrap.ps1` via `Invoke-ScriptAnalyzer` + smoke; `bootstrap.sh` via `shellcheck`/`shfmt` + smoke

## Contrato (já confirmado no código)
- `bootstrap.ps1:7` → `irm https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.ps1 | iex`: baixa automaticamente `envctl-windows-<arch>.zip` de `releases/latest` (`gh release download` → HTTPS direto → fallback `git clone --depth 1 && go build ./cmd/envctl`) e executa `run all`. **O usuário não clona nem baixa nada manualmente.**
- `assets.go:12` → `//go:embed all:manifests all:configs`: `configs/web/` entra em **todo** build, inclusive no fallback de compilação do próprio bootstrap.
- `bootstrap.ps1` hoje monta `$ArgsList` só com `$Command`, `$Subsystem` (se `run`) e `$DryRun` — não repassa `--ui`.
- `bootstrap.sh` já repassa `"$@"`, então `curl ... | bash -s -- doctor --ui` já funciona; falta só a detecção automática no default sem args.

## Detecção de GUI interativa (bootstrap)
| Sinal | Windows (`bootstrap.ps1`) | Linux (`bootstrap.sh`) |
|---|---|---|
| Sessão gráfica | `[Environment]::UserInteractive -eq $true` e `$env:SESSIONNAME -ne "Service"` | `-n "$DISPLAY"` ou `-n "$WAYLAND_DISPLAY"` |
| Interatividade | console anexado (`[Console]::IsInputRedirected -eq $false`) | `[ -t 0 ] && [ -t 1 ]` |
| Exclusões | `$env:CI`, `$env:GITHUB_ACTIONS`, sessão de serviço/sistema | `$env:CI`, `$env:GITHUB_ACTIONS`, `$SSH_CONNECTION`/`$SSH_TTY` |
| Resultado | passa `--ui` no Day-0 | passa `--ui` no Day-0 |
| Sem GUI / SSH / CI | **nenhuma flag**: permanece headless, sem erro e sem `xdg-open` | idem |
| Opt-out | `-NoUI` | `--no-ui` |
| Forçar | `-UI` / `-UINoOpen` | `--ui` / `--ui-no-open` |

Regra: a detecção só decide o **bootstrap Day-0**; o CLI `envctl` continua `--ui` opt-in (com `ENVCTL_UI=auto|on|off` como opção persistente do operador).

## Passos
- [ ] Escrever verificação RED: `irm ... | iex` / `bootstrap.ps1` sem args **não** adiciona `--ui` ainda; `bootstrap.sh` sem args **não** adiciona `--ui`; `Invoke-ScriptAnalyzer`/`shellcheck` como baseline.
- [ ] Rodar RED e registrar a evidência.
- [ ] Implementar a detecção da tabela + `-UI`, `-NoUI`, `-UINoOpen` no `bootstrap.ps1`, anexando `--ui`/`--ui-no-open` a `$ArgsList` após os parâmetros existentes.
- [ ] Implementar a detecção equivalente + `--ui`/`--no-ui`/`--ui-no-open` no `bootstrap.sh`, preservando o repasse de `"$@"` e a ordem dos argumentos quando nenhuma opção de UI é passada.
- [ ] Documentar no `README.md` e em `docs/guides/getting-started.md`:
  - Windows: `irm https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.ps1 | iex` (UI abre sozinha no desktop; `-NoUI` desliga; `-UINoOpen` mostra só a URL);
  - Linux desktop: `curl -fsSL .../bootstrap.sh | bash` ( idem; `--no-ui` desliga);
  - clone fresco com Go: `git clone --depth 1 ... && cd envctl && go run ./cmd/envctl doctor --ui`;
  - servidor sem GUI/SSH: permanece headless; `envctl doctor --ui --ui-no-open` imprime `ssh -L <porta>:127.0.0.1:<porta> <host>` + link one-time.
- [ ] Observar no guia que o Windows pode exibir o prompt do Firewall na primeira escuta em `127.0.0.1` (permitir só rede privada) e que o code one-time expira em 5 min.
- [ ] Rodar GREEN + validação de scripts + smoke Day-0 (GUI e headless simulados).

## Critérios de aceite (Dado/Quando/Então)
- Dado `bootstrap.ps1` sem args numa sessão Windows interativa com GUI, Quando monta `$ArgsList`, Então contém `@("run", "all", "--ui")`; com `-NoUI`, volta a `@("run", "all")`.
- Dado `bootstrap.ps1` em sessão de serviço/CI ou sem console interativo, Quando monta `$ArgsList`, Então **não** contém `--ui` e não abre browser.
- Dado `bootstrap.sh` sem args com `$DISPLAY` + TTY, Quando executa, Então repassa `"run all --ui"`; sem `$DISPLAY`/`$WAYLAND_DISPLAY` ou com `SSH_CONNECTION`/`CI`, Então repassa `"run all"` sem `--ui`.
- Dado um clone fresco do GitHub **sem** `npm install`, sem build frontend e sem binário de release, Quando `go run ./cmd/envctl doctor --ui` roda, Então a UI é servida a partir de `configs/web/` embutido e abre no browser (ou imprime `ssh -L` em headless).
- Dado o binário baixado pelo one-liner do GitHub (Windows e Linux), Quando o bootstrap termina em desktop, Então a UI já está aberta sem download adicional nem flag.
- Dado `Invoke-ScriptAnalyzer -Path bootstrap.ps1`, `shellcheck bootstrap.sh` e `shfmt -d bootstrap.sh`, Então zero WARNING/ERROR.

## Verificação
```bash
# RED: auto-UI e -NoUI/-UI ainda não existem → `--ui` ausente no "Launching:" do bootstrap
# GREEN:
Invoke-ScriptAnalyzer -Path bootstrap.ps1
shellcheck bootstrap.sh && shfmt -d bootstrap.sh
# smoke Day-0 (clone fresco, sem node/npm):
git clone --depth 1 https://github.com/eajdias/envctl.git "$TMP/envctl-day0"
(cd "$TMP/envctl-day0" && go run ./cmd/envctl doctor --ui --ui-no-open)   # imprime URL/forward, encerra com Ctrl-C
# detecção headless / opt-out (sem mutação: --dry-run / -DryRun):
env -u DISPLAY -u WAYLAND_DISPLAY bash bootstrap.sh --dry-run
env DISPLAY=:0 SSH_CONNECTION='1 2 3 4' bash bootstrap.sh --dry-run
env DISPLAY=:0 bash bootstrap.sh --dry-run --no-ui
# Windows (comparar a linha "Launching:"; -DryRun evita mutação):
& ./bootstrap.ps1 -DryRun
& ./bootstrap.ps1 -DryRun -NoUI
$env:CI='1'; & ./bootstrap.ps1 -DryRun; Remove-Item Env:CI
```
Cada comando acima imprime a linha `Executing:` / `Launching:` com os argumentos montados; a verificação é conferir presença/ausência de `--ui` em cada cenário.

## Rollback
`git checkout HEAD -- bootstrap.ps1 bootstrap.sh README.md docs/guides/getting-started.md`. Nenhum dado do usuário é tocado; `-NoUI`/`--no-ui` restaura o comportamento textual do Day-0.

## Resultado esperado
Usuário novo, vindo direto do GitHub, executa um comando no terminal e já vê a UI no PC em Windows 11 e Linux desktop; em servidor headless recebe o comando de port-forward em vez de erro.
