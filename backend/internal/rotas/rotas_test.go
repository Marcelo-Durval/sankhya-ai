package rotas_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"

	"github.com/Marcelo-Durval/sankhya-ai/internal/rotas"
	_ "github.com/Marcelo-Durval/sankhya-ai/migrations"
)

type ambiente struct {
	t       *testing.T
	app     *tests.TestApp
	handler http.Handler
}

func novo(t *testing.T) *ambiente {
	t.Helper()
	t.Setenv("SANKHYA_MASTER_KEY", "chave-de-teste")
	t.Setenv("ANTHROPIC_API_KEY", "")
	app, err := tests.NewTestAppWithConfig(core.BaseAppConfig{DataDir: t.TempDir(), EncryptionEnv: "pb_test_env"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	rotas.Register(app)
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	se := &core.ServeEvent{App: app, Router: r}
	var h http.Handler
	if err := app.OnServe().Trigger(se, func(e *core.ServeEvent) error {
		mux, err := e.Router.BuildMux()
		h = mux
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return &ambiente{t: t, app: app, handler: h}
}

func (a *ambiente) usuario(username, papel string, ativo bool) string {
	a.t.Helper()
	col, _ := a.app.FindCollectionByNameOrId("users")
	u := core.NewRecord(col)
	u.Set("email", username+"@teste.local")
	u.Set("username", username)
	u.Set("nome", username)
	u.Set("papel", papel)
	u.Set("ativo", ativo)
	u.SetPassword("senha-forte-123")
	if err := a.app.Save(u); err != nil {
		a.t.Fatal(err)
	}
	tok, err := u.NewAuthToken()
	if err != nil {
		a.t.Fatal(err)
	}
	return tok
}

func (a *ambiente) req(metodo, url, token string, corpo any) (int, map[string]any) {
	a.t.Helper()
	var rd io.Reader
	if s, ok := corpo.(string); ok {
		rd = strings.NewReader(s)
	} else if corpo != nil {
		b, _ := json.Marshal(corpo)
		rd = bytes.NewReader(b)
	}
	r := httptest.NewRequest(metodo, url, rd)
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", token)
	}
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestLoginPorUsernameEPapeis(t *testing.T) {
	a := novo(t)
	a.usuario("joao", "operador", true)
	code, out := a.req("POST", "/api/collections/users/auth-with-password", "", map[string]any{"identity": "joao", "password": "senha-forte-123"})
	if code != 200 || out["token"] == nil {
		t.Fatalf("login por username falhou: %d %v", code, out)
	}
	a.usuario("inativo", "operador", false)
	code, _ = a.req("POST", "/api/collections/users/auth-with-password", "", map[string]any{"identity": "inativo", "password": "senha-forte-123"})
	if code == 200 {
		t.Fatal("usuário inativo não deveria entrar")
	}
}

func TestStatusConfigEFerramentas(t *testing.T) {
	a := novo(t)
	admin := a.usuario("admin", "admin", true)
	oper := a.usuario("oper", "operador", true)
	leitor := a.usuario("leitor", "leitor", true)

	if code, _ := a.req("GET", "/api/sankhya/status", "", nil); code != 401 {
		t.Fatalf("status sem login: %d", code)
	}
	code, st := a.req("GET", "/api/sankhya/status", oper, nil)
	if code != 200 || st["ambiente"] != "simulado" {
		t.Fatalf("status: %d %v", code, st)
	}

	// só admin configura
	if code, _ := a.req("POST", "/api/sankhya/config", oper, map[string]any{"chave_ia": "x"}); code != 403 {
		t.Fatalf("operador configurou: %d", code)
	}
	code, out := a.req("POST", "/api/sankhya/config", admin, map[string]any{
		"segredo":     map[string]any{"token": "tok", "client_secret": "seg"},
		"solicitacao": map[string]any{"codtipoper": "1"},
		"chave_ia":    "sk-ant-teste",
	})
	if code != 200 {
		t.Fatalf("config: %d %v", code, out)
	}
	if code, _ := a.req("POST", "/api/sankhya/config", admin, map[string]any{"solicitacao": map[string]any{"codemp": "1; drop"}}); code != 400 {
		t.Fatalf("código não numérico aceito: %d", code)
	}
	_, st = a.req("GET", "/api/sankhya/status", admin, nil)
	seg := st["segredos"].(map[string]any)
	if seg["token"] != true || seg["appkey"] != false || st["ia"].(map[string]any)["configurada"] != true {
		t.Fatalf("segredos: %v", st)
	}
	// segredo nunca aparece na API de coleções
	cfg, _ := a.app.FindFirstRecordByFilter("configuracoes", "")
	if strings.Contains(cfg.GetString("sankhya_segredo"), "tok") {
		t.Fatal("segredo gravado em claro")
	}
	_, lista := a.req("GET", "/api/collections/configuracoes/records", admin, nil)
	if b, _ := json.Marshal(lista); strings.Contains(string(b), "sankhya_segredo") || strings.Contains(string(b), "ia_segredo") {
		t.Fatalf("campo oculto exposto: %s", b)
	}

	// ferramentas (simulado)
	code, out = a.req("POST", "/api/sankhya/ferramentas/buscar_produtos", oper, map[string]any{"termo": "parafuso m8"})
	if code != 200 {
		t.Fatalf("buscar_produtos: %d %v", code, out)
	}
	prods := out["resultado"].(map[string]any)["produtos"].([]any)
	if len(prods) != 1 || prods[0].(map[string]any)["CODPROD"] != "1001" {
		t.Fatalf("produtos: %v", prods)
	}
	if code, _ := a.req("POST", "/api/sankhya/ferramentas/buscar_produtos", oper, map[string]any{"termo": "x", "extra": 1}); code != 400 {
		t.Fatalf("argumento desconhecido aceito: %d", code)
	}
	criar := map[string]any{"itens": []any{map[string]any{"codprod": 1001, "quantidade": 10}}}
	if code, _ := a.req("POST", "/api/sankhya/ferramentas/criar_solicitacao_compra", leitor, criar); code != 404 && code != 403 {
		t.Fatalf("leitor criou solicitação: %d", code)
	}
	code, out = a.req("POST", "/api/sankhya/ferramentas/criar_solicitacao_compra", oper, criar)
	if code != 200 {
		t.Fatalf("criar: %d %v", code, out)
	}
	if out["resultado"].(map[string]any)["nunota"] == nil {
		t.Fatalf("sem nunota: %v", out)
	}
	if n, _ := a.app.CountRecords("auditoria"); n == 0 {
		t.Fatal("criação não auditada")
	}
}

func TestChavesDeAPIeMCP(t *testing.T) {
	a := novo(t)
	admin := a.usuario("admin", "admin", true)
	oper := a.usuario("oper", "operador", true)

	if code, _ := a.req("POST", "/api/sankhya/chaves", oper, map[string]any{"nome": "x"}); code != 403 {
		t.Fatalf("operador criou chave: %d", code)
	}
	code, out := a.req("POST", "/api/sankhya/chaves", admin, map[string]any{"nome": "Claude", "papel": "leitor"})
	if code != 201 {
		t.Fatalf("chave: %d %v", code, out)
	}
	chave := out["valor"].(string)
	if !strings.HasPrefix(chave, "sk_sankhya_") {
		t.Fatalf("valor: %s", chave)
	}
	rec, _ := a.app.FindRecordById("chaves_api", out["id"].(string))
	if rec.GetString("hash") == chave {
		t.Fatal("chave gravada em claro")
	}

	if code, _ := a.req("GET", "/api/sankhya/ferramentas", "Bearer sk_sankhya_errada", nil); code != 401 {
		t.Fatalf("chave errada aceita: %d", code)
	}
	code, out = a.req("GET", "/api/sankhya/ferramentas", "Bearer "+chave, nil)
	if code != 200 {
		t.Fatalf("ferramentas: %d", code)
	}
	for _, f := range out["ferramentas"].([]any) {
		if f.(map[string]any)["escrita"] == true {
			t.Fatal("chave leitor vê ferramenta de escrita")
		}
	}

	// MCP pelo header e pelo caminho
	code, out = a.req("POST", "/mcp", "Bearer "+chave, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18"}})
	if code != 200 || out["result"] == nil {
		t.Fatalf("initialize: %d %v", code, out)
	}
	code, out = a.req("POST", "/mcp/k/"+chave, "", map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": map[string]any{"name": "buscar_produtos", "arguments": map[string]any{"termo": "disjuntor"}}})
	if code != 200 {
		t.Fatalf("tools/call: %d %v", code, out)
	}
	txt := out["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(txt, "2003") {
		t.Fatalf("resultado MCP: %s", txt)
	}
	if code, _ := a.req("POST", "/mcp", "", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}); code != 401 {
		t.Fatalf("MCP sem chave: %d", code)
	}
	// revogar (apagar) invalida
	if err := a.app.Delete(rec); err != nil {
		t.Fatal(err)
	}
	if code, _ := a.req("GET", "/api/sankhya/ferramentas", "Bearer "+chave, nil); code != 401 {
		t.Fatalf("chave revogada aceita: %d", code)
	}
}

// API da Anthropic falsa: 1ª volta pede buscar_produtos e criar_solicitacao; 2ª devolve o JSON final.
func anthropicFalsa(t *testing.T) (*httptest.Server, *[]map[string]any) {
	var mu sync.Mutex
	pedidos := []map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var corpo map[string]any
		_ = json.NewDecoder(r.Body).Decode(&corpo)
		mu.Lock()
		pedidos = append(pedidos, corpo)
		n := len(pedidos)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		var content []any
		stop := "end_turn"
		if n == 1 {
			stop = "tool_use"
			content = []any{
				map[string]any{"type": "tool_use", "id": "tu_1", "name": "buscar_produtos", "input": map[string]any{"termo": "parafuso m8"}},
				map[string]any{"type": "tool_use", "id": "tu_2", "name": "criar_solicitacao_compra", "input": map[string]any{"itens": []any{map[string]any{"codprod": 1001, "quantidade": 100}}}},
			}
		} else {
			content = []any{map[string]any{"type": "text", "text": "Encontrei 1 item.\n```json\n{\"itens\":[{\"linha\":1,\"descricao_orcamento\":\"Parafuso M8x30\",\"codprod\":1001,\"confianca\":\"alta\"}]}\n```"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-5",
			"content": content, "stop_reason": stop,
			"usage": map[string]any{"input_tokens": 100, "output_tokens": 50},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &pedidos
}

func TestOrcamentoComIA(t *testing.T) {
	a := novo(t)
	oper := a.usuario("oper", "operador", true)
	leitor := a.usuario("leitor", "leitor", true)
	admin := a.usuario("admin", "admin", true)
	if code, _ := a.req("POST", "/api/sankhya/config", admin, map[string]any{"solicitacao": map[string]any{"codtipoper": "500", "codemp": "1"}}); code != 200 {
		t.Fatal("config TOP")
	}

	if code, out := a.req("POST", "/api/sankhya/orcamentos", oper, map[string]any{"texto": "100 parafusos M8x30"}); code != 400 || !strings.Contains(out["message"].(string), "Anthropic") {
		t.Fatalf("sem chave da IA: %d %v", code, out)
	}
	srv, pedidos := anthropicFalsa(t)
	rotas.OpcoesIA.APIKey = "sk-ant-falsa"
	rotas.OpcoesIA.ClientOptions = []option.RequestOption{option.WithBaseURL(srv.URL), option.WithMaxRetries(0)}
	t.Cleanup(func() { rotas.OpcoesIA = rotasZero })

	if code, _ := a.req("POST", "/api/sankhya/orcamentos", leitor, map[string]any{"texto": "x", "modo": "criar"}); code != 403 {
		t.Fatalf("leitor no modo criar: %d", code)
	}
	if code, _ := a.req("POST", "/api/sankhya/orcamentos", oper, map[string]any{}); code != 400 {
		t.Fatalf("orçamento vazio: %d", code)
	}

	code, out := a.req("POST", "/api/sankhya/orcamentos?aguardar=1", oper, map[string]any{"texto": "100 parafusos M8x30", "modo": "criar"})
	if code != 202 {
		t.Fatalf("orçamento: %d %v", code, out)
	}
	if out["status"] != "concluido" {
		t.Fatalf("status: %v", out)
	}
	itens := out["itens"].([]any)
	if len(itens) != 1 || itens[0].(map[string]any)["codprod"] != float64(1001) {
		t.Fatalf("itens: %v", itens)
	}
	sols := out["solicitacoes"].([]any)
	if len(sols) != 1 || sols[0].(map[string]any)["nunota"] == nil {
		t.Fatalf("solicitações: %v", sols)
	}
	if strings.Contains(out["resposta"].(string), "```") {
		t.Fatal("bloco JSON não removido da resposta")
	}
	// os resultados das duas ferramentas voltam numa única mensagem do usuário
	segundo := (*pedidos)[1]["messages"].([]any)
	ultima := segundo[len(segundo)-1].(map[string]any)
	if ultima["role"] != "user" || len(ultima["content"].([]any)) != 2 {
		t.Fatalf("resultados das ferramentas: %v", ultima)
	}

	// modo buscar: a IA não recebe a ferramenta de escrita
	*pedidos = (*pedidos)[:0]
	code, out = a.req("POST", "/api/sankhya/orcamentos?aguardar=1", oper, map[string]any{"texto": "100 parafusos M8x30"})
	if code != 202 {
		t.Fatalf("buscar: %d %v", code, out)
	}
	for _, f := range (*pedidos)[0]["tools"].([]any) {
		if f.(map[string]any)["name"] == "criar_solicitacao_compra" {
			t.Fatal("modo buscar recebeu ferramenta de escrita")
		}
	}
	// no modo buscar a tentativa de criar volta como erro para a IA, não cria nada
	if len(out["solicitacoes"].([]any)) != 0 {
		t.Fatalf("modo buscar criou solicitação: %v", out["solicitacoes"])
	}
	time.Sleep(10 * time.Millisecond)
}

var rotasZero = rotas.OpcoesIA
