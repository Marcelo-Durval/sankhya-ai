# Sankhya IA

Aplicação que liga o **ERP Sankhya** à IA. Você envia um orçamento (texto, PDF, foto ou CSV) e:

- **Modo buscar**: a IA procura cada item no cadastro de produtos do Sankhya e devolve os códigos
  (CODPROD), com a confiança de cada correspondência e as alternativas;
- **Modo criar**: além disso, lança a **solicitação de compra** (nota pela TOP configurada) com os
  itens certos e a deixa **pendente de liberação**. A liberação é sempre feita por uma pessoa no
  Sankhya: a aplicação nunca confirma nem libera notas (`CACSP.confirmarNota` fica bloqueado).

Isso funciona de duas formas:

1. **IA da própria aplicação**: a tela "Orçamentos com IA" usa o Claude pela API da Anthropic.
2. **O Claude conectado direto nas funções**: em "Conectar ao Claude" você gera uma chave e liga o
   Claude (conector MCP no app/web, ou Claude Code) ou qualquer ferramenta (API REST) nas mesmas
   funções: buscar produtos, buscar parceiros, consultar nota, criar solicitação.

Segue o padrão do **Motus ERP** e sobe pelo **SaaS Hub** (ver [`deploy/HUB.md`](deploy/HUB.md)).

## Arquitetura

| Parte | Tecnologia |
|---|---|
| Backend | Go + PocketBase v0.38 como biblioteca (um único binário `sankhyaia`), migrations em Go |
| Login | coleção `users` do PocketBase, entrada por **e-mail ou usuário**, papéis `admin`, `operador`, `leitor` |
| Frontend | SvelteKit (SPA, adapter-static) + Tailwind v4, com o design system do Hub/Motus (temas, tour, PWA) |
| IA | Claude (anthropic-sdk-go), loop de ferramentas manual, modelo e esforço configuráveis |
| Sankhya | API Gateway: OAuth 2.0 (`/authenticate`, X-Token) ou login legado (`/login`); `CRUDServiceProvider.loadRecords`, `CACSP.incluirNota`, `DbExplorerSP.executeQuery` |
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
com 12 produtos), que responde nos mesmos formatos da API real. Dá para treinar o fluxo inteiro
antes de ligar no Sankhya; a barra superior mostra "Modo simulado" até as credenciais serem
cadastradas em **Configurações → Conexão Sankhya**.

## Papéis

| Papel | Pode |
|---|---|
| `admin` | tudo: configurações, equipe, chaves de API, histórico |
| `operador` | processar orçamentos nos dois modos e criar solicitações |
| `leitor` | só consultar (modo buscar, busca de produtos) |

Chaves de API têm papel `operador` ou `leitor`. Toda criação no Sankhya entra no **Histórico**
(coleção `auditoria`), com quem fez e por qual caminho (tela, IA, MCP ou API).

## API

Autenticação: token de usuário do PocketBase **ou** `Authorization: Bearer sk_sankhya_…`
(também `X-Api-Key`).

| Método e rota | O que faz |
|---|---|
| `GET /api/sankhya/status` | ambiente, conexão (sem segredos), IA, endereços |
| `POST /api/sankhya/config` | admin: conexão, segredos (`""` mantém, `null` apaga), padrões da solicitação, IA |
| `POST /api/sankhya/testar` | admin: testa a conexão lendo produtos |
| `GET /api/sankhya/ferramentas` | lista as funções disponíveis para quem chama |
| `POST /api/sankhya/ferramentas/{nome}` | executa uma função (corpo = argumentos JSON) |
| `POST /api/sankhya/orcamentos` | processa um orçamento (multipart `texto`, `arquivo`, `modo`, `instrucoes`, ou JSON com `arquivo.base64`); `?aguardar=1` espera o resultado |
| `POST /api/sankhya/chaves` | admin: cria uma chave (o valor aparece só na resposta) |
| `POST /mcp` · `POST /mcp/k/{chave}` | servidor MCP (a segunda forma é para conectores que não mandam cabeçalho) |

Funções: `buscar_produtos`, `obter_produto`, `buscar_parceiros`, `criar_solicitacao_compra`,
`consultar_nota` e, com `SANKHYA_PERMITIR_SQL=1`, `consultar_sql` (só SELECT).

```bash
curl -X POST https://sankhya.exemplo.com/api/sankhya/ferramentas/buscar_produtos \
  -H "Authorization: Bearer sk_sankhya_..." -H "Content-Type: application/json" \
  -d '{"termo":"parafuso m8"}'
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
| `APP_ORIGIN` | endereço público (monta as URLs do MCP/API na tela) |
| `ANTHROPIC_API_KEY`, `IA_MODELO`, `IA_ESFORCO` | padrões da IA (a tela tem prioridade) |
| `SANKHYA_PERMITIR_SQL` | `1` libera `consultar_sql` |
| `SANKHYA_CAMPOS_PRODUTO`, `SANKHYA_CAMPOS_REFERENCIA` | campos do cadastro de produto lidos e pesquisados (ex.: campos `AD_*`) |
