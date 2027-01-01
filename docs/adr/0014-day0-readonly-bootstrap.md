# ADR 0014: Day-0 somente leitura — bootstrap instala, audita (snapshot) e abre a UI sem provisionar

## Status
Aceito (Accepted) — 2027-01-01. Substitui o default histórico do bootstrap
(`run all` implícito) a partir da v2.4.0.

## Contexto
Até a v2.3.0, `irm .../bootstrap.ps1 | iex` e `curl .../bootstrap.sh | bash`
instalavam o envctl e em seguida executavam `run all` (perfil completo),
alterando pacotes, registro, configs e shell sem confirmação explícita. O dono
definiu que o primeiro contato deve ser seguro: instalar o binário, rodar o
analisador (`doctor --diff`, read-only), guardar o resultado para consulta
agora (`doctor --last`) e no futuro (histórico) e abrir a UI quando houver
ambiente gráfico; qualquer escrita no SO só acontece por ação explícita na UI
(check-mode) ou por comandos de terminal específicos.

## Decisão
- Default sem argumentos do bootstrap (Windows e Linux) = `envctl doctor --diff`
  com `--ui` automático em sessão gráfica interativa; em headless roda só o
  texto e encerra (sem servidor).
- Provisionamento continua explícito: `-Command run`/`-Subsystem <nome>`
  (Windows), `bash -s -- run ...` (Linux), ou pela UI/terminal.
- Toda auditoria concluída (CLI, UI ou `--fix`) grava um snapshot JSON em
  `~/.envctl/audits/audit-YYYYMMDD-HHMMSS.json` e atualiza
  `~/.envctl/audits/latest.json` (schema versionado com `generated_at`,
  `envctl_version` e `report`, incluindo `diffs` quando `--diff` está ativo).
  `envctl doctor --last` relê o último snapshot sem re-auditar. Falha de
  escrita do snapshot é WARN de log e não derruba a auditoria.
- O histórico vive no diretório de estado do envctl (`~/.envctl`); o único
  efeito de instalação é o já existente (`%LOCALAPPDATA%\envctl` no Windows /
  `~/.local/bin` no Linux + PATH do usuário).

## Consequências
- Breaking change de UX no Day-0 (v2.4.0): o one-liner não provisiona mais por
  omissão; para convergir use `envctl run all` (ou `-Command run` no
  bootstrap) ou aplique pela UI.
- O primeiro `doctor` salva o estado inicial; `doctor --last` e os arquivos de
  histórico permitem consultar/comparar depois sem rodar auditoria.
- A UI em desktop abre já em modo inspeção (read-only); aplicar continua
  exigindo check-mode explícito, undo window de 3 s e backups restauráveis.
