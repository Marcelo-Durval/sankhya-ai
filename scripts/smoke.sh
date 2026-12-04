#!/usr/bin/env bash
# Smoke test de ponta a ponta: sobe o binário com banco novo, aplica as migrations, entra com o
# admin semeado (e-mail e username) e percorre: configuração → ferramentas no Sankhya simulado →
# orçamento com IA (numa API da Anthropic falsa) criando a solicitação pendente → chave de API →
# MCP → papéis (leitor não cria).
# Uso: scripts/smoke.sh <binário> <pasta do frontend buildado>
set -uo pipefail

BIN="${1:?binário}"; PUB="${2:?pasta pb_public}"
DIR="$(mktemp -d)"; PORT=18290; URL="http://127.0.0.1:$PORT"
export HUB_ADMIN_EMAIL="admin@teste.local" HUB_ADMIN_USERNAME="admin" HUB_ADMIN_PASSWORD="Senha-Teste-123"
export TZ=America/Recife SANKHYA_MASTER_KEY="chave-mestra-do-smoke"
export ANTHROPIC_API_KEY="sk-ant-falsa" ANTHROPIC_BASE_URL="http://127.0.0.1:18291"

falha() { echo "::error title=smoke::$1"; echo "FALHOU: $1"; [ -f "$DIR/serve.log" ] && tail -n 40 "$DIR/serve.log" | sed 's/^/  log: /'; exit 1; }
j() { python3 -c "import sys,json; d=json.load(sys.stdin); print($1)" 2>/dev/null; }

# API da Anthropic falsa: 1ª volta pede buscar_produtos (+ criar_solicitacao_compra, se oferecida);
# 2ª devolve o resumo com o bloco JSON final.
cat >"$DIR/fakeia.py" <<'PY'
import json
from http.server import BaseHTTPRequestHandler, HTTPServer
class H(BaseHTTPRequestHandler):
    def do_POST(self):
        b = json.loads(self.rfile.read(int(self.headers.get('Content-Length', 0))))
        last = b['messages'][-1]['content']
        retorno = isinstance(last, list) and any(c.get('type') == 'tool_result' for c in last)
        nomes = [t['name'] for t in b.get('tools', [])]
        if not retorno:
            c = [{"type": "tool_use", "id": "t1", "name": "buscar_produtos", "input": {"termo": "parafuso m8"}}]
            if 'criar_solicitacao_compra' in nomes:
                c.append({"type": "tool_use", "id": "t2", "name": "criar_solicitacao_compra",
                          "input": {"itens": [{"codprod": 1001, "quantidade": 100}]}})
            stop = "tool_use"
        else:
            erros = [x for x in last if x.get('is_error')]
            if erros:
                raise SystemExit("ferramenta falhou: %s" % erros)
            c = [{"type": "text", "text": "1 item.\n```json\n{\"itens\":[{\"item_orcamento\":\"100 PARAFUSO M8X30\",\"quantidade\":100,\"codprod\":1001,\"confianca\":\"alta\"}]}\n```"}]
            stop = "end_turn"
        if b.get('stream'):  # conversa: mesma resposta em SSE
            evs = [("message_start", {"message": {"id": "m", "type": "message", "role": "assistant", "model": b['model'],
                    "content": [], "stop_reason": None, "usage": {"input_tokens": 10, "output_tokens": 0}}})]
            for i, x in enumerate(c):
                if x["type"] == "text":
                    evs += [("content_block_start", {"index": i, "content_block": {"type": "text", "text": ""}}),
                            ("content_block_delta", {"index": i, "delta": {"type": "text_delta", "text": x["text"]}})]
                else:
                    evs += [("content_block_start", {"index": i, "content_block": dict(x, input={})}),
                            ("content_block_delta", {"index": i, "delta": {"type": "input_json_delta", "partial_json": json.dumps(x["input"])}})]
                evs.append(("content_block_stop", {"index": i}))
            evs += [("message_delta", {"delta": {"stop_reason": stop}, "usage": {"output_tokens": 5}}), ("message_stop", {})]
            out = "".join("event: %s\ndata: %s\n\n" % (t, json.dumps(dict(d, type=t))) for t, d in evs).encode()
            ctype = 'text/event-stream'
        else:
            out = json.dumps({"id": "m", "type": "message", "role": "assistant", "model": b['model'], "content": c,
                              "stop_reason": stop, "usage": {"input_tokens": 10, "output_tokens": 5}}).encode()
            ctype = 'application/json'
        self.send_response(200); self.send_header('Content-Type', ctype)
        self.send_header('Content-Length', str(len(out))); self.end_headers(); self.wfile.write(out)
    def log_message(self, *a): pass
