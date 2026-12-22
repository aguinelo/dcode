# Um passo obrigatório

**Data:** 2026-12-22
**Tarefa:** T15, com o recorte aprovado pelo Aguinelo no mesmo dia

A regra não muda: são a RN-9 e a RN-10 daqui e a RN-13 de `behavior-definition`. Isto
registra como a v2 as cumpre e o que ficou fora.

**Como ficou**

- O critério é um só, o de `verify.command` (`DCODE_VERIFY_COMMAND`). `done.enabled`
  (`DCODE_DONE_ENABLED`) desliga. São 2 ciclos parados e 10 minutos por verificação, os
  valores do `.config`, ainda sem chave.
- **A verificação pede permissão, como qualquer comando.** Sem sandbox, um `make check`
  roda o que o modelo acabou de escrever no `Makefile`. A pergunta sai sem
  `tool_call_id`, porque nenhuma chamada do modelo a fez. Negada, conta como
  `unavailable`. A T12 revê isto.
- `done.checked` ganha `output`, `truncated` e `reminder`. O lembrete fica gravado palavra
  por palavra, porque o contexto é refeito do registro e o que já foi enviado não muda.
- O lembrete vai entre `<reminder>`, e a doutrina diz que ele vem do dcode.
- Se o próprio modelo rodou o comando de verificação depois da última mudança, o
  resultado vale, e a pessoa não é perguntada duas vezes.
- Mudança feita por comando também conta: o estado do git é comparado antes e depois.
  Arquivo ignorado não conta, e commit não é mudança. Sem repositório, só `write` e
  `edit` são vistos.
- Turno interrompido antes da verificação deixa a cobrança para o próximo da conversa,
  enquanto o daemon estiver no ar.
- Comando que não existe (código 126 ou 127) é `unavailable`. O que passa do tempo é
  `unmet`.
- `unverified` não é falha para a tela: o resumo do turno aparece, com o aviso.

**Fora do recorte**

- `done.toml`, mais de um critério, `Protected` e desfazer o ciclo que piorou.
- O selo na linha de estado (`client-tui` §6.9). O resumo do turno diz `verificado`.
- Os contratos comportamentais: nenhum foi medido na v2.
