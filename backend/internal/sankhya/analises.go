package sankhya

// Análises de compras e almoxarifado (só leitura): histórico de compras, consumo, itens a receber,
// estoque abaixo do mínimo, cadastros auxiliares e a ficha completa de um produto.
//
// Tudo é montado com loadRecords (entidades Estoque, ItemNota, CabecalhoNota…), sem SQL livre:
// os itens do produto primeiro (ItemNota) e depois os cabeçalhos dessas notas, filtrando pelo tipo
// de movimento (TIPMOV), pela data e pela confirmação.

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxPaginas = 20

// carregarTudo lê até maxPag páginas; incompleto = havia mais.
func (c *Cliente) carregarTudo(ctx context.Context, ent string, campos []string, expr string, ps []param, maxPag int) ([]Registro, bool, error) {
	var out []Registro
	for pag := 0; pag < maxPag; pag++ {
		p, err := c.loadRecordsPagina(ctx, ent, campos, expr, ps, pag)
		if err != nil {
			return nil, false, err
		}
		out = append(out, p.Registros...)
		if !p.TemMais || len(p.Registros) == 0 {
			return out, false, nil
		}
	}
	return out, true, nil
}

// cabecalhosDe lê os cabeçalhos das notas (em lotes) que atendem à condição extra.
func (c *Cliente) cabecalhosDe(ctx context.Context, nunotas []string, campos []string, extra string, extraPs []param) (map[string]Registro, error) {
	out := map[string]Registro{}
	for i := 0; i < len(nunotas); i += 150 {
		in, ps := inParams(nunotas[i:min(i+150, len(nunotas))], "I")
		expr := "this.NUNOTA IN " + in
		if extra != "" {
			expr += " AND " + extra
		}
		regs, _, err := c.carregarTudo(ctx, "CabecalhoNota", campos, expr, append(ps, extraPs...), 5)
		if err != nil {
			return nil, err
		}
		for _, r := range regs {
			out[fmt.Sprint(r["NUNOTA"])] = r
		}
	}
	return out, nil
}

func unicos(regs []Registro, campo string) []string {
	var out []string
	vistos := map[string]bool{}
	for _, r := range regs {
		v := fmt.Sprint(r[campo])
		if v != "" && v != "<nil>" && !vistos[v] {
			vistos[v] = true
			out = append(out, v)
		}
	}
	return out
}

func desdeMeses(meses int) (time.Time, string) {
	d := time.Now().AddDate(0, -meses, 0)
	d = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.Local)
	return d, d.Format("02/01/2006")
}

func dataBR(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("02/01/2006")
}

func arred(f float64, casas int) float64 {
	p := 1.0
	for range casas {
		p *= 10
	}
	if f < 0 {
		return -float64(int64(-f*p+0.5)) / p
	}
	return float64(int64(f*p+0.5)) / p
}

// movimento é um item de nota do produto com os dados do cabeçalho.
type movimento struct {
	nunota, codparc, codtipoper, codlocal, codvol string
	data                                          time.Time
	qtd, entregue, vlrUnit, vlrTot                float64
}

