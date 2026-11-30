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
