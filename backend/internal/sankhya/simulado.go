package sankhya

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Gateway Sankhya SIMULADO: um http.RoundTripper que responde como a API real (mesmos formatos),
// com um catálogo pequeno de exemplo. Usado enquanto o cliente não cadastra as credenciais (a
// instância nasce em modo simulado) e nos testes — assim o cliente real é exercitado.

type produtoSim struct{ CODPROD, DESCRPROD, REFERENCIA, REFFORN, MARCA, CODVOL string }

var catalogoSim = []produtoSim{
	{"1001", "PARAFUSO SEXTAVADO ZINCADO M8 X 30", "PSZ-M8X30", "CIS-8830", "CISER", "UN"},
	{"1002", "PARAFUSO SEXTAVADO ZINCADO M10 X 40", "PSZ-M10X40", "CIS-1040", "CISER", "UN"},
	{"1003", "PORCA SEXTAVADA ZINCADA M8", "PCZ-M8", "CIS-P08", "CISER", "UN"},
	{"1004", "ARRUELA LISA ZINCADA 8MM", "ARZ-8", "CIS-A08", "CISER", "UN"},
	{"2001", "CABO FLEXIVEL 2,5MM AZUL 100M", "CF25-AZ", "SIL-25AZ", "SIL", "RL"},
	{"2002", "CABO FLEXIVEL 4MM PRETO 100M", "CF40-PT", "SIL-40PT", "SIL", "RL"},
	{"2003", "DISJUNTOR MONOPOLAR 20A CURVA C", "DJ1P20C", "5SL1120-7", "SIEMENS", "UN"},
	{"2004", "DISJUNTOR BIPOLAR 32A CURVA C", "DJ2P32C", "5SL1232-7", "SIEMENS", "UN"},
	{"3001", "LUVA NITRILICA DESCARTAVEL TAM M CX 100", "LNM-100", "SUP-LN-M", "SUPERMAX", "CX"},
	{"3002", "OCULOS DE PROTECAO INCOLOR", "OCP-INC", "KAL-OC01", "KALIPSO", "UN"},
	{"3003", "PAPEL A4 75G RESMA 500 FOLHAS", "PA4-500", "CHA-A4", "CHAMEX", "PCT"},
	{"3004", "CANETA ESFEROGRAFICA AZUL CX 50", "CEA-50", "BIC-CRAZ", "BIC", "CX"},
}

func (p produtoSim) mapa() map[string]string {
	return map[string]string{"CODPROD": p.CODPROD, "DESCRPROD": p.DESCRPROD, "REFERENCIA": p.REFERENCIA,
		"REFFORN": p.REFFORN, "MARCA": p.MARCA, "CODVOL": p.CODVOL, "ATIVO": "S"}
}

var parceirosSim = []map[string]string{
	{"CODPARC": "10", "NOMEPARC": "DISTRIBUIDORA ALFA", "RAZAOSOCIAL": "ALFA DISTRIBUIDORA LTDA", "CGC_CPF": "11222333000181", "ATIVO": "S"},
	{"CODPARC": "20", "NOMEPARC": "ELETRICA BETA", "RAZAOSOCIAL": "BETA MATERIAIS ELETRICOS LTDA", "CGC_CPF": "44555666000172", "ATIVO": "S"},
}

// Chamada registrada pelo simulador (para os testes conferirem o formato).
type Chamada struct {
	Tipo    string // auth | login | servico
	Nome    string
	Modulo  string
	Headers http.Header
	Corpo   string
}

