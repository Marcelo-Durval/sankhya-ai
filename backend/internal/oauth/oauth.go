// Package oauth é o servidor de autorização OAuth 2.1 do conector MCP.
//
// Fluxo (o mesmo que o claude.ai usa em "Adicionar conector personalizado"):
//  1. o Claude chama /mcp sem token, recebe 401 e descobre os metadados
//     (/.well-known/oauth-protected-resource e /.well-known/oauth-authorization-server);
//  2. registra-se em /oauth/register (registro dinâmico, RFC 7591);
//  3. abre /oauth/authorize no navegador: a pessoa entra com o próprio usuário desta aplicação e
//     clica em Permitir (tela /autorizar);
//  4. troca o código por tokens em /oauth/token (PKCE S256 obrigatório) e renova com refresh_token.
//
// Tokens e segredos só ficam no banco como hash SHA-256. O código de autorização vive só na
// memória (vale 2 minutos e é de uso único).
package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

const (
	PrefixoAcesso    = "sko_"
	prefixoRenovacao = "skr_"
	Escopo           = "sankhya"

	DuracaoAcesso    = 8 * time.Hour
	DuracaoRenovacao = 60 * 24 * time.Hour
	duracaoCodigo    = 2 * time.Minute
	maxClientes      = 500
)

// Erro no formato da RFC 6749 (error, error_description).
type Erro struct {
	Codigo    string
	Descricao string
}

func (e *Erro) Error() string { return e.Codigo + ": " + e.Descricao }

func erro(c, d string) *Erro { return &Erro{c, d} }

func aleatorio(prefixo string, n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefixo + base64.RawURLEncoding.EncodeToString(b)
}

func Hash(v string) string {
	h := sha256.Sum256([]byte(v))
	return hex.EncodeToString(h[:])
}

// --- registro de clientes

// Registro é o pedido de registro dinâmico (campos que usamos).
type Registro struct {
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
}

// RedirectValido: https em qualquer host, ou http só no próprio computador (Claude Desktop/Code).
func RedirectValido(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.Fragment != "" || u.User != nil || len(s) > 500 {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		h := u.Hostname()
		if h == "localhost" {
			return true
		}
		ip := net.ParseIP(h)
		return ip != nil && ip.IsLoopback()
	}
	return false
}

// Registrar grava um cliente novo e devolve a resposta da RFC 7591.
func Registrar(app core.App, r Registro) (map[string]any, error) {
	if len(r.RedirectURIs) == 0 || len(r.RedirectURIs) > 10 {
		return nil, erro("invalid_redirect_uri", "Informe de 1 a 10 redirect_uris.")
	}
	for _, u := range r.RedirectURIs {
		if !RedirectValido(u) {
			return nil, erro("invalid_redirect_uri", "redirect_uri não permitido: "+u)
		}
	}
	for _, g := range r.GrantTypes {
		if g != "authorization_code" && g != "refresh_token" {
			return nil, erro("invalid_client_metadata", "grant_type não suportado: "+g)
		}
	}
	for _, t := range r.ResponseTypes {
		if t != "code" {
			return nil, erro("invalid_client_metadata", "response_type não suportado: "+t)
		}
	}
	metodo := r.TokenEndpointAuthMethod
	switch metodo {
	case "":
		metodo = "none"
	case "none", "client_secret_post", "client_secret_basic":
	default:
		return nil, erro("invalid_client_metadata", "token_endpoint_auth_method não suportado: "+metodo)
	}
	nome := strings.TrimSpace(r.ClientName)
	if nome == "" {
		nome = "Cliente MCP"
	}
	if len([]rune(nome)) > 120 {
		nome = string([]rune(nome)[:120])
	}
	limparClientes(app)

	col, err := app.FindCollectionByNameOrId("oauth_clientes")
	if err != nil {
		return nil, err
	}
	id := aleatorio("mcp_", 18)
	rec := core.NewRecord(col)
	rec.Set("client_id", id)
	rec.Set("nome", nome)
	rec.Set("redirect_uris", r.RedirectURIs)
	rec.Set("metodo_auth", metodo)
	var segredo string
	if metodo != "none" {
		segredo = aleatorio("", 32)
		rec.Set("segredo_hash", Hash(segredo))
	}
	if err := app.Save(rec); err != nil {
		return nil, err
	}
	out := map[string]any{
		"client_id":                  id,
		"client_id_issued_at":        time.Now().Unix(),
		"client_name":                nome,
		"redirect_uris":              r.RedirectURIs,
		"token_endpoint_auth_method": metodo,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"scope":                      Escopo,
	}
	if segredo != "" {
		out["client_secret"] = segredo
		out["client_secret_expires_at"] = 0
	}
	return out, nil
}