HTTPServer(('127.0.0.1', 18291), H).serve_forever()
PY
python3 "$DIR/fakeia.py" & FPID=$!
trap 'kill $FPID ${SPID:-} 2>/dev/null; rm -rf "$DIR"' EXIT

"$BIN" superuser upsert su@teste.local Senha-Teste-123 --dir "$DIR/pb" >"$DIR/su.log" 2>&1 || falha "superuser upsert"
"$BIN" migrate up --dir "$DIR/pb" >>"$DIR/su.log" 2>&1 || falha "migrate up: $(tail -n 3 "$DIR/su.log")"
"$BIN" serve --http "127.0.0.1:$PORT" --dir "$DIR/pb" --publicDir "$PUB" >"$DIR/serve.log" 2>&1 & SPID=$!

for i in $(seq 1 40); do curl -sf "$URL/api/health" >/dev/null && break; sleep 0.5; done
curl -sf "$URL/api/health" >/dev/null || falha "servidor não subiu"
echo "ok: servidor no ar"

curl -sf "$URL/" | grep -qi "<html" || falha "SPA não servida em /"
curl -sf "$URL/orcamentos/qualquer" | grep -qi "<html" || falha "fallback da SPA não funciona"

login() { curl -s -X POST "$URL/api/collections/users/auth-with-password" -H 'Content-Type: application/json' \
  -d "{\"identity\":\"$1\",\"password\":\"$2\"}"; }
R=$(login "$HUB_ADMIN_EMAIL" "$HUB_ADMIN_PASSWORD"); TOKEN=$(echo "$R" | j "d['token']"); [ -n "$TOKEN" ] || falha "login por e-mail: $R"
R=$(login admin "$HUB_ADMIN_PASSWORD"); [ -n "$(echo "$R" | j "d['token']")" ] || falha "login por username: $R"
[ "$(echo "$R" | j "d['record']['papel']")" = "admin" ] || falha "admin semeado sem papel admin"
echo "ok: login do admin semeado (e-mail e username)"

H=(-H "Authorization: $TOKEN" -H 'Content-Type: application/json')
api() { curl -s -X "$1" "$URL$2" "${H[@]}" ${3:+-d "$3"}; }

R=$(api GET /api/sankhya/status); [ "$(echo "$R" | j "d['ambiente']")" = "simulado" ] || falha "status: $R"
R=$(api POST /api/sankhya/config '{"solicitacao":{"codtipoper":"500","codemp":"1"},"requisicao":{"codtipoper":"502","codlocalorig":"101"},"compras":{"tops_pedido":"501"},"cadastro":{"codgrupoprod":"10","codvol":"UN"},"segredo":{"token":"x"}}')
[ "$(echo "$R" | j "d['ok']")" = "True" ] || falha "config: $R"
R=$(api POST /api/sankhya/testar); [ "$(echo "$R" | j "d['ok']")" = "True" ] || falha "testar conexão: $R"
echo "ok: configuração e teste de conexão"

R=$(api POST /api/sankhya/ferramentas/buscar_produtos '{"termo":"disjuntor"}')
[ "$(echo "$R" | j "len(d['resultado']['produtos'])")" = "2" ] || falha "buscar_produtos: $R"
R=$(api POST /api/sankhya/ferramentas/consultar_estoque '{"codprods":[1001]}')
[ "$(echo "$R" | j "d['resultado']['produtos'][0]['disponivel'] == 370")" = "True" ] || falha "consultar_estoque: $R"
R=$(api POST /api/sankhya/ferramentas/listar_pedidos_compra '{"codprod":1003}')
[ "$(echo "$R" | j "len(d['resultado']['notas'])")" = "1" ] || falha "listar_pedidos_compra: $R"
CODE=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$URL/api/sankhya/ferramentas/criar_solicitacao_compra" "${H[@]}" -d '{"itens":[{"codprod":1003,"quantidade":50}]}')
[ "$CODE" = "403" ] || falha "gravou em modo somente leitura (HTTP $CODE)"
echo "ok: somente leitura por padrão (consultas liberadas, gravação bloqueada)"
R=$(api POST /api/sankhya/config '{"modo":{"gravacao":true}}'); [ "$(echo "$R" | j "d['ok']")" = "True" ] || falha "ligar gravação: $R"
R=$(api POST /api/sankhya/ferramentas/requisitar_material '{"itens":[{"codprod":3003,"quantidade":2}]}')
[ "$(echo "$R" | j "d['resultado']['nunota']")" != "" ] || falha "requisitar_material: $R"
R=$(api POST /api/sankhya/ferramentas/cadastrar_produto '{"descricao":"FITA ISOLANTE 19MM"}')
[ "$(echo "$R" | j "d['resultado']['codprod']")" = "5001" ] || falha "cadastrar_produto: $R"
echo "ok: gravação ligada (requisição e cadastro de produto)"
R=$(api POST /api/sankhya/ferramentas/criar_solicitacao_compra '{"itens":[{"codprod":1003,"quantidade":50}]}')
NUNOTA=$(echo "$R" | j "d['resultado']['nunota']"); [ -n "$NUNOTA" ] || falha "criar solicitação: $R"
R=$(api POST /api/sankhya/ferramentas/consultar_nota "{\"nunota\":$NUNOTA}")
[ "$(echo "$R" | j "d['resultado']['PENDENTE']")" = "S" ] || falha "solicitação não está pendente: $R"
echo "ok: ferramentas (busca, solicitação $NUNOTA pendente)"

