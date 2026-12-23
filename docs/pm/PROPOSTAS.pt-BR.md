# Mudanças de spec propostas

**As de P1 a P9 foram aprovadas pelo Aguinelo em 22/12/2026** e já aplicadas nas specs, cada
família com a sua entrada de changelog. A tabela fica como registro do que mudou:
"hoje" é como a spec era antes.

| # | Spec | Hoje a spec diz | O código faz | Por quê |
|---|---|---|---|---|
| P1 | client-server-protocol §5 | Não há evento com o contexto da sessão | `session.context` grava, uma vez, as instruções e as ferramentas | A API recusa a conversa se esse começo mudar depois. Gravado, retomar funciona mesmo depois de atualizar o dcode |
| P2 | client-server-protocol §5, provider-adapter RN-10 | Raciocínio nunca entra no histórico | `message.ended` guarda a resposta como o provedor a mandou, e ela volta intacta. Nenhum cliente a mostra | O Claude exige o raciocínio assinado de volta, sem mudança |
| P3 | client-server-protocol §5 | `boundary_crossed` é rede, escrita ou leitura | Existe também `command` | Sem sandbox, o comando é a própria fronteira. Pode sair com a T12 |
| P4 | client-server-protocol §8 | Não há código para pergunta desconhecida | `approval_not_found`, 404 | O cliente precisa distinguir de sessão desconhecida |
| P5 | configuration | Modelo padrão é o MiniMax-M3 | Padrão é `claude-opus-5-6` | Decisão D1 |
| P6 | configuration, precedência | `<projeto>/.dcode/config.toml` vale mais que o do usuário | O arquivo do projeto não é lido | Um repositório clonado poderia trocar o endereço do provedor e receber a chave. Se voltar, volta sem endereço |
| P7 | backlog T08 | "Modelo e credencial lidos de arquivo" | Credencial só por `DCODE_API_KEY`; no arquivo, a partida falha | É o que a RN-3 da própria spec manda |
| P8 | client-tui §6 | `a`, `A`, `P` e `G` permitem por alcances diferentes | Só `a`, uma vez | Recorte da D4 |
| P9 | client-tui | Coluna lateral, barra no topo, painel de plano, mascote | Nada disso | Tela "Resumo", aprovada em 22/12/2026 |

## Esperando aprovação

Vieram da T12, em 23/12/2026. As specs ainda dizem o que está em "hoje".

| # | Spec | Hoje a spec diz | O código faz | Por quê |
|---|---|---|---|---|
| P10 | sandbox-policy `.config` | `DCODE_ALLOW_NETWORK` é `true`: rede não pergunta | Rede sempre pergunta; não há a chave | É o recorte aprovado para a T12, e é o que a tabela do `.r` diz |
| P11 | sandbox-policy, changelog de 26/08/2026 | O modelo não tem como pedir para um comando sair da fronteira | `bash` tem o campo `access`: `network` ou `full`. Os dois perguntam | Sem isso, um comando barrado não podia virar pergunta |
| P12 | client-server-protocol §5.1 | A pergunta leva só o comando | Leva também `path` e `rule`, e `boundary_crossed` pode ser `rule:write`, `rule:read` ou `rule:command` | A tela precisa dizer o que está sendo liberado |
| P13 | sandbox-policy `.config` | Regras e caminhos escondidos vêm da configuração | São fixos no código | Configurar fica para depois; os padrões são os da spec |
| P14 | sandbox-policy `.p` | `untrusted` escalona a escrita no workspace | Escalona também cada comando, com `boundary_crossed` igual a `command` | O texto do comando não diz o que ele escreve. Por isso a P3 fica |
| P15 | sandbox-policy `.p`, interface `Sandbox` | Só `Available` e `Wrap` | Há também `Settle`, chamado quando o comando termina | No Linux não dá para proibir pelo nome um `.git` que ainda não existe. O que um comando deixou para o git rodar é renomeado para `.held` |
| P16 | client-server-protocol | A mudança de modo vai para quem assiste | O modelo também é avisado, na próxima mensagem da pessoa | O prompt não muda no meio da conversa, e sem o aviso o modelo seguiria a regra antiga |
| P17 | configuration `.p` | O arquivo não lista `sandbox.backend` | Existe, com `DCODE_SANDBOX_BACKEND` | A variável já está na spec; o arquivo aceita as mesmas chaves |