// TOPs do simulador. A 500 tem duas versões (a vigente é a de DHALTER mais recente).
var topsSim = []map[string]string{
	{"CODTIPOPER": "500", "DESCROPER": "SOLICITACAO DE COMPRA (ANTIGA)", "TIPMOV": "C", "DHALTER": "01/01/2020 08:00:00", "ATIVO": "S"},
	{"CODTIPOPER": "500", "DESCROPER": "SOLICITACAO DE COMPRA", "TIPMOV": "J", "DHALTER": "10/03/2024 09:30:00", "ATIVO": "S"},
	{"CODTIPOPER": "501", "DESCROPER": "PEDIDO DE COMPRA", "TIPMOV": "O", "DHALTER": "10/03/2024 09:30:00", "ATIVO": "S"},
	{"CODTIPOPER": "502", "DESCROPER": "REQUISICAO DE MATERIAL AO ALMOXARIFADO", "TIPMOV": "Q", "DHALTER": "10/03/2024 09:30:00", "ATIVO": "S"},
	{"CODTIPOPER": "600", "DESCROPER": "COMPRA DE MATERIAIS", "TIPMOV": "C", "DHALTER": "10/03/2024 09:30:00", "ATIVO": "S"},
	{"CODTIPOPER": "1", "DESCROPER": "OPERACAO DE TESTE", "TIPMOV": "J", "DHALTER": "01/01/2024 00:00:00", "ATIVO": "S"},
}

var locaisSim = []map[string]string{
	{"CODLOCAL": "101", "DESCRLOCAL": "ALMOXARIFADO CENTRAL"},
	{"CODLOCAL": "102", "DESCRLOCAL": "ALMOXARIFADO MANUTENCAO"},
}

// estoque inicial (TGFEST): CODPROD → local → [estoque, reservado]
var estoqueSim = []map[string]string{
	{"CODEMP": "1", "CODPROD": "1001", "CODLOCAL": "101", "CONTROLE": " ", "ESTOQUE": "350", "RESERVADO": "20", "TIPO": "P"},
	{"CODEMP": "1", "CODPROD": "1001", "CODLOCAL": "102", "CONTROLE": " ", "ESTOQUE": "40", "RESERVADO": "0", "TIPO": "P", "ESTMIN": "50", "ESTMAX": "200"},
	{"CODEMP": "1", "CODPROD": "1003", "CODLOCAL": "101", "CONTROLE": " ", "ESTOQUE": "500", "RESERVADO": "0", "TIPO": "P"},
	{"CODEMP": "1", "CODPROD": "1004", "CODLOCAL": "101", "CONTROLE": " ", "ESTOQUE": "12", "RESERVADO": "12", "TIPO": "P"},
	{"CODEMP": "1", "CODPROD": "2001", "CODLOCAL": "101", "CONTROLE": " ", "ESTOQUE": "3", "RESERVADO": "1", "TIPO": "P"},
	{"CODEMP": "1", "CODPROD": "2003", "CODLOCAL": "102", "CONTROLE": " ", "ESTOQUE": "18", "RESERVADO": "0", "TIPO": "P", "ESTMIN": "10", "ESTMAX": "40"},
	{"CODEMP": "1", "CODPROD": "3001", "CODLOCAL": "101", "CONTROLE": " ", "ESTOQUE": "25", "RESERVADO": "5", "TIPO": "P"},
	{"CODEMP": "1", "CODPROD": "3003", "CODLOCAL": "101", "CONTROLE": " ", "ESTOQUE": "60", "RESERVADO": "0", "TIPO": "P"},
	{"CODEMP": "1", "CODPROD": "3002", "CODLOCAL": "101", "CONTROLE": " ", "ESTOQUE": "4", "RESERVADO": "0", "TIPO": "T"},
}

// cadastros auxiliares do simulador (consultar_cadastro)
var cadastrosSim = map[string][]map[string]string{
	"CentroResultado": {{"CODCENCUS": "10100", "DESCRCENCUS": "MANUTENCAO INDUSTRIAL"}, {"CODCENCUS": "20100", "DESCRCENCUS": "ADMINISTRATIVO"}},
	"Natureza":        {{"CODNAT": "2010100", "DESCRNAT": "MATERIAL DE MANUTENCAO"}, {"CODNAT": "2020100", "DESCRNAT": "MATERIAL DE ESCRITORIO"}},
	"Empresa":         {{"CODEMP": "1", "NOMEFANTASIA": "EMPRESA SIMULADA"}},
	"GrupoProduto":    {{"CODGRUPOPROD": "10000", "DESCRGRUPOPROD": "MATERIAIS ELETRICOS"}, {"CODGRUPOPROD": "20000", "DESCRGRUPOPROD": "FIXACAO"}},
	"Volume":          {{"CODVOL": "UN", "DESCRVOL": "UNIDADE"}, {"CODVOL": "CX", "DESCRVOL": "CAIXA"}, {"CODVOL": "PC", "DESCRVOL": "PECA"}},
}

