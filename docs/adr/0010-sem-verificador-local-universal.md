# ADR 0010: Sem verificador local universal — comandos do projeto locais, CI autoritativo

## Status
Aceito. **Alterna parcialmente o ADR 0006** (o gate local universal sai;
a detecção de stack vira Cookbook explícito em `docs/verification.md`) e
**a cláusula "envctl-verify permanece" do ADR 0009** (a decisão de não
instalar hooks globais continua valendo integralmente).

## Contexto
O `envctl-verify` (script bash de ~650 linhas, deployado em
`~/.local/bin`, com ~750 linhas de testes próprios) duplicava o CI
repositório a repositório: detectava stack, package manager, venvs e
resolvia ferramentas em cascata. Na prática:

- O verde local não é autoritativo — ferramenta ausente virava skip, e
  versões locais divergem do ambiente limpo do CI.
- O custo de manutenção (drift de detecção, timeouts, shims) compra só
  feedback rápido, que os comandos diretos do projeto já dão.
- Desde a v2 ele era invocação explícita (sem hooks globais), então o
  ganho residual era conveniência, não garantia.
- Nesta máquina o binário deployado já havia sido removido por decisão
  do dono; nenhum projeto ou máquina externa depende dele neste
  momento (projeto em refinamento pré-publish).

## Decisão
- **Remove-se o verificador universal por completo**: script, entrada
  de deploy no `shell.yaml`, check de presença no doctor e
  `verify_script_test.go`.
- **Verificação = comandos do próprio projeto localmente + CI como
  gate autoritativo** (ver `docs/verification.md`). O escopo que o
  script automatizava (lint só nos arquivos tocados, type checks e
  testes repo-wide, script `lint` declarado como autoridade) fica
  documentado como regra explícita.
- **O papel `verifier` permanece**: o subagente roda os comandos
  diretos da stack e reporta saída real (`GATE GREEN/RED/NOT RUN`).
- **`.envctl/verify.sh` continua válido como script do projeto** —
  executado diretamente, sem runner fornecido pelo envctl.
- **As ferramentas de lint/teste seguem provisionadas** (golangci-lint,
  ruff, shellcheck, PSScriptAnalyzer, Pester…): a justificativa passa
  a ser CI + uso direto, não o verificador removido.
- **O audit de wiring global legado fica**: o doctor continua
  reportando resíduo de `~/.config/git/hooks` (ADR 0009 intacto).

## Consequências
- Superfície menor: ~1.400 linhas de bash/teste e um check de doctor a
  menos; `envctl run shell` não deploya mais nenhum gate.
- Perde-se o feedback orquestrado em um comando; ganha-se um caminho
  único e óbvio (comandos do projeto + CI), sem verde local ambíguo.
- Projetos que apontavam para `envctl-verify` em automação própria
  passam a chamar os próprios comandos/scripts diretamente —
  breaking aceito neste momento de refinamento, sem usuários externos.
