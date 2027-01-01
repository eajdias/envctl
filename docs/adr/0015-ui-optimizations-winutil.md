# ADR 0015: Aba "Debloat & otimizações" detectada por OS + extra WinUtil (Chris Titus)

## Status
Aceito (Accepted) — 2027-01-01.

## Contexto
O debloat e as otimizações existiam só em comandos de terminal (`run debloat`,
`run performance`, `run tweaks`, `run cleanup`), sem lugar próprio na UI. O dono
pediu uma aba/guia dedicada com **detecção automática de OS** para apresentar as
opções aplicáveis, e o debloat extra do **Chris Titus Tech WinUtil** (preset
Standard) incorporado ao envctl com o comando exato
`& ([ScriptBlock]::Create((irm https://christitus.com/win))) -Preset Standard`,
com crédito ao projeto (https://github.com/ChrisTitusTech/winutil, MIT).

## Decisão
- **Catálogo no backend:** `buildOptimizationOptions(platform, profile, profileErr, counts)`
  (`internal/ui/cli/optimizations.go`) gera `OptimizationOption` conforme
  `entity.DetectedPlatform()` + perfil de performance do manifesto; a UI só
  renderiza o catálogo recebido (`GET /api/optimizations`, campos
  `platform`/`optimizations` em `GET /api/console`) — nunca hardcoda OS.
  - Windows: `windows.debloat` (`envctl run debloat`), `windows.tweaks`
    (`envctl run tweaks`), `windows.winutil` (`envctl run winutil`, external,
    crédito/link/comando-fonte exatos), `cleanup` (`envctl run cleanup`).
  - Linux: `linux.performance` (`envctl run performance`, Ubuntu Server ≥ mínimo
    do manifesto ou CachyOS), `linux.debloat` (`envctl run performance
    --debloat-only`, somente Ubuntu/Debian com perfil ubuntu-server),
    `cleanup`; quando não aplicável o card aparece indisponível com o motivo
    (ex.: mínimo de release do manifesto).
  - Outros OS: somente `cleanup`.
- **Execução só por confirmação explícita:** `POST /api/optimizations/run`
  (check-mode com comandos exatos, risco, exigência de Administrador, aviso de
  script externo/sem undo) chama `UIConsoleUseCase.RunOptimization`, que emite
  `run.step`/`run.outcome`/`session.done` no SSE, aceita uma execução por vez e
  usa os usecases idempotentes existentes.
- **CLI `envctl run winutil`:** Windows-only (skip informativo em outros OS),
  imprime crédito/fonte/comando e executa exatamente
  `powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "& ([ScriptBlock]::Create((irm https://christitus.com/win))) -Preset Standard"`;
  `-DryRun` apenas mostra o comando.
- **Crédito:** a UI e a documentação creditam **Chris Titus Tech — WinUtil (MIT)**
  com link para o repositório; o comando externo continua sendo baixado de
  `christitus.com/win` só sob ação explícita do usuário.

## Consequências
- O WinUtil é código de terceiros baixado em runtime: não há undo pelo envctl;
  o card/confirmação avisa isso e exige check-mode. Nada roda em bootstrap nem
  em `run all`.
- Novas opções/OS entram no builder + runners (mesmo ponto para UI e testes);
  `doctor` continua read-only e não executa debloat.
- `cleanup` fica disponível em qualquer OS e reutiliza `CleanupOpenCodeUC` +
  `TempHygieneUC`.
