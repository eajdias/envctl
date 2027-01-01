# Windows DEV desktop (DESKTOP-DN7HVDC, Win10 LTSC 21H2)

Absorção do kit `ambiente-desktop/` (perfil DEV + performance, 18-21/11/2026)
para o envctl. Convenção: o que é dado idempotente e verificável vive no
manifesto; o que precisa de GUI, driver de terceiro ou decisão do operador
vive aqui como passo manual. Nada aqui é aplicado sem `run windows` /
`run debloat` explícito; itens sensíveis nunca entram em `--fix`.

## Cobertura por área do kit

| Kit | envctl | Notas |
|---|---|---|
| `02-energia`: Alto desempenho, `PROCTHROTTLEMIN` 5%, `PowerThrottlingOff=1` | parcial: `tier3-power-high-performance` (plano) | `PROCTHROTTLEMIN`/`PowerThrottlingOff` ainda manuais (`powercfg /q`, kit `plano-energia.cmd`) |
| `02-energia`: `DisablePagingExecutive=1`, pagefile 16 GB fixo | manual | Pagefile exige reboot + espaço em C:; nunca automatizar sem confirmação. `R:` jamais recebe pagefile (RAM paginando para RAM) |
| `02-energia`: disco/USB/PCIe sem economia | manual | `powercfg` por esquema; validar com `powercfg /q` |
| `02-energia`: TrkWks + Appraiser off | `svc-trkwks` (Disabled) | Appraiser é Scheduled Task (não serviço): desligar à mão no Agendador (`Microsoft\Windows\Application Experience`) |
| `02-energia`: Fast Startup off, `SysMain` Auto, `WSearch/DiagTrack` off | parcial | Fast Startup = `tier3-hibernation-off`; `SysMain`/`WSearch` seguem decisão 2026-09-26 (`Manual`, não `Disabled`) — ver § Divergências |
| `03-ramdisk`: ImDisk R: 3 GB + env vars + junctions Edge | manual | Driver de terceiro (sem winget; baixar do autor com checksum). Sem R:, o isolamento TEMP=C: do OpenCode não é necessário |
| `05-navegadores`: Brave Nightly padrão (`Brave.Brave.Nightly`) | manual | `winget install --id Brave.Brave.Nightly -e`; envctl prefere Brave estável (extras) |
| `05-navegadores`: Edge só DRM, 20+ policies, AutoLaunch removido, 4 tarefas Update Ready | manual | Policies em `HKLM\SOFTWARE\Policies\Microsoft\Edge` (`politicas-edge.ps1` do kit); `ComponentUpdatesEnabled` intocado (Widevine); throttle de recriação via `check-dcomp.ps1` |
| `05/08/09`: `--disable-direct-composition` nos atalhos Brave/Edge/OpenCode + ProgId | manual | Parse de `.lnk` exige sessão do usuário; reaplicar após updates (`check-dcomp.ps1` acusa) |
| `06-jogos`: GameDVR off, Game Mode on, SSDPSRV Automatic, rede Private | parcial | GameDVR/GameMode em `debloat_windows.yaml` (gaming-win); **SSDPSRV fica `Automatic`** (Steam Link/Remote Play) — nunca desabilitar; `upnphost` Manual |
| `06-jogos`: 12 emuladores, saves `C:\Emuladores\saves`, Xbox XInput | manual | Valores Vulkan reaproveitados dos seeds Linux (`configs/emulators/`), caminhos `C:\Emuladores/D:\Roms`; BIOS/keys/ROMs são dumps do operador |
| `07-rede`: DNS Cloudflare v4+v6 | manual | `dns-cloudflare.ps1` (detecta a Ethernet ativa); envctl não toca DNS no Windows |
| `07-rede`: W32Time Automatic + `time.cloudflare.com,a.st1.ntp.br`, `VMICTimeProvider` off | manual | `w32tm /query /status` valida; rollback `Set-Service w32time -StartupType Manual` |
| `08-display-gpu`: 1080p60 (teto do scaler 150 MHz), driver-only, caches no C: | manual | Nunca forçar 75 Hz (frame-skipping); driver 26.1.1 mantido (branch Polaris é maintenance-only) |
| `09-opencode`: shims TEMP=C: + browse MCP, sem `chrome-devtools` | parcial | MCP `browse` provisionado; shims TEMP=C: só fazem sentido com R: (sem R: não há bug EISDIR) |
| `10-manutencao`: `health-check.ps1`, `limpeza-caches.ps1`, R: 0.5–1.4 GB/3 GB | manual | Rotina do kit; envctl `doctor` cobre tweaks/debloat, não o R: |
| `01-diagnostico-crash`: Event 41/6008/WHEA/TDR/disk, Caps Lock/ping/`Win+Ctrl+Shift+B` | manual | Diagnóstico, não provisionamento; caso real foi o Seagate com 359 setores (removido) |
| `04-wsl-docker`: WSL2 + Ubuntu + Docker Engine + tmpfs | referência | **Obsoleto neste PC** (hypervisor off desde 21/11); mantido como `run windows --with-wsl` para outras máquinas. Sem AVX2: MongoDB 4.4, nunca 5+ |
| 18 serviços `Manual` + DoSvc HTTP-only + sshd | parcial | Debloat cobre os 11 `Manual` + 10 `Disabled`; DoSvc/sshd ficam de fora de propósito |

## Divergências conscientes (decisão do dono prevalece)

- `SysMain`: kit mantém `Automático`, envctl fixa `Manual` (decisão 2026-09-26).
  Para voltar ao kit: `Set-Service SysMain -StartupType Automatic`.
- `WSearch`: kit desliga, envctl fixa `Manual` (mesma decisão). Everything
  substitui a busca nos dois desenhos.

## Verificar (no Windows)

```powershell
.\health-check.ps1          # 0 FAILs = ambiente íntegro (kit)
.\check-dcomp.ps1           # flags DComp nos atalhos
Get-Service SSDPSRV,upnphost
envctl doctor               # 0 WARN/0 ERROR = manifestos convergidos
```