// movimentosProduto: itens do produto em notas com TIPMOV na lista, desde a data, só confirmadas.
func (c *Cliente) movimentosProduto(ctx context.Context, codprod string, tipmovs []string, desde string) ([]movimento, bool, error) {
	itens, incompleto, err := c.carregarTudo(ctx, "ItemNota",
		[]string{"NUNOTA", "QTDNEG", "QTDENTREGUE", "VLRUNIT", "VLRTOT", "CODVOL", "CODLOCALORIG"},
		"this.CODPROD = ?", []param{{valor: codprod, tipo: "I"}}, maxPaginas)
	if err != nil {
		return nil, false, err
	}
	in, ps := inParams(tipmovs, "S")
	cabs, err := c.cabecalhosDe(ctx, unicos(itens, "NUNOTA"), []string{"NUNOTA", "CODTIPOPER", "CODPARC", "DTNEG"},
		"this.TIPMOV IN "+in+" AND this.STATUSNOTA = 'L' AND this.DTNEG >= ?", append(ps, param{valor: desde, tipo: "D"}))
	if err != nil {
		return nil, false, err
	}
	var out []movimento
	for _, it := range itens {
		cab, ok := cabs[fmt.Sprint(it["NUNOTA"])]
		if !ok {
			continue
		}
		out = append(out, movimento{
			nunota: fmt.Sprint(it["NUNOTA"]), codparc: fmt.Sprint(cab["CODPARC"]), codtipoper: fmt.Sprint(cab["CODTIPOPER"]),
			codlocal: fmt.Sprint(it["CODLOCALORIG"]), codvol: fmt.Sprint(it["CODVOL"]), data: paraData(fmt.Sprint(cab["DTNEG"])),
			qtd: numero(it["QTDNEG"]), entregue: numero(it["QTDENTREGUE"]), vlrUnit: numero(it["VLRUNIT"]), vlrTot: numero(it["VLRTOT"]),
		})
	}
	slices.SortFunc(out, func(a, b movimento) int {
		if d := b.data.Compare(a.data); d != 0 {
			return d
		}
		return strings.Compare(b.nunota, a.nunota)
	})
	return out, incompleto, nil
}

func (c *Cliente) cabecalhoProduto(ctx context.Context, codprod string) map[string]any {
	pr := c.descricoesProdutos(ctx, []string{codprod})[codprod]
	if pr == nil {
		return map[string]any{"codprod": codprod, "encontrado": false}
	}
	return map[string]any{"codprod": codprod, "descricao": pr["DESCRPROD"], "codvol": pr["CODVOL"]}
}

// HistoricoCompras: compras confirmadas (TIPMOV C) do produto no período, com resumo de preços e
// fornecedores.
func (c *Cliente) HistoricoCompras(ctx context.Context, codprod int64, meses, limite int) (map[string]any, error) {
	meses = min(max(meses, 1), 60)
	limite = min(max(limite, 1), 100)
	cod := strconv.FormatInt(codprod, 10)
	_, desde := desdeMeses(meses)
	movs, incompleto, err := c.movimentosProduto(ctx, cod, []string{"C"}, desde)
	if err != nil {
		return nil, err
	}
	nomes := c.nomesParceiros(ctx, func() []string {
		var p []string
		for _, m := range movs {
			p = append(p, m.codparc)
		}
		return p
	}())
	type forn struct {
		codparc, nome  string
		compras        int
		qtd            float64
		ultima         time.Time
		ultimoPreco    float64
		menorPreco     float64
		valorAcumulado float64
	}
	fs := map[string]*forn{}
	var qtdTotal, valorTotal, menor, maior float64
	compras := []map[string]any{}
	for i, m := range movs {
		qtdTotal += m.qtd
		valorTotal += m.vlrTot
		if i == 0 || m.vlrUnit < menor {
			menor = m.vlrUnit
		}
		if m.vlrUnit > maior {
			maior = m.vlrUnit
		}
		f, ok := fs[m.codparc]
		if !ok {
			f = &forn{codparc: m.codparc, nome: nomes[m.codparc], ultima: m.data, ultimoPreco: m.vlrUnit, menorPreco: m.vlrUnit}
			fs[m.codparc] = f
		}
		f.compras++
		f.qtd += m.qtd
		f.valorAcumulado += m.vlrTot
		f.menorPreco = min(f.menorPreco, m.vlrUnit)
		if len(compras) < limite {
			compras = append(compras, map[string]any{"nunota": m.nunota, "data": dataBR(m.data), "codparc": m.codparc,
				"fornecedor": nomes[m.codparc], "qtd": m.qtd, "codvol": m.codvol, "vlrunit": m.vlrUnit, "vlrtot": m.vlrTot})
		}
	}
	fornecedores := []map[string]any{}
	for _, f := range fs {
		medio := 0.0
		if f.qtd > 0 {
			medio = arred(f.valorAcumulado/f.qtd, 4)
		}
		fornecedores = append(fornecedores, map[string]any{"codparc": f.codparc, "nome": f.nome, "compras": f.compras,
			"qtd_total": f.qtd, "ultima_compra": dataBR(f.ultima), "ultimo_preco": f.ultimoPreco, "menor_preco": f.menorPreco, "preco_medio": medio})
	}
	slices.SortFunc(fornecedores, func(a, b map[string]any) int { return b["compras"].(int) - a["compras"].(int) })
	out := map[string]any{"produto": c.cabecalhoProduto(ctx, cod), "periodo": "desde " + desde, "total_compras": len(movs), "compras": compras, "fornecedores": fornecedores}
	if len(movs) > 0 {
		out["resumo"] = map[string]any{
			"ultima_compra": compras[0], "qtd_total": qtdTotal, "valor_total": arred(valorTotal, 2),
			"preco_medio": arred(valorTotal/max(qtdTotal, 1e-9), 4), "menor_preco": menor, "maior_preco": maior,
		}
	} else {
		out["observacao"] = "Nenhuma compra confirmada (TIPMOV C) deste produto no período. Aumente meses ou confira se as entradas usam outro tipo de movimento."
	}
	if incompleto {
		out["aviso"] = "O produto tem muitos movimentos; o histórico pode estar incompleto."
	}
	return out, nil
}

