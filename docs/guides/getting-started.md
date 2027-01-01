# Primeiros Passos: instalando e usando o envctl

> Para quem nunca usou o projeto. Este guia cobre o essencial: o que o `envctl`
> faz, o comando de instalação, como confirmar que deu certo e o uso do dia a
> dia. Para detalhes técnicos, veja os links no final.

## O que é isto, em 3 linhas

O `envctl` deixa uma máquina nova pronta para trabalhar com agentes de IA:
instala os programas do dia a dia (git, ripgrep, Docker, Node.js, Python, Go…),
ajusta o sistema e configura o agente **OpenCode** com as
skills deste repositório.

Suporta **Windows 11**, **Ubuntu/Debian** e **Arch/CachyOS** (64 bits).

## ⚠️ Antes de instalar: o que ele mexe na máquina

- Instala dezenas de programas — alguns passos podem pedir permissão elevada
  (UAC/Administrador no Windows, `sudo` no Linux).
- Configura terminal/shell, variáveis de ambiente e pastas de trabalho.
- **Windows (perfil completo):** tweaks de registro + **debloat** (desativa
  telemetria e alguns recursos, remove aplicativos pré-instalados) + pacotes.
- **Linux (perfil completo):** pacotes + tuning de performance (sysctl/zram) +
  serviços (ex.: Docker). No CachyOS, também a stack de gaming.
- Configura o agente de IA (OpenCode) e as skills do repositório.
- Nenhum segredo/token fica no repositório — chaves locais ficam fora do git.
- É **idempotente**: pode rodar de novo quando quiser; o que já está certo não
  é refeito.

> O projeto é **opinativo**: ele configura o ambiente do jeito que este
> repositório documenta — não é um instalador genérico que pergunta tudo. Se
> quiser aplicar só partes, veja "Quero só uma parte" abaixo.

## 🚀 1. Instalação (comando único)

### Windows 11 (PowerShell)

```powershell
irm https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.ps1 | iex
```

### Linux (Ubuntu / Debian / servidor / desktop)

```bash
curl -fsSL https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.sh | bash
```

O script detecta a sua máquina, baixa o programa mais recente, **instala** o
`envctl` (em `%LOCALAPPDATA%\envctl` no Windows / `~/.local/bin` no Linux, no
PATH do usuário) e roda a **auditoria read-only** (`doctor --diff`): ele
**não altera nada no SO** nesse primeiro momento. O relatório é salvo em
`~/.envctl/audits/` (o último fica em `latest.json`, consultável com
`envctl doctor --last`) e, em desktop com ambiente gráfico, a **UI abre já em
modo inspeção**. Para aplicar mudanças use a própria UI (check-mode + undo) ou
os comandos explícitos de terminal (`envctl run windows` / `run all` / `run
<parte>`) — nada é provisionado automaticamente.

### Quero aplicar mudanças (provisionar)

Pela UI (recomendado para revisar): abra `envctl doctor --ui`, confira erros e
avisos, use **Corrigir** (pede confirmação com os comandos exatos, dá 3 s para
Desfazer e cria backups restauráveis).

Ou pelo terminal, de forma explícita:

```powershell
# Windows — perfil completo ou subsistema específico:
envctl run windows
envctl run shell
# ou pelo bootstrap, forçando o provisionamento:
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.ps1))) -Command run -Subsystem shell
```

```bash
# Linux — perfil completo ou subsistema específico:
envctl run all
envctl run shell
# ou pelo bootstrap:
curl -fsSL https://raw.githubusercontent.com/eajdias/envctl/main/bootstrap.sh | bash -s -- run shell
```

Use `--dry-run` para ver o que seria feito sem alterar nada.

## ✅ 2. Deu certo? (verificação em 1 minuto)

1. **Abra um terminal novo** — as mudanças de PATH/shell só valem em sessões
   novas.
2. Rode a auditoria:

```bash
envctl doctor
```

O rodapé da tabela mostra a saúde geral: **EXCELLENT** = tudo certo (0 avisos,
0 erros). Se aparecer algum aviso, cada linha traz a dica do que fazer (ex.:
`run 'envctl run X'`).

3. Se algo falhar, o log completo fica em `~/.envctl/logs/`.

