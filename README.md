# Sankhya IA

Ponte entre o **ERP Sankhya** (API Gateway) e a **IA**. Você manda um orçamento e ela
procura os códigos dos produtos no Sankhya e devolve a lista, ou já cria a **solicitação de compra
preenchida, pendente de liberação** (a liberação continua sendo manual, no Sankhya).

Projeto do catálogo do SaaS Hub (molde em `deploy/projetos/sankhya-ia.json` do repositório `saas-hub`). Um container só, sem banco
externo: os dados ficam no volume `dados`.

## Três formas de usar

| Forma                     | Para quê                                                                                                                                                                                                             |
| ------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Painel**                | _Orçamento com IA_: cole o texto ou anexe PDF/imagem/CSV, escolha "só encontrar os códigos" ou "encontrar e criar a solicitação". Também tem busca direta de produtos.                                               |
| **Conector MCP (Claude)** | O Claude (claude.ai, Claude Desktop, Claude Code) se conecta à ferramenta e usa as funções dela direto na conversa: "ache os códigos deste orçamento", "crie a solicitação". Não usa a chave da Anthropic do painel. |
| **API REST**              | Outros sistemas e automações chamam as mesmas funções com `Authorization: Bearer <chave>`.                                                                                                                           |

O painel e a API REST usam o Claude pela **API da Anthropic** (a chave é cadastrada em Configurações).
O conector MCP funciona ao contrário: o Claude que você já usa chama esta ferramenta. As chaves de
acesso são criadas em **Conectar ao Claude / API** (cada chave aparece uma vez e pode ser revogada).

### Funções (iguais nas três formas)

| Função                     | O que faz                                                                                                  |
| -------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `buscar_produtos`          | Por descrição (todas as palavras), CODPROD ou referência/código do fornecedor (`REFERENCIA`, `REFFORN`).   |
| `obter_produto`            | Lê um produto pelo CODPROD.                                                                                |
| `buscar_parceiros`         | Fornecedor/cliente por nome, razão social, CNPJ/CPF ou CODPARC.                                            |
| `criar_solicitacao_compra` | `CACSP.incluirNota` com a TOP configurada. **Nunca confirma**: a nota fica pendente para liberação manual. |
| `consultar_nota`           | Status de uma nota pelo NUNOTA.                                                                            |
| `consultar_sql`            | `SELECT` somente leitura via DbExplorer. **Desligada por padrão** (`BRIDGE_PERMITIR_SQL=1` liga).          |

**Trava de segurança:** o cliente Sankhya só chama `CRUDServiceProvider.loadRecords`,
`DbExplorerSP.executeQuery` e `CACSP.incluirNota`. `CACSP.confirmarNota` (e qualquer outro serviço)
é bloqueado no código, venha o pedido do painel, da API, do MCP ou da IA. Toda criação de solicitação
fica registrada no **Histórico** (quem, quando, itens, NUNOTA).

## Subir pelo SaaS Hub

1. No `saas-hub`, cadastre o projeto: `node scripts/seed_projetos.mjs sankhya-ia` (ou crie pelo
   editor: **Projetos → Novo → Repositório Git** com `git@github.com:Marcelo-Durval/sankhya-ai.git`,
   branch `main`, compose `deploy/docker-compose.yml`, serviço `sankhya-ia`, porta interna `8080`).
   Clique em **Gerar chave** e cadastre a chave pública como _deploy key_ (somente leitura) deste
   repositório no GitHub.
2. Venda/crie a instância normalmente. O Hub gera a porta, o domínio, o `APP_MASTER_KEY={{segredo}}`
   e o login inicial (`HUB_ADMIN_EMAIL`/`HUB_ADMIN_PASSWORD`, entregue ao cliente).
3. A instância **nasce em modo simulado** (catálogo de exemplo, nada é gravado no ERP). O cliente
   entra no painel e, em **Configurações**:
   - **Conexão com o Sankhya**: URL do gateway (padrão `https://api.sankhya.com.br`), tipo de
     autenticação e credenciais do Portal do Desenvolvedor Sankhya:
     - _OAuth_: X-Token (token do gateway) + `client_id` + `client_secret`;
     - _Legado_: token + AppKey + usuário + senha do Sankhya (um usuário de integração, com
       permissão só no que for preciso).
   - **Padrões da solicitação**: a **TOP** (obrigatória) e, se quiser, empresa, parceiro, tipo de
     negociação, centro de resultado, natureza, comprador e local.
   - **Testar conexão** e, para o modo IA do painel, a **chave da API da Anthropic**.
