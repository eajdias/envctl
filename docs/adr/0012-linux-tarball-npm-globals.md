# ADR 0012: Linux — Node/Go latest via tarball oficial + npm globals (fim do mise global)

## Status
Aceito (Accepted) — completa o ADR 0011 no Linux e apaga o restante do
desenho do ADR 0002 (backend `npm:` do mise). Arch segue com pacman dono.

## Contexto
O ADR 0011 moveu o Windows para Node latest via winget + globals `type: npm`,
mas o Linux (Debian/Ubuntu, bootstrap da VPS) continuava provisionando os
runtimes globais pelo mise: `mise use -g node@24.19.0 pnpm` no bootstrap e
`go@latest` via mise. Isso sustentava um segundo caminho inteiro só para ele:
o backend `npm:<pkg>` do `MiseManager`, o `legacy_sweep` de shims pré-mise, o
grupo `mise` do `envctl update` e o tipo `mise` no manifesto — com o mesmo
defeito da assimetria #30 (globals presos à versão pinada do runtime, e um
Node LTS pinado contra a preferência por latest).

## Decisão
- Node global no Linux = **tarball oficial latest** descompactado em
  `~/.local` (bin/lib do tarball caem no prefixo; `~/.local/bin` já é
  ToolchainDirs). O mesmo script roda na Fase 0 (providers) e no bootstrap,
  como já acontecia com o instalador do `browse`. "Latest" significa a versão
  **estável** mais recente: o `index.json` da nodejs.org lista os pré-releases
  primeiro (ex.: `v27.0.0-alpha.*` antes da linha LTS) e entradas com `-` são
  ignoradas na seleção.
- Go global no Linux = **tarball oficial latest** em `~/.local/go`
  (`~/.local/go/bin` entra no ToolchainDirs).
- Globals npm = `type: npm` também no Linux; o `NpmManager` pina
  `--prefix ~/.local` (o prefixo default de npm de distro é root-owned).
- Removidos como código morto: `MiseManager`, `legacy_sweep`, o grupo `mise`
  do update, o tipo `mise` e o subcomando `run mise`. O binário do mise
  continua instalado (winget `jdx.mise` / installer oficial) **apenas** para
  pinagem por projeto.
- Corolários aprovados junto: `envctl update --only winget` (upgrade por ID
  declarado, opt-in), `--dry-run` nos perfis `run all/windows/vps/cachyos` e
  nos subcomandos de pacotes/extras, debloat do perfil Windows opt-in
  (`--with-debloat`) e guidance de fechamento nos perfis.

## Consequências
- Sem compatibilidade: máquinas Linux antigas mantêm o que têm; a Fase 0 e o
  bootstrap só instalam o tarball quando `node`/`go` não resolvem.
- A prova viva do caminho Linux é a VM (gate multiplataforma do projeto);
  localmente vale build/vet/test + cross-compile `GOOS=linux`.
- O doctor audita o `node` do Linux como tarball (não mais "via mise") e os
  shims do mise apenas como PATH de ferramentas por projeto.
