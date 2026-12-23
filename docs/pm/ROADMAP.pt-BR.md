# Roadmap do dcode

Cada fase é um loop: repete o mesmo ciclo até os critérios de saída ficarem
verdes. O [plano](PLAN.pt-BR.md) diz o porquê, o [backlog](BACKLOG.pt-BR.md)
detalha as tarefas, e este arquivo diz a ordem e quando cada fase acaba.

**Fase atual:** 7, fronteira. A T12 está pronta e espera revisão: sandbox no macOS e no
Linux, e os três modos. Em 23/12/2026 o dcode concluiu três tarefas fora deste repositório,
e a fase espera o aceite do Aguinelo. Da fase 6, a T13, a T14 e a T15 esperam revisão.

A v0 fechou em 22/12/2026, com o aceite da T11: o dcode fez uma mudança real neste
repositório, e o Aguinelo deu o veredito "resolveu". A conferência está no
[roteiro de aceite](ACEITE-v0.pt-BR.md). A fase 0 foi aceita em 21/12/2026.

O trabalho anda em loops de cerca de uma hora. Cada um abre com a revisão do
anterior: o que não ficou bom entra como correção.

## Como um loop funciona

1. **Medir antes.** Rodar os critérios de saída. Critério novo começa vermelho;
   se já passa, ele não mede nada e precisa ser refeito.
2. **Pegar** a próxima tarefa da fase com dependências prontas.
3. **Teste que falha,** depois o mínimo de código para passar.
4. **`make check`** verde.
5. **Revisão** contra a spec e os critérios do backlog. Reprovou, volta ao 3.
6. **Medir de novo.** Sobrou critério vermelho, volta ao 2. Tudo verde, a fase
   fecha com o aceite do Aguinelo.

**O loop para e pergunta quando:**

- a mesma tarefa passa por três voltas sem nenhum critério novo ficar verde;
- a spec e o recorte do backlog discordam;
- a saída exigiria mudar uma spec, um critério ou um teste já aceito.

Quem executa nunca afrouxa a régua: mudar critério é decisão do Aguinelo.

## Visão geral

| Fase | Loop | Tarefas | Precisa de | Entrega |
|---|---|---|---|---|
| 0 | Fundação | T00 | — | Repositório que compila e se verifica |
| 1 | Espinha e tela | T01, T02, T09 | Fase 0 | Daemon com sessão e eventos, e **a TUI ligada nele** |
| 2 | Mãos e contexto | T04, T05, T06 | Fase 1 | Ferramentas e prompt montado |
| 3 | Modelo | T03, T08 | Fase 0, **D1** | Resposta de um modelo real |
| 4 | Agente | T07 | Fases 1, 2 e 3 | Pedido vira mudança em arquivo |
| 5 | Uso diário | T10, T11 | Fase 4 | **v0** |
| 6 | Comportamento | T13, T14, T15 | Fase 5 | Instruções, memória e fluxo de trabalho |
| 7 | Fronteira | T12 | Fase 6 | dcode em outros projetos |
| 8 | Crescimento | saem das notas de uso | Fase 7 | Uma melhora medida por volta |
| 9 | Prova | a cortar | Fase 8 | Números publicados |

Aprovado pelo Aguinelo em 21/12/2026. As fases 8 e 9 ainda não têm tarefas: elas
são cortadas no backlog quando a fase anterior fechar.

**Mudança de 22/12/2026, aprovada pelo Aguinelo:** a fase 6, Comportamento, é nova
e vem antes do sandbox. É uma exceção à regra de só aceitar recurso com falha
contada, e vale só para T13, T14 e T15. O resto da regra continua: cada um entra
com chave de liga/desliga. O dcode ficou só neste repositório até a T12, em 23/12/2026.

## Quando a TUI aparece

| Momento | O que dá para ver |
|---|---|
| Fim da fase 1 | A TUI roda ligada ao daemon, com respostas roteirizadas. Serve para julgar a tela, não o agente |
| Fim da fase 4 | A mesma TUI com o modelo real, editando arquivos |
| Fim da fase 5 | v0: uma mudança real neste repositório, com custo e veredito |

## Fases

### Fase 0 — Fundação

**Saída**
- `make build` gera um binário que imprime a versão.
- `make check` passa num clone limpo e falha quando um teste quebra.

### Fase 1 — Espinha e tela

**Saída**
- Fechar e reabrir o log reconstrói a mesma sessão (teste dourado).
- Dois clientes no socket unix recebem os mesmos eventos, na mesma ordem.
- O fluxo inteiro funciona com `curl --unix-socket`.
- A TUI mostra um turno roteirizado: texto chegando aos poucos e uma linha por
  ferramenta. Fechar e abrir de novo retoma a sessão.
- O roteiro só liga por opção explícita e a tela avisa que não é um modelo.

### Fase 2 — Mãos e contexto

