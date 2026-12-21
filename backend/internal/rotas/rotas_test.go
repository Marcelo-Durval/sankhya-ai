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
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"

	"github.com/Marcelo-Durval/sankhya-ai/internal/config"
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
	config.ReiniciarSimulador()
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
	// a instância nasce em SOMENTE LEITURA: nenhuma escrita, para nenhum papel
	_, st = a.req("GET", "/api/sankhya/status", oper, nil)
	if st["modo"].(map[string]any)["somente_leitura"] != true {
		t.Fatalf("modo inicial: %v", st["modo"])
	}
	if code, out := a.req("POST", "/api/sankhya/ferramentas/criar_solicitacao_compra", admin, criar); code != 403 || !strings.Contains(out["message"].(string), "somente leitura") {
		t.Fatalf("escrita em somente leitura: %d %v", code, out)
	}
	_, fl := a.req("GET", "/api/sankhya/ferramentas", admin, nil)
	if b, _ := json.Marshal(fl); strings.Contains(string(b), "criar_solicitacao_compra") || !strings.Contains(string(b), "consultar_estoque") {
		t.Fatalf("lista em somente leitura: %s", b)
	}
	if code, _ := a.req("POST", "/api/sankhya/config", oper, map[string]any{"modo": map[string]any{"gravacao": true}}); code != 403 {
		t.Fatalf("operador ligou a gravação: %d", code)
	}
	if code, _ := a.req("POST", "/api/sankhya/config", admin, map[string]any{"modo": map[string]any{"gravacao": true, "operacoes": map[string]any{"xpto": true}}}); code != 400 {
		t.Fatalf("operação desconhecida aceita: %d", code)
	}
	if code, _ := a.req("POST", "/api/sankhya/config", admin, map[string]any{"modo": map[string]any{"gravacao": true, "operacoes": map[string]any{"solicitacao_compra": false}}}); code != 200 {
		t.Fatal("ligar gravação")
	}
	if code, _ := a.req("POST", "/api/sankhya/ferramentas/criar_solicitacao_compra", oper, criar); code != 403 {
		t.Fatalf("operação desligada executou: %d", code)
	}
	if code, _ := a.req("POST", "/api/sankhya/config", admin, map[string]any{"modo": map[string]any{"gravacao": true}}); code != 200 {
		t.Fatal("ligar gravação")
	}
	if n, _ := a.app.CountRecords("auditoria", dbx.HashExp{"acao": "modo.gravacao"}); n != 2 {
		t.Fatalf("mudança de modo não auditada: %d", n)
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
	srv0, _ := anthropicFalsa(t)
	rotas.OpcoesIA.APIKey = "sk-ant-falsa"
	rotas.OpcoesIA.ClientOptions = []option.RequestOption{option.WithBaseURL(srv0.URL), option.WithMaxRetries(0)}
	if code, _ := a.req("POST", "/api/sankhya/orcamentos", oper, map[string]any{"texto": "x", "modo": "criar"}); code != 403 {
		t.Fatalf("modo criar em somente leitura: %d", code)
	}
	rotas.OpcoesIA = rotasZero
	if code, _ := a.req("POST", "/api/sankhya/config", admin, map[string]any{"modo": map[string]any{"gravacao": true}}); code != 200 {
		t.Fatal("ligar gravação")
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

func TestComprasEstoqueRequisicaoCadastro(t *testing.T) {
	a := novo(t)
	admin := a.usuario("admin", "admin", true)
	oper := a.usuario("oper", "operador", true)
	leitor := a.usuario("leitor", "leitor", true)
	res := func(out map[string]any) map[string]any { return out["resultado"].(map[string]any) }
	exec := func(tok, nome string, args map[string]any, esperado int) map[string]any {
		t.Helper()
		code, out := a.req("POST", "/api/sankhya/ferramentas/"+nome, tok, args)
		if code != esperado {
			t.Fatalf("%s: %d %v", nome, code, out)
		}
		return out
	}

	// consultas funcionam em somente leitura, mesmo para o leitor
	e := res(exec(leitor, "consultar_estoque", map[string]any{"codprods": []int{1001, 1002}}, 200))["produtos"].([]any)
	p1 := e[0].(map[string]any)
	if p1["disponivel"] != 370.0 || len(p1["locais"].([]any)) != 2 || p1["locais"].([]any)[0].(map[string]any)["local"] != "ALMOXARIFADO CENTRAL" {
		t.Fatalf("estoque 1001: %v", p1)
	}
	if e[1].(map[string]any)["disponivel"] != 0.0 {
		t.Fatalf("estoque 1002: %v", e[1])
	}
	if p := res(exec(leitor, "consultar_estoque", map[string]any{"codprods": []int{1001}, "codlocal": 102}, 200))["produtos"].([]any)[0].(map[string]any); p["disponivel"] != 40.0 {
		t.Fatalf("estoque por local: %v", p)
	}
	// estoque de um local pelo nome (simulador: 102 = ALMOXARIFADO MANUTENCAO, itens 1001 e 2003)
	loc := res(exec(leitor, "estoque_do_local", map[string]any{"local": "manut"}, 200))
	if loc["local"].(map[string]any)["codlocal"] != "102" || loc["total_itens"] != 2.0 {
		t.Fatalf("estoque do local: %v", loc)
	}
	if it := loc["itens"].([]any)[0].(map[string]any); it["codprod"] != "2003" && it["codprod"] != "1001" {
		t.Fatalf("itens: %v", loc["itens"])
	}
	if amb := res(exec(leitor, "estoque_do_local", map[string]any{"local": "almoxarifado"}, 200)); amb["ambiguo"] != true {
		t.Fatalf("local ambíguo: %v", amb)
	}
	if f := res(exec(leitor, "estoque_do_local", map[string]any{"local": 102, "termo": "disjuntor"}, 200)); f["total_itens"] != 1.0 {
		t.Fatalf("filtro termo: %v", f)
	}
	if l := res(exec(leitor, "listar_locais_estoque", map[string]any{}, 200)); l["total"] != 2.0 {
		t.Fatalf("locais: %v", l)
	}
	exec(leitor, "listar_pedidos_compra", map[string]any{}, 502) // sem TOPs configuradas

	code, out := a.req("POST", "/api/sankhya/config", admin, map[string]any{
		"compras":     map[string]any{"tops_pedido": "501, 501 x", "tops_solicitacao": ""},
		"solicitacao": map[string]any{"codtipoper": "500"},
		"requisicao":  map[string]any{"codtipoper": "502", "codlocalorig": "101", "codemp": "1"},
		"cadastro":    map[string]any{"codgrupoprod": "10", "codvol": "un", "extras": map[string]any{"origprod": "0"}},
	})
	if code != 200 {
		t.Fatalf("config compras: %d %v", code, out)
	}
	if code, _ := a.req("POST", "/api/sankhya/config", admin, map[string]any{"cadastro": map[string]any{"extras": map[string]any{"CODPROD": "1"}}}); code != 400 {
		t.Fatalf("extra proibido aceito: %d", code)
	}
	_, st := a.req("GET", "/api/sankhya/status", admin, nil)
	if st["compras"].(map[string]any)["tops_pedido"] != "501" || st["cadastro"].(map[string]any)["codvol"] != "UN" {
		t.Fatalf("status compras/cadastro: %v %v", st["compras"], st["cadastro"])
	}

	ped := res(exec(leitor, "listar_pedidos_compra", map[string]any{}, 200))
	notas := ped["notas"].([]any)
	if len(notas) != 3 || notas[0].(map[string]any)["NUNOTA"] != "40003" && notas[0].(map[string]any)["NUNOTA"] != "40002" {
		t.Fatalf("pedidos: %v", ped)
	}
	if notas[0].(map[string]any)["NOMEPARC"] == "" {
		t.Fatalf("pedido sem nome do parceiro: %v", notas[0])
	}
	cont := func(args map[string]any) int {
		return len(res(exec(leitor, "listar_pedidos_compra", args, 200))["notas"].([]any))
	}
	if n := cont(map[string]any{"codprod": 1003}); n != 1 {
		t.Fatalf("pedidos com 1003: %d", n)
	}
	if n := cont(map[string]any{"somente_pendentes": true}); n != 2 {
		t.Fatalf("pedidos pendentes: %d", n)
	}
	if n := cont(map[string]any{"data_inicial": "01/11/2026", "codparc": 10}); n != 1 {
		t.Fatalf("pedidos por data/parceiro: %d", n)
	}
	exec(leitor, "listar_pedidos_compra", map[string]any{"data_inicial": "2026-11-01"}, 502)

	nota := res(exec(leitor, "consultar_nota", map[string]any{"nunota": 40001}, 200))
	itens := nota["itens"].([]any)
	if len(itens) != 2 || itens[0].(map[string]any)["DESCRPROD"] != "PARAFUSO SEXTAVADO ZINCADO M8 X 30" || nota["TIPMOV"] != "O" {
		t.Fatalf("nota 40001: %v", nota)
	}

	// TOPs conferidas: a 500 vale pela versão mais recente
	code, out = a.req("POST", "/api/sankhya/tops", admin, map[string]any{"tops": []string{"500", "502", "999"}})
	tops := out["tops"].([]any)
	if code != 200 || tops[0].(map[string]any)["tipmov"] != "J" || tops[1].(map[string]any)["tipmov"] != "Q" || tops[2].(map[string]any)["existe"] != false {
		t.Fatalf("tops: %d %v", code, out)
	}
	if code, _ := a.req("POST", "/api/sankhya/tops", oper, map[string]any{"tops": []string{"500"}}); code != 403 {
		t.Fatalf("operador conferiu TOPs: %d", code)
	}

	// escritas: bloqueadas até o admin ligar a gravação
	req := map[string]any{"itens": []any{map[string]any{"codprod": 3003, "quantidade": 2}}, "observacao": "Manutenção"}
	exec(oper, "requisitar_material", req, 403)
	exec(oper, "cadastrar_produto", map[string]any{"descricao": "fita isolante 19mm"}, 403)
	if code, _ := a.req("POST", "/api/sankhya/config", admin, map[string]any{"modo": map[string]any{"gravacao": true}}); code != 200 {
		t.Fatal("ligar gravação")
	}
	exec(leitor, "requisitar_material", req, 403)
	r := res(exec(oper, "requisitar_material", req, 200))
	if r["nunota"] == nil || !strings.Contains(r["situacao"].(string), "atendimento") {
		t.Fatalf("requisição: %v", r)
	}
	reqs := res(exec(leitor, "listar_requisicoes", map[string]any{}, 200))["notas"].([]any)
	if len(reqs) != 2 || reqs[0].(map[string]any)["NUNOTA"] != r["nunota"] {
		t.Fatalf("requisições: %v", reqs)
	}
	nr := res(exec(leitor, "consultar_nota", map[string]any{"nunota": r["nunota"]}, 200))
	if it := nr["itens"].([]any)[0].(map[string]any); it["CODLOCALORIG"] != "101" {
		t.Fatalf("requisição sem o local do almoxarifado: %v", nr)
	}

	c := res(exec(oper, "cadastrar_produto", map[string]any{"descricao": "fita isolante  19mm", "marca": "3m"}, 200))
	if c["cadastrado"] != true || c["codprod"] != "5001" || c["descricao"] != "FITA ISOLANTE 19MM" {
		t.Fatalf("cadastro: %v", c)
	}
	if c := res(exec(oper, "cadastrar_produto", map[string]any{"descricao": "Fita isolante 19mm"}, 200)); c["cadastrado"] != false {
		t.Fatalf("duplicado cadastrado: %v", c)
	}
	exec(oper, "cadastrar_produto", map[string]any{"descricao": " "}, 502)
	b := res(exec(leitor, "buscar_produtos", map[string]any{"termo": "fita isolante"}, 200))["produtos"].([]any)
	if len(b) != 1 || b[0].(map[string]any)["CODPROD"] != "5001" {
		t.Fatalf("produto cadastrado não aparece na busca: %v", b)
	}
	exec(oper, "criar_solicitacao_compra", map[string]any{"itens": []any{map[string]any{"codprod": 5001, "quantidade": 3}}}, 200)
	if n, _ := a.app.CountRecords("auditoria", dbx.HashExp{"acao": "cadastrar_produto"}); n != 3 {
		t.Fatalf("cadastros auditados: %d", n)
	}
}
