# Planning: Medição de uso

> Segue o `.r` desta família. Os eventos e as rotas entram no protocolo
> (`client-server-protocol`); aqui estão os nomes deles.

## 1. Eventos

| `type` | Payload | Quando |
|---|---|---|
| `model.called` | `{"turn_id":string,"model":string,"usage"?:Usage}` | uma chamada ao modelo acabou, bem ou mal. Sem `usage`: ela pode ter sido cobrada e o provedor não disse quanto (RN-3) |
| `session.note` | `{"text":string}` | a pessoa anotou algo, com ou sem turno rodando |
| `session.verdict` | `{"verdict":string}` | `solved`, `fixed` (resolveu com correção) ou `abandoned`; o último vale |

```go
type Usage struct {
    InputTokens      int `json:"input_tokens"` // fora do cache
    OutputTokens     int `json:"output_tokens"`
    CacheReadTokens  int `json:"cache_read_tokens"`
    CacheWriteTokens int `json:"cache_write_tokens"`
}
```

Um evento por **chamada**, e não por turno: um turno que o daemon não terminou
ainda mostra o que gastou. Chamada que o provedor recusou antes de responder
(credencial, limite, pedido inválido) não é cobrada e não gera evento.

Nenhum dos três entra no contexto do modelo.

## 2. Rotas

| Rota | Corpo | Resposta |
|---|---|---|
| `POST /v1/sessions/{id}/notes` | `{"text":string}` | 204; `invalid_input` se vazio |
| `POST /v1/sessions/{id}/verdict` | `{"verdict":string}` | 204; `invalid_input` se for outro valor |

## 3. Preço

`internal/usage` tem a tabela, com a data em que foi conferida e o endereço da
página. O nome do modelo casa inteiro: um nome parecido é preço desconhecido.
O cálculo é em inteiros, em bilionésimos de dólar, e só arredonda ao mostrar.

A escrita de cache usa o preço de 5 minutos, que é o que o dcode pede. O Claude
Haiku 5.5 tem outro preço quando o pedido passa de 100.000 tokens, cache incluído.

Mudar a tabela muda o custo mostrado de conversas antigas. É aceito: ela muda
pouco, e o registro guarda os tokens, não o dinheiro.

## 4. Tela

- `/note <texto>` grava a nota. Não vai para a fila nem para o modelo.
- `/verdict` faz a pergunta do veredito a qualquer hora, e é como se troca um.
- Sair da conversa, para fechar o dcode ou para abrir outra, faz a pergunta
  quando algum `edit` ou `write` deu certo depois do último veredito e não há
  turno rodando. `1` resolveu, `2` resolveu com correção, `3` abandonou.
  `Esc`, `Ctrl+C` e `Ctrl+D` seguem sem responder. Qualquer outra tecla deixa a
  pergunta aberta.
- Mudança feita por `bash` não conta: a tela não tem como saber dela.

## 5. `dcode stats`

| Comando | Resume |
|---|---|
| `dcode stats` | a última conversa deste projeto |
| `dcode stats <id>` | uma conversa |
| `dcode stats --days N` | as conversas deste projeto nos últimos N dias |

Lê os registros sem mudar nada, com o daemon rodando ou não. Num período contam as
chamadas, os turnos e as notas de dentro dele; o veredito é o que a conversa tem
hoje. A duração soma os turnos que terminaram, com a espera pela pessoa.

Uma chamada feita e sem fim no registro aparece como "em andamento ou perdida": de
fora não dá para saber se ela ainda roda. Com ela, o custo nunca aparece como exato.

Um registro que não dá para ler é dito na saída de erro e fica fora da soma.

## 6. Invariantes verificáveis

- Dois turnos com provedor falso dão a soma exata dos quatro números e o custo
  calculado à mão.
- Modelo sem preço mostra os tokens e "desconhecido", nunca 0.
- Chamada interrompida, ou que quebrou no meio, conta como uso desconhecido.
- Nota no meio de um turno não muda a requisição seguinte ao modelo.
- Trocar o veredito muda o resumo; sair sem responder deixa "sem veredito".