// tipmovSim: TIPMOV da versão vigente da TOP.
func tipmovSim(top string) string {
	var t string
	var dh time.Time
	for _, r := range topsSim {
		if r["CODTIPOPER"] == top {
			if d := paraData(r["DHALTER"]); t == "" || d.After(dh) {
				t, dh = r["TIPMOV"], d
			}
		}
	}
	return t
}

// Simulado implementa http.RoundTripper.
type Simulado struct {
	mu       sync.Mutex
	notas    map[string]map[string]string
	itens    []map[string]string
	produtos []map[string]string
	proximo  int
	proxProd int
	Chamadas []Chamada
	// Falhar401 faz o próximo serviço responder 401 (testa a renovação do login).
	Falhar401 bool
}

// NovoSimulado cria um gateway simulado com o catálogo e alguns pedidos de compra de exemplo.
func NovoSimulado() *Simulado {
	s := &Simulado{notas: map[string]map[string]string{}, proximo: 50001, proxProd: 5001}
	for _, p := range catalogoSim {
		s.produtos = append(s.produtos, p.mapa())
	}
	exemplos := []struct {
		nunota, top, parc, dt, pend string
		itens                       [][3]string // codprod, qtd, entregue
	}{
		{"40001", "501", "10", "05/11/2026", "S", [][3]string{{"1001", "500", "200"}, {"1003", "500", "0"}}},
		{"40002", "501", "20", "18/11/2026", "S", [][3]string{{"2001", "10", "0"}, {"2003", "30", "0"}}},
		{"40003", "501", "10", "02/10/2026", "N", [][3]string{{"3001", "20", "20"}}},
		{"40004", "500", "", "25/11/2026", "S", [][3]string{{"2004", "6", "0"}}},
		{"40005", "502", "", "01/12/2026", "S", [][3]string{{"3003", "5", "0"}, {"3004", "2", "0"}}},
	}
	// compras confirmadas (TOP 600, TIPMOV C) e requisições atendidas (TOP 502) com datas relativas a hoje
	dias := func(n int) string { return time.Now().AddDate(0, 0, -n).Format("02/01/2006") }
	for _, e := range []struct {
		nunota, top, parc, dt string
		itens                 [][3]string // codprod, qtd, preço
	}{
		{"39001", "600", "10", dias(200), [][3]string{{"1001", "400", "0.42"}}},
		{"39002", "600", "20", dias(90), [][3]string{{"1001", "300", "0.39"}, {"2003", "20", "18.90"}}},
		{"39003", "600", "10", dias(20), [][3]string{{"1001", "500", "0.45"}}},
		{"39101", "502", "", dias(75), [][3]string{{"1001", "60", "0"}}},
		{"39102", "502", "", dias(45), [][3]string{{"1001", "90", "0"}, {"2003", "4", "0"}}},
		{"39103", "502", "", dias(10), [][3]string{{"1001", "30", "0"}}},
	} {
		var total float64
		for i, it := range e.itens {
			q, _ := strconv.ParseFloat(it[1], 64)
			pr, _ := strconv.ParseFloat(it[2], 64)
			total += q * pr
			s.itens = append(s.itens, map[string]string{"NUNOTA": e.nunota, "SEQUENCIA": strconv.Itoa(i + 1), "CODPROD": it[0],
				"QTDNEG": it[1], "QTDENTREGUE": it[1], "CODVOL": s.produto(it[0])["CODVOL"], "VLRUNIT": it[2],
				"VLRTOT": strconv.FormatFloat(q*pr, 'f', 2, 64), "PENDENTE": "N", "CODLOCALORIG": "102"})
		}
		s.notas[e.nunota] = map[string]string{"NUNOTA": e.nunota, "NUMNOTA": "0", "CODTIPOPER": e.top, "TIPMOV": tipmovSim(e.top), "CODEMP": "1",
			"CODPARC": e.parc, "DTNEG": e.dt, "STATUSNOTA": "L", "PENDENTE": "N", "VLRNOTA": strconv.FormatFloat(total, 'f', 2, 64)}
	}
	for _, e := range exemplos {
		var total float64
		for i, it := range e.itens {
			qtd, _ := strconv.ParseFloat(it[1], 64)
			vlr := 2.5
			total += qtd * vlr
			s.itens = append(s.itens, map[string]string{"NUNOTA": e.nunota, "SEQUENCIA": strconv.Itoa(i + 1), "CODPROD": it[0],
				"QTDNEG": it[1], "QTDENTREGUE": it[2], "CODVOL": s.produto(it[0])["CODVOL"], "VLRUNIT": "2.5",
				"VLRTOT": strconv.FormatFloat(qtd*vlr, 'f', 2, 64), "PENDENTE": map[bool]string{true: "S", false: "N"}[it[1] != it[2]], "CODLOCALORIG": "101"})
		}
		s.notas[e.nunota] = map[string]string{"NUNOTA": e.nunota, "NUMNOTA": "0", "CODTIPOPER": e.top, "TIPMOV": tipmovSim(e.top), "CODEMP": "1", "CODPARC": e.parc,
			"DTNEG": e.dt, "STATUSNOTA": "L", "PENDENTE": e.pend, "VLRNOTA": strconv.FormatFloat(total, 'f', 2, 64)}
	}
	return s
}

