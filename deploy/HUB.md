# Sankhya IA no SaaS Hub

Contrato do app com o Hub (ver README do Hub, "Contrato para um app rodar no Hub"):

| Item | Como o Sankhya IA cumpre |
|---|---|
| Nome, volumes e rede | derivados de `COMPOSE_PROJECT_NAME` (`deploy/docker-compose.yml`) |
| Porta | `SANKHYA_IA_PORT` (host, loopback); interna 8090 |
| Superuser | `PB_ADMIN_EMAIL` / `PB_ADMIN_PASSWORD` → `sankhyaia superuser upsert` no entrypoint |
| 1º usuário | `HUB_ADMIN_EMAIL` / `HUB_ADMIN_USERNAME` / `HUB_ADMIN_PASSWORD` → `backend/bootstrap/admin.go` cria o admin (idempotente) |
| Login por usuário | `users.passwordAuth.identityFields = [email, username]`; papéis `admin`, `operador`, `leitor` |
| Domínio | `APP_ORIGIN=https://{{dominio}}` (também monta os endereços do MCP/API na tela "Conectar") |
| Saúde | `GET /api/health` (nativo do PocketBase) — usado no healthcheck e no rollback |
| Segredos | `SANKHYA_MASTER_KEY={{segredo}}` cifra as credenciais do Sankhya e a chave da IA guardadas no banco |
| Nome da empresa | `pos_config` grava `configuracoes.nome_empresa = {{cliente_empresa}}` no 1º deploy |
| Backup | nativo do PocketBase (precisa de `PB_ADMIN_*`) + volume em `BACKUP_DIR` |

## Catálogo

`deploy/projetos/sankhya-ia.json` é o registro do projeto no formato do catálogo do Hub (uma cópia
fica em `deploy/projetos/` do repositório do Hub). Para cadastrar ou atualizar:

```bash
HUB_URL=https://hub.seudominio ADMIN_EMAIL=… ADMIN_PASSWORD=… node scripts/seed_projetos.mjs sankhya-ia --dry-run
HUB_URL=… ADMIN_EMAIL=… ADMIN_PASSWORD=… node scripts/seed_projetos.mjs sankhya-ia
```

Depois, em **Projetos → Sankhya IA**, gere a _deploy key_ e cadastre-a (somente leitura) no GitHub
do repositório `Marcelo-Durval/sankhya-ai`.

## Primeiro acesso do cliente

A instância sobe em **modo simulado** (catálogo de exemplo), para testar o fluxo sem credenciais.
O administrador então:

1. **Configurações → Conexão Sankhya**: URL do gateway, Client ID, Client secret e X-Token (ou o
   login legado), salva e clica **Testar conexão**.
2. **Configurações → Compras e almoxarifado**: TOP e padrões da solicitação de compra, TOP e local
   do almoxarifado da requisição, TOPs dos pedidos de compra (consulta) e grupo/unidade do cadastro
   de produto; **Conferir TOPs** confere tudo no Sankhya.
3. **Configurações → IA**: a chave da API da Anthropic (ou `ANTHROPIC_API_KEY` no `.env`).
4. **Configurações → Equipe**: cria os usuários (operador grava; leitor só consulta).
5. **Configurações → Modo de operação**: a instância nasce em **somente leitura**. Quando tudo
   estiver conferido, libera a gravação (com aviso) e escolhe as operações permitidas.
6. Opcional, **Conectar ao Claude**: gera chaves para ligar o Claude (conector MCP) ou outra
   ferramenta (API REST) direto nas funções.

## Critério de aceite

Vender uma instância de teste pelo Hub e ver: **venda → instância no ar → login do cliente por
usuário → consulta de produto e estoque → gravação liberada → requisição e solicitação criadas
(pendentes) no Sankhya simulado**.
