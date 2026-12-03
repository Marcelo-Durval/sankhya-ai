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

// Simulado implementa http.RoundTripper.
type Simulado struct {
	mu       sync.Mutex
	notas    map[string]map[string]string
	proximo  int
	Chamadas []Chamada
	// Falhar401 faz o próximo serviço responder 401 (testa a renovação do login).
	Falhar401 bool
}

// NovoSimulado cria um gateway simulado vazio.
func NovoSimulado() *Simulado {
	return &Simulado{notas: map[string]map[string]string{}, proximo: 50001}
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

func filtrar(base []map[string]string, params []map[string]string, texto, iguais []string) []map[string]string {
	if len(params) == 0 {
		return base
	}
	var likes [][]string
	var eqs []string
	for _, p := range params {
		val := strings.ToUpper(p["$"])
		if strings.HasPrefix(val, "%") {
			likes = append(likes, strings.Split(strings.Trim(val, "%"), "%"))
		} else {
			eqs = append(eqs, val)
		}
	}
	out := []map[string]string{}
	for _, r := range base {
		var sb strings.Builder
		for _, c := range texto {
			sb.WriteString(strings.ToUpper(r[c]) + " ")
		}
		t := sb.String()
		okLike := len(likes) > 0
		for _, partes := range likes {
			for _, p := range partes {
				if !strings.Contains(t, p) {
					okLike = false
				}
			}
		}
		okEq := false
		for _, x := range eqs {
			for _, c := range iguais {
				if strings.ToUpper(r[c]) == x {
					okEq = true
				}
			}
		}
		if okLike || okEq {
			out = append(out, r)
		}
	}
	return out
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
					Parameter []map[string]string `json:"parameter"`
				} `json:"criteria"`
			} `json:"dataSet"`
		}
		_ = json.Unmarshal(env.RequestBody, &rb)
		campos := strings.Split(rb.DataSet.Entity.Fieldset.List, ",")
		params := rb.DataSet.Criteria.Parameter
		var base []map[string]string
		switch rb.DataSet.RootEntity {
		case "Produto":
			for _, p := range catalogoSim {
				base = append(base, p.mapa())
			}
			base = filtrar(base, params, []string{"DESCRPROD"}, []string{"CODPROD", "REFERENCIA", "REFFORN"})
		case "Parceiro":
			base = filtrar(parceirosSim, params, []string{"NOMEPARC", "RAZAOSOCIAL"}, []string{"CODPARC", "CGC_CPF"})
		case "CabecalhoNota":
			for _, p := range params {
				if n, ok := s.notas[p["$"]]; ok {
					base = append(base, n)
				}
			}
		default:
			return falha(fmt.Sprintf("Entidade %s não existe no simulador.", rb.DataSet.RootEntity)), nil
		}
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
		for _, it := range rb.Nota.Itens.Item {
			cod := fmt.Sprint(it["CODPROD"]["$"])
			if !slices.ContainsFunc(catalogoSim, func(p produtoSim) bool { return p.CODPROD == cod }) {
				return falha(fmt.Sprintf("Produto %s não encontrado.", cod)), nil
			}
		}
		nunota := strconv.Itoa(s.proximo)
		s.proximo++
		cab := rb.Nota.Cabecalho
		str := func(k string) string {
			if x, ok := cab[k]["$"]; ok {
				return fmt.Sprint(x)
			}
			return ""
		}
		s.notas[nunota] = map[string]string{"NUNOTA": nunota, "NUMNOTA": "0", "CODTIPOPER": str("CODTIPOPER"),
			"CODPARC": str("CODPARC"), "DTNEG": str("DTNEG"), "STATUSNOTA": "A", "PENDENTE": "S", "VLRNOTA": "0"}
		return ok(map[string]any{"pk": map[string]any{"NUNOTA": map[string]string{"$": nunota}}}), nil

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
