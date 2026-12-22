// Package mcp implementa o servidor MCP (Model Context Protocol), transporte "Streamable HTTP" sem
// estado: cada POST traz uma mensagem JSON-RPC e recebe a resposta em JSON. É assim que o Claude
// (claude.ai, Claude Desktop, Claude Code) usa as funções desta ferramenta diretamente.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/Marcelo-Durval/sankhya-ai/internal/ferramentas"
)

var versoes = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

const instrucoes = `Ferramenta de integração com o ERP Sankhya.
- Para achar códigos de produto de um orçamento: use buscar_produtos item a item (tente variações de termo se nada vier) e confirme com obter_produto quando preciso. Nunca invente CODPROD.
- Fluxo de um material: buscar_produtos (tente variações) → consultar_estoque → se faltar, veja se já há pedido (listar_pedidos_compra com codprod) ou solicitação (listar_solicitacoes_compra) → só então crie a solicitação (criar_solicitacao_compra) ou, havendo saldo, a requisição ao almoxarifado (requisitar_material).
- "O que tem no estoque da manutenção/almoxarifado X?": estoque_do_local com parte do nome do local (ex.: MANUT); listar_locais_estoque mostra os locais.
- Análises: ficha_produto (tudo de um item numa chamada), historico_compras (último preço e fornecedores), consumo_produto (média mensal e cobertura do estoque, para dimensionar a compra), itens_a_receber (pedidos pendentes, para cobrar fornecedor), estoque_abaixo_minimo (o que repor num local) e consultar_cadastro (centro de resultado, natureza, empresa, grupo, TOP, unidade).
- Ao sugerir uma compra, considere o consumo médio, o estoque disponível e o que já está a receber; diga de onde vieram os números.
- cadastrar_produto só depois de procurar bem sem achar e com a confirmação do usuário.
- criar_solicitacao_compra e requisitar_material criam notas PENDENTES; a liberação/confirmação é sempre manual no Sankhya. Antes de gravar, mostre ao usuário os itens e códigos, a menos que ele já tenha pedido para gravar direto.
- Se as ferramentas de gravação não aparecerem, a aplicação está em modo SOMENTE LEITURA (o administrador libera em Configurações).`

// Executor roda uma ferramenta (com permissão e auditoria já aplicadas por quem chama).
type Executor func(ctx context.Context, nome string, args json.RawMessage) (any, error)

// Servidor responde às mensagens de uma conexão MCP.
type Servidor struct {
	Versao   string
	Filtro   ferramentas.Filtro
	Executar Executor
}

type mensagem struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcErro struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func resultado(id json.RawMessage, r any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": r}
}

// Erro monta uma resposta de erro JSON-RPC.
func Erro(id json.RawMessage, code int, msg string) map[string]any {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return map[string]any{"jsonrpc": "2.0", "id": id, "error": rpcErro{code, msg}}
}

func (s *Servidor) tratar(ctx context.Context, raw json.RawMessage) any {
	var m mensagem
	if json.Unmarshal(raw, &m) != nil || m.JSONRPC != "2.0" || m.Method == "" {
		var x struct {
			ID json.RawMessage `json:"id"`
		}
		_ = json.Unmarshal(raw, &x)
		return Erro(x.ID, -32600, "Requisição JSON-RPC inválida.")
	}
	if len(m.ID) == 0 || string(m.ID) == "null" {
		return nil // notificação (initialized, cancelled…): nada a responder
	}
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(m.Params, &p)
		v := versoes[0]
		if slices.Contains(versoes, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		return resultado(m.ID, map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "sankhya-ia", "title": "Sankhya IA", "version": s.Versao},
			"instructions":    instrucoes,
		})
	case "ping":
		return resultado(m.ID, map[string]any{})
	case "tools/list":
		tools := []map[string]any{}
		for _, f := range ferramentas.Ativas(s.Filtro) {
			tools = append(tools, map[string]any{
				"name":        f.Nome,
				"title":       strings.ReplaceAll(f.Nome, "_", " "),
				"description": f.Descricao,
				"inputSchema": f.Schema,
				"annotations": map[string]any{
					"readOnlyHint": !f.Escrita, "destructiveHint": false, "idempotentHint": !f.Escrita, "openWorldHint": false,
				},
			})
		}
		return resultado(m.ID, map[string]any{"tools": tools})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		_ = json.Unmarshal(m.Params, &p)
		if _, ok := ferramentas.Buscar(s.Filtro, p.Name); !ok {
			return Erro(m.ID, -32602, "Ferramenta desconhecida: "+p.Name)
		}
		r, err := s.Executar(ctx, p.Name, p.Arguments)
		if err != nil {
			// erro de execução volta como resultado: o modelo lê e pode corrigir
			return resultado(m.ID, map[string]any{
				"content": []map[string]any{{"type": "text", "text": "Erro: " + err.Error()}},
				"isError": true,
			})
		}
		texto, _ := json.MarshalIndent(r, "", "  ")
		out := map[string]any{"content": []map[string]any{{"type": "text", "text": string(texto)}}, "isError": false}
		var estruturado map[string]any
		if json.Unmarshal(texto, &estruturado) == nil {
			out["structuredContent"] = estruturado
		} else {
			out["structuredContent"] = map[string]any{"resultado": r}
		}
		return resultado(m.ID, out)
	case "resources/list":
		return resultado(m.ID, map[string]any{"resources": []any{}})
	case "prompts/list":
		return resultado(m.ID, map[string]any{"prompts": []any{}})
	}
	return Erro(m.ID, -32601, "Método não suportado: "+m.Method)
}

// Tratar aceita uma mensagem ou um lote; devolve (status HTTP, corpo ou nil).
func (s *Servidor) Tratar(ctx context.Context, corpo []byte) (int, any) {
	corpo = bytes.TrimSpace(corpo)
	if len(corpo) > 0 && corpo[0] == '[' {
		var lote []json.RawMessage
		if json.Unmarshal(corpo, &lote) != nil {
			return 400, Erro(nil, -32700, "JSON inválido.")
		}
		out := []any{}
		for _, m := range lote {
			if r := s.tratar(ctx, m); r != nil {
				out = append(out, r)
			}
		}
		if len(out) == 0 {
			return 202, nil
		}
		return 200, out
	}
	if !json.Valid(corpo) {
		return 400, Erro(nil, -32700, "JSON inválido.")
	}
	if r := s.tratar(ctx, corpo); r != nil {
		return 200, r
	}
	return 202, nil
}
