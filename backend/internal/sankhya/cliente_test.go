package sankhya

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func novoTeste(t *testing.T, cfg Config) (*Cliente, *Simulado) {
	t.Helper()
	sim := NovoSimulado()
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://gw.teste"
	}
	c, err := Novo(cfg, sim)
	if err != nil {
		t.Fatal(err)
	}
	return c, sim
}

var oauth = Config{Token: "xt", ClientID: "cid", ClientSecret: "cs", Solicitacao: Padroes{CodTipOper: "500", CodEmp: "1"}}

func TestAutenticacaoOAuthELegado(t *testing.T) {
	ctx := context.Background()
	c, sim := novoTeste(t, oauth)
	if _, err := c.TestarConexao(ctx); err != nil {
		t.Fatal(err)
	}
	a := sim.Chamadas[0]
	if a.Tipo != "auth" || a.Headers.Get("X-Token") != "xt" || !strings.Contains(a.Corpo, "grant_type=client_credentials") || !strings.Contains(a.Corpo, "client_secret=cs") {
		t.Fatalf("auth oauth: %+v", a)
	}
	leg := Config{Auth: "legado", Token: "t", AppKey: "ak", Usuario: "u", Senha: "s"}
	c2, sim2 := novoTeste(t, leg)
	if _, err := c2.TestarConexao(ctx); err != nil {
		t.Fatal(err)
	}
	h := sim2.Chamadas[0].Headers
	if sim2.Chamadas[0].Tipo != "login" || h.Get("appkey") != "ak" || h.Get("username") != "u" || h.Get("password") != "s" {
		t.Fatalf("login legado: %+v", sim2.Chamadas[0])
	}
}

func TestRenovaLoginEm401(t *testing.T) {
	ctx := context.Background()
	c, sim := novoTeste(t, oauth)
	if _, err := c.TestarConexao(ctx); err != nil {
		t.Fatal(err)
	}
	sim.Falhar401 = true
	if _, err := c.BuscarProdutos(ctx, "porca", 5, true); err != nil {
		t.Fatalf("não renovou: %v", err)
	}
	auths := 0
	for _, ch := range sim.Chamadas {
		if ch.Tipo == "auth" {
			auths++
		}
	}
	if auths != 2 {
		t.Fatalf("esperava 2 autenticações, houve %d", auths)
	}
}

func TestBuscaUsaParametrosEObjetoUnico(t *testing.T) {
	ctx := context.Background()
	c, sim := novoTeste(t, oauth)
	r, err := c.BuscarProdutos(ctx, "disjuntor 20a' OR 1=1", 10, true)
	if err != nil {
		t.Fatal(err)
	}
	ultima := sim.Chamadas[len(sim.Chamadas)-1]
	if strings.Contains(strings.SplitN(ultima.Corpo, `"parameter"`, 2)[0], "OR 1=1") {
		t.Fatal("termo concatenado na expressão")
	}
	_ = r
	// 1 registro: o gateway devolve objeto, não lista
	r, err = c.BuscarProdutos(ctx, "5SL1120-7", 10, true)
	if err != nil || len(r.Produtos) != 1 || r.Produtos[0]["CODPROD"] != "2003" {
		t.Fatalf("busca por REFFORN: %v %v", r, err)
	}
}

func TestCriarSolicitacaoFicaPendente(t *testing.T) {
	ctx := context.Background()
	c, sim := novoTeste(t, oauth)
	v := 12.5
	r, err := c.CriarSolicitacao(ctx, Solicitacao{Itens: []ItemSolicitacao{{CodProd: 1001, Quantidade: 100, ValorUnitario: &v}}, Observacao: "orçamento X"})
	if err != nil {
		t.Fatal(err)
	}
	if r.NUNOTA == "" || r.Situacao != "pendente de liberação" {
		t.Fatalf("retorno: %+v", r)
	}
	var corpo struct {
		RequestBody struct {
			Nota struct {
				Cabecalho map[string]map[string]any `json:"cabecalho"`
			} `json:"nota"`
		} `json:"requestBody"`
	}
	for _, ch := range sim.Chamadas {
		if ch.Nome == "CACSP.confirmarNota" || ch.Nome == "CACSP.liberarNota" {
			t.Fatal("a solicitação foi confirmada/liberada automaticamente")
		}
		if ch.Nome == "CACSP.incluirNota" {
			if ch.Modulo != "mgecom" {
				t.Fatalf("módulo: %s", ch.Modulo)
			}
			_ = json.Unmarshal([]byte(ch.Corpo), &corpo)
		}
	}
	if corpo.RequestBody.Nota.Cabecalho["CODTIPOPER"]["$"] != "500" {
		t.Fatalf("TOP padrão não aplicada: %v", corpo.RequestBody.Nota.Cabecalho)
	}
	// TIPMOV obrigatório: vem da versão vigente da TOP (a 500 tem uma versão antiga com "C")
	if corpo.RequestBody.Nota.Cabecalho["TIPMOV"]["$"] != "J" {
		t.Fatalf("TIPMOV: %v", corpo.RequestBody.Nota.Cabecalho["TIPMOV"])
	}
	// TOP inexistente: erro claro antes de chamar o incluirNota
	if _, err := c.CriarSolicitacao(ctx, Solicitacao{Itens: []ItemSolicitacao{{CodProd: 1001, Quantidade: 1}}, Padroes: Padroes{CodTipOper: "777"}}); err == nil || !strings.Contains(err.Error(), "777") {
		t.Fatalf("TOP inexistente: %v", err)
	}
	// sem TOP configurada: erro claro
	c2, _ := novoTeste(t, Config{Token: "xt", ClientID: "cid", ClientSecret: "cs"})
	if _, err := c2.CriarSolicitacao(ctx, Solicitacao{Itens: []ItemSolicitacao{{CodProd: 1001, Quantidade: 1}}}); err == nil {
		t.Fatal("criou sem TOP")
	}
	// produto inexistente: erro do Sankhya repassado
	if _, err := c.CriarSolicitacao(ctx, Solicitacao{Itens: []ItemSolicitacao{{CodProd: 9999, Quantidade: 1}}}); err == nil || !strings.Contains(err.Error(), "9999") {
		t.Fatalf("produto inexistente: %v", err)
	}
}

