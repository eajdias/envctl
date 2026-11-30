# AGENTS.md — ~/Dev (contexto da máquina para agentes LLM)

- Discos: `/` btrfs NVMe (SSD) · `/mnt/games` ext4 4 TB (Steam library) · `/mnt/ROMS` exFAT (ROMs, sem perms) · `/tmp` tmpfs 8G (só regenerável).
- Toolchain: `mise` (node/go/python), `uv`, `pnpm` (corepack), `rg/fd/bat/fzf/jq/yq/delta`, `mold`, `ccache`.
- pnpm respeita `packageManager`; `uv tool install` → `~/.local/bin` (sempre no PATH).
- Commits em PT, `git push`/`reset --hard` pedem confirmação, `formatter:true`, ignora node_modules/dist/build/.next/coverage/*.log.
- Regra /tmp: nunca saves/shaders/perfis/senhas/bancos/executáveis. Shader caches em `~/.cache` (SSD).
- Proton: `proton-cachyos` padrão, fallback GE-Proton; 19 MANTER_WINDOWS* ficam no Windows (ver CSV).
- exFAT não tem symlink/perm: saves/BIOS sempre no SSD, nunca em `/mnt/ROMS`.