// TiposConsumo traduz o pedido em tipos de movimento de saída.
func TiposConsumo(incluirVendas bool) []string {
	if incluirVendas {
		return []string{"Q", "V"}
	}
	return []string{"Q"}
}

// ConsumoProduto: saídas confirmadas (requisições; opcionalmente vendas) por mês, média mensal e
// cobertura do estoque atual.
func (c *Cliente) ConsumoProduto(ctx context.Context, codprod int64, meses int, codlocal string, incluirVendas bool) (map[string]any, error) {
	meses = min(max(meses, 1), 36)
	cod := strconv.FormatInt(codprod, 10)
	inicio, desde := desdeMeses(meses)
	movs, incompleto, err := c.movimentosProduto(ctx, cod, TiposConsumo(incluirVendas), desde)
	if err != nil {
		return nil, err
	}
	porMes := map[string]float64{}
	var total float64
	n := 0
	for _, m := range movs {
		if codlocal != "" && m.codlocal != codlocal {
			continue
		}
		porMes[m.data.Format("2006-01")] += m.qtd
		total += m.qtd
		n++
	}
	mensal := []map[string]any{}
	for d := time.Date(inicio.Year(), inicio.Month(), 1, 0, 0, 0, 0, time.Local); !d.After(time.Now()); d = d.AddDate(0, 1, 0) {
		k := d.Format("2006-01")
		mensal = append(mensal, map[string]any{"mes": d.Format("01/2006"), "qtd": porMes[k]})
	}
	media := total / float64(meses)
	out := map[string]any{
		"produto": c.cabecalhoProduto(ctx, cod), "periodo": "desde " + desde, "tipos_movimento": TiposConsumo(incluirVendas),
		"saidas": n, "consumo_total": total, "media_mensal": arred(media, 2), "por_mes": mensal,
	}
	if codlocal != "" {
		out["codlocal"] = codlocal
	}
	if est, err := c.ConsultarEstoque(ctx, []int64{codprod}, "", codlocal); err == nil {
		if ps, ok := est["produtos"].([]map[string]any); ok && len(ps) > 0 {
			disp := numero(ps[0]["disponivel"])
			out["estoque_disponivel"] = disp
			if media > 0 {
				out["cobertura_meses"] = arred(disp/media, 1)
			}
		}
	}
	if n == 0 {
		out["observacao"] = "Sem saídas confirmadas no período (requisições, TIPMOV Q" + map[bool]string{true: ", e vendas, V", false: ""}[incluirVendas] + ")."
	}
	if incompleto {
		out["aviso"] = "O produto tem muitos movimentos; o consumo pode estar subestimado."
	}
	return out, nil
}

