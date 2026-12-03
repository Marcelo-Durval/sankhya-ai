package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Marcelo-Durval/sankhya-ai/internal/ferramentas"
)

func srv() *Servidor {
	return &Servidor{Versao: "t", Filtro: ferramentas.Filtro{SomenteLeitura: true},
		Executar: func(ctx context.Context, nome string, args json.RawMessage) (any, error) {
			if nome == "obter_produto" {
				return nil, errors.New("falhou")
			}
			return map[string]any{"ok": nome}, nil
		}}
}

func chamar(t *testing.T, corpo string) (int, map[string]any) {
	t.Helper()
	st, out := srv().Tratar(context.Background(), []byte(corpo))
	if out == nil {
		return st, nil
	}
	b, _ := json.Marshal(out)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	return st, m
}

func TestProtocolo(t *testing.T) {
	_, r := chamar(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2099-01-01"}}`)
	if r["result"].(map[string]any)["protocolVersion"] != versoes[0] {
		t.Fatalf("versão: %v", r)
	}
	if st, r := chamar(t, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); st != 202 || r != nil {
		t.Fatalf("notificação: %d %v", st, r)
	}
	_, r = chamar(t, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	for _, f := range r["result"].(map[string]any)["tools"].([]any) {
		if f.(map[string]any)["name"] == "criar_solicitacao_compra" || f.(map[string]any)["name"] == "consultar_sql" {
			t.Fatal("ferramenta filtrada listada")
		}
	}
	_, r = chamar(t, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"obter_produto","arguments":{}}}`)
	if r["result"].(map[string]any)["isError"] != true {
		t.Fatalf("erro de ferramenta: %v", r)
	}
	_, r = chamar(t, `{"jsonrpc":"2.0","id":4,"method":"nao/existe"}`)
	if r["error"].(map[string]any)["code"] != float64(-32601) {
		t.Fatalf("método inexistente: %v", r)
	}
	if _, r = chamar(t, `{bad`); r["error"].(map[string]any)["code"] != float64(-32700) {
		t.Fatalf("parse: %v", r)
	}
}
