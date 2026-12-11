---
name: subagent-supervision
description: >-
  Vigiar subagentes no OpenCode: status, coleta, interrupção e retry por sessionID.
when_to_use: >-
  Subagente em background que demora, repete tool call, fica sem progresso ou precisa ser
  interrompido e retomado.
license: MIT
---


# Subagent Supervision (o coordenador vigia os subagentes)

Supervisão é responsabilidade do coordenador; execução, depuração e verificação
continuam inline. Um subagente só se justifica quando o contexto que ele produz é
volumoso e o retorno é compactado.

## OpenCode V2

- Guarde o `sessionID` devolvido no dispatch. Em foreground, interromper a sessão pai
  cancela a filha — aguarde a confirmação antes de qualquer retry.
- Status: `opencode api get /api/session/active`.
- Interrupção: `opencode api post /api/session/<sessionID>/interrupt`.
- Probe seguro de rota: um id inexistente devolve `SessionNotFoundError` (404) —
  prova o endpoint sem tocar em sessão viva.
- `sessionID` **não** é PID: processo externo só com PID rastreado e command line
  conferida (SIGTERM, espera, SIGKILL). Nunca inferir PID pelo nome do agente.

## Regras

- Só supervisione sessões/agentes que o coordenador atual criou ou recebeu
  explicitamente.
- `interrupt` encerra a execução — não apaga worktree, não faz `reset`, `clean`,
  commit nem `worktree remove --force`.
- Resultado suspeito não é motivo de kill: peça evidência nova (`file:line`, saída de
  comando) ou revisão independente.
- Retry: **uma** tentativa, com escopo menor e prompt refinado. Duas falhas: escalar
  para o usuário. Nunca entrar em loop de retry.
- Devolva ao coordenador um resumo compacto: decisão, evidência, arquivos afetados,
  risco e próximo passo — nunca o transcript bruto.

## Verificação

- [ ] O comando veio do `sessionID` guardado no dispatch.
- [ ] O filho realmente parou (ou escalado com evidência).
- [ ] Worktree, arquivos e logs preservados.
- [ ] Retry no máximo 1×, com escopo refinado.
- [ ] Coordenador recebeu resumo compacto, não o log bruto.