## 🖥️ 2.1 UI local (já embutida no binário)

A UI viaja dentro do próprio `envctl` (sem npm, sem download extra, sem clonar):

- **Day-0 em Windows 11 / Linux desktop:** o one-liner do bootstrap instala o
  binário, roda `doctor --diff` (read-only), salva o snapshot em
  `~/.envctl/audits/` e abre a UI já em modo inspeção (`-NoUI` no Windows,
  `--no-ui` no Linux desligam; `-UI`/`--ui` forçam; `-UINoOpen`/`--ui-no-open`
  só imprimem o link). Em servidor/SSH o bootstrap permanece texto e encerra.
- **Depois, no terminal:** `envctl doctor --ui` (ou `envctl run <parte> --ui`,
  ex.: `envctl run providers --ui`), e `envctl doctor --last` para rever o
  último snapshot salvo sem re-auditar.
- **Aba `debloat & otimizações`:** detecta o OS automaticamente e mostra só as
  opções aplicáveis — Windows: debloat nativo (`envctl run debloat`), tweaks
  (`envctl run tweaks`) e o extra **Chris Titus Tech WinUtil** (`envctl run
  winutil`, preset Standard, crédito [ChrisTitusTech/winutil](https://github.com/ChrisTitusTech/winutil));
  Linux: perfil de performance (`envctl run performance`) e, em Ubuntu/Debian,
  remoção opt-in de pacotes (`--debloat-only`); todos: limpeza
  (`envctl run cleanup`). Cada card mostra comando, risco, se exige
  Administrador e se é script externo/sem undo; executar exige check-mode.
- **Clone direto com Go:** `git clone --depth 1 https://github.com/eajdias/envctl.git && cd envctl && go run ./cmd/envctl doctor --ui`.
- **A UI abre em modo inspeção (read-only).** Aplicar correções exige confirmar
  os comandos exatos (check-mode), dá 3 segundos para **Desfazer** e só chama os
  mesmos usecases de `envctl run <subsistema>`; toda escrita divergente gera
  backup `.bak.*`, listado e restaurável na própria janela.
- **SSH / servidor sem tela:** `envctl doctor --ui --ui-no-open` imprime o
  port-forward e o link de uso único (5 min):
  `ssh -L <porta>:127.0.0.1:<porta> <host>`.
- **Segurança/uso:** escuta só em `127.0.0.1`; `Ctrl-C` no terminal encerra a
  janela. Se um firewall local perguntar, permita apenas rede privada. Preferência
  persistente opcional: `ENVCTL_UI=auto|on|off` (default `off` no CLI).

## 🔧 3. No dia a dia

```bash
envctl doctor          # audita a saúde da máquina (só relata)
envctl doctor --fix    # corrige o que for possível automaticamente
envctl run all         # reaplica o perfil completo do seu sistema
envctl update          # atualiza as ferramentas gerenciadas (mise/uv)
envctl run cleanup     # limpa caches e temporários dos agentes
envctl --help          # lista todos os comandos
```

## 🩹 4. Problemas comuns

| Sintoma | O que fazer |
| :--- | :--- |
| `envctl` não é reconhecido | Abra um terminal novo (o PATH foi atualizado, mas o shell atual não percebe). |
| Aviso do `mise` sobre versão nova | Informativo — pode ignorar. |
| Terminal diferente após instalar | Feche e abra de novo (configs de shell novas). |
| Instalou a partir de um clone do repo | Faça o rebuild antes de rodar (ver [provisioning](provisioning.md) §3). |
| Quero voltar atrás | Arquivos alterados ganham backup automático (`.bak` com data/hora); os itens mais agressivos do Windows estão no [guia de debloat](windows-debloat-tier3.md). |

## 📚 5. Próximos passos

- [Guia de Provisionamento](provisioning.md) — outras formas de instalar
  (binário pré-compilado, fonte, por subsistema).
- [Guia Windows 11](windows.md) · [Guia Linux](linux.md) ·
  [Guia CachyOS Gaming](cachyos-gaming.md)
- [Doctor, idempotência e logs](../doctor-and-idempotency.md)
- [README](../../README.md) — visão completa do projeto.
