// Package sankhya é o cliente da API Gateway do Sankhya (api.sankhya.com.br).
//
// Autenticação (escolhida em Configurações):
//   - oauth : POST {base}/authenticate (x-www-form-urlencoded: client_id, client_secret,
//     grant_type=client_credentials) com o header X-Token = token do gateway → {access_token, expires_in}
//   - legado: POST {base}/login com os headers token, appkey, username, password → {bearerToken}
//
// Serviços: POST {base}/gateway/v1/{modulo}/service.sbr?serviceName=X&outputType=json
//
// SEGURANÇA: só os serviços de ServicosPermitidos podem ser chamados. CACSP.confirmarNota NÃO está
// na lista: a solicitação é criada e fica pendente — a liberação é sempre feita por uma pessoa.
package sankhya

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ServicosPermitidos: serviço → módulo do gateway.
var ServicosPermitidos = map[string]string{
	"CRUDServiceProvider.loadRecords": "mge",
	"DbExplorerSP.executeQuery":       "mge",
	"CACSP.incluirNota":               "mgecom",
	// só usado por CadastrarProduto (entidade Produto fixa no código)
	"DatasetSP.save": "mge",
}

// Config é a conexão com o Sankhya (segredos já decifrados).
type Config struct {
	BaseURL      string
	Auth         string // oauth | legado
	AuthPath     string
	Token        string // X-Token / token do gateway
	ClientID     string
	ClientSecret string
	AppKey       string
	Usuario      string
	Senha        string
	Timeout      time.Duration

	CamposProduto    []string
	CamposReferencia []string
	Solicitacao      Padroes
	Requisicao       Padroes
	Cadastro         PadroesCadastro
	Compras          Compras
}

// Padroes da solicitação de compra (Configurações → Solicitação).
type Padroes struct {
	CodTipOper   string `json:"codtipoper"`
	CodTipVenda  string `json:"codtipvenda"`
	CodEmp       string `json:"codemp"`
	CodParc      string `json:"codparc"`
	CodCenCus    string `json:"codcencus"`
	CodNat       string `json:"codnat"`
	CodVend      string `json:"codvend"`
	CodLocalOrig string `json:"codlocalorig"`
	// TipMov sobrescreve o tipo de movimento; vazio = lido da própria TOP no Sankhya
	TipMov string `json:"tipmov"`
}

// Completa diz se há credenciais suficientes para falar com o Sankhya de verdade.
func (c Config) Completa() bool {
	if c.Auth == "legado" {
		return c.Token != "" && c.AppKey != "" && c.Usuario != "" && c.Senha != ""
	}
	return c.Token != "" && c.ClientID != "" && c.ClientSecret != ""
}

// Erro de negócio ou de comunicação com o Sankhya (mensagem pronta para o usuário).
type Erro struct{ Msg string }

func (e *Erro) Error() string { return e.Msg }

func erro(f string, a ...any) error { return &Erro{Msg: fmt.Sprintf(f, a...)} }

// Cliente fala com um gateway Sankhya.
type Cliente struct {
	cfg  Config
	http *http.Client
	base string

	mu     sync.Mutex
	bearer string
	expira time.Time

	camposProduto    []string
	camposReferencia []string

	tops sync.Map // CODTIPOPER → Registro (cache de DadosTOP)
}

