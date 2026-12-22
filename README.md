# Sankhya IA

Aplicação que liga o **ERP Sankhya** à IA e ao dia a dia de compras e almoxarifado:

- **Converse com a IA** (tela inicial): a pessoa pede em linguagem normal ("tem parafuso M8?",
  "preciso de 2 resmas de A4 para o financeiro", "já pedimos cabo 2,5mm?") ou manda a foto/PDF de um
  orçamento, e a IA faz as consultas no Sankhya por ela. Quando for preciso gravar (requisição,
  solicitação, cadastro), a IA prepara o lançamento e a tela mostra um **cartão de confirmação**:
  nada é gravado sem a pessoa clicar em "Confirmar e gravar". Cada pessoa vê só as suas conversas;
- **Produtos e estoque**: procure o material no cadastro, veja o saldo por local e os pedidos e
  solicitações pendentes; se não existir, **cadastre o produto**; depois **requisite ao
  almoxarifado** ou **solicite a compra**;
- **Compras**: consulta de pedidos e solicitações de compra (com os itens e o que já foi entregue);
- **Requisições**: consulta das requisições de material ao almoxarifado;
- **Orçamentos pela API** (`POST /api/sankhya/orcamentos`, para integrações; na tela isso agora é
  feito na conversa): você envia um orçamento (texto, PDF, foto ou CSV) e:

- **Modo buscar**: a IA procura cada item no cadastro de produtos do Sankhya e devolve os códigos
  (CODPROD), com a confiança de cada correspondência e as alternativas;
- **Modo criar**: além disso, lança a **solicitação de compra** (nota pela TOP configurada) com os
  itens certos e a deixa **pendente de liberação**. A liberação é sempre feita por uma pessoa no
  Sankhya: a aplicação nunca confirma nem libera notas (`CACSP.confirmarNota` fica bloqueado).

Isso funciona de duas formas:

1. **IA da própria aplicação**: a tela "Converse com a IA" usa o Claude pela API da Anthropic.
2. **O Claude conectado direto nas funções**: em "Conectar ao Claude" você gera uma chave e liga o
   Claude (conector MCP no app/web, ou Claude Code) ou qualquer ferramenta (API REST) nas mesmas
   funções (as mesmas das telas).

## Modo de operação: somente leitura ou gravação

Em **Configurações → Modo de operação** o administrador escolhe:

- **Somente leitura** (padrão de toda instância nova **e das que forem atualizadas**): só consultas.
  Nada é gravado no Sankhya, por nenhum papel nem caminho (telas, IA, MCP, API);
- **Permitir gravação**: pede confirmação com aviso e libera, por operação, *criar solicitação de
  compra*, *requisitar material* e *cadastrar produto*.

Toda troca de modo e toda gravação entram no **Histórico**. Nada é confirmado nem liberado: as
notas ficam pendentes para uma pessoa liberar no Sankhya.

Segue o padrão do **Motus ERP** e sobe pelo **SaaS Hub** (ver [`deploy/HUB.md`](deploy/HUB.md)).

## Arquitetura

| Parte | Tecnologia |
|---|---|
| Backend | Go + PocketBase v0.38 como biblioteca (um único binário `sankhyaia`), migrations em Go |
| Login | coleção `users` do PocketBase, entrada por **e-mail ou usuário**, papéis `admin`, `operador`, `leitor` |
| Frontend | SvelteKit (SPA, adapter-static) + Tailwind v4, com o design system do Hub/Motus (temas, tour, PWA) |
| IA | Claude (anthropic-sdk-go), loop de ferramentas manual, modelo e esforço configuráveis |
| Sankhya | API Gateway: OAuth 2.0 (`/authenticate`, X-Token) ou login legado (`/login`); `CRUDServiceProvider.loadRecords` (Produto, Estoque, CabecalhoNota, ItemNota, TipoOperacao…), `CACSP.incluirNota`, `DatasetSP.save` (só a entidade Produto), `DbExplorerSP.executeQuery` |
| Deploy | `deploy/Dockerfile` multi-stage + `docker-compose.yml` no contrato do SaaS Hub |

