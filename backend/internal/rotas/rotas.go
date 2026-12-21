// Package rotas expõe a API da aplicação em /api/sankhya/* e o endpoint MCP em /mcp.
//
// Autenticação: token de usuário do PocketBase (a tela) OU chave de API
// (Authorization: Bearer sk_sankhya_…, X-Api-Key, ou /mcp/k/<chave> para clientes MCP sem header)
// OU token OAuth do conector do Claude (Bearer sko_…, ver internal/oauth e rotas/oauth.go).
package rotas

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/pocketbase/pocketbase/tools/router"

	"github.com/Marcelo-Durval/sankhya-ai/internal/audit"
	"github.com/Marcelo-Durval/sankhya-ai/internal/chaves"
	"github.com/Marcelo-Durval/sankhya-ai/internal/config"
	"github.com/Marcelo-Durval/sankhya-ai/internal/ferramentas"
	"github.com/Marcelo-Durval/sankhya-ai/internal/ia"
	"github.com/Marcelo-Durval/sankhya-ai/internal/mcp"
	"github.com/Marcelo-Durval/sankhya-ai/internal/oauth"
	"github.com/Marcelo-Durval/sankhya-ai/internal/sankhya"
	"github.com/Marcelo-Durval/sankhya-ai/internal/servico"
)

// Versao da aplicação (mostrada no MCP e no status).
var Versao = "0.4.0"

// OpcoesIA extras (testes apontam para uma API da Anthropic falsa).
var OpcoesIA ia.Opcoes

// autenticar resolve quem chama: usuário logado ou chave de API.
func autenticar(e *core.RequestEvent, origem, chaveURL string) (servico.Acesso, bool) {
	if e.Auth != nil && e.Auth.Collection().Name == "users" {
		if !e.Auth.GetBool("ativo") {
			return servico.Acesso{}, false
		}
		return servico.Acesso{Ator: e.Auth.GetString("email"), Papel: e.Auth.GetString("papel"), Origem: origem}, true
	}
	if e.Auth != nil && e.Auth.IsSuperuser() {
		return servico.Acesso{Ator: e.Auth.GetString("email"), Papel: "admin", Origem: origem}, true
	}
	valor := chaveURL
	if h := e.Request.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(h), "bearer ") {
		valor = strings.TrimSpace(h[7:])
	} else if k := e.Request.Header.Get("X-Api-Key"); k != "" {
		valor = k
	}
	if rec := chaves.Validar(e.App, valor); rec != nil {
		return servico.Acesso{Ator: "chave:" + rec.GetString("nome"), Papel: rec.GetString("papel"), Origem: origem}, true
	}
	// conector do Claude (OAuth): age como a pessoa que autorizou, com o papel dela
	if u := oauth.ValidarAcesso(e.App, valor); u != nil {
		return servico.Acesso{Ator: u.GetString("email"), Papel: u.GetString("papel"), Origem: origem}, true
	}
	return servico.Acesso{}, false
}

func ehAdmin(e *core.RequestEvent) bool {
	return e.Auth != nil && ((e.Auth.Collection().Name == "users" && e.Auth.GetString("papel") == "admin" && e.Auth.GetBool("ativo")) || e.Auth.IsSuperuser())
}

func ator(e *core.RequestEvent) string {
	if e.Auth == nil {
		return ""
	}
	return e.Auth.GetString("email")
}

// erroHTTP traduz erros de domínio para respostas HTTP.
func erroHTTP(e *core.RequestEvent, err error) error {
	var ea *ferramentas.ErroArgs
	var es *sankhya.Erro
	var ee *ia.ErroEntrada
	switch {
	case errors.As(err, &ea), errors.As(err, &ee):
		return e.BadRequestError(err.Error(), nil)
	case errors.Is(err, servico.ErrSemPermissao):
		return e.ForbiddenError("Seu perfil não pode executar esta ação.", nil)
	case errors.Is(err, servico.ErrModoLeitura):
		return e.ForbiddenError("A aplicação está em modo somente leitura para esta operação. O administrador libera a gravação em Configurações → Modo de operação.", nil)
	case errors.Is(err, ferramentas.ErrIndisponivel):
		return e.NotFoundError("Ferramenta indisponível.", nil)
	case errors.As(err, &es):
		return router.NewApiError(http.StatusBadGateway, err.Error(), nil)
	}
	return err
}

