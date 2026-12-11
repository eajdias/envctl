# Gaming e emulação

> **Fronteira:** isto é *operar e ajustar* o stack de games. *Provisionar*
> pacotes e AUR é do `envctl` (`manifests/gaming.yaml`, perfil `cachyos`).

## Frontend e organização

- Sem frontend único no desktop: emuladores standalone abrem direto (Steam
  p/ jogos PC). ROMs em `/mnt/ROMS` por sistema (exFAT, só leitura);
  BIOS em `~/Emuladores/bios` (dump do próprio console).
- Regra de engine: **core libretro só quando o standalone não tem render HW
  ou não existe** — não duplicar engine à toa.

## Emuladores

- Standalones por sistema: dolphin (GC/Wii), mgba-qt (GBA), ppsspp (PSP),
  pcsx2 (PS2), duckstation (PS1), azahar (3DS), cemu (Wii U), melonDS (DS),
  RMG (N64).
- RetroArch + cores (fbneo arcade, nestopia NES) onde o standalone por
  sistema não cobre; Snes9x standalone foi aposentado em favor do core
  do RetroArch.
- **Eden** (Switch) AppImage pinned legacy em `~/Applications/` (CPU sem
  AVX2), auto-update desligado, fora dos timers de update.

## Controle e streaming

- `emu-wrap`: L3+R3 por 0,6s mata qualquer emulador travado em fullscreen
  (onde teclado/mouse não alcançam). Confirms off, fullscreen default.
- RetroAchievements: login configurado nos emuladores que suportam.
- Overlay e limit de FPS: gamescope/mangohud/goverlay.
- GPU AMD: sem daemon de controle — OverDrive via `ppfeaturemask` (gate
  arriscado) + mclk manual testado; freezes longos com suspeita de hardware
  se investigam com `vulkaninfo`/journal antes de culpar software.
- Boosteroid (assinatura): streaming de AAA que o host não roda.

## Saves

- Ativos em `~/Emuladores/saves/<emu>` no SSD (btrfs); BIOS em
  `~/Emuladores/bios`. **Nunca** saves/shaders no `/tmp` nem EEPROM/saves
  em `/mnt/ROMS` (exFAT sem symlinks/permissões; exceção melonDS, que exige
  save ao lado da ROM).
- **Nunca** sync vivo nem states entre builds (`sstates/`/`savestates/` não cruzam).