// limparClientes mantém a tabela pequena: acima do limite, apaga os mais antigos sem conexão.
func limparClientes(app core.App) {
	n, err := app.CountRecords("oauth_clientes")
	if err != nil || n < maxClientes {
		return
	}
	recs, err := app.FindRecordsByFilter("oauth_clientes", "", "created", 100, 0)
	if err != nil {
		return
	}
	for _, r := range recs {
		if c, _ := app.CountRecords("oauth_conexoes", dbx.HashExp{"client_id": r.GetString("client_id")}); c == 0 {
			_ = app.Delete(r)
		}
	}
}

// Cliente é um cliente registrado.
type Cliente struct {
	ID        string
	Nome      string
	Redirects []string
	Metodo    string
	segredo   string
}

// BuscarCliente devolve o cliente (nil se não existe).
func BuscarCliente(app core.App, id string) *Cliente {
	if id == "" || len(id) > 80 {
		return nil
	}
	rec, err := app.FindFirstRecordByData("oauth_clientes", "client_id", id)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			app.Logger().Error("oauth: falha ao buscar cliente", "erro", err)
		}
		return nil
	}
	var uris []string
	_ = json.Unmarshal([]byte(rec.GetString("redirect_uris")), &uris)
	return &Cliente{ID: id, Nome: rec.GetString("nome"), Redirects: uris, Metodo: rec.GetString("metodo_auth"), segredo: rec.GetString("segredo_hash")}
}

// Redirect confere o redirect_uri pedido (igualdade exata). Vazio vale se só há um registrado.
func (c *Cliente) Redirect(pedido string) (string, bool) {
	if pedido == "" {
		if len(c.Redirects) == 1 {
			return c.Redirects[0], true
		}
		return "", false
	}
	return pedido, slices.Contains(c.Redirects, pedido)
}

// Autenticar confere o segredo do cliente confidencial (público: sempre ok).
func (c *Cliente) Autenticar(segredo string) bool {
	if c.Metodo == "none" || c.Metodo == "" {
		return true
	}
	return segredo != "" && subtle.ConstantTimeCompare([]byte(Hash(segredo)), []byte(c.segredo)) == 1
}

// --- pedido de autorização

// Pedido são os parâmetros de /oauth/authorize (repassados à tela de consentimento).
type Pedido struct {
	ClientID      string `json:"client_id"`
	RedirectURI   string `json:"redirect_uri"`
	ResponseType  string `json:"response_type"`
	CodeChallenge string `json:"code_challenge"`
	Metodo        string `json:"code_challenge_method"`
	State         string `json:"state"`
	Scope         string `json:"scope"`
	Resource      string `json:"resource"`
}

// Validar confere o pedido. Devolve o cliente e o redirect efetivo; erroRedirect indica se o erro
// pode voltar ao cliente pelo redirect (true) ou precisa ser mostrado na tela (false).
func (p Pedido) Validar(app core.App) (cli *Cliente, redirect string, e *Erro, erroRedirect bool) {
	cli = BuscarCliente(app, p.ClientID)
	if cli == nil {
		return nil, "", erro("invalid_client", "Cliente desconhecido. Remova o conector no Claude e adicione de novo."), false
	}
	redirect, ok := cli.Redirect(p.RedirectURI)
	if !ok {
		return cli, "", erro("invalid_request", "Endereço de retorno (redirect_uri) não registrado para este cliente."), false
	}
	if p.ResponseType != "code" {
		return cli, redirect, erro("unsupported_response_type", "Só response_type=code é aceito."), true
	}
	if p.CodeChallenge == "" || p.Metodo != "S256" {
		return cli, redirect, erro("invalid_request", "PKCE com code_challenge_method=S256 é obrigatório."), true
	}
	if len(p.CodeChallenge) < 43 || len(p.CodeChallenge) > 128 {
		return cli, redirect, erro("invalid_request", "code_challenge inválido."), true
	}
	if len(p.State) > 1000 || len(p.Scope) > 200 || len(p.Resource) > 500 {
		return cli, redirect, erro("invalid_request", "Parâmetros grandes demais."), true
	}
	return cli, redirect, nil, true
}