// FiltroReceber para ItensAReceber.
type FiltroReceber struct {
	CodProd, CodParc int64
	Limite           int
}

// ItensAReceber: itens com saldo a entregar nos pedidos de compra pendentes (TOPs de pedido).
func (c *Cliente) ItensAReceber(ctx context.Context, f FiltroReceber) (map[string]any, error) {
	tops := c.TOPsDe("pedido")
	if len(tops) == 0 {
		return nil, erro("Configure as TOPs de pedidos de compra em Configurações → Compras e almoxarifado.")
	}
	f.Limite = min(max(f.Limite, 1), 300)
	in, ps := inParams(tops, "I")
	expr := "this.CODTIPOPER IN " + in + " AND this.PENDENTE = 'S'"
	if f.CodParc > 0 {
		expr += " AND this.CODPARC = ?"
		ps = append(ps, param{valor: strconv.FormatInt(f.CodParc, 10), tipo: "I"})
	}
	cabsL, incompleto, err := c.carregarTudo(ctx, "CabecalhoNota", []string{"NUNOTA", "CODPARC", "DTNEG", "STATUSNOTA", "CODTIPOPER"}, expr, ps, 10)
	if err != nil {
		return nil, err
	}
	cabs := map[string]Registro{}
	for _, r := range cabsL {
		cabs[fmt.Sprint(r["NUNOTA"])] = r
	}
	nunotas := unicos(cabsL, "NUNOTA")
	var itens []Registro
	for i := 0; i < len(nunotas); i += 150 {
		inN, psN := inParams(nunotas[i:min(i+150, len(nunotas))], "I")
		e := "this.NUNOTA IN " + inN
		if f.CodProd > 0 {
			e += " AND this.CODPROD = ?"
			psN = append(psN, param{valor: strconv.FormatInt(f.CodProd, 10), tipo: "I"})
		}
		regs, _, err := c.carregarTudo(ctx, "ItemNota", []string{"NUNOTA", "SEQUENCIA", "CODPROD", "QTDNEG", "QTDENTREGUE", "CODVOL", "VLRUNIT"}, e, psN, 5)
		if err != nil {
			return nil, err
		}
		itens = append(itens, regs...)
	}
	prods := c.descricoesProdutos(ctx, unicos(itens, "CODPROD"))
	nomes := c.nomesParceiros(ctx, unicos(cabsL, "CODPARC"))
	type tot struct {
		qtd     float64
		pedidos int
	}
	porProd := map[string]*tot{}
	lista := []map[string]any{}
	hoje := time.Now()
	for _, it := range itens {
		falta := numero(it["QTDNEG"]) - numero(it["QTDENTREGUE"])
		if falta <= 0 {
			continue
		}
		cab := cabs[fmt.Sprint(it["NUNOTA"])]
		dt := paraData(fmt.Sprint(cab["DTNEG"]))
		cod := fmt.Sprint(it["CODPROD"])
		t, ok := porProd[cod]
		if !ok {
			t = &tot{}
			porProd[cod] = t
		}
		t.qtd += falta
		t.pedidos++
		item := map[string]any{
			"nunota": it["NUNOTA"], "data_pedido": dataBR(dt), "codparc": cab["CODPARC"], "fornecedor": nomes[fmt.Sprint(cab["CODPARC"])],
			"codprod": cod, "descricao": prods[cod]["DESCRPROD"], "codvol": it["CODVOL"],
			"qtd_pedida": numero(it["QTDNEG"]), "qtd_entregue": numero(it["QTDENTREGUE"]), "a_receber": falta, "vlrunit": numero(it["VLRUNIT"]),
			"status_nota": cab["STATUSNOTA"],
		}
		if !dt.IsZero() {
			item["dias_desde_pedido"] = int(hoje.Sub(dt).Hours() / 24)
		}
		lista = append(lista, item)
	}
	// mais antigos primeiro: são os que mais merecem cobrança ao fornecedor
	slices.SortFunc(lista, func(a, b map[string]any) int {
		return paraData(fmt.Sprint(a["data_pedido"])).Compare(paraData(fmt.Sprint(b["data_pedido"])))
	})
	resumo := []map[string]any{}
	for cod, t := range porProd {
		resumo = append(resumo, map[string]any{"codprod": cod, "descricao": prods[cod]["DESCRPROD"], "a_receber": t.qtd, "pedidos": t.pedidos})
	}
	slices.SortFunc(resumo, func(a, b map[string]any) int {
		return strings.Compare(fmt.Sprint(a["descricao"]), fmt.Sprint(b["descricao"]))
	})
	total := len(lista)
	temMais := false
	if len(lista) > f.Limite {
		lista, temMais = lista[:f.Limite], true
	}
	out := map[string]any{"itens": lista, "total_itens": total, "tem_mais": temMais, "por_produto": resumo, "pedidos_pendentes": len(cabsL)}
	if incompleto {
		out["aviso"] = "Há muitos pedidos pendentes; a lista pode estar incompleta. Filtre por produto ou fornecedor."
	}
	return out, nil
}

