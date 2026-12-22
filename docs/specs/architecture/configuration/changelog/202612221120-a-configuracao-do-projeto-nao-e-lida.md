# A configuração do projeto não é lida na v0

**Data:** 2026-12-22
**Aprovado por:** Aguinelo, na abertura do loop 3 (`docs/pm/PROPOSTAS.pt-BR.md`)

- O arquivo do projeto fica fora da cadeia na v0, pelo risco para a credencial.
  Quando voltar, volta sem `model.base_url`.
- O modelo padrão passa a ser `claude-opus-5-6` (decisão D1).
- Sem mudança de regra, mas dito: na v0 a credencial vem só de `DCODE_API_KEY`. A
  store do `.p` §3.1 não foi construída, e credencial no arquivo faz a partida
  falhar (RN-3).
