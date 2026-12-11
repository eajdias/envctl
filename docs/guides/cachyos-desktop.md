# CachyOS desktop adaptativo

Guia do `run desktop --profile X --with-*` (tasks 02-09 implementam cada
categoria; a Task 01 entrega só o plano validado, sem provisionar).

## Perfis

| Perfil | Alvo | Notas |
|---|---|---|
| `desktop-atual` | DN7HVDC (i7-2600, RX 580, btrfs) | Exige flag explícita; nunca default |
| `desktop-generico` | Qualquer CachyOS (default seguro) | Detecta e pula o que o host não tem |
| `notebook-alta` | Notebook com AVX2/GPU | Sem HDD spin-down, power balanceado |
| `notebook-baixa` | note-server B800 (sem AVX/VT-x, i915, HDD, sem bateria) | schedutil + BD-PROCHOT, sem games/emus/browser |
| `windows-dev` | Win10 LTSC DEV | Ver `guides/windows-desktop.md` (task 09) |

## Categorias

`--with-games --with-dev --with-performance --with-media --with-browser --with-rede --with-emuladores --with-servicos`
+ `--with-tuning-arriscado` (mitigations=off, ppfeaturemask, OC — com confirmação)
+ `--with-agentes-completos` (default é mínimo browse-only)
+ `--dry-run` (só mostra o plano).

```bash
envctl run desktop --profile desktop-atual --dry-run
envctl run desktop --profile notebook-baixa --with-dev --with-rede --dry-run
```

## Agentes (Task 07)

Default zero-fricção: `run desktop` semeia `configs/opencode.desktop-min.json`
(formatter, watcher.ignore, commands commit/review em PT como objeto com
`template`, `experimental.todo`, só MCP `browse`) **apenas se** `~/.config/opencode/opencode.json`
não existir; arquivo existente nunca é tocado. `--with-agentes-completos`
provisiona a config completa (subagentes + plugins) via `run opencode` — os
demais MCPs foram descontinuados e saíram dos templates em 30/11/2026.
`~/Dev/AGENTS.md` é pessoal desta máquina (contexto local: discos,
toolchain, Proton, regra /tmp) — o envctl não o provisiona nem audita.

## Runtimes no Arch (decisão 30/11/2026)

No Arch/CachyOS o **pacman é dono** de Node/Go/pnpm/TypeScript/Prettier
(latest rolling do repo) e o **Python centraliza no uv** (`uv python install
latest`, venvs `--python`, `uv tool`): sistema limpo, sem camada de shims.
O mise continua só nos caminhos não-Arch (Windows/Ubuntu), onde o pacman não
existe — providers/bootstrap pulam o mise no Arch com INFO explícito.