// AbaixoMinimo: produtos de um local com disponível abaixo do estoque mínimo (ESTMIN da TGFEST),
// com o que já está pedido e a sugestão de compra (até o máximo, ou até o mínimo se não houver).
func (c *Cliente) AbaixoMinimo(ctx context.Context, local, codemp string, limite int) (map[string]any, error) {
	limite = min(max(limite, 1), 300)
	codlocal, nomeLocal, alt, err := c.resolverLocal(ctx, local)
	if err != nil || alt != nil {
		return alt, err
	}
	expr := "this.CODLOCAL = ? AND this.TIPO = 'P' AND this.ESTMIN > 0"
	ps := []param{{valor: codlocal, tipo: "I"}}
	if codemp != "" {
		expr += " AND this.CODEMP = ?"
		ps = append(ps, param{valor: codemp, tipo: "I"})
	}
	regs, incompleto, err := c.carregarTudo(ctx, "Estoque", []string{"CODEMP", "CODPROD", "ESTOQUE", "RESERVADO", "ESTMIN", "ESTMAX"}, expr, ps, maxPaginas)
	if err != nil {
		return nil, erro("Não consegui ler o estoque mínimo (ESTMIN) deste local: %v", err)
	}
	type s struct{ est, res, mn, mx float64 }
	ag := map[string]*s{}
	for _, r := range regs {
		cod := fmt.Sprint(r["CODPROD"])
		x, ok := ag[cod]
		if !ok {
			x = &s{}
			ag[cod] = x
		}
		x.est += numero(r["ESTOQUE"])
		x.res += numero(r["RESERVADO"])
		x.mn = max(x.mn, numero(r["ESTMIN"]))
		x.mx = max(x.mx, numero(r["ESTMAX"]))
	}
	var abaixo []string
	for cod, x := range ag {
		if x.est-x.res < x.mn {
			abaixo = append(abaixo, cod)
		}
	}
	prods := map[string]Registro{}
	for i := 0; i < len(abaixo); i += 100 {
		maps.Copy(prods, c.descricoesProdutos(ctx, abaixo[i:min(i+100, len(abaixo))]))
	}
	pedido := map[string]float64{}
	if len(abaixo) > 0 && len(c.TOPsDe("pedido")) > 0 {
		if r, err := c.ItensAReceber(ctx, FiltroReceber{Limite: 300}); err == nil {
			for _, p := range r["por_produto"].([]map[string]any) {
				pedido[fmt.Sprint(p["codprod"])] = numero(p["a_receber"])
			}
		}
	}
	itens := []map[string]any{}
	for _, cod := range abaixo {
		x := ag[cod]
		disp := x.est - x.res
		alvo := x.mx
		if alvo <= x.mn {
			alvo = x.mn
		}
		sugestao := max(0, alvo-disp-pedido[cod])
		itens = append(itens, map[string]any{
			"codprod": cod, "descricao": fmt.Sprint(prods[cod]["DESCRPROD"]), "codvol": prods[cod]["CODVOL"],
			"disponivel": disp, "estoque_minimo": x.mn, "estoque_maximo": x.mx, "ja_pedido": pedido[cod], "sugestao_compra": sugestao,
		})
	}
	slices.SortFunc(itens, func(a, b map[string]any) int {
		return strings.Compare(a["descricao"].(string), b["descricao"].(string))
	})
	total := len(itens)
	temMais := false
	if len(itens) > limite {
		itens, temMais = itens[:limite], true
	}
	out := map[string]any{
		"local": map[string]any{"codlocal": codlocal, "descricao": nomeLocal}, "produtos_com_minimo": len(ag),
		"total_abaixo": total, "itens": itens, "tem_mais": temMais,
	}
	if len(ag) == 0 {
		out["observacao"] = "Nenhum produto deste local tem estoque mínimo cadastrado no Sankhya (ESTMIN)."
	}
	if incompleto {
		out["aviso"] = "O local tem muitos registros; a lista pode estar incompleta."
	}
	return out, nil
}

