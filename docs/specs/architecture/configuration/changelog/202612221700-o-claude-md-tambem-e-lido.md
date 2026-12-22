# O CLAUDE.md também é lido

**Data:** 2026-12-22
**Aprovado por:** Aguinelo, na abertura da T13

- `CLAUDE.md` entra na cadeia, abaixo do `AGENTS.md` no mesmo diretório. Muitos
  projetos só têm esse arquivo.
- Fica escrito o que é silêncio e o que é erro ao ler um arquivo de instrução, e o
  limite de 64 KiB por arquivo.
- `Instruction` (`behavior-definition` `.p` §3) ganha `File`, porque a T13 pede a
  origem de cada instrução no prompt.

**Recorte da T13, sem mudar a regra:**

- O workspace é a pasta onde o dcode foi aberto, então não há nível abaixo dele na
  cadeia (`SourceDirectory`). `OutOfChain` depende do canal de lembretes, que ainda
  não existe: o arquivo de uma subpasta só é lido se o modelo o abrir.
- A cadeia é lida no primeiro turno, que é quando o contexto da sessão é gravado.
- Instrução que tenta afrouxar a segurança não é detectada nem descartada
  (`behavior-definition` RN-10). O que segura é a política, que não lê o prompt.
- Um `@arquivo` dentro do `CLAUDE.md` não é expandido.