```
backend/
  main.go                 binário: PocketBase + SPA + rotas
  bootstrap/              1º admin a partir de HUB_ADMIN_*
  migrations/             users (username/papel/ativo), configuracoes, orcamentos, chaves_api, auditoria
  internal/sankhya/       cliente do API Gateway + gateway SIMULADO (mesmos formatos)
  internal/ferramentas/   as funções (uma definição para tela, API, MCP e IA)
  internal/servico/       permissões por papel + auditoria das escritas
  internal/ia/            modo IA (Claude)
  internal/mcp/           servidor MCP (Streamable HTTP, JSON-RPC sem estado)
  internal/rotas/         /api/sankhya/* e /mcp
  internal/chaves/        chaves de API (só o hash fica no banco)
  internal/cripto/        AES-256-GCM das credenciais (SANKHYA_MASTER_KEY)
frontend/                 SvelteKit
deploy/                   Dockerfile, entrypoint, compose, .env.example, HUB.md, projetos/sankhya-ia.json
scripts/smoke.sh          teste de ponta a ponta do binário
```

## Modo simulado

Sem credenciais completas do Sankhya, a instância usa um **gateway simulado** (catálogo de exemplo
com 12 produtos, estoque, TOPs 500 solicitação, 501 pedido e 502 requisição, e alguns pedidos de
compra), que responde nos mesmos formatos da API real. Dá para treinar o fluxo inteiro
antes de ligar no Sankhya; a barra superior mostra "Modo simulado" até as credenciais serem
cadastradas em **Configurações → Conexão Sankhya**.

## Papéis

| Papel | Pode |
|---|---|
| `admin` | tudo: configurações, equipe, chaves de API, histórico |
| `operador` | consultar e, com a gravação liberada, criar solicitações e requisições e cadastrar produtos |
| `leitor` | só consultar (produtos, estoque, compras, requisições, modo buscar) |

Chaves de API têm papel `operador` ou `leitor`. Toda criação no Sankhya entra no **Histórico**
(coleção `auditoria`), com quem fez e por qual caminho (tela, IA, MCP ou API).

## API

Autenticação: token de usuário do PocketBase **ou** `Authorization: Bearer sk_sankhya_…`
(também `X-Api-Key`).

| Método e rota | O que faz |
|---|---|
| `GET /api/sankhya/status` | ambiente, conexão (sem segredos), IA, endereços |
| `POST /api/sankhya/config` | admin: conexão, segredos (`""` mantém, `null` apaga), `modo`, `solicitacao`, `requisicao`, `compras`, `cadastro`, IA |
| `POST /api/sankhya/tops` | admin: confere TOPs no Sankhya (descrição e TIPMOV da versão vigente) |
| `POST /api/sankhya/testar` | admin: testa a conexão lendo produtos |
| `GET /api/sankhya/ferramentas` | lista as funções disponíveis para quem chama |
| `POST /api/sankhya/ferramentas/{nome}` | executa uma função (corpo = argumentos JSON) |
| `POST /api/sankhya/orcamentos` | processa um orçamento (multipart `texto`, `arquivo`, `modo`, `instrucoes`, ou JSON com `arquivo.base64`); `?aguardar=1` espera o resultado |
| `POST /api/sankhya/chat` | conversa (só usuário logado): `conversa`, `texto`, `arquivo`, `confirmar=sim\|nao`; responde em `text/event-stream` |
| `POST /api/sankhya/chaves` | admin: cria uma chave (o valor aparece só na resposta) |
| `POST /mcp` · `POST /mcp/k/{chave}` | servidor MCP: token OAuth do conector do Claude ou chave de API (a segunda forma é para clientes que não mandam cabeçalho) |
| `/.well-known/oauth-*` · `/oauth/register` · `/oauth/authorize` · `/oauth/token` · `/oauth/revoke` | OAuth 2.1 do conector (registro dinâmico, PKCE S256, refresh com rotação); a tela de consentimento é `/autorizar` |

Funções de consulta: `buscar_produtos`, `obter_produto`, `buscar_parceiros`, `consultar_estoque`,
`listar_locais_estoque`, `estoque_do_local` (o que tem com saldo num local, pelo código ou parte do nome),
`ficha_produto` (cadastro, estoque, compras, consumo e a receber numa chamada), `historico_compras`
(último preço, preço médio e fornecedores, notas TIPMOV C confirmadas), `consumo_produto` (saídas por
requisição, TIPMOV Q, mês a mês, média e cobertura do estoque), `itens_a_receber` (saldo dos pedidos
pendentes), `estoque_abaixo_minimo` (ESTMIN/ESTMAX da TGFEST, com sugestão de compra descontando o já
pedido), `consultar_cadastro` (centro de resultado, natureza, empresa, grupo, TOP e unidade),
`listar_solicitacoes_compra`, `listar_pedidos_compra`, `listar_requisicoes`, `consultar_nota`
(cabeçalho e itens) e, com `SANKHYA_PERMITIR_SQL=1`, `consultar_sql` (só SELECT).