// cadastrosAuxiliares: tipo → entidade, campo do código e campo da descrição.
var cadastrosAuxiliares = map[string][3]string{
	"centro_resultado": {"CentroResultado", "CODCENCUS", "DESCRCENCUS"},
	"natureza":         {"Natureza", "CODNAT", "DESCRNAT"},
	"empresa":          {"Empresa", "CODEMP", "NOMEFANTASIA"},
	"grupo_produto":    {"GrupoProduto", "CODGRUPOPROD", "DESCRGRUPOPROD"},
	"tipo_operacao":    {"TipoOperacao", "CODTIPOPER", "DESCROPER"},
	"unidade":          {"Volume", "CODVOL", "DESCRVOL"},
}

// TiposCadastro lista os tipos aceitos por ConsultarCadastro.
func TiposCadastro() []string {
	return slices.Sorted(maps.Keys(cadastrosAuxiliares))
}

// ConsultarCadastro procura num cadastro auxiliar por código ou por palavras da descrição.
func (c *Cliente) ConsultarCadastro(ctx context.Context, tipo, termo string, limite int) (map[string]any, error) {
	d, ok := cadastrosAuxiliares[tipo]
	if !ok {
		return nil, erro("Tipo de cadastro desconhecido: %s (use %s).", tipo, strings.Join(TiposCadastro(), ", "))
	}
	limite = min(max(limite, 1), 100)
	ent, campoCod, campoDesc := d[0], d[1], d[2]
	t := strings.TrimSpace(termo)
	var conds []string
	var ps []param
	switch {
	case t == "":
	case soDigitos.MatchString(t) && tipo != "unidade":
		conds, ps = []string{"this." + campoCod + " = ?"}, []param{{valor: t, tipo: "I"}}
	case tipo == "unidade" && len(t) <= 6:
		conds = []string{"(UPPER(this.CODVOL) = ? OR UPPER(this.DESCRVOL) LIKE ?)"}
		ps = []param{{valor: strings.ToUpper(t)}, {valor: like(t)}}
	default:
		for _, w := range strings.Fields(t) {
			conds = append(conds, "UPPER(this."+campoDesc+") LIKE ?")
			ps = append(ps, param{valor: like(w)})
		}
	}
	campos := []string{campoCod, campoDesc}
	if tipo == "tipo_operacao" {
		campos = append(campos, "TIPMOV", "DHALTER")
	}
	regs, incompleto, err := c.carregarTudo(ctx, ent, campos, strings.Join(conds, " AND "), ps, 3)
	if err != nil {
		return nil, err
	}
	if tipo == "tipo_operacao" {
		// a TOP tem várias versões: fica a de DHALTER mais recente
		vig := map[string]Registro{}
		for _, r := range regs {
			k := fmt.Sprint(r["CODTIPOPER"])
			if a, ok := vig[k]; !ok || paraData(fmt.Sprint(r["DHALTER"])).After(paraData(fmt.Sprint(a["DHALTER"]))) {
				vig[k] = r
			}
		}
		regs = slices.Collect(maps.Values(vig))
		for _, r := range regs {
			r["TIPMOV_DESCRICAO"] = DescricaoTipMov(fmt.Sprint(r["TIPMOV"]))
		}
	}
	slices.SortFunc(regs, func(a, b Registro) int { return int(numero(a[campoCod]) - numero(b[campoCod])) })
	temMais := incompleto
	if len(regs) > limite {
		regs, temMais = regs[:limite], true
	}
	return map[string]any{"tipo": tipo, "registros": regs, "total": len(regs), "tem_mais": temMais}, nil
}

