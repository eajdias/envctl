# Guia de Execução & Provisionamento: Windows 11 PRO

Este guia detalha todos os métodos de execução do `envctl` no **Windows 11 PRO (22H2 / 23H2 / 24H2 / 25H2)** ou **Windows Server 2022+**.

> Instalação (1-liner, binário ou fonte): ver o guia único
> [`provisioning.md`](provisioning.md). Abaixo, só o que é específico do Windows.

---

## 🎛️ 4. Subcomandos e Operações Modulares no Windows

Você pode executar etapas específicas conforme sua necessidade:

```bash
# Apenas pacotes do sistema via Winget (VSCode, Windows Terminal, Ripgrep, etc.)
envctl run winget

# Apenas pacotes npm globais (latest, no prefixo %APPDATA%\npm do Node de sistema)
envctl run npm

# Pré-visualizar o perfil sem alterar nada (steps de escrita são listados e pulados)
envctl run windows --dry-run

# Perfil completo da workstation (tweaks + debloat + pacotes + shell + skills)
envctl run windows

# Apenas ajustes de Registro, Modo Desenvolvedor e Modo Escuro
envctl run tweaks

# Apenas variáveis de ambiente (NODE_PATH, ENVCTL_TEMP) e arquivos de shell
envctl run shell

# Apenas catálogo de 10 skills do OpenCode
envctl run skills

# Limpeza de acúmulo do OpenCode (cache duplicado, tool-output, scratch >24h)
envctl run cleanup
```

---

## ⚙️ 5. Particularidades e Ajustes Críticos no Windows

### A. Stack de Shell: PowerShell 7 (primário) + WSL Ubuntu (secundário)
O ambiente Windows é padronizado em **PowerShell 7** como shell default do OpenCode e do Windows Terminal.
- **PowerShell 7**: shell primário (OpenCode, Windows Terminal default, scripts de automação).
- **WSL Ubuntu 26.04**: subshell POSIX secundário para ferramentas Linux — use `wsl -e bash -lc "..."` quando um comando exigir ambiente Linux.
- Comandos Docker rodam nativamente do PowerShell, sem conversão de caminhos ou wrappers.

### B. Resolução Global de Módulos Node (`NODE_PATH`)
Para garantir que scripts autônomos (como Playwright) funcionem a partir de qualquer pasta de projeto:
- `NODE_PATH` aponta para `%USERPROFILE%\node_modules`.

### C. Pasta de Scratch Padrão dos Agentes LLM (`ENVCTL_TEMP`)
Todo arquivo temporário criado por agentes LLM (downloads, builds, extrações, screenshots) deve ir para `C:\temp` — pasta na raiz do disco, sem relação com o OpenCode, facilitando identificação e exclusão. `envctl run cleanup` remove scratch com mais de 24h.

### D. Debloat & otimizações
- `envctl run debloat` aplica o debloat nativo opt-in (100 itens: telemetria,
  privacidade, gaming, Appx, serviços, startup; Administrador recomendado).
- Extra **Chris Titus Tech WinUtil** (MIT — https://github.com/ChrisTitusTech/winutil):
  `envctl run winutil` executa o preset Standard
  (`& ([ScriptBlock]::Create((irm https://christitus.com/win))) -Preset Standard`).
- Na UI (`--ui`), a aba **debloat & otimizações** detecta o Windows e apresenta
  essas opções + tweaks + limpeza, com check-mode e avisos de risco.

### E. Automação de Browser (`playwright-cli`)
- O `envctl` provisiona o `playwright-cli` (via npm global do Node de sistema) para automação determinística no shell, usando o Chromium próprio do Playwright (`ms-playwright`). O wrapper `pw` foi removido em 2027-01-02: o shell do OpenCode atual drena os pipes após o exit (`anomalyco/opencode#46085`), então o `playwright-cli` roda direto sem travar (upstream `microsoft/playwright#41530` segue sem fix). Em shells/CI fora do OpenCode que ainda esperem EOF de pipes herdados, o hang pode persistir. O MCP `chrome-devtools` e o Google Chrome do sistema não são mais provisionados (descontinuados em 2027-01-01; navegação pontual usa as ferramentas nativas do OpenCode).