**Saída**
- `edit` recusa arquivo não lido e trecho ambíguo, e o erro diz o que fazer.
- `bash` respeita o tempo limite e corta saída longa.
- O mesmo log gera o mesmo contexto, byte a byte, já com o piso do prompt.

### Fase 3 — Modelo

Não começa sem a decisão D1 (provedor e modelo).

**Saída**
- Contra um servidor falso: texto e chamadas de ferramenta em streaming, com tokens.
- Erro do provedor vira evento visível.
- Sem credencial, a partida falha e diz o que configurar.
- Uma chamada real ao modelo escolhido responde (manual, porque custa dinheiro).

### Fase 4 — Agente

**Saída**
- Ponta a ponta com provedor falso: uma tarefa de duas ferramentas termina.
- O teto de rodadas encerra o turno e avisa.
- Cancelar no meio encerra limpo, e a sessão continua utilizável.

### Fase 5 — Uso diário (v0)

Antes do código da T10, o Aguinelo aprova a spec curta de medição de uso.

**Saída**
- Pela TUI, o dcode faz uma mudança real neste repositório, com testes verdes.
- Fechar e reabrir retoma a sessão.
- `dcode stats` mostra tokens, custo e veredito dessa tarefa.

Daqui em diante, o dcode é desenvolvido com o próprio dcode.

### Fase 6 — Comportamento

Cada comportamento se divide em dois: o que o código garante é harness, o que
depende de julgamento é prompt (`behavior-definition`, RN-2).

Dois loops: instruções e memória no primeiro, fluxo de trabalho no segundo.

**Saída**
- O `AGENTS.md` chega ao modelo sem que ele precise abrir o arquivo, e a ordem de
  quem vence é a da spec.
- O que uma sessão anotou está no contexto da seguinte, abaixo das regras escritas
  por pessoas, e aparece no diff.
- Um passo obrigatório do fluxo não pode ser pulado pelo modelo.
- Cada um desliga por configuração, e desligado o prompt não fala dele.

### Fase 7 — Fronteira

Sandbox reescrito a partir da spec, sem código da v1.

**Saída**
- Testes de fuga, com o sistema real, no macOS e no Linux: escrita fora da área
  permitida e acesso à rede são barrados.
- Sandbox e aprovação mudam de forma independente.
- O dcode conclui uma tarefa em outro projeto.

### Fase 8 — Crescimento

Este loop não tem fim previsto. Cada volta dura uma semana:

1. Usar o dcode no trabalho real, com veredito e `/note`.
2. Ler as trilhas e contar os modos de falha.
3. Escolher **um**, o do topo.
4. Corrigir com chave de liga/desliga.
5. Rodar o conjunto fixo de tarefas com a chave ligada e desligada.
6. Melhorou, fica. Não melhorou, sai.

**Saída de cada volta:** uma mudança aceita ou descartada, com o número ao lado.

**Pronto para a fase 9:** conjunto fixo com pelo menos 10 tarefas reais e
quatro voltas completas.

### Fase 9 — Prova

Retoma a tese de medição do diagnóstico de 15/12/2026. Cada volta produz uma
tabela e precisa de teto de gasto aprovado antes de rodar.

| Volta | Pergunta | Saída |
|---|---|---|
| 1 | O comportamento muda entre modelos? | Contrato × modelo, 50 ou mais execuções por célula, com intervalo de confiança |
| 2 | Cada peça do harness se paga? | Ligada × desligada: taxa, tokens e custo |
| 3 | O dcode resolve tarefas? | dcode e dois harnesses conhecidos, mesmo modelo, reproduzível por script |

## Fila de candidatos

O que a v1 tinha e ficou de fora. Nada aqui tem data: entra pela fase 8, e só
quando a falha da direita aparecer contada nas notas.

| Família | Falha que justificaria |
|---|---|
| failure-feedback | O modelo repete o erro porque não recebeu a saída que falhou |
| done-qualifier | O agente diz que acabou e não acabou |
| loop-command | Traduzir specs em critérios à mão, toda vez |
| recoverable-cycle | Uma tentativa piora o que já funcionava |
| working-defaults | A mesma prática básica precisa ser pedida de novo |
| task-ledger | O trabalho não cabe numa sessão e o fio se perde |
| delegated-writing | A espera por tarefas independentes em sequência atrapalha |
| orchestration | Coordenar vários agentes à mão toma o seu tempo |
| distribution | Instalar ou atualizar em outra máquina dá trabalho |
| cliente desktop | A TUI impede um uso real |

A T15 pode puxar `done-qualifier`, `loop-command` ou `working-defaults` desta lista;
o recorte dela diz quais.

Compactação de contexto também ficou fora da v0. Ela entra quando sessões reais
baterem no limite da janela.

## Decisões que travam o caminho

| Decisão | Trava |
|---|---|
| D1: provedor e modelo | Fase 3 e tudo que vem depois |
| D2: remoto no GitHub | O fluxo pede um PR por tarefa, e sem remoto não há PR. Até lá, a revisão é na branch local |
| Aprovar a spec de medição | T10, na fase 5 |