func urlPublica(e *core.RequestEvent) string {
	if o := strings.TrimRight(strings.TrimSpace(envOrigem()), "/"); o != "" {
		return o
	}
	proto := "http"
	if e.Request.TLS != nil || e.Request.Header.Get("X-Forwarded-Proto") == "https" {
		proto = "https"
	}
	return proto + "://" + e.Request.Host
}

// Register liga as rotas ao servidor.
func Register(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		g := se.Router.Group("/api/sankhya")

		// --- situação e configuração (tela)
		g.GET("/status", func(e *core.RequestEvent) error {
			if e.Auth == nil {
				return e.UnauthorizedError("Faça login.", nil)
			}
			cfg, err := config.Carregar(e.App)
			if err != nil {
				return err
			}
			seg, segErr := config.LerSegredo(cfg)
			out := map[string]any{
				"versao":      Versao,
				"ambiente":    config.Ambiente(cfg),
				"conexao":     config.LerConexao(cfg),
				"solicitacao": config.LerPadroes(cfg),
				"requisicao":  config.LerRequisicao(cfg),
				"cadastro":    config.LerCadastro(cfg),
				"compras":     config.LerCompras(cfg),
				"modo":        modoStatus(config.LerModo(cfg)),
				"segredos": map[string]bool{
					"token": seg.Token != "", "client_secret": seg.ClientSecret != "", "appkey": seg.AppKey != "", "senha": seg.Senha != "",
				},
				"ia":           map[string]any{"configurada": config.ChaveIA(cfg) != "", "modelo": config.LerIA(cfg).Modelo, "esforco": config.LerIA(cfg).Esforco},
				"permitir_sql": servico.PermitirSQL(),
				"url_mcp":      urlPublica(e) + "/mcp",
				"url_api":      urlPublica(e) + "/api/sankhya",
			}
			if segErr != nil {
				out["erro_segredo"] = segErr.Error()
			}
			return e.JSON(http.StatusOK, out)
		})

		g.POST("/config", func(e *core.RequestEvent) error {
			if !ehAdmin(e) {
				return e.ForbiddenError("Só o administrador altera a configuração.", nil)
			}
			var body struct {
				Conexao     *config.Conexao          `json:"conexao"`
				Segredo     map[string]*string       `json:"segredo"` // "" = manter; null = apagar
				Solicitacao *sankhya.Padroes         `json:"solicitacao"`
				Requisicao  *sankhya.Padroes         `json:"requisicao"`
				Cadastro    *sankhya.PadroesCadastro `json:"cadastro"`
				Compras     *sankhya.Compras         `json:"compras"`
				Modo        *config.Modo             `json:"modo"`
				IA          *config.IA               `json:"ia"`
				ChaveIA     *string                  `json:"chave_ia"` // "" = apagar
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("Corpo inválido.", nil)
			}
			cfg, err := config.Carregar(e.App)
			if err != nil {
				return err
			}
			mudou := []string{}
			if c := body.Conexao; c != nil {
				c.BaseURL, c.AuthPath = strings.TrimSpace(c.BaseURL), strings.TrimSpace(c.AuthPath)
				if c.BaseURL != "" && !(strings.HasPrefix(c.BaseURL, "https://") || strings.HasPrefix(c.BaseURL, "http://")) {
					return e.BadRequestError("URL do gateway inválida.", nil)
				}
				if c.AuthPath != "" && !reCaminho.MatchString(c.AuthPath) {
					return e.BadRequestError("Caminho de autenticação inválido (ex.: /authenticate).", nil)
				}
				if c.Auth != "legado" {
					c.Auth = "oauth"
				}
				c.ClientID, c.Usuario = strings.TrimSpace(c.ClientID), strings.TrimSpace(c.Usuario)
				cfg.Set("sankhya", c)
				mudou = append(mudou, "conexao")
			}
			if len(body.Segredo) > 0 {
				atual, _ := config.LerSegredo(cfg)
				campos := map[string]*string{"token": &atual.Token, "client_secret": &atual.ClientSecret, "appkey": &atual.AppKey, "senha": &atual.Senha}
				for k, v := range body.Segredo {
					dest, ok := campos[k]
					if !ok {
						return e.BadRequestError("Segredo desconhecido: "+k, nil)
					}
					if v == nil {
						*dest = ""
					} else if s := strings.TrimSpace(*v); s != "" {
						*dest = s
					}
				}
				if err := config.GravarSegredo(cfg, atual); err != nil {
					return e.BadRequestError(err.Error(), nil)
				}
				mudou = append(mudou, "segredo")
			}
			for campo, p := range map[string]*sankhya.Padroes{"solicitacao": body.Solicitacao, "requisicao": body.Requisicao} {
				if p == nil {
					continue
				}
				if err := validarPadroes(p); err != nil {
					return e.BadRequestError(err.Error(), nil)
				}
				cfg.Set(campo, p)
				mudou = append(mudou, campo)
			}
			if p := body.Cadastro; p != nil {
				if err := validarCadastro(p); err != nil {
					return e.BadRequestError(err.Error(), nil)
				}
				cfg.Set("cadastro", p)
				mudou = append(mudou, "cadastro")
			}
			if p := body.Compras; p != nil {
				p.TOPsPedido = strings.Join(sankhya.Tops(p.TOPsPedido), ", ")
				p.TOPsSolicitacao = strings.Join(sankhya.Tops(p.TOPsSolicitacao), ", ")
				p.TOPsRequisicao = strings.Join(sankhya.Tops(p.TOPsRequisicao), ", ")
				cfg.Set("compras", p)
				mudou = append(mudou, "compras")
			}
			var mudancaModo map[string]any
			if m := body.Modo; m != nil {
				ops := map[string]bool{}
				for k, v := range m.Operacoes {
					if !slices.Contains(ferramentas.Operacoes, k) {
						return e.BadRequestError("Operação desconhecida: "+k, nil)
					}
					ops[k] = v
				}
				m.Operacoes = ops
				antes := config.LerModo(cfg)
				cfg.Set("modo", m)
				mudou = append(mudou, "modo")
				if antes.Gravacao != m.Gravacao || !maps.Equal(antes.Operacoes, m.Operacoes) {
					mudancaModo = map[string]any{"antes": modoStatus(antes), "depois": modoStatus(*m)}
				}
			}
			if body.IA != nil {
				cfg.Set("ia", body.IA)
				mudou = append(mudou, "ia")
			}
			if body.ChaveIA != nil {
				if err := config.GravarChaveIA(cfg, strings.TrimSpace(*body.ChaveIA)); err != nil {
					return e.BadRequestError(err.Error(), nil)
				}
				mudou = append(mudou, "chave_ia")
			}
			if err := e.App.Save(cfg); err != nil {
				return err
			}
			audit.Log(e.App, ator(e), "config.salvar", "configuracoes", cfg.Id, map[string]any{"campos": mudou})
			if mudancaModo != nil {
				acao := "modo.somente_leitura"
				if body.Modo.Gravacao {
					acao = "modo.gravacao"
				}
				audit.Log(e.App, ator(e), acao, "configuracoes", cfg.Id, mudancaModo)
			}
			return e.JSON(http.StatusOK, map[string]any{"ok": true, "ambiente": config.Ambiente(cfg)})
		})

		g.POST("/testar", func(e *core.RequestEvent) error {
			if !ehAdmin(e) {
				return e.ForbiddenError("Só o administrador.", nil)
			}
			cfg, err := config.Carregar(e.App)
			if err != nil {
				return err
			}
			cli, ambiente, err := config.Cliente(cfg)
			if err != nil {
				return erroHTTP(e, err)
			}
			ctx, cancel := context.WithTimeout(e.Request.Context(), 45*time.Second)
			defer cancel()
			amostra, err := cli.TestarConexao(ctx)
			if err != nil {
				return e.JSON(http.StatusOK, map[string]any{"ok": false, "ambiente": ambiente, "erro": err.Error()})
			}
			return e.JSON(http.StatusOK, map[string]any{"ok": true, "ambiente": ambiente, "amostra": amostra})
		})

		// --- confere as TOPs configuradas no Sankhya (descrição e tipo de movimento)
		g.POST("/tops", func(e *core.RequestEvent) error {
			if !ehAdmin(e) {
				return e.ForbiddenError("Só o administrador.", nil)
			}
			var body struct {
				Tops []string `json:"tops"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("Corpo inválido.", nil)
			}
			tops := sankhya.Tops(strings.Join(body.Tops, ","))
			if len(tops) == 0 || len(tops) > 30 {
				return e.BadRequestError("Informe de 1 a 30 TOPs.", nil)
			}
			cfg, err := config.Carregar(e.App)
			if err != nil {
				return err
			}
			cli, ambiente, err := config.Cliente(cfg)
			if err != nil {
				return erroHTTP(e, err)
			}
			ctx, cancel := context.WithTimeout(e.Request.Context(), 45*time.Second)
			defer cancel()
			out := []map[string]any{}
			for _, t := range tops {
				r, err := cli.DadosTOP(ctx, t)
				item := map[string]any{"codtipoper": t}
				switch {
				case err != nil:
					item["erro"] = err.Error()
				case r == nil:
					item["existe"] = false
				default:
					item["existe"], item["descricao"], item["tipmov"], item["ativo"] = true, r["DESCROPER"], r["TIPMOV"], r["ATIVO"]
				}
				out = append(out, item)
			}
			return e.JSON(http.StatusOK, map[string]any{"ambiente": ambiente, "tops": out})
		})

		// --- chaves de API (admin): o valor volta só aqui
		g.POST("/chaves", func(e *core.RequestEvent) error {
			if !ehAdmin(e) {
				return e.ForbiddenError("Só o administrador cria chaves.", nil)
			}
			var body struct {
				Nome  string `json:"nome"`
				Papel string `json:"papel"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("Corpo inválido.", nil)
			}
			criador := ""
			if e.Auth.Collection().Name == "users" {
				criador = e.Auth.Id
			}
			valor, rec, err := chaves.Gerar(e.App, body.Nome, body.Papel, criador)
			if err != nil {
				return err
			}
			audit.Log(e.App, ator(e), "chave.criar", "chaves_api", rec.Id, map[string]any{"nome": rec.GetString("nome"), "papel": rec.GetString("papel")})
			return e.JSON(http.StatusCreated, map[string]any{"id": rec.Id, "nome": rec.GetString("nome"), "papel": rec.GetString("papel"), "prefixo": rec.GetString("prefixo"), "valor": valor})
		})

		// --- ferramentas (tela e chave de API)
		g.GET("/ferramentas", func(e *core.RequestEvent) error {
			a, ok := autenticar(e, "api", "")
			if !ok {
				return e.UnauthorizedError("Use o login ou Authorization: Bearer <chave>.", nil)
			}
			filtro, err := servico.FiltroApp(e.App, a)
			if err != nil {
				return err
			}
			lista := []map[string]any{}
			for _, f := range ferramentas.Ativas(filtro) {
				lista = append(lista, map[string]any{"nome": f.Nome, "descricao": f.Descricao, "escrita": f.Escrita, "operacao": f.Operacao, "parametros": f.Schema})
			}
			return e.JSON(http.StatusOK, map[string]any{"ferramentas": lista})
		})

		g.POST("/ferramentas/{nome}", func(e *core.RequestEvent) error {
			origem := "api"
			if e.Auth != nil {
				origem = "tela"
			}
			a, ok := autenticar(e, origem, "")
			if !ok {
				return e.UnauthorizedError("Use o login ou Authorization: Bearer <chave>.", nil)
			}
			args, err := io.ReadAll(io.LimitReader(e.Request.Body, 1<<20))
			if err != nil {
				return e.BadRequestError("Corpo inválido.", nil)
			}
			ctx, cancel := context.WithTimeout(e.Request.Context(), 60*time.Second)
			defer cancel()
			r, ambiente, err := servico.Executar(ctx, e.App, a, e.Request.PathValue("nome"), args)
			if err != nil {
				return erroHTTP(e, err)
			}
			return e.JSON(http.StatusOK, map[string]any{"ok": true, "ambiente": ambiente, "resultado": r})
		})

		// --- orçamento com IA: cria o registro e processa em segundo plano
		g.POST("/orcamentos", func(e *core.RequestEvent) error {
			origem := "api"
			if e.Auth != nil {
				origem = "tela"
			}
			a, ok := autenticar(e, origem, "")
			if !ok {
				return e.UnauthorizedError("Use o login ou Authorization: Bearer <chave>.", nil)
			}
			return criarOrcamento(e, a)
		}).Bind(apis.BodyLimit(25 << 20))

		// --- conversa com a IA (stream)
		g.POST("/chat", tratarChat).Bind(apis.BodyLimit(25 << 20))

		// --- MCP
		tratarMCP := func(e *core.RequestEvent) error {
			a, ok := autenticar(e, "mcp", e.Request.PathValue("chave"))
			if !ok {
				e.Response.Header().Set("WWW-Authenticate", cabecalhoDesafio(e))
				return e.JSON(http.StatusUnauthorized, mcp.Erro(nil, -32001, "Conecte-se: entre com seu usuário (OAuth) ou use uma chave de API."))
			}
			if e.Request.Method != http.MethodPost {
				e.Response.Header().Set("Allow", "POST")
				return e.NoContent(http.StatusMethodNotAllowed)
			}
			corpo, err := io.ReadAll(io.LimitReader(e.Request.Body, 2<<20))
			if err != nil {
				return e.JSON(http.StatusBadRequest, mcp.Erro(nil, -32700, "Corpo inválido."))
			}
			filtro, err := servico.FiltroApp(e.App, a)
			if err != nil {
				return err
			}
			srv := &mcp.Servidor{
				Versao: Versao,
				Filtro: filtro,
				Executar: func(ctx context.Context, nome string, args json.RawMessage) (any, error) {
					ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
					defer cancel()
					r, _, err := servico.Executar(ctx, e.App, a, nome, args)
					return r, err
				},
			}
			status, out := srv.Tratar(e.Request.Context(), corpo)
			if out == nil {
				return e.NoContent(status)
			}
			return e.JSON(status, out)
		}
		registrarOAuth(se)

		for _, p := range []string{"/mcp", "/mcp/k/{chave}"} {
			se.Router.POST(p, tratarMCP)
			se.Router.GET(p, tratarMCP)
			se.Router.DELETE(p, tratarMCP)
		}

		return se.Next()
	})

	// Orçamentos que ficaram "processando" quando o servidor caiu viram erro (não ficam presos).
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		for _, col := range []string{"orcamentos", "conversas"} {
			recs, err := se.App.FindRecordsByFilter(col, "status = 'processando'", "", 0, 0)
			if err != nil {
				continue
			}
			for _, r := range recs {
				r.Set("status", "erro")
				r.Set("erro", "Processamento interrompido (o servidor reiniciou). Envie de novo.")
				_ = se.App.Save(r)
			}
		}
		return se.Next()
	})
}