var reIdent = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,40}$`)

func identificadores(lista, padrao []string) ([]string, error) {
	if len(lista) == 0 {
		lista = padrao
	}
	out := make([]string, 0, len(lista))
	for _, c := range lista {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c == "" {
			continue
		}
		// nomes de campo vão na expressão: só identificadores simples
		if !reIdent.MatchString(c) {
			return nil, erro("Nome de campo inválido: %s", c)
		}
		out = append(out, c)
	}
	return out, nil
}

// Novo cria o cliente. transport nil usa o padrão (o simulado passa o próprio).
func Novo(cfg Config, transport http.RoundTripper) (*Cliente, error) {
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.Auth == "" {
		cfg.Auth = "oauth"
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = "https://api.sankhya.com.br"
	}
	cp, err := identificadores(cfg.CamposProduto, []string{"CODPROD", "DESCRPROD", "REFERENCIA", "REFFORN", "MARCA", "CODVOL", "ATIVO"})
	if err != nil {
		return nil, err
	}
	cr, err := identificadores(cfg.CamposReferencia, []string{"REFERENCIA", "REFFORN"})
	if err != nil {
		return nil, err
	}
	return &Cliente{
		cfg:              cfg,
		base:             base,
		http:             &http.Client{Timeout: cfg.Timeout, Transport: transport},
		camposProduto:    cp,
		camposReferencia: cr,
	}, nil
}

type resposta struct {
	status int
	corpo  []byte
}

func (c *Cliente) enviar(ctx context.Context, req *http.Request) (resposta, error) {
	req = req.WithContext(ctx)
	r, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Timeout") {
			return resposta{}, erro("Sem resposta do Sankhya (tempo esgotado).")
		}
		return resposta{}, erro("Sem resposta do Sankhya (%v).", err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 20<<20))
	return resposta{status: r.StatusCode, corpo: b}, nil
}

func (c *Cliente) autenticar(ctx context.Context) error {
	cfg := c.cfg
	if cfg.Auth == "legado" {
		if cfg.Token == "" || cfg.AppKey == "" || cfg.Usuario == "" || cfg.Senha == "" {
			return erro("Credenciais incompletas (token, appkey, usuário e senha).")
		}
		path := cfg.AuthPath
		if path == "" {
			path = "/login"
		}
		req, _ := http.NewRequest(http.MethodPost, c.base+path, nil)
		req.Header.Set("token", cfg.Token)
		req.Header.Set("appkey", cfg.AppKey)
		req.Header.Set("username", cfg.Usuario)
		req.Header.Set("password", cfg.Senha)
		r, err := c.enviar(ctx, req)
		if err != nil {
			return err
		}
		var out struct {
			BearerToken string `json:"bearerToken"`
		}
		_ = json.Unmarshal(r.corpo, &out)
		if r.status >= 400 || out.BearerToken == "" {
			return erro("Login no Sankhya recusado (HTTP %d)%s", r.status, motivo(r.corpo))
		}
		// o gateway expira o bearer por inatividade; renovamos a cada 20 min
		c.bearer, c.expira = out.BearerToken, time.Now().Add(20*time.Minute)
		return nil
	}

	if cfg.Token == "" || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return erro("Credenciais incompletas (X-Token, client_id e client_secret).")
	}
	path := cfg.AuthPath
	if path == "" {
		path = "/authenticate"
	}
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {cfg.ClientID}, "client_secret": {cfg.ClientSecret}}
	req, _ := http.NewRequest(http.MethodPost, c.base+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Token", cfg.Token)
	r, err := c.enviar(ctx, req)
	if err != nil {
		return err
	}
	var out struct {
		AccessToken string  `json:"access_token"`
		ExpiresIn   float64 `json:"expires_in"`
	}
	_ = json.Unmarshal(r.corpo, &out)
	if r.status >= 400 || out.AccessToken == "" {
		return erro("Autenticação no Sankhya recusada (HTTP %d)%s", r.status, motivo(r.corpo))
	}
	ttl := out.ExpiresIn
	if ttl <= 0 {
		ttl = 300
	}
	ttl = max(60, ttl-30)
	c.bearer, c.expira = out.AccessToken, time.Now().Add(time.Duration(ttl)*time.Second)
	return nil
}

func (c *Cliente) token(ctx context.Context, renovar bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if renovar || c.bearer == "" || time.Now().After(c.expira) {
		if err := c.autenticar(ctx); err != nil {
			return "", err
		}
	}
	return c.bearer, nil
}

// Servico chama um serviço permitido. Renova o login uma vez se a sessão expirou.
func (c *Cliente) Servico(ctx context.Context, nome string, requestBody any) (json.RawMessage, error) {
	modulo, ok := ServicosPermitidos[nome]
	if !ok {
		return nil, erro("Serviço não permitido por esta ferramenta: %s", nome)
	}
	corpo, _ := json.Marshal(map[string]any{"serviceName": nome, "requestBody": requestBody})
	u := fmt.Sprintf("%s/gateway/v1/%s/service.sbr?serviceName=%s&outputType=json", c.base, modulo, url.QueryEscape(nome))

	for tentativa := 0; tentativa < 2; tentativa++ {
		bearer, err := c.token(ctx, tentativa > 0)
		if err != nil {
			return nil, err
		}
		req, _ := http.NewRequest(http.MethodPost, u, bytes.NewReader(corpo))
		req.Header.Set("Authorization", "Bearer "+bearer)
		req.Header.Set("Content-Type", "application/json")
		r, err := c.enviar(ctx, req)
		if err != nil {
			return nil, err
		}
		var out struct {
			Status        any             `json:"status"`
			StatusMessage string          `json:"statusMessage"`
			ResponseBody  json.RawMessage `json:"responseBody"`
		}
		jsonOk := json.Unmarshal(r.corpo, &out) == nil
		status := fmt.Sprint(out.Status)
		if (r.status == 401 || r.status == 403 || status == "3") && tentativa == 0 {
			continue
		}
		if r.status >= 400 || !jsonOk {
			return nil, erro("Erro HTTP %d do Sankhya em %s.", r.status, nome)
		}
		if status != "1" {
			msg := out.StatusMessage
			if msg == "" {
				msg = "erro sem mensagem"
			}
			return nil, erro("Sankhya: %s", msg)
		}
		if len(out.ResponseBody) == 0 {
			return json.RawMessage(`{}`), nil
		}
		return out.ResponseBody, nil
	}
	return nil, erro("Sessão do Sankhya expirada.")
}

// Registro é uma linha devolvida pelo Sankhya (valores como texto; nil quando vazio).
type Registro map[string]any

// Pagina é o resultado de loadRecords.
type Pagina struct {
	Registros []Registro
	Total     int
	TemMais   bool
}

func lista(raw json.RawMessage) []json.RawMessage {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] == '[' {
		var l []json.RawMessage
		_ = json.Unmarshal(raw, &l)
		return l
	}
	return []json.RawMessage{raw}
}

// ParseLoadRecords converte a resposta de CRUDServiceProvider.loadRecords. O Sankhya devolve
// entity como objeto (1 registro) ou array, campos f0..fN no formato {"$":"valor"} (ou {} quando
// nulo) e os nomes em metadata.fields.field.
func ParseLoadRecords(responseBody json.RawMessage) Pagina {
	var rb struct {
		Entities *struct {
			Total         any `json:"total"`
			HasMoreResult any `json:"hasMoreResult"`
			Metadata      struct {
				Fields struct {
					Field json.RawMessage `json:"field"`
				} `json:"fields"`
			} `json:"metadata"`
			Entity json.RawMessage `json:"entity"`
		} `json:"entities"`
	}
	if json.Unmarshal(responseBody, &rb) != nil || rb.Entities == nil {
		return Pagina{Registros: []Registro{}}
	}
	var nomes []string
	for _, f := range lista(rb.Entities.Metadata.Fields.Field) {
		var x struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(f, &x)
		nomes = append(nomes, x.Name)
	}
	regs := []Registro{}
	for _, e := range lista(rb.Entities.Entity) {
		var campos map[string]map[string]any
		_ = json.Unmarshal(e, &campos)
		r := Registro{}
		for i, n := range nomes {
			if v, ok := campos["f"+strconv.Itoa(i)]["$"]; ok {
				r[n] = fmt.Sprint(v)
			} else {
				r[n] = nil
			}
		}
		regs = append(regs, r)
	}
	total, err := strconv.Atoi(fmt.Sprint(rb.Entities.Total))
	if err != nil {
		total = len(regs)
	}
	return Pagina{Registros: regs, Total: total, TemMais: fmt.Sprint(rb.Entities.HasMoreResult) == "true"}
}

type param struct {
	valor string
	tipo  string // S (texto) | I (inteiro)
}

func v(x any) map[string]string { return map[string]string{"$": fmt.Sprint(x)} }

func (c *Cliente) loadRecords(ctx context.Context, entidade string, campos []string, expr string, params []param) (Pagina, error) {
	return c.loadRecordsPagina(ctx, entidade, campos, expr, params, 0)
}

// loadRecordsPagina lê uma página (offsetPage) do loadRecords.
func (c *Cliente) loadRecordsPagina(ctx context.Context, entidade string, campos []string, expr string, params []param, pagina int) (Pagina, error) {
	ds := map[string]any{
		"rootEntity":                entidade,
		"includePresentationFields": "N",
		"offsetPage":                strconv.Itoa(pagina),
		"entity":                    map[string]any{"fieldset": map[string]any{"list": strings.Join(campos, ",")}},
	}
	if expr != "" {
		ps := make([]map[string]string, 0, len(params))
		for _, p := range params {
			t := p.tipo
			if t == "" {
				t = "S"
			}
			ps = append(ps, map[string]string{"$": p.valor, "type": t})
		}
		ds["criteria"] = map[string]any{"expression": v(expr), "parameter": ps}
	}
	rb, err := c.Servico(ctx, "CRUDServiceProvider.loadRecords", map[string]any{"dataSet": ds})
	if err != nil {
		return Pagina{}, err
	}
	return ParseLoadRecords(rb), nil
}

// like monta o parâmetro de LIKE (o valor vai como parâmetro, nunca concatenado na expressão).
func like(t string) string {
	return "%" + strings.Join(strings.Fields(strings.ToUpper(t)), "%") + "%"
}

var soDigitos = regexp.MustCompile(`^\d+$`)

// TestarConexao autentica do zero e lê uma amostra de produtos.
func (c *Cliente) TestarConexao(ctx context.Context) ([]Registro, error) {
	if _, err := c.token(ctx, true); err != nil {
		return nil, err
	}
	p, err := c.loadRecords(ctx, "Produto", []string{"CODPROD", "DESCRPROD"}, "this.CODPROD > 0", nil)
	if err != nil {
		return nil, err
	}
	if len(p.Registros) > 3 {
		p.Registros = p.Registros[:3]
	}
	return p.Registros, nil
}

// ResultadoProdutos de BuscarProdutos.
type ResultadoProdutos struct {
	Produtos []Registro `json:"produtos"`
	Total    int        `json:"total"`
	TemMais  bool       `json:"tem_mais"`
}

// BuscarProdutos procura por descrição (todas as palavras), código interno exato ou referência.
func (c *Cliente) BuscarProdutos(ctx context.Context, termo string, limite int, somenteAtivos bool) (ResultadoProdutos, error) {
	t := strings.TrimSpace(termo)
	if t == "" {
		return ResultadoProdutos{}, erro("Informe um termo de busca.")
	}
	limite = min(max(limite, 1), 50)
	palavras := strings.Fields(t)
	if len(palavras) > 6 {
		palavras = palavras[:6]
	}
	var conds, likes []string
	var params []param
	for _, p := range palavras {
		likes = append(likes, "UPPER(this.DESCRPROD) LIKE ?")
		params = append(params, param{valor: like(p)})
	}
	conds = append(conds, "("+strings.Join(likes, " AND ")+")")
	for _, campo := range c.camposReferencia {
		conds = append(conds, "UPPER(this."+campo+") = ?")
		params = append(params, param{valor: strings.ToUpper(t)})
	}
	if soDigitos.MatchString(t) {
		conds = append(conds, "this.CODPROD = ?")
		params = append(params, param{valor: t, tipo: "I"})
	}
	expr := "(" + strings.Join(conds, " OR ") + ")"
	if somenteAtivos {
		expr += " AND this.ATIVO = 'S'"
	}
	p, err := c.loadRecords(ctx, "Produto", c.camposProduto, expr, params)
	if err != nil {
		return ResultadoProdutos{}, err
	}
	out := ResultadoProdutos{Produtos: p.Registros, Total: p.Total, TemMais: p.TemMais}
	if len(out.Produtos) > limite {
		out.Produtos, out.TemMais = out.Produtos[:limite], true
	}
	return out, nil
}

// ObterProduto pelo CODPROD (nil se não existe).
func (c *Cliente) ObterProduto(ctx context.Context, codprod int64) (Registro, error) {
	p, err := c.loadRecords(ctx, "Produto", c.camposProduto, "this.CODPROD = ?", []param{{valor: strconv.FormatInt(codprod, 10), tipo: "I"}})
	if err != nil || len(p.Registros) == 0 {
		return nil, err
	}
	return p.Registros[0], nil
}

// BuscarParceiros por nome, razão social, CNPJ/CPF ou CODPARC.
func (c *Cliente) BuscarParceiros(ctx context.Context, termo string, limite int) (map[string]any, error) {
	t := strings.TrimSpace(termo)
	if t == "" {
		return nil, erro("Informe um termo de busca.")
	}
	limite = min(max(limite, 1), 30)
	digitos := regexp.MustCompile(`\D`).ReplaceAllString(t, "")
	conds := []string{"UPPER(this.NOMEPARC) LIKE ?", "UPPER(this.RAZAOSOCIAL) LIKE ?"}
	params := []param{{valor: like(t)}, {valor: like(t)}}
	if len(digitos) >= 11 {
		conds = append(conds, "this.CGC_CPF = ?")
		params = append(params, param{valor: digitos})
	}
	if soDigitos.MatchString(t) && len(t) < 11 {
		conds = append(conds, "this.CODPARC = ?")
		params = append(params, param{valor: t, tipo: "I"})
	}
	p, err := c.loadRecords(ctx, "Parceiro", []string{"CODPARC", "NOMEPARC", "RAZAOSOCIAL", "CGC_CPF", "ATIVO"}, "("+strings.Join(conds, " OR ")+")", params)
	if err != nil {
		return nil, err
	}
	if len(p.Registros) > limite {
		p.Registros = p.Registros[:limite]
	}
	return map[string]any{"parceiros": p.Registros, "total": p.Total}, nil
}

// ItemSolicitacao de uma solicitação de compra.
type ItemSolicitacao struct {
	CodProd       int64    `json:"codprod"`
	Quantidade    float64  `json:"quantidade"`
	CodVol        string   `json:"codvol,omitempty"`
	ValorUnitario *float64 `json:"valor_unitario,omitempty"`
	Observacao    string   `json:"observacao,omitempty"`
}

// Solicitacao a criar; campos vazios usam os padrões configurados.
type Solicitacao struct {
	Itens      []ItemSolicitacao `json:"itens"`
	Observacao string            `json:"observacao,omitempty"`
	Padroes
	DtNeg string `json:"-"`
}

// SolicitacaoCriada é o retorno de CriarSolicitacao.
type SolicitacaoCriada struct {
	NUNOTA   string `json:"nunota"`
	Itens    int    `json:"itens"`
	Situacao string `json:"situacao"`
}

// DataSankhya em dd/mm/aaaa, fuso de São Paulo.
func DataSankhya(t time.Time) string {
	if loc, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		t = t.In(loc)
	}
	return t.Format("02/01/2006")
}

func primeiro(a ...string) string {
	for _, x := range a {
		if strings.TrimSpace(x) != "" {
			return strings.TrimSpace(x)
		}
	}
	return ""
}

func limitar(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// CriarSolicitacao inclui a solicitação de compra (TOP da solicitação). NUNCA confirma: fica pendente.
func (c *Cliente) CriarSolicitacao(ctx context.Context, s Solicitacao) (SolicitacaoCriada, error) {
	if primeiro(s.CodTipOper, c.cfg.Solicitacao.CodTipOper) == "" {
		return SolicitacaoCriada{}, erro("Configure a TOP (tipo de operação) da solicitação de compra em Configurações.")
	}
	return c.incluirMovimento(ctx, c.cfg.Solicitacao, s, "pendente de liberação")
}

// CriarRequisicao inclui a requisição de materiais ao almoxarifado (TOP da requisição). Também
// fica pendente: o atendimento/confirmação é feito no Sankhya.
func (c *Cliente) CriarRequisicao(ctx context.Context, s Solicitacao) (SolicitacaoCriada, error) {
	p := c.cfg.Requisicao
	if primeiro(s.CodTipOper, p.CodTipOper) == "" {
		return SolicitacaoCriada{}, erro("Configure a TOP da requisição de materiais em Configurações → Compras e almoxarifado.")
	}
	if primeiro(s.CodLocalOrig, p.CodLocalOrig) == "" {
		return SolicitacaoCriada{}, erro("Configure o local de estoque do almoxarifado (CODLOCAL) da requisição em Configurações.")
	}
	return c.incluirMovimento(ctx, p, s, "pendente de atendimento")
}

// incluirMovimento grava a nota via CACSP.incluirNota com os padrões do tipo de operação.
func (c *Cliente) incluirMovimento(ctx context.Context, p Padroes, s Solicitacao, situacao string) (SolicitacaoCriada, error) {
	top := primeiro(s.CodTipOper, p.CodTipOper)
	if !soDigitos.MatchString(top) {
		return SolicitacaoCriada{}, erro("TOP inválida: %s", top)
	}
	if len(s.Itens) == 0 {
		return SolicitacaoCriada{}, erro("A solicitação precisa de ao menos um item.")
	}
	if len(s.Itens) > 200 {
		return SolicitacaoCriada{}, erro("Máximo de 200 itens por solicitação.")
	}
	tipmov := primeiro(s.TipMov, p.TipMov)
	if tipmov == "" {
		t, err := c.DadosTOP(ctx, top)
		if err != nil {
			return SolicitacaoCriada{}, err
		}
		if t == nil {
			return SolicitacaoCriada{}, erro("A TOP %s não existe no Sankhya.", top)
		}
		tipmov = fmt.Sprint(t["TIPMOV"])
	}
	cab := map[string]any{
		"NUNOTA":     map[string]any{},
		"CODTIPOPER": v(top),
		"TIPMOV":     v(tipmov),
		"CODEMP":     v(primeiro(s.CodEmp, p.CodEmp, "1")),
		"DTNEG":      v(primeiro(s.DtNeg, DataSankhya(time.Now()))),
		"CODVEND":    v(primeiro(s.CodVend, p.CodVend, "0")),
	}
	opcional := map[string]string{
		"CODPARC":     primeiro(s.CodParc, p.CodParc),
		"CODTIPVENDA": primeiro(s.CodTipVenda, p.CodTipVenda),
		"CODCENCUS":   primeiro(s.CodCenCus, p.CodCenCus),
		"CODNAT":      primeiro(s.CodNat, p.CodNat),
	}
	for k, val := range opcional {
		if val != "" {
			cab[k] = v(val)
		}
	}
	if s.Observacao != "" {
		cab["OBSERVACAO"] = v(limitar(s.Observacao, 4000))
	}
	local := primeiro(s.CodLocalOrig, p.CodLocalOrig, "0")
	informarPreco := false
	itens := make([]map[string]any, 0, len(s.Itens))
	for _, i := range s.Itens {
		if i.CodProd <= 0 || i.Quantidade <= 0 {
			return SolicitacaoCriada{}, erro("Cada item precisa de codprod e quantidade maior que zero.")
		}
		it := map[string]any{
			"NUNOTA":       map[string]any{},
			"CODPROD":      v(i.CodProd),
			"QTDNEG":       v(strconv.FormatFloat(i.Quantidade, 'f', -1, 64)),
			"CODLOCALORIG": v(local),
		}
		if i.CodVol != "" {
			it["CODVOL"] = v(i.CodVol)
		}
		if i.ValorUnitario != nil {
			informarPreco = true
			it["VLRUNIT"] = v(strconv.FormatFloat(*i.ValorUnitario, 'f', -1, 64))
		}
		if i.Observacao != "" {
			it["OBSERVACAO"] = v(limitar(i.Observacao, 500))
		}
		itens = append(itens, it)
	}
	ip := "False"
	if informarPreco {
		ip = "True"
	}
	rb, err := c.Servico(ctx, "CACSP.incluirNota", map[string]any{
		"nota": map[string]any{"cabecalho": cab, "itens": map[string]any{"INFORMARPRECO": ip, "item": itens}},
	})
	if err != nil {
		return SolicitacaoCriada{}, err
	}
	var out struct {
		Pk struct {
			NUNOTA json.RawMessage `json:"NUNOTA"`
		} `json:"pk"`
	}
	_ = json.Unmarshal(rb, &out)
	nunota := ""
	var obj map[string]any
	if json.Unmarshal(out.Pk.NUNOTA, &obj) == nil && obj["$"] != nil {
		nunota = fmt.Sprint(obj["$"])
	} else {
		nunota = strings.Trim(string(out.Pk.NUNOTA), `"`)
	}
	if nunota == "" || nunota == "null" {
		return SolicitacaoCriada{}, erro("O Sankhya não devolveu o número único (NUNOTA).")
	}
	return SolicitacaoCriada{NUNOTA: nunota, Itens: len(itens), Situacao: situacao}, nil
}

