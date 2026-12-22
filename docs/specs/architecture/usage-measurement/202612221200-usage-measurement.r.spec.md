# Medição de uso

**Família:** `usage-measurement`
**Data:** 2026-12-22
**Estado:** `.r` aprovado pelo Aguinelo em 22/12/2026. Os nomes estão no `.p`.

---

## 1. Contexto

O dcode cresce por falha contada: nada entra sem um modo de falha por trás
(`docs/pm/PLAN.pt-BR.md`). Para contar, cada tarefa precisa deixar três coisas:
quanto custou, se resolveu, e onde a pessoa teve de intervir.

O registro da sessão já guarda o que aconteceu. Falta o que o provedor cobrou e o
que a pessoa achou.

## 2. User stories

| # | Como | Quero | Para |
|---|---|---|---|
| US-1 | usuário | ver quanto a tarefa custou | decidir se valeu |
| US-2 | usuário | dizer numa tecla se resolveu | não parar o trabalho para avaliar |
| US-3 | usuário | anotar o atrito na hora em que acontece | lembrar dele na revisão da semana |
| US-4 | usuário | resumir uma sessão ou um período | escolher a próxima correção pelo topo da lista |

## 3. Regras de negócio

### RN-1 — O uso é do provedor, o preço é nosso
Os tokens são os que o provedor informou, nunca uma estimativa. São quatro
números: entrada, saída, leitura de cache e escrita de cache. O custo é calculado
com uma tabela de preços do dcode, que tem data.

### RN-2 — Preço desconhecido não vira zero
Modelo fora da tabela mostra os tokens e diz que o custo é desconhecido. Um total
que inclui algo sem preço diz isso.

### RN-3 — Todo turno conta, inclusive o que falhou
Turno interrompido, recusado ou com erro registra o uso das chamadas que
terminaram. Chamada cortada antes de o provedor informar o uso conta como "uso
desconhecido", e o resumo diz quantas foram.

### RN-4 — O veredito é da pessoa, e é opcional
Três valores: **resolveu**, **resolveu com correção**, **abandonou**. Vale para a
conversa, pode ser trocado, e o último vale. Sem resposta, a conversa fica **sem
veredito** no resumo; o dcode nunca deduz um.

### RN-5 — Pedir o veredito não bloqueia
A pergunta aparece ao sair de uma conversa que mudou algum arquivo e ainda não
tem veredito. Uma tecla responde e outra sai sem responder. Uma tecla que não é
nenhuma das duas deixa a pergunta aberta, para ninguém achar que respondeu.

### RN-6 — A nota é da pessoa e não vai para o modelo
`/note <texto>` grava a nota no ponto da conversa em que foi escrita, com ou sem
turno rodando. Ela não entra no contexto e não gasta tokens.

### RN-7 — Tudo é evento no registro da sessão
Uso, veredito e nota são eventos como os outros. O resumo é calculado do registro
a cada vez, e não há segundo lugar que possa discordar dele.

### RN-8 — O resumo é local e reproduzível
`dcode stats` resume a última conversa do projeto, uma conversa dada ou um
período. Mostra conversas, turnos, tokens, custo, duração, vereditos e notas.
O mesmo registro dá sempre o mesmo resumo. Nada sai da máquina.

## 4. Fora de escopo

- Teto de gasto por turno ou por conversa.
- Painel gráfico, exportação e envio a qualquer serviço.
- Agrupar notas em modos de falha: na revisão semanal, isso é feito por pessoa.

## 5. Critérios de aceite

- Uma conversa de dois turnos, com provedor falso, mostra a soma exata dos quatro
  números e o custo calculado à mão no teste.
- Um modelo sem preço mostra tokens e "custo desconhecido", nunca 0.
- Uma nota gravada no meio de um turno não muda a requisição seguinte ao modelo.
- Trocar o veredito muda o resumo; sair sem responder deixa "sem veredito".