// RetornoErro monta o redirect de erro para o cliente.
func RetornoErro(redirect, state, emissor string, e *Erro) string {
	q := url.Values{"error": {e.Codigo}, "error_description": {e.Descricao}}
	return juntar(redirect, q, state, emissor)
}

func juntar(redirect string, q url.Values, state, emissor string) string {
	if state != "" {
		q.Set("state", state)
	}
	if emissor != "" {
		q.Set("iss", emissor)
	}
	sep := "?"
	if strings.Contains(redirect, "?") {
		sep = "&"
	}
	return redirect + sep + q.Encode()
}

// --- códigos de autorização (memória)

type codigo struct {
	clientID, redirect, desafio, usuario string
	expira                               time.Time
}

var (
	muCodigos sync.Mutex
	codigos   = map[string]codigo{}
)

// EmitirCodigo cria o código para o usuário e devolve a URL de retorno ao cliente.
func EmitirCodigo(p Pedido, redirect, usuarioID, emissor string) string {
	c := aleatorio("", 32)
	muCodigos.Lock()
	agora := time.Now()
	for k, v := range codigos {
		if agora.After(v.expira) {
			delete(codigos, k)
		}
	}
	codigos[Hash(c)] = codigo{clientID: p.ClientID, redirect: redirect, desafio: p.CodeChallenge, usuario: usuarioID, expira: agora.Add(duracaoCodigo)}
	muCodigos.Unlock()
	return juntar(redirect, url.Values{"code": {c}}, p.State, emissor)
}

func tomarCodigo(c string) (codigo, bool) {
	muCodigos.Lock()
	defer muCodigos.Unlock()
	k := Hash(c)
	v, ok := codigos[k]
	delete(codigos, k) // uso único, mesmo se falhar adiante
	if !ok || time.Now().After(v.expira) {
		return codigo{}, false
	}
	return v, true
}

func pkceOK(verificador, desafio string) bool {
	if len(verificador) < 43 || len(verificador) > 128 {
		return false
	}
	h := sha256.Sum256([]byte(verificador))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(h[:])), []byte(desafio)) == 1
}

// --- tokens

// Tokens é a resposta do /oauth/token.
type Tokens struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

func usuarioAtivo(app core.App, id string) (*core.Record, bool) {
	u, err := app.FindRecordById("users", id)
	if err != nil || !u.GetBool("ativo") {
		return nil, false
	}
	return u, true
}

func preencher(rec *core.Record) Tokens {
	acesso := aleatorio(PrefixoAcesso, 32)
	renov := aleatorio(prefixoRenovacao, 32)
	agora := time.Now()
	rec.Set("acesso_hash", Hash(acesso))
	rec.Set("renovacao_hash", Hash(renov))
	ae, _ := types.ParseDateTime(agora.Add(DuracaoAcesso))
	re, _ := types.ParseDateTime(agora.Add(DuracaoRenovacao))
	rec.Set("acesso_expira", ae)
	rec.Set("renovacao_expira", re)
	return Tokens{AccessToken: acesso, TokenType: "Bearer", ExpiresIn: int(DuracaoAcesso.Seconds()), RefreshToken: renov, Scope: Escopo}
}

