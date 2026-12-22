# Config: Adaptador de Provider

> Nenhuma variável de ambiente nova no código sem estar aqui.
> Precedência: flag > variável de ambiente > arquivo de config > default.

## 1. Seleção de modelo

| Variável | Tipo | Default | Uso |
|---|---|---|---|
| `DCODE_MODEL` | string | `claude-opus-5-6` | Identificador do modelo. O prefixo resolve a **família** no `Registry`. Modelo desconhecido falha na criação da sessão, com a lista de famílias disponíveis no erro — nunca cai em família genérica. |
| `DCODE_TRANSPORT` | enum | vazio | Sobrescreve o formato de fio: `openai` ou `anthropic`. Vazio usa o preferido da família. Valor fora de `Transports()` da família falha nomeando os compatíveis. Existe para contornar bug de um lado do provedor sem trocar de modelo. |
| `DCODE_FAMILY` | string | vazio | Força a família, ignorando a resolução por prefixo. `generic` é o escape hatch para modelo não suportado: funciona, mas **emite aviso de que os limiares de contrato comportamental não foram medidos** para ele. |
| `DCODE_WINDOW` | inteiro | vazio (usa o palpite da família) | Sobrescreve a janela de contexto que a família devolveria. Existe para `generic`, onde a janela é chute — ver `.r`, seção sobre família sem medição — e o chute erra no sentido perigoso contra um endpoint pequeno: `dcode` acha que sobra espaço, o provedor é quem descobre que não sobrava, no meio do turno. Zero ou ausente não desliga a janela, só deixa a família decidir. |

## 2. Credenciais

| Variável | Tipo | Default | Uso |
|---|---|---|---|
| `DCODE_API_KEY` | string | — | Credencial. Lida uma vez na inicialização. **Nunca** registrada, nunca em mensagem de erro, nunca em evento (RN-6). |
| `DCODE_BASE_URL` | URL | default da família | Endpoint alternativo — proxy corporativo, gateway, servidor compatível. Trocar isto **não** muda a família (RN-1). |
| `DCODE_ANTHROPIC_WORKSPACE` | string | vazio | Workspace que uma chave Anthropic **sem escopo de workspace** precisa nomear em toda requisição. Vai no cabeçalho `anthropic-workspace-id`, só no transporte `anthropic`; vazio não manda nada, que é o certo para a chave comum, já presa a um workspace. Só letras, dígitos, `_` e `-`: o valor vira cabeçalho HTTP e é conferido na entrada. Um perfil pode trazer o seu (`anthropic_workspace`). Não é credencial — o id não abre nada sem a chave. |

> **Não implementado.** Esta nota dizia que cada adaptador também aceitava a
> variável convencional da sua família (`ANTHROPIC_API_KEY` e afins), com
> `DCODE_API_KEY` na frente. O código não lê nenhuma: a credencial vem de
> `DCODE_API_KEY` e, sem ela, do armazenamento de credenciais por família
> (`internal/app`, `LookupCredential`). Fica como pendência registrada, não
> como comportamento — ver
> [202610171700 — A spec alcança o código](changelog/202610171700-a-spec-alcanca-o-codigo.md).

## 3. Rede e resiliência

| Variável | Tipo | Default | Uso |
|---|---|---|---|

## 4. Medição de contratos comportamentais

> **Dono único destas três variáveis em todo o projeto.** Elas são transversais: valem para os contratos comportamentais desta spec (seção 6 do `.p`) **e** para os da spec do loop do agente (`202608072335-agent-loop`, seção 7 do `.p`). Nenhuma outra `.config.spec.md` as redeclara.

Registra contra o que os limiares foram medidos. Trocar qualquer valor aqui **invalida os limiares de todas as specs que dependem deles** e exige nova medição — não é ajuste de ambiente, é mudança de premissa.

| Variável | Tipo | Default | Uso |
|---|---|---|---|
| `DCODE_EVAL_MODEL` | string | — | Modelo usado na medição. Registrado junto do resultado. |
| `DCODE_EVAL_RUNS` | inteiro | `20` | Piso global de execuções por cenário. Contrato com limiar **≥ 95%** mede **50 vezes**, derivado do próprio limiar e não declarável por contrato. Um valor maior aqui vence os dois. |

> **Por que 20 não serve para um limiar de 95%.** Em 20 execuções uma falha vale
> 5 pontos, então a medição não distingue 90% de 100% — que é exatamente a
> pergunta que um limiar de 95% faz. Em 50, uma falha vale 2 pontos, mais fino
> que a distância julgada.
>
> O piso é **derivado do limiar** em `Contract.RunCount`, nunca escrito contrato
> a contrato: dezenove entradas com o mesmo literal são dezenove chances de uma
> derivar, e a deriva seria invisível — um contrato medindo pouco ainda imprime
> uma taxa, e a taxa ainda parece evidência.
>
> Não é de graça: dezenove dos trinta e cinco contratos ficam nessa faixa, então
> a suíte dobra em tempo e em gasto. A alternativa era rebaixar toda afirmação
> forte do produto — inclusive as sobre não burlar a segurança — ao que uma
> medição barata sustenta.
| `DCODE_EVAL_ENABLED` | booleano | `false` | Eval depende de modelo real e custa dinheiro: fica atrás de build tag e desta chave. Nunca liga na suíte padrão (RN-4). |

## 5. Constantes não configuráveis

| Constante | Valor | Motivo |
|---|---|---|
| Streaming | sempre ligado | RN-3; sem streaming não há interrupção no meio do turno. |
| Validação de tool call contra schema | sempre | RN-8; executar tool call adivinhada corrompe arquivo. |
| Filtro de nome de ferramenta fora do conjunto declarado | sempre | Sustenta o limiar de 100% em `no-phantom-tool`. |
| Família resolvida por prefixo de modelo, nunca por transporte | sempre | RN-1; "OpenAI-compatible" é formato de fio, não comportamento. |

## 6. Changelog

- [202608072352 — Transporte e família como eixos ortogonais](changelog/202608072352-transporte-familia-ortogonais.md)
- [202609141800 — A janela agora pode ser dita](changelog/202609141800-a-janela-agora-pode-ser-dita.md)
- [202610151200 — Uma chave sem workspace nomeia um](changelog/202610151200-uma-chave-sem-workspace-nomeia-um.md)
- [202610171700 — A spec alcança o código](changelog/202610171700-a-spec-alcanca-o-codigo.md)