// criarOrcamento lê texto/arquivo (multipart ou JSON), grava e dispara o processamento.
func criarOrcamento(e *core.RequestEvent, a servico.Acesso) error {
	var texto, instrucoes, modo, titulo string
	aguardar := e.Request.URL.Query().Get("aguardar") == "1"
	var arq *ia.Arquivo
	var arquivoPB *filesystem.File

	if strings.HasPrefix(e.Request.Header.Get("Content-Type"), "multipart/form-data") {
		texto, instrucoes, modo, titulo = e.Request.FormValue("texto"), e.Request.FormValue("instrucoes"), e.Request.FormValue("modo"), e.Request.FormValue("titulo")
		if fs, err := e.FindUploadedFiles("arquivo"); err == nil && len(fs) > 0 {
			f := fs[0]
			rd, err := f.Reader.Open()
			if err != nil {
				return err
			}
			dados, err := io.ReadAll(io.LimitReader(rd, 20<<20+1))
			rd.Close()
			if err != nil {
				return err
			}
			if len(dados) > 20<<20 {
				return e.BadRequestError("Arquivo grande demais (máx. 20 MB).", nil)
			}
			tipo := http.DetectContentType(dados)
			if ct := e.Request.MultipartForm.File["arquivo"][0].Header.Get("Content-Type"); ct != "" && ct != "application/octet-stream" {
				tipo = ct
			}
			arq = &ia.Arquivo{Nome: f.OriginalName, Tipo: tipo, Dados: dados}
			arquivoPB = f
		}
	} else {
		var body struct {
			Texto      string `json:"texto"`
			Instrucoes string `json:"instrucoes"`
			Modo       string `json:"modo"`
			Titulo     string `json:"titulo"`
			Arquivo    *struct {
				Nome   string `json:"nome"`
				Tipo   string `json:"tipo"`
				Base64 string `json:"base64"`
			} `json:"arquivo"`
		}
		if err := e.BindBody(&body); err != nil {
			return e.BadRequestError("Corpo inválido.", nil)
		}
		texto, instrucoes, modo, titulo = body.Texto, body.Instrucoes, body.Modo, body.Titulo
		if body.Arquivo != nil && body.Arquivo.Base64 != "" {
			dados, err := decodificarBase64(body.Arquivo.Base64)
			if err != nil {
				return e.BadRequestError("arquivo.base64 inválido.", nil)
			}
			nome := body.Arquivo.Nome
			if nome == "" {
				nome = "orcamento"
			}
			arq = &ia.Arquivo{Nome: nome, Tipo: body.Arquivo.Tipo, Dados: dados}
			if f, err := filesystem.NewFileFromBytes(dados, nome); err == nil {
				arquivoPB = f
			}
		}
	}

	if modo != "criar" {
		modo = "buscar"
	}
	if modo == "criar" && a.Papel == "leitor" {
		return e.ForbiddenError("Seu perfil só consulta: use o modo \"buscar\".", nil)
	}
	if _, err := ia.MontarConteudo(ia.Entrada{Texto: texto, Arquivo: arq}); err != nil {
		return erroHTTP(e, err)
	}
	cfg, err := config.Carregar(e.App)
	if err != nil {
		return err
	}
	if modo == "criar" && !config.LerModo(cfg).Permite(ferramentas.OpSolicitacao) {
		return e.ForbiddenError("A aplicação está em modo somente leitura: o modo \"criar\" fica disponível quando o administrador liberar a gravação de solicitações em Configurações → Modo de operação.", nil)
	}
	chave := config.ChaveIA(cfg)
	if chave == "" && OpcoesIA.APIKey == "" {
		return e.BadRequestError("Cadastre a chave da API da Anthropic em Configurações para usar o modo IA.", nil)
	}

	col, err := e.App.FindCollectionByNameOrId("orcamentos")
	if err != nil {
		return err
	}
	rec := core.NewRecord(col)
	if e.Auth != nil && e.Auth.Collection().Name == "users" {
		rec.Set("usuario", e.Auth.Id)
	}
	if titulo == "" {
		titulo = tituloDe(texto, arq)
	}
	rec.Set("origem", a.Origem+":"+a.Ator)
	rec.Set("titulo", titulo)
	rec.Set("modo", modo)
	rec.Set("texto", texto)
	rec.Set("instrucoes", instrucoes)
	rec.Set("status", "processando")
	rec.Set("ambiente", config.Ambiente(cfg))
	if arquivoPB != nil {
		rec.Set("arquivo", arquivoPB)
	}
	if err := e.App.Save(rec); err != nil {
		return e.BadRequestError("Não foi possível gravar o orçamento: "+err.Error(), nil)
	}

	iaCfg := config.LerIA(cfg)
	op := ia.Opcoes{APIKey: chave, Modelo: iaCfg.Modelo, Esforco: iaCfg.Esforco, MaxIteracoes: 30}
	if OpcoesIA.APIKey != "" {
		op.APIKey = OpcoesIA.APIKey
	}
	op.ClientOptions = OpcoesIA.ClientOptions
	entrada := ia.Entrada{Texto: texto, Instrucoes: instrucoes, Arquivo: arq}
	acessoIA := a
	acessoIA.Origem = a.Origem + ":ia"
	acessoIA.SomenteLeitura = modo != "criar"

	pronto := make(chan struct{})
	go func() {
		defer close(pronto)
		processar(e.App, rec.Id, op, modo == "criar", acessoIA, entrada)
	}()
	if aguardar {
		select {
		case <-pronto:
		case <-time.After(14 * time.Minute):
		}
		if r, err := e.App.FindRecordById("orcamentos", rec.Id); err == nil {
			rec = r
		}
	}
	return e.JSON(http.StatusAccepted, rec)
}

