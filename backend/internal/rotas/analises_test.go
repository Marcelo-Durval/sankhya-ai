package rotas_test

import "testing"

// Análises de compras/almoxarifado com os dados do simulador (compras 39001–39003 do 1001, requisições
// 39101–39103, pedidos pendentes 40001/40002, ESTMIN no local 102).
func TestAnalisesCompras(t *testing.T) {
	a := novo(t)
	admin := a.usuario("admin", "admin", true)
	leitor := a.usuario("leitor", "leitor", true)
	exec := func(nome string, args map[string]any) map[string]any {
		t.Helper()
		code, out := a.req("POST", "/api/sankhya/ferramentas/"+nome, leitor, args)
		if code != 200 {
			t.Fatalf("%s: %d %v", nome, code, out)
		}
		return out["resultado"].(map[string]any)
	}
	m := func(x any) map[string]any { return x.(map[string]any) }
	l := func(x any) []any { return x.([]any) }

	// sem TOPs de pedido, itens a receber explica o que falta
	if code, _ := a.req("POST", "/api/sankhya/ferramentas/itens_a_receber", leitor, map[string]any{}); code != 502 {
		t.Fatalf("a receber sem TOPs: %d", code)
	}
	if code, out := a.req("POST", "/api/sankhya/config", admin, map[string]any{"compras": map[string]any{"tops_pedido": "501"}}); code != 200 {
		t.Fatalf("config: %d %v", code, out)
	}

	h := exec("historico_compras", map[string]any{"codprod": 1001})
	r := m(h["resumo"])
	if h["total_compras"] != 3.0 || m(r["ultima_compra"])["vlrunit"] != 0.45 || r["menor_preco"] != 0.39 || r["maior_preco"] != 0.45 {
		t.Fatalf("histórico: %v", h)
	}
	if f := l(h["fornecedores"]); len(f) != 2 || m(f[0])["codparc"] != "10" || m(f[0])["compras"] != 2.0 || m(f[0])["nome"] != "DISTRIBUIDORA ALFA" {
		t.Fatalf("fornecedores: %v", h["fornecedores"])
	}
	if h2 := exec("historico_compras", map[string]any{"codprod": "1001", "meses": 2}); h2["total_compras"] != 1.0 {
		t.Fatalf("histórico 2 meses: %v", h2)
	}

	c := exec("consumo_produto", map[string]any{"codprod": 1001})
	if c["consumo_total"] != 180.0 || c["media_mensal"] != 30.0 || c["estoque_disponivel"] != 370.0 || c["cobertura_meses"] != 12.3 {
		t.Fatalf("consumo: %v", c)
	}
	if c2 := exec("consumo_produto", map[string]any{"codprod": 1001, "codlocal": 101}); c2["consumo_total"] != 0.0 {
		t.Fatalf("consumo local 101: %v", c2)
	}

	rc := exec("itens_a_receber", map[string]any{})
	if rc["total_itens"] != 4.0 || m(l(rc["itens"])[0])["nunota"] != "40001" {
		t.Fatalf("a receber: %v", rc)
	}
	if r1 := exec("itens_a_receber", map[string]any{"codprod": 1001}); r1["total_itens"] != 1.0 || m(l(r1["itens"])[0])["a_receber"] != 300.0 {
		t.Fatalf("a receber 1001: %v", r1)
	}
	if r2 := exec("itens_a_receber", map[string]any{"codparc": 20}); r2["total_itens"] != 2.0 {
		t.Fatalf("a receber fornecedor 20: %v", r2)
	}

	ab := exec("estoque_abaixo_minimo", map[string]any{"local": "manut"})
	if ab["total_abaixo"] != 1.0 || ab["produtos_com_minimo"] != 2.0 {
		t.Fatalf("abaixo do mínimo: %v", ab)
	}
	if it := m(l(ab["itens"])[0]); it["codprod"] != "1001" || it["ja_pedido"] != 300.0 || it["sugestao_compra"] != 0.0 || it["estoque_minimo"] != 50.0 {
		t.Fatalf("item abaixo: %v", it)
	}

	if cc := exec("consultar_cadastro", map[string]any{"tipo": "centro_resultado", "termo": "manut"}); cc["total"] != 1.0 || m(l(cc["registros"])[0])["CODCENCUS"] != "10100" {
		t.Fatalf("centro de resultado: %v", cc)
	}
	if top := exec("consultar_cadastro", map[string]any{"tipo": "tipo_operacao", "termo": 500}); top["total"] != 1.0 || m(l(top["registros"])[0])["TIPMOV"] != "J" {
		t.Fatalf("TOP: %v", top)
	}
	if code, _ := a.req("POST", "/api/sankhya/ferramentas/consultar_cadastro", leitor, map[string]any{"tipo": "usuarios"}); code != 400 && code != 502 {
		t.Fatalf("cadastro fora da lista: %d", code)
	}

	f := exec("ficha_produto", map[string]any{"codprod": 1001})
	if m(f["estoque"])["disponivel"] != 370.0 || m(f["compras_12_meses"])["total_compras"] != 3.0 ||
		m(f["consumo_6_meses"])["media_mensal"] != 30.0 || m(f["a_receber"])["total"] != 300.0 {
		t.Fatalf("ficha: %v", f)
	}
	if nf := exec("ficha_produto", map[string]any{"codprod": 999999}); nf["encontrado"] != false {
		t.Fatalf("ficha inexistente: %v", nf)
	}
}