func TestServicoForaDaListaEConsultaSQL(t *testing.T) {
	ctx := context.Background()
	c, _ := novoTeste(t, oauth)
	if _, err := c.Servico(ctx, "CACSP.confirmarNota", map[string]any{}); err == nil {
		t.Fatal("serviço fora da lista permitido")
	}
	for _, sql := range []string{"DELETE FROM TGFPRO", "SELECT 1; DROP TABLE X", "update tgfpro set x=1"} {
		if _, err := c.ConsultarSQL(ctx, sql, 10); err == nil {
			t.Fatalf("SQL aceito: %s", sql)
		}
	}
	if _, err := c.ConsultarSQL(ctx, "SELECT CODPROD, DESCRPROD FROM TGFPRO", 10); err != nil {
		t.Fatal(err)
	}
}

func TestCadastrarProdutoUsaDatasetSave(t *testing.T) {
	ctx := context.Background()
	cfg := oauth
	cfg.Cadastro = PadroesCadastro{CodGrupoProd: "10", CodVol: "UN", UsoProd: "C", Extras: map[string]string{"ORIGPROD": "0", "x;drop": "1"}}
	c, sim := novoTeste(t, cfg)
	r, err := c.CadastrarProduto(ctx, NovoProduto{Descricao: "luva de vaqueta", NCM: "4203.29.00"})
	if err != nil || r["cadastrado"] != true || r["codprod"] != "5001" {
		t.Fatalf("cadastro: %v %v", r, err)
	}
	var corpo struct {
		RequestBody struct {
			EntityName string            `json:"entityName"`
			Fields     []string          `json:"fields"`
			Records    []json.RawMessage `json:"records"`
		} `json:"requestBody"`
	}
	for _, ch := range sim.Chamadas {
		if ch.Nome == "DatasetSP.save" {
			if ch.Modulo != "mge" {
				t.Fatalf("módulo: %s", ch.Modulo)
			}
			_ = json.Unmarshal([]byte(ch.Corpo), &corpo)
		}
	}
	b := corpo.RequestBody
	if b.EntityName != "Produto" || b.Fields[0] != "CODPROD" || !slices.Contains(b.Fields, "ORIGPROD") || slices.Contains(b.Fields, "X;DROP") || !slices.Contains(b.Fields, "NCM") {
		t.Fatalf("corpo do save: %+v", b)
	}
	if strings.Contains(string(b.Records[0]), `"pk"`) {
		t.Fatal("inclusão mandou pk (viraria alteração)")
	}
	// sem grupo configurado nem informado: não grava
	c2, _ := novoTeste(t, oauth)
	if _, err := c2.CadastrarProduto(ctx, NovoProduto{Descricao: "x", CodVol: "UN"}); err == nil {
		t.Fatal("cadastrou sem grupo")
	}
}

func TestExpressaoDoSimulador(t *testing.T) {
	r := map[string]string{"CODPROD": "10", "DESCRPROD": "PARAFUSO M8", "DTNEG": "05/11/2026", "TIPO": "P"}
	casos := []struct {
		expr string
		ps   []map[string]string
		ok   bool
	}{
		{"this.CODPROD IN (?,?) AND this.TIPO = 'P'", []map[string]string{{"$": "9"}, {"$": "10"}}, true},
		{"(UPPER(this.DESCRPROD) LIKE ? AND UPPER(this.DESCRPROD) LIKE ?) OR this.CODPROD = ?", []map[string]string{{"$": "%PARA%"}, {"$": "%M9%"}, {"$": "11"}}, false},
		{"this.DTNEG >= ? AND this.DTNEG <= ?", []map[string]string{{"$": "01/11/2026", "type": "D"}, {"$": "30/11/2026", "type": "D"}}, true},
		{"this.CODPROD > 9", nil, true},
	}
	for _, cs := range casos {
		c, err := compilarSim(cs.expr, cs.ps)
		if err != nil || c(r) != cs.ok {
			t.Fatalf("%s: %v %v", cs.expr, err, err == nil && c(r))
		}
	}
	if _, err := compilarSim("this.X = ? AND", []map[string]string{{"$": "1"}}); err == nil {
		t.Fatal("expressão quebrada aceita")
	}
}

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLoginRecusadoMostraMotivo(t *testing.T) {
	rt := rtFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 401, Header: http.Header{}, Request: r,
			Body: io.NopCloser(strings.NewReader(`{"error":"invalid_client","error_description":"Client authentication failed"}`))}, nil
	})
	c, err := Novo(Config{BaseURL: "https://gw.teste", Token: "xt", ClientID: "cid", ClientSecret: "cs"}, rt)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.TestarConexao(context.Background())
	if err == nil || !strings.Contains(err.Error(), "HTTP 401): invalid_client · Client authentication failed") {
		t.Fatalf("erro: %v", err)
	}
	if motivo([]byte("<html>")) != "." || motivo(nil) != "." {
		t.Fatal("motivo sem corpo útil")
	}
}
