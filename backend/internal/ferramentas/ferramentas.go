// Package ferramentas define as funções expostas pela aplicação. Uma única definição serve aos três
// caminhos: API REST, servidor MCP (o Claude usa direto) e o modo IA interno (Claude via API).
package ferramentas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Marcelo-Durval/sankhya-ai/internal/sankhya"
)

// Ferramenta é uma função chamável.
type Ferramenta struct {
	Nome      string
	Descricao string
	Escrita   bool // cria algo no Sankhya (exige papel operador ou admin e o modo gravação ligado)
	// Operacao agrupa as escritas para o admin liberar/bloquear cada uma em Configurações.
	Operacao string
	SQL      bool // só disponível com SANKHYA_PERMITIR_SQL=1
	Schema   map[string]any
	Executar func(ctx context.Context, c *sankhya.Cliente, args json.RawMessage) (any, error)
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

// numFlex aceita número ou texto numérico (o NUNOTA volta como texto das criações).
type numFlex int64

func (n *numFlex) UnmarshalJSON(b []byte) error {
	t := strings.Trim(string(b), `"`)
	v, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
	if err != nil {
		return fmt.Errorf("esperado um número, veio %s", string(b))
	}
	*n = numFlex(v)
	return nil
}

// textoFlex aceita texto ou número (o modelo às vezes manda o código como número).
type textoFlex string

func (t *textoFlex) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*t = textoFlex(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("esperado texto ou número, veio %s", string(b))
	}
	*t = textoFlex(n.String())
	return nil
}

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
		Escrita:  true,
		Operacao: OpSolicitacao,
		Schema:   schemaMovimento("Texto do item como veio no orçamento.", true),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			s, err := lerMovimento(raw)
			if err != nil {
				return nil, err
			}
			return c.CriarSolicitacao(ctx, s)
		},
	},
	{
		Nome: "requisitar_material",
		Descricao: "Cria no Sankhya uma requisição de materiais ao almoxarifado (nota pela TOP de requisição " +
			"configurada, saindo do local do almoxarifado configurado). A requisição fica PENDENTE de atendimento/" +
			"liberação no Sankhya: esta ferramenta nunca confirma a nota nem baixa estoque. Confira antes o saldo " +
			"com consultar_estoque e use só CODPROD confirmados.",
		Escrita:  true,
		Operacao: OpRequisicao,
		Schema:   schemaMovimento("Finalidade ou observação do item.", false),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			s, err := lerMovimento(raw)
			if err != nil {
				return nil, err
			}
			return c.CriarRequisicao(ctx, s)
		},
	},
	{
		Nome: "cadastrar_produto",
		Descricao: "Cadastra um produto novo no Sankhya e devolve o CODPROD. Use SÓ depois de procurar com " +
			"buscar_produtos (várias variações) sem achar, e com a confirmação do usuário. Antes de gravar, a " +
			"ferramenta confere se já existe produto com a mesma descrição ou referência e, se existir, não cadastra " +
			"(devolve os existentes); forcar=true ignora essa conferência. Grupo e unidade não informados usam os " +
			"padrões configurados.",
		Escrita:  true,
		Operacao: OpCadastro,
		Schema: obj(map[string]any{
			"descricao":    map[string]any{"type": "string", "maxLength": 120, "description": "Descrição do produto (vai em maiúsculas)."},
			"codvol":       map[string]any{"type": "string", "description": "Unidade (ex.: UN, PC, KG)."},
			"codgrupoprod": map[string]any{"type": "string", "description": "Grupo de produto (código)."},
			"referencia":   map[string]any{"type": "string", "description": "Referência/código de barras."},
			"refforn":      map[string]any{"type": "string", "description": "Código do produto no fornecedor."},
			"marca":        map[string]any{"type": "string"},
			"ncm":          map[string]any{"type": "string"},
			"forcar":       map[string]any{"type": "boolean", "description": "Cadastrar mesmo havendo produto parecido."},
		}, "descricao"),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a sankhya.NovoProduto
			if err := decodificar(raw, &a, "descricao"); err != nil {
				return nil, err
			}
			return c.CadastrarProduto(ctx, a)
		},
	},
	{
		Nome: "consultar_estoque",
		Descricao: "Consulta o estoque de um ou mais produtos (CODPROD) no Sankhya: saldo, reservado e disponível, " +
			"total e por empresa/local. Filtre pelo local do almoxarifado com codlocal.",
		Schema: obj(map[string]any{
			"codprods": map[string]any{"type": "array", "minItems": 1, "maxItems": 50, "items": map[string]any{"type": "integer"}, "description": "Códigos dos produtos."},
			"codemp":   map[string]any{"type": "integer", "description": "Só esta empresa."},
			"codlocal": map[string]any{"type": "integer", "description": "Só este local de estoque."},
		}, "codprods"),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a struct {
				Codprods []int64 `json:"codprods"`
				Codemp   intOpc  `json:"codemp"`
				Codlocal intOpc  `json:"codlocal"`
			}
			if err := decodificar(raw, &a, "codprods"); err != nil {
				return nil, err
			}
			if len(a.Codprods) == 0 || len(a.Codprods) > 50 {
				return nil, &ErroArgs{"codprods: de 1 a 50"}
			}
			return c.ConsultarEstoque(ctx, a.Codprods, str(a.Codemp), str(a.Codlocal))
		},
	},
	{
		Nome: "listar_locais_estoque",
		Descricao: "Lista os locais de estoque do Sankhya (almoxarifados, manutenção…) com código (CODLOCAL) e " +
			"descrição. Filtre por parte do nome (ex.: \"MANUT\") ou pelo código; vazio lista todos.",
		Schema: obj(map[string]any{
			"termo": map[string]any{"type": "string", "description": "Parte do nome ou o código do local."},
		}),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a struct {
				Termo string `json:"termo"`
			}
			if err := decodificar(raw, &a); err != nil {
				return nil, err
			}
			return c.ListarLocais(ctx, a.Termo)
		},
	},
	{
		Nome: "estoque_do_local",
		Descricao: "Lista os produtos COM SALDO num local de estoque (ex.: o almoxarifado da manutenção): CODPROD, " +
			"descrição, unidade, estoque, reservado e disponível, em ordem alfabética. Informe o local pelo código " +
			"(CODLOCAL) ou por parte do nome (use a raiz sem acento, ex.: \"MANUT\"); se mais de um local combinar, " +
			"a resposta traz as opções. Use termo para filtrar os produtos pela descrição.",
		Schema: obj(map[string]any{
			"local":  map[string]any{"type": "string", "description": "CODLOCAL ou parte do nome do local."},
			"termo":  map[string]any{"type": "string", "description": "Só produtos cuja descrição tenha estas palavras."},
			"codemp": map[string]any{"type": "integer", "description": "Só esta empresa."},
			"limite": map[string]any{"type": "integer", "minimum": 1, "maximum": 300, "description": "Padrão 100."},
		}, "local"),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a struct {
				Local  textoFlex `json:"local"`
				Termo  string    `json:"termo"`
				Codemp intOpc    `json:"codemp"`
				Limite int       `json:"limite"`
			}
			if err := decodificar(raw, &a, "local"); err != nil {
				return nil, err
			}
			if a.Limite == 0 {
				a.Limite = 100
			}
			return c.EstoqueDoLocal(ctx, sankhya.FiltroEstoqueLocal{Local: string(a.Local), CodEmp: str(a.Codemp), Termo: a.Termo, Limite: a.Limite})
		},
	},
	listar("listar_solicitacoes_compra", "solicitacao", "Lista as solicitações de compra do Sankhya (TOPs de solicitação configuradas), mais recentes primeiro."),
	listar("listar_pedidos_compra", "pedido", "Lista os pedidos de compra do Sankhya (TOPs de pedido configuradas), mais recentes primeiro. Use para saber se um material já foi pedido e a quem."),
	listar("listar_requisicoes", "requisicao", "Lista as requisições de material ao almoxarifado (TOPs de requisição configuradas), mais recentes primeiro."),
	{
		Nome:      "consultar_nota",
		Descricao: "Consulta uma nota (solicitação, pedido de compra ou requisição) pelo número único (NUNOTA): cabeçalho (TOP, parceiro, status, pendência, valor) e itens (produto, quantidade, quantidade entregue, pendência).",
		Schema:    obj(map[string]any{"nunota": map[string]any{"type": "integer", "description": "Número único da nota (NUNOTA)."}}, "nunota"),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a struct {
				Nunota numFlex `json:"nunota"`
			}
			if err := decodificar(raw, &a, "nunota"); err != nil {
				return nil, err
			}
			if a.Nunota <= 0 {
				return nil, &ErroArgs{"nunota: informe o número único da nota"}
			}
			r, err := c.ConsultarNota(ctx, int64(a.Nunota))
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

// Operações de escrita (chaves de configuracoes.modo.operacoes).
const (
	OpSolicitacao = "solicitacao_compra"
	OpRequisicao  = "requisicao_material"
	OpCadastro    = "cadastro_produto"
)

// Operacoes na ordem da tela.
var Operacoes = []string{OpSolicitacao, OpRequisicao, OpCadastro}

// Filtro de disponibilidade. O valor zero libera tudo (menos SQL).
type Filtro struct {
	PermitirSQL bool
	// SomenteLeitura: o acesso só consulta (papel leitor, orçamento em modo buscar).
	SomenteLeitura bool
	// Bloqueada diz se a operação de escrita está desligada na instância (modo somente leitura).
	Bloqueada func(op string) bool
	// Excluir tira ferramentas pelo nome (ex.: o modo IA do orçamento não cadastra produto).
	Excluir []string
}

// Disponivel diz se a ferramenta passa no filtro.
func (f Filtro) Disponivel(t Ferramenta) bool {
	if (t.SQL && !f.PermitirSQL) || slices.Contains(f.Excluir, t.Nome) {
		return false
	}
	if t.Escrita && (f.SomenteLeitura || (f.Bloqueada != nil && f.Bloqueada(t.Operacao))) {
		return false
	}
	return true
}

// Ativas devolve as ferramentas disponíveis para o filtro.
func Ativas(f Filtro) []Ferramenta {
	out := []Ferramenta{}
	for _, t := range Todas {
		if !f.Disponivel(t) {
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

// Todas pelo nome (sem filtro).
func PorNome(nome string) (Ferramenta, bool) {
	for _, t := range Todas {
		if t.Nome == nome {
			return t, true
		}
	}
	return Ferramenta{}, false
}

func schemaMovimento(obsItem string, comPreco bool) map[string]any {
	item := map[string]any{
		"codprod":    propCodprod,
		"quantidade": map[string]any{"type": "number", "exclusiveMinimum": 0},
		"codvol":     map[string]any{"type": "string", "description": "Unidade (ex.: UN, CX). Padrão: a do produto."},
		"observacao": map[string]any{"type": "string", "description": obsItem},
	}
	if comPreco {
		item["valor_unitario"] = map[string]any{"type": "number", "minimum": 0, "description": "Preço unitário do orçamento, se houver."}
	}
	return obj(map[string]any{
		"itens": map[string]any{
			"type": "array", "minItems": 1, "maxItems": 200,
			"items": obj(item, "codprod", "quantidade"),
		},
		"codparc":    map[string]any{"type": "integer", "description": "Parceiro, se aplicável. Omitir para usar o configurado."},
		"observacao": map[string]any{"type": "string", "description": "Observação do cabeçalho (ex.: origem, solicitante, finalidade)."},
		"codtipoper": map[string]any{"type": "integer", "description": "TOP. Omitir para usar a configurada."},
		"codemp":     map[string]any{"type": "integer"},
		"codcencus":  map[string]any{"type": "integer", "description": "Centro de resultado."},
		"codnat":     map[string]any{"type": "integer", "description": "Natureza."},
	}, "itens")
}

func lerMovimento(raw json.RawMessage) (sankhya.Solicitacao, error) {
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
		return sankhya.Solicitacao{}, err
	}
	if len(a.Itens) == 0 || len(a.Itens) > 200 {
		return sankhya.Solicitacao{}, &ErroArgs{"itens: de 1 a 200"}
	}
	for i, it := range a.Itens {
		if it.CodProd <= 0 || it.Quantidade <= 0 {
			return sankhya.Solicitacao{}, &ErroArgs{fmt.Sprintf("itens[%d]: codprod e quantidade (> 0) são obrigatórios", i)}
		}
		if it.ValorUnitario != nil && *it.ValorUnitario < 0 {
			return sankhya.Solicitacao{}, &ErroArgs{fmt.Sprintf("itens[%d].valor_unitario: não pode ser negativo", i)}
		}
	}
	s := sankhya.Solicitacao{Itens: a.Itens, Observacao: a.Observacao}
	s.CodParc, s.CodTipOper, s.CodEmp, s.CodCenCus, s.CodNat = str(a.Codparc), str(a.Codtipoper), str(a.Codemp), str(a.Codcencus), str(a.Codnat)
	return s, nil
}

func listar(nome, tipo, descricao string) Ferramenta {
	return Ferramenta{
		Nome:      nome,
		Descricao: descricao + " Filtros opcionais: codprod (notas que têm o produto), codparc, período (dd/mm/aaaa) e somente_pendentes. Para ver os itens use consultar_nota.",
		Schema: obj(map[string]any{
			"codprod":           propCodprod,
			"codparc":           map[string]any{"type": "integer", "description": "Parceiro (fornecedor)."},
			"data_inicial":      map[string]any{"type": "string", "description": "dd/mm/aaaa"},
			"data_final":        map[string]any{"type": "string", "description": "dd/mm/aaaa"},
			"somente_pendentes": map[string]any{"type": "boolean"},
			"limite":            map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "description": "Padrão 30."},
		}),
		Executar: func(ctx context.Context, c *sankhya.Cliente, raw json.RawMessage) (any, error) {
			var a struct {
				Codprod          int64  `json:"codprod"`
				Codparc          int64  `json:"codparc"`
				DataInicial      string `json:"data_inicial"`
				DataFinal        string `json:"data_final"`
				SomentePendentes bool   `json:"somente_pendentes"`
				Limite           *int   `json:"limite"`
			}
			if err := decodificar(raw, &a); err != nil {
				return nil, err
			}
			limite := 30
			if a.Limite != nil {
				limite = *a.Limite
			}
			return c.ListarPorTipo(ctx, tipo, sankhya.FiltroNotas{
				CodProd: a.Codprod, CodParc: a.Codparc, DataIni: strings.TrimSpace(a.DataInicial), DataFim: strings.TrimSpace(a.DataFinal),
				SomentePendentes: a.SomentePendentes, Limite: limite,
			})
		},
	}
}
