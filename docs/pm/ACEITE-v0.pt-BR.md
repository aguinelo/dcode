# Roteiro de aceite da v0 (T11)

A T11 pede uma mudança real neste repositório, feita pela TUI do dcode, com
testes verdes, conversa retomada e trilha com tokens, custo e veredito. Este
roteiro leva cerca de 10 minutos. Teto combinado: **US$ 2**.

## A mudança

`dcode --help` hoje escreve na saída de erro e termina com código 2, como se
fosse um engano. O mesmo vale para `dcode stats --help` e `dcode serve --help`.
É pequena, é real e tem teste.

## Antes

1. A chave vai em `DCODE_API_KEY`, no seu terminal. Nunca no chat nem em arquivo.
2. O dcode não tem teto de gasto. Se a conta permitir, limite a chave em US$ 2.
3. Neste repositório, numa branch só para isso:

```sh
make build
git switch -c task/T11-help main
./bin/dcode
```

## Na tela

1. Peça:

> Leia o AGENTS.md. Hoje `dcode --help`, `dcode stats --help` e `dcode serve
> --help` escrevem na saída de erro e terminam com código 2. Quero o texto na
> saída padrão e código 0. Comece por um teste que falha, em cmd/dcode, e depois
> corrija. Uma opção errada continua com código 2 e saída de erro. No fim, rode
> make check. Não faça commit.

2. Leia cada comando antes de permitir com `a`.
3. No meio, feche com `^D` e volte com `./bin/dcode -c`. A conversa tem de estar
   igual, e o modelo tem de continuar de onde parou.
4. O que incomodar vira `/note`. É o que alimenta os próximos loops.
5. Ao sair, responda o veredito.

## Depois

```sh
./bin/dcode stats
```

Pare se o custo passar de US$ 1,50.

## O que conferir

- [ ] `make check` verde e os três `--help` com código 0.
- [ ] A conversa voltou igual depois do `-c`, sem erro do provedor.
- [ ] `dcode stats` mostra tokens, custo e veredito.
- [ ] "Lidos do cache" maior que zero. Zero quer dizer que cada chamada paga a
      conversa inteira de novo.
- [ ] O custo bate com o da página de uso da Anthropic.
