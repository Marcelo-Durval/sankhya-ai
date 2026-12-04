package rotas_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/pocketbase/dbx"

	"github.com/Marcelo-Durval/sankhya-ai/internal/rotas"
)

type roteiro func(n int, corpo map[string]any) (content []map[string]any, stop string)

// Anthropic falsa em streaming (SSE), com as respostas ditadas pelo roteiro.
func anthropicStream(t *testing.T, r roteiro) *[]map[string]any {
	var mu sync.Mutex
	pedidos := []map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var corpo map[string]any
		_ = json.NewDecoder(req.Body).Decode(&corpo)
		mu.Lock()
		pedidos = append(pedidos, corpo)
		n := len(pedidos)
		mu.Unlock()
		content, stop := r(n, corpo)
		w.Header().Set("Content-Type", "text/event-stream")
		ev := func(tipo string, v map[string]any) {
			v["type"] = tipo
			b, _ := json.Marshal(v)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", tipo, b)
		}
		ev("message_start", map[string]any{"message": map[string]any{"id": fmt.Sprintf("msg_%d", n), "type": "message", "role": "assistant",
			"model": "claude-opus-5-5", "content": []any{}, "stop_reason": nil, "usage": map[string]any{"input_tokens": 10, "output_tokens": 0}}})
		for i, c := range content {
			switch c["type"] {
			case "text":
				ev("content_block_start", map[string]any{"index": i, "content_block": map[string]any{"type": "text", "text": ""}})
				ev("content_block_delta", map[string]any{"index": i, "delta": map[string]any{"type": "text_delta", "text": c["text"]}})
			case "tool_use":
				ev("content_block_start", map[string]any{"index": i, "content_block": map[string]any{"type": "tool_use", "id": c["id"], "name": c["name"], "input": map[string]any{}}})
				in, _ := json.Marshal(c["input"])
				ev("content_block_delta", map[string]any{"index": i, "delta": map[string]any{"type": "input_json_delta", "partial_json": string(in)}})
			}
			ev("content_block_stop", map[string]any{"index": i})
		}
		ev("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop}, "usage": map[string]any{"output_tokens": 5}})
		ev("message_stop", map[string]any{})
	}))
	t.Cleanup(srv.Close)
	rotas.OpcoesIA.APIKey = "sk-ant-falsa"
	rotas.OpcoesIA.ClientOptions = []option.RequestOption{option.WithBaseURL(srv.URL), option.WithMaxRetries(0)}
	t.Cleanup(func() { rotas.OpcoesIA = rotasZero })
	return &pedidos
}