var reSelect = regexp.MustCompile(`(?is)^(select|with)\s`)

// ConsultarSQL executa um SELECT via DbExplorerSP (só quando liberado na configuração).
func (c *Cliente) ConsultarSQL(ctx context.Context, sql string, limite int) (map[string]any, error) {
	s := strings.TrimRight(strings.TrimSpace(sql), "; \n\t")
	if !reSelect.MatchString(s) || strings.Contains(s, ";") {
		return nil, erro("Somente uma consulta SELECT é permitida.")
	}
	limite = min(max(limite, 1), 500)
	rb, err := c.Servico(ctx, "DbExplorerSP.executeQuery", map[string]any{"sql": s})
	if err != nil {
		return nil, err
	}
	var out struct {
		FieldsMetadata []struct {
			Name string `json:"name"`
		} `json:"fieldsMetadata"`
		Rows [][]any `json:"rows"`
	}
	_ = json.Unmarshal(rb, &out)
	nomes := make([]string, len(out.FieldsMetadata))
	for i, f := range out.FieldsMetadata {
		nomes[i] = f.Name
	}
	linhas := []map[string]any{}
	for i, row := range out.Rows {
		if i >= limite {
			break
		}
		l := map[string]any{}
		for j, n := range nomes {
			if j < len(row) {
				l[n] = row[j]
			}
		}
		linhas = append(linhas, l)
	}
	return map[string]any{"colunas": nomes, "linhas": linhas, "total": len(out.Rows)}, nil
}

// motivo resume o que o Sankhya disse ao recusar o login (sem ecoar credenciais: o corpo é a
// resposta dele). Ajuda a saber se é client_id/secret, X-Token ou usuário integrador.
func motivo(corpo []byte) string {
	var j map[string]any
	partes := []string{}
	if json.Unmarshal(corpo, &j) == nil {
		for _, k := range []string{"error", "error_description", "message", "statusMessage", "mensagem", "detail"} {
			if v, ok := j[k].(string); ok && strings.TrimSpace(v) != "" {
				partes = append(partes, strings.TrimSpace(v))
			}
		}
		if e, ok := j["error"].(map[string]any); ok {
			for _, k := range []string{"code", "message", "descricao"} {
				if v, ok := e[k].(string); ok && v != "" {
					partes = append(partes, v)
				}
			}
		}
	} else if t := strings.TrimSpace(string(corpo)); t != "" && !strings.HasPrefix(t, "<") {
		partes = append(partes, t)
	}
	if len(partes) == 0 {
		return "."
	}
	m := strings.Join(partes, " · ")
	if r := []rune(m); len(r) > 300 {
		m = string(r[:300]) + "…"
	}
	return ": " + m
}
