package rotas

import (
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/Marcelo-Durval/sankhya-ai/internal/audit"
	"github.com/Marcelo-Durval/sankhya-ai/internal/oauth"
)

// metadadosRecurso: RFC 9728 (onde o Claude descobre quem autoriza o /mcp).
func metadadosRecurso(e *core.RequestEvent) map[string]any {
	o := urlPublica(e)
	return map[string]any{
		"resource":                 o + "/mcp",
		"resource_name":            "Sankhya IA",
		"authorization_servers":    []string{o},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         []string{oauth.Escopo},
	}
}

// metadadosServidor: RFC 8414.
func metadadosServidor(e *core.RequestEvent) map[string]any {
	o := urlPublica(e)
	return map[string]any{
		"issuer":                                         o,
		"authorization_endpoint":                         o + "/oauth/authorize",
		"token_endpoint":                                 o + "/oauth/token",
		"registration_endpoint":                          o + "/oauth/register",
		"revocation_endpoint":                            o + "/oauth/revoke",
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none", "client_secret_post", "client_secret_basic"},
		"revocation_endpoint_auth_methods_supported":     []string{"none", "client_secret_post", "client_secret_basic"},
		"scopes_supported":                               []string{oauth.Escopo},
		"authorization_response_iss_parameter_supported": true,
	}
}

// cabecalhoDesafio é o WWW-Authenticate do 401 do /mcp (aponta para os metadados).
func cabecalhoDesafio(e *core.RequestEvent) string {
	return `Bearer realm="sankhya-ia", resource_metadata="` + urlPublica(e) + `/.well-known/oauth-protected-resource/mcp"`
}

func erroOAuth(e *core.RequestEvent, status int, err error) error {
	var oe *oauth.Erro
	if !errors.As(err, &oe) {
		e.App.Logger().Error("oauth", "erro", err)
		oe = &oauth.Erro{Codigo: "server_error", Descricao: "Falha interna."}
		status = http.StatusInternalServerError
	}
	if oe.Codigo == "invalid_client" && status == http.StatusUnauthorized {
		e.Response.Header().Set("WWW-Authenticate", `Basic realm="sankhya-ia"`)
	}
	semCache(e)
	return e.JSON(status, map[string]string{"error": oe.Codigo, "error_description": oe.Descricao})
}

func semCache(e *core.RequestEvent) {
	e.Response.Header().Set("Cache-Control", "no-store")
	e.Response.Header().Set("Pragma", "no-cache")
}