4. Em **Conectar ao Claude / API**, gere uma chave e siga as instruções da tela.

Backup: o Hub faz por volumes (a instância não tem PocketBase); o volume guarda configurações
(segredos cifrados com `APP_MASTER_KEY`), chaves (só o hash) e o histórico.

> **Não troque `APP_MASTER_KEY`** depois de configurar: as credenciais salvas ficam ilegíveis e
> precisam ser recadastradas.

## Rodar localmente

```bash
npm ci
npm run demo     # http://localhost:8080 — login demo@local / demo-senha-123, modo simulado
npm test
```

Ou com Docker: `cp deploy/.env.example deploy/.env`, ajuste e
`docker compose -f deploy/docker-compose.yml up -d --build`.

## Variáveis de ambiente

| Variável                                 | Padrão                       | Uso                                                                          |
| ---------------------------------------- | ---------------------------- | ---------------------------------------------------------------------------- |
| `APP_MASTER_KEY`                         | —                            | Obrigatória (mín. 16). Cifra os segredos gravados. No Hub: `{{segredo}}`.    |
| `HUB_ADMIN_EMAIL` / `HUB_ADMIN_PASSWORD` | —                            | Login do painel (a senha trocada na tela passa a valer no lugar desta).      |
| `APP_ORIGIN`                             | —                            | URL pública (mostrada nas instruções do MCP/API; cookie `Secure` com https). |
| `BRIDGE_API_KEYS`                        | —                            | Chaves de API extras, separadas por vírgula (além das criadas na tela).      |
| `BRIDGE_PERMITIR_SQL`                    | `0`                          | Liga `consultar_sql`.                                                        |
| `ANTHROPIC_API_KEY`                      | —                            | Alternativa a cadastrar a chave na tela.                                     |
| `IA_MODELO` / `IA_ESFORCO`               | `claude-opus-5-5` / `medium` | Modelo e nível de esforço do modo IA.                                        |
| `SANKHYA_BASE_URL`, `SANKHYA_AUTH`, …    | —                            | Valores iniciais da conexão (o que for salvo na tela tem prioridade).        |

## API REST

Autenticação: `Authorization: Bearer <chave>` (ou `X-Api-Key`).

- `GET /api/ferramentas` — lista as funções e os parâmetros (JSON Schema).
- `POST /api/ferramentas/<nome>` — executa; corpo = argumentos. Resposta `{ ok, modo, resultado }`.
- `POST /api/ia/orcamento` — `{ modo: "buscar"|"criar", texto?, arquivo?: { nome, tipo, base64 }, instrucoes? }`.
  Resposta: `resposta` (resumo), `itens` (tabela com CODPROD e confiança `alta`/`media`/`baixa`/`nao_encontrado`)
  e `solicitacoes` (NUNOTAs criados).
- `POST /mcp` — endpoint MCP (Streamable HTTP, JSON-RPC). Para clientes que não deixam configurar
  cabeçalho: `POST /mcp/k/<chave>` (trate essa URL como senha).

## Como a IA trabalha

O modo IA usa o Claude (`claude-opus-5-5`) com as mesmas funções acima (no modo "só encontrar",
a função de criar nem é oferecida). Ela lista os itens do orçamento, busca cada um (referência
impressa primeiro, depois o núcleo da descrição, depois variações e abreviações de cadastro), nunca
inventa CODPROD e marca a confiança de cada item. No modo "criar" entram na solicitação só os itens
de confiança alta, com quantidade, unidade do cadastro e preço do orçamento; os demais voltam
listados para você decidir. Recusas de segurança do modelo são reexecutadas automaticamente em outro
modelo (`fallbacks: "default"`).

## Pontos a validar na sua implantação

- **Endpoints de autenticação.** Implementados no formato conhecido do Gateway (`POST /authenticate`
  com `X-Token` + `client_credentials`; legado `POST /login`). Confira no Portal do Desenvolvedor
  da sua conta: se o caminho for outro, ele é configurável (campo _Caminho da autenticação_ em Configurações).
- **TOP da solicitação de compra.** Use uma TOP que gere a nota **sem confirmar automaticamente**
  e que exija liberação, conforme o seu fluxo de compras.
- **Campos de produto.** A busca usa `DESCRPROD`, `REFERENCIA` e `REFFORN` da entidade `Produto`.
  Se a empresa usa outros campos (ex.: um campo adicional `AD_...`), defina
  `SANKHYA_CAMPOS_REFERENCIA` (onde procurar códigos impressos) e `SANKHYA_CAMPOS_PRODUTO`
  (o que devolver), separados por vírgula, no `env_fixo` do projeto no Hub.
