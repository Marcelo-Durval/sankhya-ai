package rotas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"

	"github.com/Marcelo-Durval/sankhya-ai/internal/config"
	"github.com/Marcelo-Durval/sankhya-ai/internal/ferramentas"
	"github.com/Marcelo-Durval/sankhya-ai/internal/ia"
	"github.com/Marcelo-Durval/sankhya-ai/internal/servico"
)

// POST /api/sankhya/chat: uma mensagem da conversa (ou a resposta a uma gravação pendente).
// Responde em text/event-stream: inicio → texto/ferramenta/resultado/confirmar… → fim | erro.
//
// Campos (multipart ou JSON): conversa (id; vazio cria), texto, arquivo (multipart),
// confirmar ("sim" executa as gravações pendentes; "nao" cancela; texto novo também cancela).
func tratarChat(e *core.RequestEvent) error {
	if e.Auth == nil || e.Auth.Collection().Name != "users" {
		return e.UnauthorizedError("Faça login para conversar com a IA.", nil)
	}
	a, ok := autenticar(e, "chat", "")
	if !ok {
		return e.ForbiddenError("Usuário inativo.", nil)
	}

	var conversaID, texto, confirmar string
	var arq *ia.Arquivo
	var arquivoPB *filesystem.File
	if strings.HasPrefix(e.Request.Header.Get("Content-Type"), "multipart/") {
		if err := e.Request.ParseMultipartForm(25 << 20); err != nil {
			return e.BadRequestError("Envio inválido (arquivos até 20 MB).", nil)
		}
		conversaID, texto, confirmar = e.Request.FormValue("conversa"), e.Request.FormValue("texto"), e.Request.FormValue("confirmar")
		if f, h, err := e.Request.FormFile("arquivo"); err == nil {
			defer f.Close()
			dados, err := io.ReadAll(io.LimitReader(f, 20<<20+1))
			if err != nil || len(dados) > 20<<20 {
				return e.BadRequestError("O arquivo pode ter até 20 MB.", nil)
			}
			arq = &ia.Arquivo{Nome: h.Filename, Tipo: h.Header.Get("Content-Type"), Dados: dados}
			if err := ia.ValidarArquivo(arq); err != nil {
				return erroHTTP(e, err)
			}
			arquivoPB, _ = filesystem.NewFileFromBytes(dados, h.Filename)
		}
	} else {
		var body struct {
			Conversa  string `json:"conversa"`
			Texto     string `json:"texto"`
			Confirmar string `json:"confirmar"`
		}
		if err := e.BindBody(&body); err != nil {
			return e.BadRequestError("Corpo inválido.", nil)
		}
		conversaID, texto, confirmar = body.Conversa, body.Texto, body.Confirmar
	}
	texto = strings.TrimSpace(texto)
	if len(texto) > 20000 {
		return e.BadRequestError("Mensagem longa demais (até 20 mil caracteres). Envie como arquivo.", nil)
	}

	cfg, err := config.Carregar(e.App)
	if err != nil {
		return err
	}
	chave := config.ChaveIA(cfg)
	if OpcoesIA.APIKey != "" {
		chave = OpcoesIA.APIKey
	}
	if chave == "" {
		return e.BadRequestError("Cadastre a chave da API da Anthropic em Configurações → IA para conversar com a IA.", nil)
	}

	var rec *core.Record
	if conversaID != "" {
		rec, err = e.App.FindRecordById("conversas", conversaID)
		if err != nil || rec.GetString("usuario") != e.Auth.Id {
			return e.NotFoundError("Conversa não encontrada.", nil)
		}
		if rec.GetString("status") == "processando" {
			return e.JSON(http.StatusConflict, map[string]any{"message": "A IA ainda está respondendo nesta conversa."})
		}
	} else {
		col, err := e.App.FindCollectionByNameOrId("conversas")
		if err != nil {
			return err
		}
		rec = core.NewRecord(col)
		rec.Set("usuario", e.Auth.Id)
		rec.Set("mensagens", []ia.Mensagem{})
	}

	var hist []ia.Mensagem
	_ = rec.UnmarshalJSONField("mensagens", &hist)
	var pend *ia.Pendente
	if raw := rec.GetString("pendente"); raw != "" && raw != "null" {
		p := &ia.Pendente{}
		if json.Unmarshal([]byte(raw), p) == nil && len(p.Acoes) > 0 {
			pend = p
		}
	}
	confirmar = strings.ToLower(strings.TrimSpace(confirmar))
	if confirmar != "" && pend == nil {
		return e.BadRequestError("Não há gravação aguardando confirmação nesta conversa.", nil)
	}
	if pend == nil && texto == "" && arq == nil {
		return e.BadRequestError("Escreva uma mensagem ou envie um arquivo.", nil)
	}

	if arquivoPB != nil {
		rec.Set("anexos+", arquivoPB)
	}
	if rec.GetString("titulo") == "" {
		rec.Set("titulo", cortar(primeiro(texto, nomeArquivo(arq), "Nova conversa"), 80))
	}
	rec.Set("status", "processando")
	rec.Set("erro", "")
	rec.Set("ambiente", config.Ambiente(cfg))
	if err := e.App.Save(rec); err != nil {
		return e.BadRequestError("Não foi possível gravar a conversa: "+err.Error(), nil)
	}

	// --- a partir daqui a resposta é um stream; o processamento segue mesmo se a aba fechar
	w := e.Response
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	var mu sync.Mutex
	vivo := true
	enviar := func(v any) {
		mu.Lock()
		defer mu.Unlock()
		if !vivo {
			return
		}
		b, _ := json.Marshal(v)
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			vivo = false
			return
		}
		_ = rc.Flush()
	}
	enviar(map[string]any{"tipo": "inicio", "conversa": rec.Id})

	ctx, cancel := context.WithTimeout(context.WithoutCancel(e.Request.Context()), 12*time.Minute)
	defer cancel()

	filtro, err := servico.FiltroApp(e.App, a)
	if err != nil {
		filtro = ferramentas.Filtro{SomenteLeitura: true}
	}
	ativas := ferramentas.Ativas(filtro)
	modo := config.LerModo(cfg)
	aviso := ""
	switch {
	case a.Papel == "leitor":
		aviso = "ATENÇÃO: o perfil desta pessoa só CONSULTA. Se ela pedir para lançar ou cadastrar algo, explique que um operador ou administrador precisa fazer isso."
	case !modo.Gravacao:
		aviso = "ATENÇÃO: a aplicação está em modo SOMENTE LEITURA: não há ferramentas de gravação. Se a pessoa pedir para lançar ou cadastrar algo, faça as consultas, mostre o que seria lançado e explique que o administrador precisa liberar a gravação em Configurações → Modo de operação."
	default:
		var bloqueadas []string
		for _, op := range ferramentas.Operacoes {
			if !modo.Permite(op) {
				bloqueadas = append(bloqueadas, op)
			}
		}
		if len(bloqueadas) > 0 {
			aviso = "Operações de gravação desligadas pelo administrador: " + strings.Join(bloqueadas, ", ") + "."
		}
	}

	fs, fsErr := e.App.NewFilesystem()
	if fsErr == nil {
		defer fs.Close()
	}
	iaCfg := config.LerIA(cfg)
	chat := &ia.Chat{
		Op:          ia.Opcoes{APIKey: chave, Modelo: iaCfg.Modelo, Esforco: iaCfg.Esforco, MaxIteracoes: 25, ClientOptions: OpcoesIA.ClientOptions},
		Ferramentas: ativas,
		Usuario:     primeiro(e.Auth.GetString("nome"), e.Auth.GetString("username"), e.Auth.GetString("email")),
		Papel:       a.Papel,
		Aviso:       aviso,
		Emitir:      func(ev ia.Evento) { enviar(ev) },
		Exec: func(ctx context.Context, nome string, args json.RawMessage) (any, error) {
			if !slices.ContainsFunc(ativas, func(f ferramentas.Ferramenta) bool { return f.Nome == nome }) {
				return nil, ferramentas.ErrIndisponivel
			}
			ctx, c := context.WithTimeout(ctx, 60*time.Second)
			defer c()
			r, _, err := servico.Executar(ctx, e.App, a, nome, args)
			return r, err
		},
		LerArquivo: func(nome string) ([]byte, error) {
			if fsErr != nil {
				return nil, fsErr
			}
			r, err := fs.GetReader(rec.BaseFilesPath() + "/" + nome)
			if err != nil {
				return nil, err
			}
			defer r.Close()
			return io.ReadAll(r)
		},
	}
	usoTotal := map[string]int64{}
	_ = rec.UnmarshalJSONField("uso", &usoTotal)
	somar := func(u map[string]int64) {
		for k, v := range u {
			usoTotal[k] += v
		}
	}
	chat.Salvar = func(h []ia.Mensagem, _ *ia.Pendente, _ map[string]int64) {
		rec.Set("mensagens", h)
		_ = e.App.Save(rec)
	}

	// mensagem da pessoa: resultados das gravações pendentes (confirmadas ou não) + texto/arquivo
	var novos []ia.Bloco
	if pend != nil {
		novos = append(novos, chat.ExecutarPendentes(ctx, pend, confirmar == "sim" && texto == "" && arq == nil)...)
	}
	if arq != nil {
		anexos := rec.GetStringSlice("anexos")
		if len(anexos) > 0 {
			novos = append(novos, ia.Bloco{Tipo: "arquivo", Arquivo: anexos[len(anexos)-1], Nome: arq.Nome, Mime: arq.Tipo})
		}
	}
	if texto != "" {
		novos = append(novos, ia.Bloco{Tipo: "texto", Texto: texto})
	}

	hist, novaPend, uso, err := chat.Turno(ctx, hist, novos)
	somar(uso)
	rec.Set("mensagens", hist)
	rec.Set("uso", usoTotal)
	if novaPend != nil {
		rec.Set("pendente", novaPend)
		rec.Set("status", "aguardando")
	} else {
		rec.Set("pendente", nil)
		rec.Set("status", "pronto")
	}
	if err != nil {
		rec.Set("status", "erro")
		rec.Set("erro", mensagemErroIA(err))
		var ee *ia.ErroEntrada
		if errors.As(err, &ee) {
			rec.Set("erro", ee.Msg)
		}
	}
	if serr := e.App.Save(rec); serr != nil {
		e.App.Logger().Error("conversa: falha ao salvar", "id", rec.Id, "erro", serr)
	}
	if err != nil {
		enviar(map[string]any{"tipo": "erro", "mensagem": rec.GetString("erro")})
	}
	enviar(map[string]any{"tipo": "fim", "conversa": rec.Id, "status": rec.GetString("status")})
	return nil
}

func nomeArquivo(a *ia.Arquivo) string {
	if a == nil {
		return ""
	}
	return a.Nome
}

func primeiro(v ...string) string {
	for _, x := range v {
		if strings.TrimSpace(x) != "" {
			return strings.TrimSpace(x)
		}
	}
	return ""
}
