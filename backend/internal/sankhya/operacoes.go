package sankhya

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PadroesCadastro: valores usados ao cadastrar um produto (Configurações → Compras e almoxarifado).
type PadroesCadastro struct {
	CodGrupoProd string `json:"codgrupoprod"`
	CodVol       string `json:"codvol"`
	UsoProd      string `json:"usoprod"`
	// Extras: campos obrigatórios específicos da empresa (ex.: {"ORIGPROD":"0"}). Definidos só pelo admin.
	Extras map[string]string `json:"extras"`
}

// Compras: TOPs usadas para CONSULTAR solicitações, pedidos de compra e requisições (listas
// separadas por vírgula). A TOP de criação da solicitação/requisição já entra na consulta.
type Compras struct {
	TOPsPedido      string `json:"tops_pedido"`
	TOPsSolicitacao string `json:"tops_solicitacao"`
	TOPsRequisicao  string `json:"tops_requisicao"`
}

// Tops normaliza uma lista "1000, 1001" (só números, sem repetição).
func Tops(listas ...string) []string {
	out := []string{}
	for _, l := range listas {
		for _, t := range strings.FieldsFunc(l, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
			if soDigitos.MatchString(t) && !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	return out
}

func inParams(valores []string, tipo string) (string, []param) {
	marcas := make([]string, len(valores))
	ps := make([]param, len(valores))
	for i, x := range valores {
		marcas[i], ps[i] = "?", param{valor: x, tipo: tipo}
	}
	return "(" + strings.Join(marcas, ",") + ")", ps
}

func paraData(s string) time.Time {
	for _, f := range []string{"02/01/2006 15:04:05", "02/01/2006 15:04", "02/01/2006", "02012006 15:04:05", "02012006"} {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// DadosTOP devolve a versão vigente da TOP (CODTIPOPER, DESCROPER, TIPMOV). nil se não existe.
func (c *Cliente) DadosTOP(ctx context.Context, codtipoper string) (Registro, error) {
	if r, ok := c.tops.Load(codtipoper); ok {
		return r.(Registro), nil
	}
	p, err := c.loadRecords(ctx, "TipoOperacao", []string{"CODTIPOPER", "DESCROPER", "TIPMOV", "DHALTER", "ATIVO"},
		"this.CODTIPOPER = ?", []param{{valor: codtipoper, tipo: "I"}})
	if err != nil || len(p.Registros) == 0 {
		return nil, err
	}
	// a TGFTOP guarda uma linha por alteração: vale a mais recente
	sort.Slice(p.Registros, func(i, j int) bool {
		return paraData(fmt.Sprint(p.Registros[i]["DHALTER"])).After(paraData(fmt.Sprint(p.Registros[j]["DHALTER"])))
	})
	r := p.Registros[0]
	c.tops.Store(codtipoper, r)
	return r, nil
}

func (c *Cliente) descricoesProdutos(ctx context.Context, cods []string) map[string]Registro {
	out := map[string]Registro{}
	if len(cods) == 0 {
		return out
	}
	in, ps := inParams(cods, "I")
	p, err := c.loadRecords(ctx, "Produto", []string{"CODPROD", "DESCRPROD", "CODVOL", "REFERENCIA"}, "this.CODPROD IN "+in, ps)
	if err != nil {
		return out
	}
	for _, r := range p.Registros {
		out[fmt.Sprint(r["CODPROD"])] = r
	}
	return out
}

func (c *Cliente) nomesParceiros(ctx context.Context, cods []string) map[string]string {
	out := map[string]string{}
	var validos []string
	for _, x := range cods {
		if x != "" && x != "0" && x != "<nil>" && !slices.Contains(validos, x) {
			validos = append(validos, x)
		}
	}
	if len(validos) == 0 {
		return out
	}
	in, ps := inParams(validos, "I")
	p, err := c.loadRecords(ctx, "Parceiro", []string{"CODPARC", "NOMEPARC"}, "this.CODPARC IN "+in, ps)
	if err != nil {
		return out
	}
	for _, r := range p.Registros {
		out[fmt.Sprint(r["CODPARC"])] = fmt.Sprint(r["NOMEPARC"])
	}
	return out
}

func numero(x any) float64 {
	f, _ := strconv.ParseFloat(strings.ReplaceAll(fmt.Sprint(x), ",", "."), 64)
	return f
}

// ConsultarEstoque devolve o estoque próprio por produto e local (entidade Estoque / TGFEST).
// Produtos sem nenhuma movimentação não têm registro de estoque: voltam com saldo zero.
func (c *Cliente) ConsultarEstoque(ctx context.Context, codprods []int64, codemp, codlocal string) (map[string]any, error) {
	if len(codprods) == 0 || len(codprods) > 50 {
		return nil, erro("Informe de 1 a 50 produtos.")
	}
	cods := make([]string, len(codprods))
	for i, x := range codprods {
		cods[i] = strconv.FormatInt(x, 10)
	}
	in, ps := inParams(cods, "I")
	expr := "this.CODPROD IN " + in + " AND this.TIPO = 'P'"
	if codemp != "" {
		expr += " AND this.CODEMP = ?"
		ps = append(ps, param{valor: codemp, tipo: "I"})
	}
	if codlocal != "" {
		expr += " AND this.CODLOCAL = ?"
		ps = append(ps, param{valor: codlocal, tipo: "I"})
	}
	p, err := c.loadRecords(ctx, "Estoque", []string{"CODEMP", "CODPROD", "CODLOCAL", "CONTROLE", "ESTOQUE", "RESERVADO"}, expr, ps)
	if err != nil {
		return nil, err
	}
	var locaisCods []string
	for _, r := range p.Registros {
		if l := fmt.Sprint(r["CODLOCAL"]); !slices.Contains(locaisCods, l) {
			locaisCods = append(locaisCods, l)
		}
	}
	nomesLocal := map[string]string{}
	if len(locaisCods) > 0 {
		inL, psL := inParams(locaisCods, "I")
		// descrição do local é só enfeite: se a entidade não responder, segue sem ela
		if pl, err := c.loadRecords(ctx, "LocalFinanceiro", []string{"CODLOCAL", "DESCRLOCAL"}, "this.CODLOCAL IN "+inL, psL); err == nil {
			for _, r := range pl.Registros {
				nomesLocal[fmt.Sprint(r["CODLOCAL"])] = fmt.Sprint(r["DESCRLOCAL"])
			}
		}
	}
	prods := c.descricoesProdutos(ctx, cods)
	resultado := []map[string]any{}
	for _, cod := range cods {
		item := map[string]any{"codprod": cod, "estoque": 0.0, "reservado": 0.0, "disponivel": 0.0, "locais": []map[string]any{}}
		if pr, ok := prods[cod]; ok {
			item["descricao"], item["codvol"] = pr["DESCRPROD"], pr["CODVOL"]
		} else {
			item["encontrado"] = false
		}
		var est, res float64
		locais := []map[string]any{}
		for _, r := range p.Registros {
			if fmt.Sprint(r["CODPROD"]) != cod {
				continue
			}
			e, rs := numero(r["ESTOQUE"]), numero(r["RESERVADO"])
			est, res = est+e, res+rs
			locais = append(locais, map[string]any{
				"codemp": r["CODEMP"], "codlocal": r["CODLOCAL"], "local": nomesLocal[fmt.Sprint(r["CODLOCAL"])],
				"controle": r["CONTROLE"], "estoque": e, "reservado": rs, "disponivel": e - rs,
			})
		}
		item["estoque"], item["reservado"], item["disponivel"], item["locais"] = est, res, est-res, locais
		if len(locais) == 0 {
			item["observacao"] = "sem registro de estoque (produto nunca movimentado ou sem saldo nos filtros)"
		}
		resultado = append(resultado, item)
	}
	return map[string]any{"produtos": resultado}, nil
}

// FiltroNotas para ListarNotas.
type FiltroNotas struct {
	TOPs             []string
	CodParc          int64
	CodProd          int64
	DataIni, DataFim string // dd/mm/aaaa
	SomentePendentes bool
	Limite           int
}

var camposCabecalho = []string{"NUNOTA", "NUMNOTA", "CODTIPOPER", "CODEMP", "CODPARC", "DTNEG", "STATUSNOTA", "PENDENTE", "VLRNOTA", "CODCENCUS", "OBSERVACAO"}

// ListarNotas lista cabeçalhos de notas das TOPs informadas, mais recentes primeiro.
func (c *Cliente) ListarNotas(ctx context.Context, f FiltroNotas) (map[string]any, error) {
	if len(f.TOPs) == 0 {
		return nil, erro("Nenhuma TOP configurada para esta consulta.")
	}
	f.Limite = min(max(f.Limite, 1), 100)
	in, ps := inParams(f.TOPs, "I")
	conds := []string{"this.CODTIPOPER IN " + in}
	if f.CodParc > 0 {
		conds = append(conds, "this.CODPARC = ?")
		ps = append(ps, param{valor: strconv.FormatInt(f.CodParc, 10), tipo: "I"})
	}
	for _, d := range []struct{ op, val string }{{">=", f.DataIni}, {"<=", f.DataFim}} {
		if d.val == "" {
			continue
		}
		if paraData(d.val).IsZero() {
			return nil, erro("Data inválida: %s (use dd/mm/aaaa).", d.val)
		}
		conds = append(conds, "this.DTNEG "+d.op+" ?")
		ps = append(ps, param{valor: d.val, tipo: "D"})
	}
	if f.SomentePendentes {
		conds = append(conds, "this.PENDENTE = 'S'")
	}
	if f.CodProd > 0 {
		pi, err := c.loadRecords(ctx, "ItemNota", []string{"NUNOTA"}, "this.CODPROD = ?", []param{{valor: strconv.FormatInt(f.CodProd, 10), tipo: "I"}})
		if err != nil {
			return nil, err
		}
		var nunotas []string
		for _, r := range pi.Registros {
			if n := fmt.Sprint(r["NUNOTA"]); !slices.Contains(nunotas, n) && len(nunotas) < 500 {
				nunotas = append(nunotas, n)
			}
		}
		if len(nunotas) == 0 {
			return map[string]any{"notas": []Registro{}, "total": 0}, nil
		}
		inN, psN := inParams(nunotas, "I")
		conds = append(conds, "this.NUNOTA IN "+inN)
		ps = append(ps, psN...)
	}
	p, err := c.loadRecords(ctx, "CabecalhoNota", camposCabecalho, strings.Join(conds, " AND "), ps)
	if err != nil {
		return nil, err
	}
	sort.Slice(p.Registros, func(i, j int) bool {
		return numero(p.Registros[i]["NUNOTA"]) > numero(p.Registros[j]["NUNOTA"])
	})
	temMais := p.TemMais
	if len(p.Registros) > f.Limite {
		p.Registros, temMais = p.Registros[:f.Limite], true
	}
	var parcs []string
	for _, r := range p.Registros {
		parcs = append(parcs, fmt.Sprint(r["CODPARC"]))
	}
	nomes := c.nomesParceiros(ctx, parcs)
	for _, r := range p.Registros {
		r["NOMEPARC"] = nomes[fmt.Sprint(r["CODPARC"])]
	}
	return map[string]any{"notas": p.Registros, "total": len(p.Registros), "tem_mais": temMais}, nil
}

// ConsultarNota devolve cabeçalho e itens de uma nota (nil se não existe).
func (c *Cliente) ConsultarNota(ctx context.Context, nunota int64) (Registro, error) {
	n := strconv.FormatInt(nunota, 10)
	p, err := c.loadRecords(ctx, "CabecalhoNota", camposCabecalho, "this.NUNOTA = ?", []param{{valor: n, tipo: "I"}})
	if err != nil || len(p.Registros) == 0 {
		return nil, err
	}
	cab := p.Registros[0]
	pi, err := c.loadRecords(ctx, "ItemNota",
		[]string{"NUNOTA", "SEQUENCIA", "CODPROD", "QTDNEG", "QTDENTREGUE", "CODVOL", "VLRUNIT", "VLRTOT", "PENDENTE", "CODLOCALORIG"},
		"this.NUNOTA = ?", []param{{valor: n, tipo: "I"}})
	if err != nil {
		return nil, err
	}
	var cods []string
	for _, it := range pi.Registros {
		cods = append(cods, fmt.Sprint(it["CODPROD"]))
	}
	prods := c.descricoesProdutos(ctx, cods)
	sort.Slice(pi.Registros, func(i, j int) bool {
		return numero(pi.Registros[i]["SEQUENCIA"]) < numero(pi.Registros[j]["SEQUENCIA"])
	})
	for _, it := range pi.Registros {
		it["DESCRPROD"] = prods[fmt.Sprint(it["CODPROD"])]["DESCRPROD"]
	}
	cab["NOMEPARC"] = c.nomesParceiros(ctx, []string{fmt.Sprint(cab["CODPARC"])})[fmt.Sprint(cab["CODPARC"])]
	if t, err := c.DadosTOP(ctx, fmt.Sprint(cab["CODTIPOPER"])); err == nil && t != nil {
		cab["DESCROPER"], cab["TIPMOV"] = t["DESCROPER"], t["TIPMOV"]
	}
	cab["itens"] = pi.Registros
	return cab, nil
}

// NovoProduto a cadastrar.
type NovoProduto struct {
	Descricao    string `json:"descricao"`
	CodVol       string `json:"codvol,omitempty"`
	CodGrupoProd string `json:"codgrupoprod,omitempty"`
	Referencia   string `json:"referencia,omitempty"`
	RefForn      string `json:"refforn,omitempty"`
	Marca        string `json:"marca,omitempty"`
	NCM          string `json:"ncm,omitempty"`
	// Forcar cadastra mesmo havendo produto com a mesma descrição/referência.
	Forcar bool `json:"forcar,omitempty"`
}

// CadastrarProduto inclui um produto (DatasetSP.save na entidade Produto) e devolve o CODPROD.
// Antes confere se já existe produto com a mesma descrição ou referência.
func (c *Cliente) CadastrarProduto(ctx context.Context, n NovoProduto) (map[string]any, error) {
	pc := c.cfg.Cadastro
	desc := strings.ToUpper(strings.Join(strings.Fields(n.Descricao), " "))
	if desc == "" {
		return nil, erro("Informe a descrição do produto.")
	}
	if len([]rune(desc)) > 120 {
		return nil, erro("A descrição pode ter até 120 caracteres.")
	}
	vol := strings.ToUpper(primeiro(n.CodVol, pc.CodVol))
	grupo := primeiro(n.CodGrupoProd, pc.CodGrupoProd)
	if vol == "" {
		return nil, erro("Informe a unidade (CODVOL) ou configure a unidade padrão do cadastro.")
	}
	if grupo == "" {
		return nil, erro("Informe o grupo (CODGRUPOPROD) ou configure o grupo padrão do cadastro em Configurações.")
	}
	if !soDigitos.MatchString(grupo) {
		return nil, erro("Grupo de produto inválido: %s", grupo)
	}
	if !n.Forcar {
		conds := []string{"UPPER(this.DESCRPROD) = ?"}
		ps := []param{{valor: desc}}
		for campo, val := range map[string]string{"REFERENCIA": n.Referencia, "REFFORN": n.RefForn} {
			if strings.TrimSpace(val) != "" && slices.Contains(c.camposProduto, campo) {
				conds = append(conds, "UPPER(this."+campo+") = ?")
				ps = append(ps, param{valor: strings.ToUpper(strings.TrimSpace(val))})
			}
		}
		p, err := c.loadRecords(ctx, "Produto", c.camposProduto, "("+strings.Join(conds, " OR ")+")", ps)
		if err != nil {
			return nil, err
		}
		if len(p.Registros) > 0 {
			return map[string]any{"cadastrado": false, "motivo": "já existe produto com a mesma descrição ou referência; use o existente ou repita com forcar=true", "existentes": p.Registros}, nil
		}
	}
	campos := []string{"CODPROD", "DESCRPROD", "CODVOL", "CODGRUPOPROD", "ATIVO"}
	valores := []string{"", desc, vol, grupo, "S"}
	add := func(campo, val string) {
		if val = strings.TrimSpace(val); val != "" && !slices.Contains(campos, campo) {
			campos, valores = append(campos, campo), append(valores, val)
		}
	}
	add("USOPROD", pc.UsoProd)
	add("REFERENCIA", strings.ToUpper(n.Referencia))
	add("REFFORN", strings.ToUpper(n.RefForn))
	add("MARCA", strings.ToUpper(n.Marca))
	add("NCM", strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, n.NCM))
	for k, val := range pc.Extras {
		k = strings.ToUpper(strings.TrimSpace(k))
		if reIdent.MatchString(k) {
			add(k, val)
		}
	}
	vals := map[string]string{}
	for i := 1; i < len(campos); i++ {
		vals[strconv.Itoa(i)] = valores[i]
	}
	rb, err := c.Servico(ctx, "DatasetSP.save", map[string]any{
		"entityName": "Produto", "standAlone": false, "fields": campos,
		"records": []map[string]any{{"values": vals}},
	})
	if err != nil {
		return nil, err
	}
	var out struct {
		Result [][]any `json:"result"`
	}
	_ = json.Unmarshal(rb, &out)
	if len(out.Result) == 0 || len(out.Result[0]) == 0 {
		return nil, erro("O Sankhya não devolveu o código do produto cadastrado.")
	}
	return map[string]any{"cadastrado": true, "codprod": fmt.Sprint(out.Result[0][0]), "descricao": desc, "codvol": vol, "codgrupoprod": grupo}, nil
}

// TOPsDe devolve as TOPs consultadas para "solicitacao", "pedido" ou "requisicao".
func (c *Cliente) TOPsDe(tipo string) []string {
	switch tipo {
	case "solicitacao":
		return Tops(c.cfg.Solicitacao.CodTipOper, c.cfg.Compras.TOPsSolicitacao)
	case "pedido":
		return Tops(c.cfg.Compras.TOPsPedido)
	case "requisicao":
		return Tops(c.cfg.Requisicao.CodTipOper, c.cfg.Compras.TOPsRequisicao)
	}
	return nil
}

var nomesTipo = map[string]string{"solicitacao": "solicitações de compra", "pedido": "pedidos de compra", "requisicao": "requisições de material"}

// ListarPorTipo lista as notas das TOPs configuradas para o tipo.
func (c *Cliente) ListarPorTipo(ctx context.Context, tipo string, f FiltroNotas) (map[string]any, error) {
	f.TOPs = c.TOPsDe(tipo)
	if len(f.TOPs) == 0 {
		return nil, erro("Configure as TOPs de %s em Configurações → Compras e almoxarifado.", nomesTipo[tipo])
	}
	r, err := c.ListarNotas(ctx, f)
	if err != nil {
		return nil, err
	}
	r["tops"] = f.TOPs
	return r, nil
}

// ListarLocais procura locais de estoque (TGFLOC) por código ou por palavras da descrição.
func (c *Cliente) ListarLocais(ctx context.Context, termo string) (map[string]any, error) {
	t := strings.TrimSpace(termo)
	expr, ps := "", []param{}
	switch {
	case soDigitos.MatchString(t):
		expr, ps = "this.CODLOCAL = ?", []param{{valor: t, tipo: "I"}}
	case t != "":
		var conds []string
		for _, p := range strings.Fields(t) {
			conds = append(conds, "UPPER(this.DESCRLOCAL) LIKE ?")
			ps = append(ps, param{valor: like(p)})
		}
		expr = strings.Join(conds, " AND ")
	}
	p, err := c.loadRecords(ctx, "LocalFinanceiro", []string{"CODLOCAL", "DESCRLOCAL"}, expr, ps)
	if err != nil {
		return nil, err
	}
	locais := []map[string]any{}
	for _, r := range p.Registros {
		locais = append(locais, map[string]any{"codlocal": r["CODLOCAL"], "descricao": r["DESCRLOCAL"]})
	}
	return map[string]any{"locais": locais, "total": len(locais), "tem_mais": p.TemMais}, nil
}

// FiltroEstoqueLocal para EstoqueDoLocal.
type FiltroEstoqueLocal struct {
	Local  string // CODLOCAL ou parte do nome (ex.: "MANUT")
	CodEmp string
	Termo  string // filtra os produtos pela descrição
	Limite int
}

// EstoqueDoLocal lista os produtos com saldo (ESTOQUE > 0) num local de estoque, somando empresas e
// controles. Lê até 20 páginas do Sankhya; se o local tiver mais, avisa.
func (c *Cliente) EstoqueDoLocal(ctx context.Context, f FiltroEstoqueLocal) (map[string]any, error) {
	f.Local = strings.TrimSpace(f.Local)
	if f.Local == "" {
		return nil, erro("Informe o local (código ou parte do nome).")
	}
	f.Limite = min(max(f.Limite, 1), 300)
	codlocal, nomeLocal, alt, err := c.resolverLocal(ctx, f.Local)
	if err != nil || alt != nil {
		return alt, err
	}

	expr := "this.CODLOCAL = ? AND this.TIPO = 'P' AND this.ESTOQUE > 0"
	ps := []param{{valor: codlocal, tipo: "I"}}
	if f.CodEmp != "" {
		expr += " AND this.CODEMP = ?"
		ps = append(ps, param{valor: f.CodEmp, tipo: "I"})
	}
	type saldo struct{ est, res float64 }
	saldos := map[string]*saldo{}
	var ordem []string
	incompleto := false
	for pag := 0; pag < 20; pag++ {
		p, err := c.loadRecordsPagina(ctx, "Estoque", []string{"CODEMP", "CODPROD", "CODLOCAL", "CONTROLE", "ESTOQUE", "RESERVADO"}, expr, ps, pag)
		if err != nil {
			return nil, err
		}
		for _, r := range p.Registros {
			cod := fmt.Sprint(r["CODPROD"])
			s, ok := saldos[cod]
			if !ok {
				s = &saldo{}
				saldos[cod] = s
				ordem = append(ordem, cod)
			}
			s.est += numero(r["ESTOQUE"])
			s.res += numero(r["RESERVADO"])
		}
		if !p.TemMais || len(p.Registros) == 0 {
			break
		}
		if pag == 19 {
			incompleto = true
		}
	}

	prods := map[string]Registro{}
	for i := 0; i < len(ordem); i += 100 {
		maps.Copy(prods, c.descricoesProdutos(ctx, ordem[i:min(i+100, len(ordem))]))
	}
	palavras := strings.Fields(strings.ToUpper(f.Termo))
	itens := []map[string]any{}
	for _, cod := range ordem {
		pr := prods[cod]
		desc := fmt.Sprint(pr["DESCRPROD"])
		if pr == nil {
			desc = ""
		}
		ok := true
		for _, w := range palavras {
			if !strings.Contains(strings.ToUpper(desc), w) && cod != w {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		s := saldos[cod]
		itens = append(itens, map[string]any{"codprod": cod, "descricao": desc, "codvol": pr["CODVOL"], "estoque": s.est, "reservado": s.res, "disponivel": s.est - s.res})
	}
	slices.SortFunc(itens, func(a, b map[string]any) int {
		return strings.Compare(a["descricao"].(string), b["descricao"].(string))
	})
	total := len(itens)
	temMais := false
	if len(itens) > f.Limite {
		itens, temMais = itens[:f.Limite], true
	}
	out := map[string]any{
		"local":       map[string]any{"codlocal": codlocal, "descricao": nomeLocal},
		"total_itens": total, "itens": itens, "tem_mais": temMais,
	}
	if incompleto {
		out["aviso"] = "O local tem muitos registros; a lista pode estar incompleta. Filtre com termo ou codemp."
	}
	return out, nil
}

// resolverLocal acha o CODLOCAL pelo código ou por parte do nome. Se não achar ou houver mais de um,
// devolve em alt a resposta para o modelo (opções ou orientação).
func (c *Cliente) resolverLocal(ctx context.Context, local string) (codlocal, nome string, alt map[string]any, err error) {
	local = strings.TrimSpace(local)
	if local == "" {
		return "", "", nil, erro("Informe o local (código ou parte do nome).")
	}
	l, err := c.ListarLocais(ctx, local)
	if err != nil {
		return "", "", nil, err
	}
	achados := l["locais"].([]map[string]any)
	if soDigitos.MatchString(local) {
		if len(achados) > 0 {
			nome = fmt.Sprint(achados[0]["descricao"])
		}
		return local, nome, nil, nil
	}
	switch len(achados) {
	case 0:
		return "", "", map[string]any{"erro": "Nenhum local de estoque com \"" + local + "\" no nome. Tente uma parte menor (ex.: MANUT) ou liste os locais com listar_locais_estoque."}, nil
	case 1:
		return fmt.Sprint(achados[0]["codlocal"]), fmt.Sprint(achados[0]["descricao"]), nil, nil
	}
	return "", "", map[string]any{"ambiguo": true, "mensagem": "Mais de um local combina; escolha o codlocal e chame de novo.", "locais": achados}, nil
}
