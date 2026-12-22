# Mudanças de spec propostas

**Todas aprovadas pelo Aguinelo em 22/12/2026** e já aplicadas nas specs, cada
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