// paginaErro mostra um erro de autorização que não pode voltar ao cliente.
func paginaErro(e *core.RequestEvent, msg string) error {
	return e.HTML(http.StatusBadRequest, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Sankhya IA</title>`+
		`<body style="font-family:system-ui;max-width:520px;margin:12vh auto;padding:0 20px;line-height:1.5">`+
		`<h1 style="font-size:20px">Não foi possível conectar</h1><p>`+html.EscapeString(msg)+`</p></body>`)
}

// credenciaisCliente lê client_id/client_secret do Basic ou do formulário.
func credenciaisCliente(r *http.Request) (string, string) {
	if id, seg, ok := r.BasicAuth(); ok {
		id, _ = url.QueryUnescape(id)
		seg, _ = url.QueryUnescape(seg)
		return id, seg
	}
	return r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
}

func pedidoDe(q url.Values) oauth.Pedido {
	return oauth.Pedido{
		ClientID: q.Get("client_id"), RedirectURI: q.Get("redirect_uri"), ResponseType: q.Get("response_type"),
		CodeChallenge: q.Get("code_challenge"), Metodo: q.Get("code_challenge_method"),
		State: q.Get("state"), Scope: q.Get("scope"), Resource: q.Get("resource"),
	}
}

func registrarOAuth(se *core.ServeEvent) {
	r := se.Router

	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		r.GET(p, func(e *core.RequestEvent) error { return e.JSON(http.StatusOK, metadadosRecurso(e)) })
	}
	for _, p := range []string{"/.well-known/oauth-authorization-server", "/.well-known/oauth-authorization-server/mcp", "/.well-known/openid-configuration"} {
		r.GET(p, func(e *core.RequestEvent) error { return e.JSON(http.StatusOK, metadadosServidor(e)) })
	}

	// registro dinâmico (RFC 7591): aberto, como o Claude espera; os redirects são restritos
	// (https ou localhost) e nada é concedido sem a pessoa entrar e permitir.
	r.POST("/oauth/register", func(e *core.RequestEvent) error {
		var reg oauth.Registro
		if err := json.NewDecoder(e.Request.Body).Decode(&reg); err != nil {
			return erroOAuth(e, http.StatusBadRequest, &oauth.Erro{Codigo: "invalid_client_metadata", Descricao: "JSON inválido."})
		}
		out, err := oauth.Registrar(e.App, reg)
		if err != nil {
			return erroOAuth(e, http.StatusBadRequest, err)
		}
		semCache(e)
		return e.JSON(http.StatusCreated, out)
	}).Bind(apis.BodyLimit(64 << 10))

	// autorização: valida e manda para a tela /autorizar (login + Permitir).
	r.GET("/oauth/authorize", func(e *core.RequestEvent) error {
		q := e.Request.URL.Query()
		p := pedidoDe(q)
		_, redirect, oe, podeVoltar := p.Validar(e.App)
		if oe != nil {
			if !podeVoltar {
				return paginaErro(e, oe.Descricao)
			}
			return e.Redirect(http.StatusFound, oauth.RetornoErro(redirect, p.State, urlPublica(e), oe))
		}
		return e.Redirect(http.StatusFound, "/autorizar?"+q.Encode())
	})

	// dados do cliente para a tela de consentimento
	r.GET("/api/sankhya/oauth/cliente", func(e *core.RequestEvent) error {
		if e.Auth == nil || e.Auth.Collection().Name != "users" || !e.Auth.GetBool("ativo") {
			return e.UnauthorizedError("Entre com seu usuário.", nil)
		}
		p := pedidoDe(e.Request.URL.Query())
		cli, redirect, oe, _ := p.Validar(e.App)
		if oe != nil {
			return e.BadRequestError(oe.Descricao, nil)
		}
		destino := ""
		if u, err := url.Parse(redirect); err == nil {
			destino = u.Host
		}
		return e.JSON(http.StatusOK, map[string]any{"nome": cli.Nome, "destino": destino})
	})

	// a pessoa (logada) permite ou nega; devolve para onde o navegador vai
	r.POST("/api/sankhya/oauth/aprovar", func(e *core.RequestEvent) error {
		if e.Auth == nil || e.Auth.Collection().Name != "users" || !e.Auth.GetBool("ativo") {
			return e.UnauthorizedError("Entre com seu usuário.", nil)
		}
		var corpo struct {
			oauth.Pedido
			Permitir bool `json:"permitir"`
		}
		if err := e.BindBody(&corpo); err != nil {
			return e.BadRequestError("Corpo inválido.", nil)
		}
		p := corpo.Pedido
		cli, redirect, oe, podeVoltar := p.Validar(e.App)
		emissor := urlPublica(e)
		if oe != nil {
			if !podeVoltar {
				return e.BadRequestError(oe.Descricao, nil)
			}
			return e.JSON(http.StatusOK, map[string]string{"redirect": oauth.RetornoErro(redirect, p.State, emissor, oe)})
		}
		if !corpo.Permitir {
			return e.JSON(http.StatusOK, map[string]string{"redirect": oauth.RetornoErro(redirect, p.State, emissor, &oauth.Erro{Codigo: "access_denied", Descricao: "A pessoa não permitiu o acesso."})})
		}
		audit.Log(e.App, ator(e), "oauth.autorizar", "oauth_clientes", "", map[string]any{"cliente": cli.Nome, "client_id": cli.ID, "destino": redirect})
		return e.JSON(http.StatusOK, map[string]string{"redirect": oauth.EmitirCodigo(p, redirect, e.Auth.Id, emissor)})
	})

	r.POST("/oauth/token", func(e *core.RequestEvent) error {
		if err := e.Request.ParseForm(); err != nil {
			return erroOAuth(e, http.StatusBadRequest, &oauth.Erro{Codigo: "invalid_request", Descricao: "Formulário inválido."})
		}
		f := e.Request.PostForm
		id, segredo := credenciaisCliente(e.Request)
		cli := oauth.BuscarCliente(e.App, id)
		if cli == nil || !cli.Autenticar(segredo) {
			return erroOAuth(e, http.StatusUnauthorized, &oauth.Erro{Codigo: "invalid_client", Descricao: "Cliente desconhecido ou credencial errada."})
		}
		switch f.Get("grant_type") {
		case "authorization_code":
			t, u, err := oauth.TrocarCodigo(e.App, cli, f.Get("code"), f.Get("redirect_uri"), f.Get("code_verifier"))
			if err != nil {
				return erroOAuth(e, http.StatusBadRequest, err)
			}
			audit.Log(e.App, u.GetString("email"), "oauth.conectar", "oauth_conexoes", "", map[string]any{"cliente": cli.Nome})
			semCache(e)
			return e.JSON(http.StatusOK, t)
		case "refresh_token":
			t, err := oauth.Renovar(e.App, cli, f.Get("refresh_token"))
			if err != nil {
				return erroOAuth(e, http.StatusBadRequest, err)
			}
			semCache(e)
			return e.JSON(http.StatusOK, t)
		}
		return erroOAuth(e, http.StatusBadRequest, &oauth.Erro{Codigo: "unsupported_grant_type", Descricao: "Use authorization_code ou refresh_token."})
	}).Bind(apis.BodyLimit(64 << 10))

	r.POST("/oauth/revoke", func(e *core.RequestEvent) error {
		if err := e.Request.ParseForm(); err == nil {
			if t := strings.TrimSpace(e.Request.PostForm.Get("token")); t != "" && len(t) < 300 {
				oauth.Revogar(e.App, t)
			}
		}
		return e.NoContent(http.StatusOK)
	}).Bind(apis.BodyLimit(64 << 10))
}
