# O contexto e a resposta crua entram no log

**Data:** 2026-12-22
**Aprovado por:** Aguinelo, na abertura do loop 3 (`docs/pm/PROPOSTAS.pt-BR.md`)

Quatro mudanças, já no código da v2:

- **`session.context`** grava, uma vez por sessão, as instruções e as
  ferramentas. O provedor recusa uma conversa cujo começo mudou depois; gravado,
  retomar funciona mesmo depois de atualizar o dcode.
- **`message.ended`** fecha a mensagem do modelo e guarda em `raw` a resposta
  como veio. Nenhum cliente a mostra.
- **`boundary_crossed: "command"`**: enquanto não há sandbox, o próprio comando é
  a fronteira. O valor é revisto na T12.
- **`approval_not_found`** (404) separa pergunta desconhecida de sessão
  desconhecida.