// TrocarCodigo: grant_type=authorization_code.
func TrocarCodigo(app core.App, cli *Cliente, code, redirectURI, verificador string) (Tokens, *core.Record, error) {
	c, ok := tomarCodigo(code)
	if !ok || c.clientID != cli.ID {
		return Tokens{}, nil, erro("invalid_grant", "Código inválido ou expirado. Conecte de novo.")
	}
	if redirectURI != "" && redirectURI != c.redirect {
		return Tokens{}, nil, erro("invalid_grant", "redirect_uri diferente do usado na autorização.")
	}
	if !pkceOK(verificador, c.desafio) {
		return Tokens{}, nil, erro("invalid_grant", "code_verifier não confere (PKCE).")
	}
	u, ok := usuarioAtivo(app, c.usuario)
	if !ok {
		return Tokens{}, nil, erro("invalid_grant", "Usuário inativo.")
	}
	col, err := app.FindCollectionByNameOrId("oauth_conexoes")
	if err != nil {
		return Tokens{}, nil, err
	}
	limparConexoes(app)
	rec := core.NewRecord(col)
	rec.Set("usuario", u.Id)
	rec.Set("client_id", cli.ID)
	rec.Set("cliente_nome", cli.Nome)
	rec.Set("ultimo_uso", types.NowDateTime())
	t := preencher(rec)
	if err := app.Save(rec); err != nil {
		return Tokens{}, nil, err
	}
	return t, u, nil
}

// Renovar: grant_type=refresh_token (com rotação: o refresh antigo deixa de valer).
func Renovar(app core.App, cli *Cliente, renov string) (Tokens, error) {
	if !strings.HasPrefix(renov, prefixoRenovacao) || len(renov) > 200 {
		return Tokens{}, erro("invalid_grant", "refresh_token inválido.")
	}
	rec, err := app.FindFirstRecordByData("oauth_conexoes", "renovacao_hash", Hash(renov))
	if err != nil || rec.GetString("client_id") != cli.ID {
		return Tokens{}, erro("invalid_grant", "refresh_token inválido ou revogado. Conecte de novo.")
	}
	if time.Now().After(rec.GetDateTime("renovacao_expira").Time()) {
		_ = app.Delete(rec)
		return Tokens{}, erro("invalid_grant", "Conexão expirada. Conecte de novo.")
	}
	if _, ok := usuarioAtivo(app, rec.GetString("usuario")); !ok {
		return Tokens{}, erro("invalid_grant", "Usuário inativo.")
	}
	t := preencher(rec)
	rec.Set("ultimo_uso", types.NowDateTime())
	if err := app.Save(rec); err != nil {
		return Tokens{}, err
	}
	return t, nil
}

// Revogar apaga a conexão do token (de acesso ou de renovação). Token desconhecido: nada a fazer.
func Revogar(app core.App, token string) {
	for _, campo := range []string{"acesso_hash", "renovacao_hash"} {
		if rec, err := app.FindFirstRecordByData("oauth_conexoes", campo, Hash(token)); err == nil {
			_ = app.Delete(rec)
			return
		}
	}
}

func limparConexoes(app core.App) {
	recs, err := app.FindRecordsByFilter("oauth_conexoes", "renovacao_expira < {:agora}", "", 200, 0, map[string]any{"agora": types.NowDateTime().String()})
	if err != nil {
		return
	}
	for _, r := range recs {
		_ = app.Delete(r)
	}
}

// ValidarAcesso devolve o usuário (ativo) dono do token de acesso, ou nil.
func ValidarAcesso(app core.App, token string) *core.Record {
	if !strings.HasPrefix(token, PrefixoAcesso) || len(token) > 200 {
		return nil
	}
	rec, err := app.FindFirstRecordByData("oauth_conexoes", "acesso_hash", Hash(token))
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			app.Logger().Error("oauth: falha ao validar token", "erro", err)
		}
		return nil
	}
	if time.Now().After(rec.GetDateTime("acesso_expira").Time()) {
		return nil
	}
	u, ok := usuarioAtivo(app, rec.GetString("usuario"))
	if !ok {
		return nil
	}
	if time.Since(rec.GetDateTime("ultimo_uso").Time()) > time.Minute {
		rec.Set("ultimo_uso", types.NowDateTime())
		if err := app.UnsafeWithoutHooks().Save(rec); err != nil {
			app.Logger().Warn("oauth: não gravou ultimo_uso", "erro", err)
		}
	}
	return u
}