R=$(api POST "/api/sankhya/orcamentos?aguardar=1" '{"texto":"100 PARAFUSO SEXT M8X30","modo":"criar"}')
[ "$(echo "$R" | j "d['status']")" = "concluido" ] || falha "orçamento com IA: $R"
[ "$(echo "$R" | j "d['itens'][0]['codprod']")" = "1001" ] || falha "itens do orçamento: $R"
[ -n "$(echo "$R" | j "d['solicitacoes'][0]['nunota']")" ] || falha "orçamento não criou a solicitação: $R"
echo "ok: orçamento com IA (modo criar)"

R=$(curl -s -X POST "$URL/api/sankhya/orcamentos?aguardar=1" -H "Authorization: $TOKEN" -F "modo=buscar" \
  -F "arquivo=@-;filename=orcamento.txt;type=text/plain" <<<"100 PARAFUSO M8")
[ "$(echo "$R" | j "d['status']")" = "concluido" ] || falha "orçamento com arquivo: $R"
echo "ok: orçamento com arquivo (modo buscar)"

chat() { curl -s -N -X POST "$URL/api/sankhya/chat" -H "Authorization: $TOKEN" "$@"; }
R=$(chat -F "texto=preciso de 100 parafusos M8")
echo "$R" | grep -q '"tipo":"confirmar"' || falha "conversa não pediu confirmação antes de gravar: $R"
CONV=$(echo "$R" | grep -o '"conversa":"[a-z0-9]*"' | head -1 | cut -d'"' -f4); [ -n "$CONV" ] || falha "conversa sem id: $R"
R=$(chat -F "conversa=$CONV" -F "confirmar=sim")
echo "$R" | grep -q '"tipo":"fim"' || falha "confirmação na conversa: $R"
R=$(api GET "/api/collections/conversas/records/$CONV")
[ "$(echo "$R" | j "d['status']")" = "pronto" ] || falha "conversa depois de confirmar: $R"
echo "$R" | grep -q 'nunota' || falha "conversa sem o NUNOTA gravado: $R"
echo "ok: conversa com a IA (stream, confirmação antes de gravar)"

R=$(api POST /api/sankhya/chaves '{"nome":"smoke","papel":"leitor"}'); CHAVE=$(echo "$R" | j "d['valor']")
[ -n "$CHAVE" ] || falha "criar chave: $R"
R=$(curl -s -X POST "$URL/mcp/k/$CHAVE" -H 'Content-Type: application/json' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}')
echo "$R" | j "[t['name'] for t in d['result']['tools']]" | grep -q buscar_produtos || falha "MCP tools/list: $R"
echo "$R" | grep -q criar_solicitacao_compra && falha "chave leitor vê ferramenta de escrita"
CODE=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$URL/api/sankhya/ferramentas/criar_solicitacao_compra" \
  -H "Authorization: Bearer $CHAVE" -H 'Content-Type: application/json' -d '{"itens":[{"codprod":1001,"quantidade":1}]}')
[ "$CODE" = "404" ] || [ "$CODE" = "403" ] || falha "chave leitor criou solicitação (HTTP $CODE)"
CODE=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$URL/mcp" -H 'Content-Type: application/json' -d '{"jsonrpc":"2.0","id":1,"method":"ping"}')
[ "$CODE" = "401" ] || falha "MCP sem chave respondeu $CODE"
echo "ok: chave de API e MCP"

R=$(api GET "/api/collections/auditoria/records?perPage=50")
[ "$(echo "$R" | j "d['totalItems'] >= 3")" = "True" ] || falha "auditoria: $R"
echo "ok: auditoria"

echo "SMOKE OK"
