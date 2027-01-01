# ADR 0011: Windows — Node latest via winget + npm globals (mise só por projeto)

## Status
Aceito (Accepted) — supersede **parcialmente** o ADR 0002, só no Windows.
O follow-up no Linux (mesmo desenho) está no ADR 0012.

## Contexto
No Windows, o Node global (`node@24.19.0`) e os pacotes npm globais
(`npm:<pkg>`) eram provisionados pelo mise com `mise use -g`. O prefixo npm
global passa a ser o diretório da versão do Node dentro do mise: atualizar o
runtime trocava o prefixo e os pacotes globais "sumiam" (`npm ls -g` vazio),
mesmo continuando instalados na versão antiga. Pin global de Node/Python no
mise é exatamente o modo de falha que esta decisão elimina: pinagem de versão
é decisão **por projeto** (`.mise.toml`), não da máquina.

## Decisão
- Camada global do Windows = sistema, em **latest** (sem canal LTS pinado):
  Node via winget `OpenJS.NodeJS`; Python via winget no minor mais novo
  (`Python.Python.3.15`); `uv`/`ruff` já eram winget.
- Globals npm viram o tipo `npm` (`NpmManager`): `npm install -g` com o npm do
  Node de sistema, prefixo default `%APPDATA%\npm` — sobrevive a updates do
  Node. `envctl update` renova cada pacote em `@latest` (grupo `npm`).
- mise continua instalado no Windows (winget `jdx.mise`, Fase 0) apenas para
  pinagem por projeto; o envctl não roda `mise use -g` de Node/Python no
  Windows, e o spec do manifesto é filtrado pela plataforma corrente.
- Sem compatibilidade com instalações migradas: nenhum shim de migração é
  mantido; a instalação limpa é o contrato. Código morto resultante (ex.:
  `providerCLI.npmPkg`) é removido, não preservado.

## Consequências
- `run npm` provisiona/audita os globals; `run mise` no Windows não tem
  entradas aplicáveis (o manifesto as escopa para Debian/Ubuntu).
- Pós-install via winget, o PATH do processo é recarregado do registry
  (`RefreshWindowsPath`): sem isso a mesma execução não enxerga `node`/`npm`
  recém-instalados.
- O doctor audita `%APPDATA%\npm` no PATH do usuário no Windows.
- Custo aceito: o Node "latest" pode cruzar major sem aviso prévio — é a
  preferência explícita (latest > LTS); projetos que precisam de reprodutibilidade
  pinam a versão deles via mise/`.nvmrc`, que é onde o pin pertence.
