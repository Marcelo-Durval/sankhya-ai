// Package ferramentas define as funções expostas pela aplicação. Uma única definição serve aos três
// caminhos: API REST, servidor MCP (o Claude usa direto) e o modo IA interno (Claude via API).
package ferramentas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Marcelo-Durval/sankhya-ai/internal/sankhya"
)

// Ferramenta é uma função chamável.
type Ferramenta struct {
	Nome      string
	Descricao string
	Escrita   bool // cria algo no Sankhya (exige papel operador ou admin)
	SQL       bool // só disponível com SANKHYA_PERMITIR_SQL=1
	Schema    map[string]any
	Executar  func(ctx context.Context, c *sankhya.Cliente, args json.RawMessage) (any, error)
}

// ErroArgs indica argumentos inválidos (HTTP 400 / isError no MCP).
type ErroArgs struct{ Msg string }

func (e *ErroArgs) Error() string { return "Argumentos inválidos: " + e.Msg }

func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

var propTermo = map[string]any{"type": "string", "description": "Texto a procurar (descrição, referência ou código)."}
var propCodprod = map[string]any{"type": "integer", "description": "Código interno do produto no Sankhya (CODPROD)."}

// decodificar faz o parse estrito (campo desconhecido = erro) e confere obrigatórios.
func decodificar(raw json.RawMessage, dest any, obrigatorios ...string) error {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		raw = json.RawMessage(`{}`)
	}
	var mapa map[string]json.RawMessage
	if err := json.Unmarshal(raw, &mapa); err != nil {
		return &ErroArgs{"esperado um objeto JSON"}
	}
	for _, o := range obrigatorios {
		if v, ok := mapa[o]; !ok || string(v) == "null" {
			return &ErroArgs{o + ": obrigatório"}
		}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(dest); err != nil {
		msg := err.Error()
		msg = strings.TrimPrefix(msg, "json: ")
		return &ErroArgs{msg}
	}
	return nil
}

type intOpc = *int64

func str(p intOpc) string {
	if p == nil {
		return ""
	}
	return strconv.FormatInt(*p, 10)
}

