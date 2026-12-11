---
name: task-hang-watchdog
description: >-
  Prevenir e recuperar comando travado ou tarefa presa: timeout, execução em background, log
  persistente e interrupção pelo id do runtime.
when_to_use: >-
  Comando longo ou não interativo, servidor, watcher, build longo, ou algo que simplesmente parou
  de responder.
license: MIT
---


# Task & Terminal Hang Watchdog

Evite que um comando ou subagente trave a sessão — e, se travar, recupere o controle
sem perder trabalho.

## OpenCode

- Comando longo: tool `shell` com `timeout` explícito; não existe task em background
  gerenciada por tool, então o que precisar sobreviver ao turno vai para log no
  scratch (`/tmp`, subdir por tarefa) e é lido depois.
- Recuperação de sessão travada: skill `subagent-supervision` (interrupt de
  `sessionID`); processo externo só com PID rastreado, verificado por
  `ps`/command line, com SIGTERM antes de SIGKILL.

## Prevenção

1. **Classifique o comando.** Read-only (`git status`, `ls`, `rg`, `cat`) não espera
   input. Comandos que removem arquivos, instalam pacotes ou abrem prompt exigem flags
   não interativas (`-y`, `--yes`, `--force`) e aprovação quando o runtime pedir.
2. **Defina timeout real.** No OpenCode o timeout é parâmetro da tool shell; sem ele,
   um comando longo segura a sessão inteira.
3. **Saída longa vira log** no scratch (`/tmp`), em subdir por tarefa —
   nunca no repositório.
4. **Prompt interativo não se responde por adivinhação.** SSH, sudo com senha e TTY
   usam o runtime local (ver `code-playbooks/references/infra.md`).

## Quando algo trava

1. **Confirme o estado real** antes de agir: `git status`, log, processo. Não presuma.
2. **Interrompa o que você possui**: sessão (skill `subagent-supervision`, interrupt
   por `sessionID`) ou processo externo com PID rastreado e command line conferida.
3. **Suave antes de forçado.** PID rastreado, SIGTERM, espera, SIGKILL — e erro real
   se o processo sobreviver (nunca "kill bem-sucedido" falso).
4. **Preserve log, worktree e arquivos.** `reset --hard`, `clean`,
   `worktree remove --force` e `kill -9` nunca são a primeira resposta.

## Não fazer

- Comando potencialmente longo sem timeout; servidor/watch em foreground na sessão
  principal sem necessidade.
- Confiar que o agente responderá um prompt interativo.
- Matar processo por padrão de nome em vez de `sessionID` ou PID verificado.
- Deixar side effect (container, porta, serviço) sem nome próprio quando duas tasks
  rodam em paralelo — worktree isola arquivos, não recursos.

## Verificação

- [ ] Comando com timeout e propriedade do processo conhecida.
- [ ] Saída disponível no log ou no resultado da task.
- [ ] Interrupção suave tentada antes de encerramento forçado.
- [ ] Nenhum arquivo, worktree ou estado Git apagado como parte do recovery.
