# O gate roda local

**Data:** 2026-12-22
**Tarefa:** T17, pedida pelo Aguinelo

O `.p` §5, passos 0 e 1, mandava o release esperar a CI da `main` e testar em matriz no
GitHub. Agora os testes rodam na máquina de quem envia, e o GitHub confere a prova.

**Por quê:** duas rodadas seguidas falharam sem rodar teste nenhum, porque o GitHub não
tinha máquina macOS. E é a regra que o Aguinelo usa nos outros projetos dele.

**Custo:** a prova vem de quem tem acesso de escrita, então não resiste a quem quiser
forjar. O Linux do gate roda na arquitetura da máquina, ARM num Mac atual; o pacote
Linux Intel é construído e não é testado. O macOS Intel, também.
