package rotas_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func (a *ambiente) form(url string, v url.Values) (int, map[string]any) {
	a.t.Helper()
	r := httptest.NewRequest("POST", url, strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (a *ambiente) bruto(metodo, url string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(metodo, url, nil)
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	return w
}

// Fluxo do conector personalizado do claude.ai: 401 → metadados → registro → autorizar (login +
// Permitir) → token com PKCE → MCP como a pessoa → renovação com rotação → revogação.
func TestConectorClaudeOAuth(t *testing.T) {
	a := novo(t)
	oper := a.usuario("maria", "operador", true)
	outro := a.usuario("jose", "operador", true)
	const retorno = "https://claude.ai/api/mcp/auth_callback"

	// 1. sem token: 401 apontando para os metadados
	w := a.bruto("POST", "/mcp")
	if w.Code != 401 || !strings.Contains(w.Header().Get("WWW-Authenticate"), `resource_metadata="`) {
		t.Fatalf("401 do MCP: %d %q", w.Code, w.Header().Get("WWW-Authenticate"))
	}
	code, rec := a.req("GET", "/.well-known/oauth-protected-resource/mcp", "", nil)
	if code != 200 || !strings.HasSuffix(rec["resource"].(string), "/mcp") {
		t.Fatalf("metadados do recurso: %d %v", code, rec)
	}
	emissor := rec["authorization_servers"].([]any)[0].(string)
	code, as := a.req("GET", "/.well-known/oauth-authorization-server", "", nil)
	if code != 200 || as["issuer"] != emissor || as["registration_endpoint"] != emissor+"/oauth/register" {
		t.Fatalf("metadados do servidor: %d %v", code, as)
	}

	// 2. registro dinâmico (redirect http fora do localhost é recusado)
	if code, _ := a.req("POST", "/oauth/register", "", map[string]any{"redirect_uris": []string{"http://mal.example/cb"}}); code != 400 {
		t.Fatalf("redirect http aceito: %d", code)
	}
	code, cli := a.req("POST", "/oauth/register", "", map[string]any{
		"client_name": "Claude", "redirect_uris": []string{retorno},
		"grant_types": []string{"authorization_code", "refresh_token"}, "token_endpoint_auth_method": "none",
	})
	if code != 201 || cli["client_id"] == nil || cli["client_secret"] != nil {
		t.Fatalf("registro: %d %v", code, cli)
	}
	clientID := cli["client_id"].(string)

	// 3. autorizar: vai para a tela /autorizar com os parâmetros
	verificador := strings.Repeat("v3rificador-pkce-", 4)
	h := sha256.Sum256([]byte(verificador))
	desafio := base64.RawURLEncoding.EncodeToString(h[:])
	q := url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {retorno},
		"code_challenge": {desafio}, "code_challenge_method": {"S256"}, "state": {"st-123"}, "scope": {"sankhya"},
		"resource": {emissor + "/mcp"}}
	w = a.bruto("GET", "/oauth/authorize?"+q.Encode())
	if w.Code != 302 || !strings.HasPrefix(w.Header().Get("Location"), "/autorizar?") {
		t.Fatalf("authorize: %d %s", w.Code, w.Header().Get("Location"))
	}
	// redirect não registrado: erro na tela, nunca redireciona para lá
	q2 := url.Values{}
	for k, v := range q {
		q2[k] = v
	}
	q2.Set("redirect_uri", "https://mal.example/cb")
	if w := a.bruto("GET", "/oauth/authorize?"+q2.Encode()); w.Code != 400 || w.Header().Get("Location") != "" {
		t.Fatalf("redirect estranho: %d %s", w.Code, w.Header().Get("Location"))
	}
	// sem PKCE: volta erro ao cliente
	q3 := url.Values{}
	for k, v := range q {
		q3[k] = v
	}
	q3.Del("code_challenge")
	if w := a.bruto("GET", "/oauth/authorize?"+q3.Encode()); w.Code != 302 || !strings.Contains(w.Header().Get("Location"), "error=invalid_request") {
		t.Fatalf("sem PKCE: %d %s", w.Code, w.Header().Get("Location"))
	}

	// tela: dados do cliente e aprovação (só logado)
	code, info := a.req("GET", "/api/sankhya/oauth/cliente?"+q.Encode(), oper, nil)
	if code != 200 || info["nome"] != "Claude" || info["destino"] != "claude.ai" {
		t.Fatalf("cliente: %d %v", code, info)
	}
	pedido := map[string]any{}
	for k := range q {
		pedido[k] = q.Get(k)
	}
	if code, _ := a.req("POST", "/api/sankhya/oauth/aprovar", "", pedido); code != 401 {
		t.Fatalf("aprovar sem login: %d", code)
	}
	pedido["permitir"] = false
	_, neg := a.req("POST", "/api/sankhya/oauth/aprovar", oper, pedido)
	if !strings.Contains(neg["redirect"].(string), "error=access_denied") {
		t.Fatalf("negar: %v", neg)
	}
	pedido["permitir"] = true
	code, ok := a.req("POST", "/api/sankhya/oauth/aprovar", oper, pedido)
	if code != 200 {
		t.Fatalf("aprovar: %d %v", code, ok)
	}
	volta, _ := url.Parse(ok["redirect"].(string))
	if !strings.HasPrefix(volta.String(), retorno+"?") || volta.Query().Get("state") != "st-123" || volta.Query().Get("iss") != emissor {
		t.Fatalf("retorno: %s", volta)
	}
	codigo := volta.Query().Get("code")

	// 4. token: verificador errado invalida o código (uso único)
	base := url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {codigo}, "redirect_uri": {retorno}}
	errado := url.Values{}
	for k, v := range base {
		errado[k] = v
	}
	errado.Set("code_verifier", strings.Repeat("x", 50))
	if code, out := a.form("/oauth/token", errado); code != 400 || out["error"] != "invalid_grant" {
		t.Fatalf("PKCE errado: %d %v", code, out)
	}
	base.Set("code_verifier", verificador)
	if code, _ := a.form("/oauth/token", base); code != 400 {
		t.Fatalf("código reaproveitado: %d", code)
	}
	// novo código, agora certo
	_, ok = a.req("POST", "/api/sankhya/oauth/aprovar", oper, pedido)
	volta, _ = url.Parse(ok["redirect"].(string))
	base.Set("code", volta.Query().Get("code"))
	code, tok := a.form("/oauth/token", base)
	if code != 200 || tok["token_type"] != "Bearer" || tok["refresh_token"] == nil {
		t.Fatalf("token: %d %v", code, tok)
	}
	acesso := tok["access_token"].(string)

	// 5. MCP como a pessoa: operador vê as ferramentas e a auditoria leva o e-mail dela
	code, out := a.req("POST", "/mcp", "Bearer "+acesso, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	if code != 200 || len(out["result"].(map[string]any)["tools"].([]any)) == 0 {
		t.Fatalf("tools/list: %d %v", code, out)
	}
	code, out = a.req("POST", "/mcp", "Bearer "+acesso, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": map[string]any{"name": "buscar_produtos", "arguments": map[string]any{"termo": "disjuntor"}}})
	if code != 200 || out["result"].(map[string]any)["isError"] != false {
		t.Fatalf("tools/call: %d %v", code, out)
	}

	// a pessoa vê a própria conexão; outra pessoa não
	code, lista := a.req("GET", "/api/collections/oauth_conexoes/records", oper, nil)
	if code != 200 || lista["totalItems"] != float64(1) {
		t.Fatalf("conexões da dona: %d %v", code, lista)
	}
	if _, l := a.req("GET", "/api/collections/oauth_conexoes/records", outro, nil); l["totalItems"] != float64(0) {
		t.Fatalf("outra pessoa vê conexões: %v", l)
	}
	if code, _ := a.req("GET", "/api/collections/oauth_clientes/records", oper, nil); code != 403 {
		t.Fatalf("clientes expostos: %d", code)
	}

	// 6. renovação com rotação
	ren := url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {tok["refresh_token"].(string)}}
	code, tok2 := a.form("/oauth/token", ren)
	if code != 200 || tok2["access_token"] == acesso {
		t.Fatalf("renovar: %d %v", code, tok2)
	}
	if code, _ := a.form("/oauth/token", ren); code != 400 {
		t.Fatalf("refresh antigo ainda vale: %d", code)
	}
	if code, _ := a.req("POST", "/mcp", "Bearer "+acesso, map[string]any{"jsonrpc": "2.0", "id": 3, "method": "ping"}); code != 401 {
		t.Fatalf("token de acesso antigo ainda vale: %d", code)
	}
	novoAcesso := tok2["access_token"].(string)

	// 7. usuário desativado perde o acesso na hora
	u, _ := a.app.FindAuthRecordByEmail("users", "maria@teste.local")
	u.Set("ativo", false)
	_ = a.app.Save(u)
	if code, _ := a.req("POST", "/mcp", "Bearer "+novoAcesso, map[string]any{"jsonrpc": "2.0", "id": 4, "method": "ping"}); code != 401 {
		t.Fatalf("inativo usa MCP: %d", code)
	}
	u.Set("ativo", true)
	_ = a.app.Save(u)

	// 8. revogar pelo endpoint
	if code, _ := a.form("/oauth/revoke", url.Values{"token": {novoAcesso}}); code != http.StatusOK {
		t.Fatalf("revoke: %d", code)
	}
	if code, _ := a.req("POST", "/mcp", "Bearer "+novoAcesso, map[string]any{"jsonrpc": "2.0", "id": 5, "method": "ping"}); code != 401 {
		t.Fatalf("revogado usa MCP: %d", code)
	}
}

func TestConectorClaudeLeitorEClienteConfidencial(t *testing.T) {
	a := novo(t)
	leitor := a.usuario("ana", "leitor", true)
	const retorno = "http://localhost:6274/callback"
	_, cli := a.req("POST", "/oauth/register", "", map[string]any{"client_name": "Desktop", "redirect_uris": []string{retorno}, "token_endpoint_auth_method": "client_secret_post"})
	segredo, _ := cli["client_secret"].(string)
	if segredo == "" {
		t.Fatalf("sem segredo: %v", cli)
	}
	verificador := strings.Repeat("abc", 20)
	h := sha256.Sum256([]byte(verificador))
	pedido := map[string]any{"response_type": "code", "client_id": cli["client_id"], "redirect_uri": retorno,
		"code_challenge": base64.RawURLEncoding.EncodeToString(h[:]), "code_challenge_method": "S256", "permitir": true}
	_, ok := a.req("POST", "/api/sankhya/oauth/aprovar", leitor, pedido)
	volta, _ := url.Parse(ok["redirect"].(string))
	f := url.Values{"grant_type": {"authorization_code"}, "client_id": {cli["client_id"].(string)}, "code": {volta.Query().Get("code")}, "code_verifier": {verificador}}
	if code, out := a.form("/oauth/token", f); code != 401 || out["error"] != "invalid_client" {
		t.Fatalf("sem segredo aceito: %d %v", code, out)
	}
	_, ok = a.req("POST", "/api/sankhya/oauth/aprovar", leitor, pedido)
	volta, _ = url.Parse(ok["redirect"].(string))
	f.Set("code", volta.Query().Get("code"))
	f.Set("client_secret", segredo)
	code, tok := a.form("/oauth/token", f)
	if code != 200 {
		t.Fatalf("token confidencial: %d %v", code, tok)
	}
	// leitor: nenhuma ferramenta de gravação
	_, out := a.req("POST", "/mcp", "Bearer "+tok["access_token"].(string), map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	for _, x := range out["result"].(map[string]any)["tools"].([]any) {
		if x.(map[string]any)["annotations"].(map[string]any)["readOnlyHint"] != true {
			t.Fatalf("leitor recebeu %v", x.(map[string]any)["name"])
		}
	}
}