// Todas as ferramentas, na ordem em que aparecem para o modelo.
var Todas = []Ferramenta{
	{
		Nome: "buscar_produtos",
		Descricao: "Procura produtos no cadastro do Sankhya por descrição (todas as palavras precisam aparecer), " +
			"pelo código interno (CODPROD) ou pela referência/código do fornecedor. Devolve CODPROD, descrição, " +
			"referências, marca e unidade (CODVOL). Use termos curtos e o núcleo do nome (ex.: \"PARAFUSO M8\") e " +
			"tente variações/sinônimos/abreviações se nada vier.",
		Schema: obj(map[string]any{
			"termo":          propTermo,
			"limite":         map[string]any{"type": "integer", "minimum": 1, "maximum": 50, "description": "Máximo de resultados (padrão 15)."},
			"somente_ativos": map[string]any{"type": "boolean", "description": "Só produtos ativos (padrão true)."},
		}, "termo"),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a struct {
				Termo         string `json:"termo"`
				Limite        *int   `json:"limite"`
				SomenteAtivos *bool  `json:"somente_ativos"`
			}
			if err := decodificar(raw, &a, "termo"); err != nil {
				return nil, err
			}
			limite, ativos := 15, true
			if a.Limite != nil {
				limite = *a.Limite
			}
			if a.SomenteAtivos != nil {
				ativos = *a.SomenteAtivos
			}
			return c.BuscarProdutos(ctx, a.Termo, limite, ativos)
		},
	},
	{
		Nome:      "obter_produto",
		Descricao: "Lê um produto do Sankhya pelo CODPROD exato.",
		Schema:    obj(map[string]any{"codprod": propCodprod}, "codprod"),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a struct {
				Codprod int64 `json:"codprod"`
			}
			if err := decodificar(raw, &a, "codprod"); err != nil {
				return nil, err
			}
			r, err := c.ObterProduto(ctx, a.Codprod)
			if err != nil {
				return nil, err
			}
			if r == nil {
				return map[string]any{"encontrado": false}, nil
			}
			return r, nil
		},
	},
	{
		Nome:      "buscar_parceiros",
		Descricao: "Procura parceiros (fornecedores/clientes) no Sankhya por nome, razão social, CNPJ/CPF ou CODPARC.",
		Schema: obj(map[string]any{
			"termo":  propTermo,
			"limite": map[string]any{"type": "integer", "minimum": 1, "maximum": 30},
		}, "termo"),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a struct {
				Termo  string `json:"termo"`
				Limite *int   `json:"limite"`
			}
			if err := decodificar(raw, &a, "termo"); err != nil {
				return nil, err
			}
			limite := 10
			if a.Limite != nil {
				limite = *a.Limite
			}
			return c.BuscarParceiros(ctx, a.Termo, limite)
		},
	},
	{
		Nome: "criar_solicitacao_compra",
		Descricao: "Cria no Sankhya uma solicitação de compra (nota pela TOP configurada) com os itens informados. " +
			"A nota fica PENDENTE DE LIBERAÇÃO: esta ferramenta nunca confirma nem libera — isso é feito por uma " +
			"pessoa no Sankhya. Só use com CODPROD confirmados por buscar_produtos/obter_produto. " +
			"Campos de cabeçalho não informados usam os padrões configurados.",
		Escrita: true,
		Schema: obj(map[string]any{
			"itens": map[string]any{
				"type": "array", "minItems": 1, "maxItems": 200,
				"items": obj(map[string]any{
					"codprod":        propCodprod,
					"quantidade":     map[string]any{"type": "number", "exclusiveMinimum": 0},
					"codvol":         map[string]any{"type": "string", "description": "Unidade (ex.: UN, CX). Padrão: a do produto."},
					"valor_unitario": map[string]any{"type": "number", "minimum": 0, "description": "Preço unitário do orçamento, se houver."},
					"observacao":     map[string]any{"type": "string", "description": "Texto do item como veio no orçamento."},
				}, "codprod", "quantidade"),
			},
			"codparc":    map[string]any{"type": "integer", "description": "Parceiro (fornecedor) da solicitação, se aplicável."},
			"observacao": map[string]any{"type": "string", "description": "Observação do cabeçalho (ex.: origem do orçamento)."},
			"codtipoper": map[string]any{"type": "integer", "description": "TOP. Omitir para usar a configurada."},
			"codemp":     map[string]any{"type": "integer"},
			"codcencus":  map[string]any{"type": "integer", "description": "Centro de resultado."},
			"codnat":     map[string]any{"type": "integer", "description": "Natureza."},
		}, "itens"),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a struct {
				Itens      []sankhya.ItemSolicitacao `json:"itens"`
				Codparc    intOpc                    `json:"codparc"`
				Observacao string                    `json:"observacao"`
				Codtipoper intOpc                    `json:"codtipoper"`
				Codemp     intOpc                    `json:"codemp"`
				Codcencus  intOpc                    `json:"codcencus"`
				Codnat     intOpc                    `json:"codnat"`
			}
			if err := decodificar(raw, &a, "itens"); err != nil {
				return nil, err
			}
			if len(a.Itens) == 0 || len(a.Itens) > 200 {
				return nil, &ErroArgs{"itens: de 1 a 200"}
			}
			for i, it := range a.Itens {
				if it.CodProd <= 0 || it.Quantidade <= 0 {
					return nil, &ErroArgs{fmt.Sprintf("itens[%d]: codprod e quantidade (> 0) são obrigatórios", i)}
				}
				if it.ValorUnitario != nil && *it.ValorUnitario < 0 {
					return nil, &ErroArgs{fmt.Sprintf("itens[%d].valor_unitario: não pode ser negativo", i)}
				}
			}
			s := sankhya.Solicitacao{Itens: a.Itens, Observacao: a.Observacao}
			s.CodParc, s.CodTipOper, s.CodEmp, s.CodCenCus, s.CodNat = str(a.Codparc), str(a.Codtipoper), str(a.Codemp), str(a.Codcencus), str(a.Codnat)
			return c.CriarSolicitacao(ctx, s)
		},
	},
	{
		Nome:      "consultar_nota",
		Descricao: "Consulta o cabeçalho de uma nota/solicitação pelo número único (NUNOTA): status, pendência, valor.",
		Schema:    obj(map[string]any{"nunota": map[string]any{"type": "integer"}}, "nunota"),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a struct {
				Nunota int64 `json:"nunota"`
			}
			if err := decodificar(raw, &a, "nunota"); err != nil {
				return nil, err
			}
			r, err := c.ConsultarNota(ctx, a.Nunota)
			if err != nil {
				return nil, err
			}
			if r == nil {
				return map[string]any{"encontrada": false}, nil
			}
			return r, nil
		},
	},
	{
		Nome: "consultar_sql",
		Descricao: "Executa uma consulta SELECT somente-leitura no banco do Sankhya (DbExplorer). Use só quando as outras " +
			"ferramentas não bastarem. Limite os resultados.",
		SQL: true,
		Schema: obj(map[string]any{
			"sql":    map[string]any{"type": "string"},
			"limite": map[string]any{"type": "integer", "minimum": 1, "maximum": 500},
		}, "sql"),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a struct {
				SQL    string `json:"sql"`
				Limite *int   `json:"limite"`
			}
			if err := decodificar(raw, &a, "sql"); err != nil {
				return nil, err
			}
			limite := 100
			if a.Limite != nil {
				limite = *a.Limite
			}
			return c.ConsultarSQL(ctx, a.SQL, limite)
		},
	},
}

// Filtro de disponibilidade.
type Filtro struct {
	PermitirSQL    bool
	SomenteLeitura bool
}

// Ativas devolve as ferramentas disponíveis para o filtro.
func Ativas(f Filtro) []Ferramenta {
	out := []Ferramenta{}
	for _, t := range Todas {
		if (t.SQL && !f.PermitirSQL) || (t.Escrita && f.SomenteLeitura) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// ErrIndisponivel: ferramenta inexistente ou não permitida para este acesso.
var ErrIndisponivel = errors.New("ferramenta indisponível")

// Buscar acha uma ferramenta ativa pelo nome.
func Buscar(f Filtro, nome string) (Ferramenta, bool) {
	for _, t := range Ativas(f) {
		if t.Nome == nome {
			return t, true
		}
	}
	return Ferramenta{}, false
}