func (s *Simulado) produto(cod string) map[string]string {
	for _, p := range s.produtos {
		if p["CODPROD"] == cod {
			return p
		}
	}
	return nil
}

const bearerSim = "token-simulado"

func resp(status int, v any) *http.Response {
	b, _ := json.Marshal(v)
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(b))}
}

func entidades(regs []map[string]string, campos []string) map[string]any {
	lista := make([]map[string]any, 0, len(regs))
	for _, r := range regs {
		e := map[string]any{}
		for i, c := range campos {
			if val, ok := r[c]; ok && val != "" {
				e["f"+strconv.Itoa(i)] = map[string]string{"$": val}
			} else {
				e["f"+strconv.Itoa(i)] = map[string]any{}
			}
		}
		lista = append(lista, e)
	}
	fields := make([]map[string]string, len(campos))
	for i, c := range campos {
		fields[i] = map[string]string{"name": c}
	}
	var entity any = lista
	if len(lista) == 1 {
		entity = lista[0] // o Sankhya real devolve objeto quando há 1 registro
	}
	return map[string]any{"total": strconv.Itoa(len(lista)), "hasMoreResult": "false", "offsetPage": "0",
		"metadata": map[string]any{"fields": map[string]any{"field": fields}}, "entity": entity}
}

// RoundTrip responde como o gateway.
func (s *Simulado) RoundTrip(req *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var corpo []byte
	if req.Body != nil {
		corpo, _ = io.ReadAll(req.Body)
	}
	switch req.URL.Path {
	case "/authenticate":
		s.Chamadas = append(s.Chamadas, Chamada{Tipo: "auth", Headers: req.Header.Clone(), Corpo: string(corpo)})
		return resp(200, map[string]any{"access_token": bearerSim, "expires_in": 300, "token_type": "Bearer"}), nil
	case "/login":
		s.Chamadas = append(s.Chamadas, Chamada{Tipo: "login", Headers: req.Header.Clone()})
		return resp(200, map[string]any{"bearerToken": bearerSim}), nil
	}
	if !strings.HasSuffix(req.URL.Path, "/service.sbr") {
		return resp(404, map[string]any{"erro": "não encontrado"}), nil
	}
	if s.Falhar401 {
		s.Falhar401 = false
		return resp(401, map[string]any{"status": "3", "statusMessage": "Não autorizado."}), nil
	}
	if req.Header.Get("Authorization") != "Bearer "+bearerSim {
		return resp(401, map[string]any{"status": "3", "statusMessage": "Não autorizado."}), nil
	}
	nome := req.URL.Query().Get("serviceName")
	partes := strings.Split(req.URL.Path, "/")
	modulo := ""
	if len(partes) > 3 {
		modulo = partes[3]
	}
	s.Chamadas = append(s.Chamadas, Chamada{Tipo: "servico", Nome: nome, Modulo: modulo, Corpo: string(corpo)})
	var env struct {
		RequestBody json.RawMessage `json:"requestBody"`
	}
	_ = json.Unmarshal(corpo, &env)
	ok := func(rb any) *http.Response { return resp(200, map[string]any{"status": "1", "responseBody": rb}) }
	falha := func(msg string) *http.Response { return resp(200, map[string]any{"status": "0", "statusMessage": msg}) }

	switch nome {
	case "CRUDServiceProvider.loadRecords":
		var rb struct {
			DataSet struct {
				RootEntity string `json:"rootEntity"`
				Entity     struct {
					Fieldset struct {
						List string `json:"list"`
					} `json:"fieldset"`
				} `json:"entity"`
				Criteria struct {
					Expression map[string]string   `json:"expression"`
					Parameter  []map[string]string `json:"parameter"`
				} `json:"criteria"`
			} `json:"dataSet"`
		}
		_ = json.Unmarshal(env.RequestBody, &rb)
		campos := strings.Split(rb.DataSet.Entity.Fieldset.List, ",")
		var base []map[string]string
		switch rb.DataSet.RootEntity {
		case "Produto":
			base = s.produtos
		case "Parceiro":
			base = parceirosSim
		case "CabecalhoNota":
			for _, n := range s.notas {
				base = append(base, n)
			}
			slices.SortFunc(base, func(a, b map[string]string) int { return strings.Compare(a["NUNOTA"], b["NUNOTA"]) })
		case "ItemNota":
			base = s.itens
		case "Estoque":
			base = estoqueSim
		case "TipoOperacao":
			base = topsSim
		case "LocalFinanceiro":
			base = locaisSim
		default:
			if b, ok := cadastrosSim[rb.DataSet.RootEntity]; ok {
				base = b
				break
			}
			return falha(fmt.Sprintf("Entidade %s não existe no simulador.", rb.DataSet.RootEntity)), nil
		}
		cond, err := compilarSim(rb.DataSet.Criteria.Expression["$"], rb.DataSet.Criteria.Parameter)
		if err != nil {
			return falha(err.Error()), nil
		}
		filtrados := []map[string]string{}
		for _, r := range base {
			if cond(r) {
				filtrados = append(filtrados, r)
			}
		}
		base = filtrados
		return ok(map[string]any{"entities": entidades(base, campos)}), nil

	case "CACSP.incluirNota":
		var rb struct {
			Nota struct {
				Cabecalho map[string]map[string]any `json:"cabecalho"`
				Itens     struct {
					Item []map[string]map[string]any `json:"item"`
				} `json:"itens"`
			} `json:"nota"`
		}
		_ = json.Unmarshal(env.RequestBody, &rb)
		cab := rb.Nota.Cabecalho
		str := func(m map[string]map[string]any, k string) string {
			if x, ok := m[k]["$"]; ok {
				return fmt.Sprint(x)
			}
			return ""
		}
		if !slices.ContainsFunc(topsSim, func(t map[string]string) bool { return t["CODTIPOPER"] == str(cab, "CODTIPOPER") }) {
			return falha(fmt.Sprintf("Tipo de operação %s não cadastrado.", str(cab, "CODTIPOPER"))), nil
		}
		if str(cab, "TIPMOV") == "" {
			return falha("Campo TIPMOV obrigatório."), nil
		}
		for _, it := range rb.Nota.Itens.Item {
			if s.produto(str(it, "CODPROD")) == nil {
				return falha(fmt.Sprintf("Produto %s não encontrado.", str(it, "CODPROD"))), nil
			}
		}
		nunota := strconv.Itoa(s.proximo)
		s.proximo++
		var total float64
		for i, it := range rb.Nota.Itens.Item {
			qtd, _ := strconv.ParseFloat(str(it, "QTDNEG"), 64)
			vlr, _ := strconv.ParseFloat(str(it, "VLRUNIT"), 64)
			total += qtd * vlr
			s.itens = append(s.itens, map[string]string{"NUNOTA": nunota, "SEQUENCIA": strconv.Itoa(i + 1), "CODPROD": str(it, "CODPROD"),
				"QTDNEG": str(it, "QTDNEG"), "QTDENTREGUE": "0", "CODVOL": str(it, "CODVOL"), "VLRUNIT": strconv.FormatFloat(vlr, 'f', 2, 64),
				"VLRTOT": strconv.FormatFloat(qtd*vlr, 'f', 2, 64), "PENDENTE": "S", "CODLOCALORIG": str(it, "CODLOCALORIG")})
		}
		s.notas[nunota] = map[string]string{"NUNOTA": nunota, "NUMNOTA": "0", "CODTIPOPER": str(cab, "CODTIPOPER"), "TIPMOV": str(cab, "TIPMOV"), "CODEMP": str(cab, "CODEMP"),
			"CODPARC": str(cab, "CODPARC"), "DTNEG": str(cab, "DTNEG"), "STATUSNOTA": "A", "PENDENTE": "S",
			"VLRNOTA": strconv.FormatFloat(total, 'f', 2, 64), "CODCENCUS": str(cab, "CODCENCUS"), "OBSERVACAO": str(cab, "OBSERVACAO")}
		return ok(map[string]any{"pk": map[string]any{"NUNOTA": map[string]string{"$": nunota}}}), nil

	case "DatasetSP.save":
		var rb struct {
			EntityName string   `json:"entityName"`
			Fields     []string `json:"fields"`
			Records    []struct {
				PK     map[string]any    `json:"pk"`
				Values map[string]string `json:"values"`
			} `json:"records"`
		}
		_ = json.Unmarshal(env.RequestBody, &rb)
		if rb.EntityName != "Produto" {
			return falha(fmt.Sprintf("Entidade %s não pode ser gravada no simulador.", rb.EntityName)), nil
		}
		if len(rb.Records) != 1 || rb.Records[0].PK != nil {
			return falha("O simulador só inclui um produto por vez."), nil
		}
		novo := map[string]string{}
		for i, f := range rb.Fields {
			novo[f] = rb.Records[0].Values[strconv.Itoa(i)]
		}
		for _, obrig := range []string{"DESCRPROD", "CODVOL", "CODGRUPOPROD"} {
			if novo[obrig] == "" {
				return falha("Campo " + obrig + " obrigatório."), nil
			}
		}
		novo["CODPROD"] = strconv.Itoa(s.proxProd)
		s.proxProd++
		s.produtos = append(s.produtos, novo)
		linha := make([]any, len(rb.Fields))
		for i, f := range rb.Fields {
			linha[i] = novo[f]
		}
		return ok(map[string]any{"result": [][]any{linha}}), nil

	case "DbExplorerSP.executeQuery":
		rows := [][]any{}
		for _, p := range catalogoSim[:5] {
			n, _ := strconv.Atoi(p.CODPROD)
			rows = append(rows, []any{n, p.DESCRPROD})
		}
		return ok(map[string]any{"fieldsMetadata": []map[string]string{{"name": "CODPROD"}, {"name": "DESCRPROD"}}, "rows": rows}), nil
	}
	return falha(fmt.Sprintf("Serviço %s não existe no simulador.", nome)), nil
}