// DescricaoTipMov traduz os tipos de movimento mais comuns do Sankhya.
func DescricaoTipMov(t string) string {
	return map[string]string{
		"C": "compra (entrada)", "O": "pedido de compra", "J": "solicitação/pedido de requisição", "Q": "requisição",
		"V": "venda", "P": "pedido de venda", "D": "devolução de venda", "E": "devolução de compra", "T": "transferência",
		"F": "produção", "L": "devolução de requisição",
	}[t]
}

// FichaProduto junta numa chamada: cadastro, estoque por local, compras (12 meses), consumo
// (6 meses) e o que está a receber. Partes que falharem vêm com o erro, sem derrubar o resto.
func (c *Cliente) FichaProduto(ctx context.Context, codprod int64) (map[string]any, error) {
	prod, err := c.ObterProduto(ctx, codprod)
	if err != nil {
		return nil, err
	}
	if prod == nil {
		return map[string]any{"encontrado": false, "codprod": codprod}, nil
	}
	out := map[string]any{"produto": prod}
	var mu sync.Mutex
	var wg sync.WaitGroup
	parte := func(nome string, f func() (any, error)) {
		wg.Go(func() {
			v, err := f()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				out[nome] = map[string]any{"erro": err.Error()}
				return
			}
			out[nome] = v
		})
	}
	parte("estoque", func() (any, error) {
		r, err := c.ConsultarEstoque(ctx, []int64{codprod}, "", "")
		if err != nil {
			return nil, err
		}
		p := r["produtos"].([]map[string]any)[0]
		return map[string]any{"disponivel": p["disponivel"], "estoque": p["estoque"], "reservado": p["reservado"], "locais": p["locais"]}, nil
	})
	parte("compras_12_meses", func() (any, error) {
		r, err := c.HistoricoCompras(ctx, codprod, 12, 3)
		if err != nil {
			return nil, err
		}
		delete(r, "produto")
		return r, nil
	})
	parte("consumo_6_meses", func() (any, error) {
		r, err := c.ConsumoProduto(ctx, codprod, 6, "", false)
		if err != nil {
			return nil, err
		}
		delete(r, "produto")
		delete(r, "por_mes")
		return r, nil
	})
	parte("a_receber", func() (any, error) {
		if len(c.TOPsDe("pedido")) == 0 {
			return map[string]any{"observacao": "TOPs de pedido de compra não configuradas."}, nil
		}
		r, err := c.ItensAReceber(ctx, FiltroReceber{CodProd: codprod, Limite: 20})
		if err != nil {
			return nil, err
		}
		total := 0.0
		for _, p := range r["por_produto"].([]map[string]any) {
			total += numero(p["a_receber"])
		}
		return map[string]any{"total": total, "itens": r["itens"]}, nil
	})
	wg.Wait()
	return out, nil
}