Funções de gravação (só com a gravação liberada): `criar_solicitacao_compra`,
`requisitar_material` e `cadastrar_produto` (confere duplicados antes de gravar).

O `TIPMOV` exigido pelo `incluirNota` é lido da própria TOP no Sankhya (versão mais recente da
TGFTOP). As TOPs das consultas e os padrões da requisição e do cadastro ficam em
**Configurações → Compras e almoxarifado**, com o botão "Conferir TOPs".

```bash
curl -X POST https://sankhya.exemplo.com/api/sankhya/ferramentas/buscar_produtos \
  -H "Authorization: Bearer sk_sankhya_..." -H "Content-Type: application/json" \
  -d '{"termo":"parafuso m8"}'
```

### Conector no Claude (claude.ai, app do computador e celular)

1. No Claude: **Configurações → Conectores → Adicionar conector personalizado** (em Team/Enterprise,
   quem adiciona é o administrador da organização).
2. URL: `https://sankhya.exemplo.com/mcp` (o endereço HTTPS publicado pelo SaaS Hub). Deixe Client
   ID/Secret em branco: o Claude se registra sozinho.
3. **Conectar** abre a tela `/autorizar` desta aplicação: a pessoa entra com o próprio usuário e
   clica em **Permitir**.

O Claude passa a agir como essa pessoa, com o papel dela (leitor só consulta) e respeitando o modo
de operação; a auditoria registra o e-mail dela com origem `mcp`. Cada pessoa vê e desconecta as
próprias conexões em **Conectar ao Claude** (o admin vê todas). Usuário desativado perde o acesso
na hora. Token de acesso vale 8 h e o refresh 60 dias (com rotação); só os hashes ficam no banco.

Claude Code (com login: depois rode `/mcp` e escolha *Authenticate*), ou com chave para automações:

```bash
claude mcp add --transport http sankhya https://sankhya.exemplo.com/mcp
```

```bash
claude mcp add --transport http sankhya https://sankhya.exemplo.com/mcp \
  --header "Authorization: Bearer sk_sankhya_..."
```

## Desenvolvimento

Requisitos: Go 1.25 e Node 22.

```bash
cd frontend && npm ci && npm run build
```

```bash
cd backend && SANKHYA_MASTER_KEY=dev HUB_ADMIN_USERNAME=admin HUB_ADMIN_PASSWORD=SenhaForte123 \
  go run . serve --publicDir ../frontend/build
```

Entre em http://127.0.0.1:8090 com `admin` / `SenhaForte123`. Para o frontend com recarga
automática, rode `npm run dev` em `frontend/` com `VITE_POCKETBASE_URL=http://127.0.0.1:8090`.

Testes:

```bash
cd backend && go vet ./... && go test ./...
```

```bash
cd frontend && npm run lint && npm run check
```

```bash
scripts/smoke.sh ./sankhyaia frontend/build
```

O CI (`.github/workflows/ci.yml`) roda backend, frontend, smoke e o build da imagem Docker.

## Variáveis de ambiente

Ver [`deploy/.env.example`](deploy/.env.example). As principais:

| Variável | Para quê |
|---|---|
| `SANKHYA_MASTER_KEY` | cifra as credenciais do Sankhya e a chave da IA (o Hub passa `{{segredo}}`; sem ela o entrypoint gera uma no volume) |
| `PB_ADMIN_EMAIL` / `PB_ADMIN_PASSWORD` | superuser do PocketBase (painel `/_/` e backup) |
| `HUB_ADMIN_*` | 1º usuário do app (vira admin) |
| `APP_ORIGIN` | endereço público HTTPS (monta as URLs do MCP/API e é o emissor do OAuth do conector: precisa ser o endereço que o Claude acessa) |
| `ANTHROPIC_API_KEY`, `IA_MODELO`, `IA_ESFORCO` | padrões da IA (a tela tem prioridade) |
| `SANKHYA_PERMITIR_SQL` | `1` libera `consultar_sql` |
| `SANKHYA_CAMPOS_PRODUTO`, `SANKHYA_CAMPOS_REFERENCIA` | campos do cadastro de produto lidos e pesquisados (ex.: campos `AD_*`) |