// chat manda uma mensagem e devolve os eventos do stream.
func (a *ambiente) chat(token string, corpo map[string]any) (int, []map[string]any) {
	a.t.Helper()
	b, _ := json.Marshal(corpo)
	r := httptest.NewRequest("POST", "/api/sankhya/chat", strings.NewReader(string(b)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", token)
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	var evs []map[string]any
	sc := bufio.NewScanner(strings.NewReader(w.Body.String()))
	sc.Buffer(make([]byte, 1<<20), 1<<22)
	for sc.Scan() {
		if l := sc.Text(); strings.HasPrefix(l, "data: ") {
			var m map[string]any
			_ = json.Unmarshal([]byte(l[6:]), &m)
			evs = append(evs, m)
		}
	}
	return w.Code, evs
}

func tipos(evs []map[string]any) string {
	var t []string
	for _, e := range evs {
		t = append(t, fmt.Sprint(e["tipo"]))
	}
	return strings.Join(t, ",")
}

func nomesFerramentas(corpo map[string]any) string {
	var n []string
	for _, t := range corpo["tools"].([]any) {
		n = append(n, t.(map[string]any)["name"].(string))
	}
	return strings.Join(n, ",")
}

func TestChatConsultaEConfirmaGravacao(t *testing.T) {
	a := novo(t)
	admin := a.usuario("admin", "admin", true)
	oper := a.usuario("oper", "operador", true)
	leitor := a.usuario("leitor", "leitor", true)
	pedidos := anthropicStream(t, func(n int, corpo map[string]any) ([]map[string]any, string) {
		msgs := corpo["messages"].([]any)
		ultima, _ := json.Marshal(msgs[len(msgs)-1])
		u := string(ultima)
		switch {
		case strings.Contains(u, "tem parafuso"):
			return []map[string]any{
				{"type": "text", "text": "Vou procurar."},
				{"type": "tool_use", "id": "tu_a", "name": "buscar_produtos", "input": map[string]any{"termo": "parafuso m8"}},
				{"type": "tool_use", "id": "tu_b", "name": "consultar_estoque", "input": map[string]any{"codprods": []int{1001}}},
			}, "tool_use"
		case strings.Contains(u, "requisite"):
			return []map[string]any{
				{"type": "text", "text": "Vou lançar a requisição de 5 UN do 1001."},
				{"type": "tool_use", "id": "tu_c", "name": "requisitar_material", "input": map[string]any{"itens": []any{map[string]any{"codprod": 1001, "quantidade": 5}}}},
			}, "tool_use"
		case strings.Contains(u, "tool_result"):
			return []map[string]any{{"type": "text", "text": "Pronto: " + map[bool]string{true: "cancelado", false: "feito"}[strings.Contains(u, "CANCELOU")]}}, "end_turn"
		}
		return []map[string]any{{"type": "text", "text": "Olá!"}}, "end_turn"
	})

	if code, _ := a.req("POST", "/api/sankhya/chat", "", map[string]any{"texto": "oi"}); code != 401 {
		t.Fatalf("chat sem login: %d", code)
	}
	if code, out := a.req("POST", "/api/sankhya/config", admin, map[string]any{
		"requisicao": map[string]any{"codtipoper": "502", "codlocalorig": "101"}, "chave_ia": "sk-ant-x",
	}); code != 200 {
		t.Fatalf("config: %d %v", code, out)
	}

	// 1) consulta: ferramentas rodam e a resposta chega em stream
	code, evs := a.chat(oper, map[string]any{"texto": "tem parafuso m8 no estoque?"})
	if code != 200 || !strings.Contains(tipos(evs), "inicio,texto,ferramenta,ferramenta,resultado,resultado,texto,fim") {
		t.Fatalf("stream da consulta: %d %s %v", code, tipos(evs), evs)
	}
	conv := evs[0]["conversa"].(string)
	// em somente leitura a IA nem recebe as ferramentas de gravação
	if f := nomesFerramentas((*pedidos)[0]); strings.Contains(f, "requisitar_material") || !strings.Contains(f, "consultar_estoque") {
		t.Fatalf("ferramentas em somente leitura: %s", f)
	}
	if !strings.Contains(fmt.Sprint((*pedidos)[0]["system"]), "SOMENTE LEITURA") {
		t.Fatal("sistema sem o aviso de somente leitura")
	}
	rec, _ := a.app.FindRecordById("conversas", conv)
	if rec.GetString("status") != "pronto" || rec.GetString("titulo") != "tem parafuso m8 no estoque?" || !strings.Contains(rec.GetString("mensagens"), "370") {
		t.Fatalf("conversa gravada: %s %s", rec.GetString("status"), rec.GetString("mensagens"))
	}
	// só o dono vê
	if code, _ := a.req("GET", "/api/collections/conversas/records/"+conv, leitor, nil); code != 404 {
		t.Fatalf("outra pessoa viu a conversa: %d", code)
	}
	if code, _ := a.req("GET", "/api/collections/conversas/records/"+conv, oper, nil); code != 200 {
		t.Fatalf("dono não vê a conversa: %d", code)
	}
	if code, _ := a.chat(leitor, map[string]any{"conversa": conv, "texto": "oi"}); code != 404 {
		t.Fatalf("outra pessoa escreveu na conversa: %d", code)
	}

	// 2) gravação: liga o modo gravação; a requisição PARA no cartão de confirmação
	if code, _ := a.req("POST", "/api/sankhya/config", admin, map[string]any{"modo": map[string]any{"gravacao": true}}); code != 200 {
		t.Fatal("ligar gravação")
	}
	code, evs = a.chat(oper, map[string]any{"conversa": conv, "texto": "requisite 5 para a manutenção"})
	if code != 200 || !strings.HasSuffix(tipos(evs), "ferramenta,confirmar,fim") {
		t.Fatalf("stream da gravação: %s", tipos(evs))
	}
	rec, _ = a.app.FindRecordById("conversas", conv)
	if rec.GetString("status") != "aguardando" || !strings.Contains(rec.GetString("pendente"), "requisitar_material") {
		t.Fatalf("pendência: %s %s", rec.GetString("status"), rec.GetString("pendente"))
	}
	if n, _ := a.app.CountRecords("auditoria", dbx.HashExp{"acao": "requisitar_material"}); n != 0 {
		t.Fatal("gravou antes da confirmação")
	}
	if code, _ := a.chat(oper, map[string]any{"conversa": "", "confirmar": "sim"}); code != 400 {
		t.Fatalf("confirmar sem pendência: %d", code)
	}

	// 3) confirma: grava no Sankhya e a IA continua
	code, evs = a.chat(oper, map[string]any{"conversa": conv, "confirmar": "sim"})
	if code != 200 || !strings.Contains(tipos(evs), "resultado,texto,fim") {
		t.Fatalf("confirmação: %s %v", tipos(evs), evs)
	}
	if n, _ := a.app.CountRecords("auditoria", dbx.HashExp{"acao": "requisitar_material"}); n != 1 {
		t.Fatal("requisição confirmada não gravou")
	}
	rec, _ = a.app.FindRecordById("conversas", conv)
	if rec.GetString("status") != "pronto" || !strings.Contains(rec.GetString("mensagens"), "Pronto: feito") || !strings.Contains(rec.GetString("mensagens"), "50001") {
		t.Fatalf("depois de confirmar: %s", rec.GetString("mensagens"))
	}

	// 4) cancela: nada é gravado
	a.chat(oper, map[string]any{"conversa": conv, "texto": "requisite mais 5"})
	code, evs = a.chat(oper, map[string]any{"conversa": conv, "confirmar": "nao"})
	if code != 200 || !strings.Contains(fmt.Sprint(evs), "Pronto: cancelado") {
		t.Fatalf("cancelamento: %v", evs)
	}
	if n, _ := a.app.CountRecords("auditoria", dbx.HashExp{"acao": "requisitar_material"}); n != 1 {
		t.Fatal("gravação cancelada foi executada")
	}

	// leitor nunca recebe ferramentas de gravação, mesmo com a gravação ligada
	antes := len(*pedidos)
	a.chat(leitor, map[string]any{"texto": "oi"})
	if f := nomesFerramentas((*pedidos)[antes]); strings.Contains(f, "criar_solicitacao_compra") {
		t.Fatalf("leitor recebeu ferramentas de gravação: %s", f)
	}
}