func processar(app core.App, id string, op ia.Opcoes, criar bool, a servico.Acesso, entrada ia.Entrada) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	// o orçamento só procura produtos e cria solicitação: nada de cadastrar ou requisitar
	filtro, err := servico.FiltroApp(app, a)
	if err != nil {
		filtro = ferramentas.Filtro{SomenteLeitura: true}
	}
	filtro.Excluir = []string{"cadastrar_produto", "requisitar_material", "listar_requisicoes"}
	ativas := ferramentas.Ativas(filtro)
	exec := func(ctx context.Context, nome string, args json.RawMessage) (any, error) {
		if !slices.ContainsFunc(ativas, func(f ferramentas.Ferramenta) bool { return f.Nome == nome }) {
			return nil, ferramentas.ErrIndisponivel
		}
		r, _, err := servico.Executar(ctx, app, a, nome, args)
		return r, err
	}
	res, err := ia.Processar(ctx, op, criar, ativas, exec, entrada)
	rec, ferr := app.FindRecordById("orcamentos", id)
	if ferr != nil {
		app.Logger().Error("orçamento sumiu durante o processamento", "id", id, "erro", ferr)
		return
	}
	det := map[string]any{"modo": map[bool]string{true: "criar", false: "buscar"}[criar], "origem": a.Origem}
	if err != nil {
		rec.Set("status", "erro")
		rec.Set("erro", mensagemErroIA(err))
		det["ok"], det["erro"] = false, err.Error()
	} else {
		rec.Set("status", "concluido")
		rec.Set("resposta", res.Resposta)
		rec.Set("itens", res.Itens)
		rec.Set("solicitacoes", res.Solicitacoes)
		rec.Set("uso", res.Uso)
		if res.Incompleto {
			rec.Set("erro", "A IA não concluiu todo o processamento (limite atingido). Confira o resultado.")
		}
		nunotas := []any{}
		for _, s := range res.Solicitacoes {
			nunotas = append(nunotas, s["nunota"])
		}
		det["ok"], det["itens"], det["nunotas"], det["uso"] = true, len(res.Itens), nunotas, res.Uso
	}
	if err := app.Save(rec); err != nil {
		app.Logger().Error("orçamento: falha ao gravar o resultado", "id", id, "erro", err)
	}
	audit.Log(app, a.Ator, "orcamento.processar", "orcamentos", id, det)
}
