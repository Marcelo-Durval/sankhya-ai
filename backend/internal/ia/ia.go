// Package ia é o modo IA: o Claude (API da Anthropic) lê o orçamento, procura cada item no Sankhya
// usando as ferramentas desta aplicação e, se pedido, monta a solicitação de compra — que fica
// pendente para liberação manual.
package ia

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/Marcelo-Durval/sankhya-ai/internal/ferramentas"
)

const sistema = `Você é um assistente de compras integrado ao ERP Sankhya de uma empresa brasileira.
Você recebe um orçamento (texto, PDF ou imagem) e trabalha com as ferramentas disponíveis, que consultam o Sankhya de verdade.

Como trabalhar:
1. Leia o orçamento inteiro e liste cada item: descrição como veio, quantidade, unidade, preço unitário (se houver) e qualquer código/referência impresso.
2. Para cada item, procure o produto com buscar_produtos. Comece pela referência/código impresso, se houver; depois pelo núcleo da descrição (tipo + medida principal, ex.: "PARAFUSO M8"). Se nada vier, tente variações: sinônimos, abreviações comuns de cadastro (ex.: "PARAF", "SEXT", "ZINC"), sem acentos, menos palavras. Faça várias buscas em paralelo quando forem independentes.
3. Escolha o produto cujo cadastro corresponde ao item (tipo, medida, material, marca quando relevante). Nunca invente um CODPROD: só use códigos devolvidos pelas ferramentas. Se houver mais de um candidato plausível, marque a confiança como "media" e cite as alternativas.
4. Confiança: "alta" = mesmo produto sem dúvida; "media" = provável, mas com diferença ou ambiguidade a conferir; "baixa" = só parecido; "nao_encontrado" = nenhum candidato.

%s

Resposta final, em português: um resumo curto (quantos itens, quantos encontrados, pontos de atenção) e, no fim, um bloco ` + "```json" + ` com exatamente este formato:
{"itens":[{"item_orcamento":"...","quantidade":0,"unidade":"...","valor_unitario":null,"codprod":null,"descricao_sankhya":null,"codvol":null,"confianca":"alta|media|baixa|nao_encontrado","alternativas":[{"codprod":0,"descricao":"..."}],"observacao":"..."}],"nunota":null}`

const modoBuscar = `Modo: SOMENTE CONSULTA. Não crie nada no Sankhya; apenas identifique os códigos.`

const modoCriar = `Modo: CRIAR SOLICITAÇÃO. Depois de identificar os itens, chame criar_solicitacao_compra UMA vez, incluindo somente os itens com confiança "alta" (e "media" apenas se o usuário pediu explicitamente), com a quantidade, a unidade do cadastro (codvol) e o valor unitário do orçamento quando houver; em observacao de cada item coloque o texto original do orçamento. Itens fora da solicitação devem ser listados na resposta. A solicitação fica pendente de liberação — deixe isso claro e informe o NUNOTA devolvido.`

// Arquivo anexado ao orçamento.
type Arquivo struct {
	Nome  string
	Tipo  string // MIME
	Dados []byte
}

// Entrada do processamento.
type Entrada struct {
	Texto      string
	Instrucoes string
	Arquivo    *Arquivo
}

// Opcoes do modelo.
type Opcoes struct {
	APIKey        string
	Modelo        string
	Esforco       string
	MaxIteracoes  int
	ClientOptions []option.RequestOption // testes: option.WithBaseURL etc.
}

// Executor roda uma ferramenta com as permissões de quem pediu.
type Executor func(ctx context.Context, nome string, args json.RawMessage) (any, error)

// Item da tabela devolvida pela IA.
type Item map[string]any

// Resultado do processamento.
type Resultado struct {
	Resposta     string           `json:"resposta"`
	Itens        []Item           `json:"itens"`
	Solicitacoes []map[string]any `json:"solicitacoes"`
	Incompleto   bool             `json:"incompleto"`
	Uso          map[string]int64 `json:"uso"`
}

// ErroEntrada: problema no que o usuário enviou (formato, vazio).
type ErroEntrada struct{ Msg string }

func (e *ErroEntrada) Error() string { return e.Msg }

var reJSON = regexp.MustCompile("(?s)```json\\s*(.*?)```")

// ExtrairJSON pega o último bloco ```json da resposta (nil se não houver ou for inválido).
func ExtrairJSON(texto string) map[string]any {
	m := reJSON.FindAllStringSubmatch(texto, -1)
	if len(m) == 0 {
		return nil
	}
	var out map[string]any
	if json.Unmarshal([]byte(m[len(m)-1][1]), &out) != nil {
		return nil
	}
	return out
}

var tiposImagem = map[string]anthropic.BetaBase64ImageSourceMediaType{
	"image/png":  anthropic.BetaBase64ImageSourceMediaTypeImagePNG,
	"image/jpeg": anthropic.BetaBase64ImageSourceMediaTypeImageJPEG,
	"image/gif":  anthropic.BetaBase64ImageSourceMediaTypeImageGIF,
	"image/webp": anthropic.BetaBase64ImageSourceMediaTypeImageWebP,
}

// MontarConteudo converte texto/arquivo nos blocos da mensagem do usuário.
func MontarConteudo(e Entrada) ([]anthropic.BetaContentBlockParamUnion, error) {
	var blocos []anthropic.BetaContentBlockParamUnion
	if e.Arquivo != nil {
		bs, err := blocosArquivo(e.Arquivo)
		if err != nil {
			return nil, err
		}
		blocos = append(blocos, bs...)
	}
	if t := strings.TrimSpace(e.Texto); t != "" {
		blocos = append(blocos, anthropic.NewBetaTextBlock("Orçamento:\n\n"+t))
	}
	if len(blocos) == 0 {
		return nil, &ErroEntrada{"Envie o texto do orçamento ou um arquivo."}
	}
	if i := strings.TrimSpace(e.Instrucoes); i != "" {
		blocos = append(blocos, anthropic.NewBetaTextBlock("Instruções adicionais do usuário: "+i))
	}
	return blocos, nil
}

// ValidarArquivo confere se o formato do anexo é aceito.
func ValidarArquivo(a *Arquivo) error {
	_, err := blocosArquivo(a)
	return err
}

// blocosArquivo converte um anexo (PDF, imagem, texto/CSV) em blocos da API.
func blocosArquivo(a *Arquivo) ([]anthropic.BetaContentBlockParamUnion, error) {
	var blocos []anthropic.BetaContentBlockParamUnion
	if a != nil && len(a.Dados) > 0 {
		tipo := strings.ToLower(strings.TrimSpace(strings.Split(a.Tipo, ";")[0]))
		nome := strings.ToLower(a.Nome)
		switch {
		case tipo == "application/pdf":
			blocos = append(blocos, anthropic.NewBetaDocumentBlock(anthropic.BetaBase64PDFSourceParam{Data: base64.StdEncoding.EncodeToString(a.Dados)}))
		case tiposImagem[tipo] != "":
			blocos = append(blocos, anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{Data: base64.StdEncoding.EncodeToString(a.Dados), MediaType: tiposImagem[tipo]}))
		case strings.HasPrefix(tipo, "text/") || strings.HasSuffix(nome, ".csv") || strings.HasSuffix(nome, ".txt") || strings.HasSuffix(nome, ".tsv"):
			if !utf8.Valid(a.Dados) {
				return nil, &ErroEntrada{"O arquivo de texto precisa estar em UTF-8."}
			}
			blocos = append(blocos, anthropic.NewBetaTextBlock(fmt.Sprintf("Arquivo %q:\n\n%s", a.Nome, a.Dados)))
		default:
			return nil, &ErroEntrada{"Formato não suportado. Envie PDF, imagem (PNG/JPG/WEBP), CSV/TXT ou cole o texto. Planilhas Excel: salve como CSV ou PDF."}
		}
	}
	return blocos, nil
}

func ferramentasAPI(lista []ferramentas.Ferramenta) []anthropic.BetaToolUnionParam {
	out := make([]anthropic.BetaToolUnionParam, 0, len(lista))
	for _, f := range lista {
		schema := anthropic.BetaToolInputSchemaParam{Properties: f.Schema["properties"]}
		if req, ok := f.Schema["required"].([]string); ok {
			schema.Required = req
		}
		schema.ExtraFields = map[string]any{"additionalProperties": false}
		t := anthropic.BetaToolParam{Name: f.Nome, Description: anthropic.String(f.Descricao), InputSchema: schema}
		out = append(out, anthropic.BetaToolUnionParam{OfTool: &t})
	}
	return out
}

// ErrRecusa: o modelo recusou processar o conteúdo.
var ErrRecusa = errors.New("a IA recusou processar este conteúdo")

// Processar roda o loop de ferramentas até a resposta final.
func Processar(ctx context.Context, op Opcoes, criar bool, disponiveis []ferramentas.Ferramenta, exec Executor, e Entrada) (*Resultado, error) {
	conteudo, err := MontarConteudo(e)
	if err != nil {
		return nil, err
	}
	if op.MaxIteracoes <= 0 {
		op.MaxIteracoes = 30
	}
	modo := modoBuscar
	if criar {
		modo = modoCriar
	}
	client := anthropic.NewClient(append([]option.RequestOption{option.WithAPIKey(op.APIKey)}, op.ClientOptions...)...)
	tools := ferramentasAPI(disponiveis)
	msgs := []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(conteudo...)}
	res := &Resultado{Itens: []Item{}, Solicitacoes: []map[string]any{}, Uso: map[string]int64{}}
	var final *anthropic.BetaMessage

	for i := 0; i < op.MaxIteracoes; i++ {
		resp, err := client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
			Model:     anthropic.Model(op.Modelo),
			MaxTokens: 16000,
			System:    []anthropic.BetaTextBlockParam{{Text: fmt.Sprintf(sistema, modo)}},
			Tools:     tools,
			Messages:  msgs,
			// cacheia ferramentas + sistema + histórico entre as voltas do loop
			CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
			OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffort(op.Esforco)},
			// recusa de segurança é reexecutada automaticamente em outro modelo
			Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
			Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		})
		if err != nil {
			return nil, err
		}
		final = resp
		res.Uso["entrada"] += resp.Usage.InputTokens
		res.Uso["saida"] += resp.Usage.OutputTokens
		res.Uso["cache"] += resp.Usage.CacheReadInputTokens
		if resp.StopReason == anthropic.BetaStopReasonRefusal {
			return nil, ErrRecusa
		}
		msgs = append(msgs, resp.ToParam())
		if resp.StopReason == anthropic.BetaStopReasonPauseTurn {
			continue
		}
		if resp.StopReason != anthropic.BetaStopReasonToolUse {
			break
		}
		var resultados []anthropic.BetaContentBlockParamUnion
		for _, b := range resp.Content {
			tu, ok := b.AsAny().(anthropic.BetaToolUseBlock)
			if !ok {
				continue
			}
			r, err := exec(ctx, tu.Name, json.RawMessage(tu.JSON.Input.Raw()))
			if err != nil {
				resultados = append(resultados, anthropic.NewBetaToolResultBlock(tu.ID, "Erro: "+err.Error(), true))
				continue
			}
			if tu.Name == "criar_solicitacao_compra" {
				var m map[string]any
				b, _ := json.Marshal(r)
				_ = json.Unmarshal(b, &m)
				res.Solicitacoes = append(res.Solicitacoes, m)
			}
			b, _ := json.Marshal(r)
			resultados = append(resultados, anthropic.NewBetaToolResultBlock(tu.ID, string(b), false))
		}
		// todos os resultados numa única mensagem
		msgs = append(msgs, anthropic.NewBetaUserMessage(resultados...))
	}

	var textos []string
	for _, b := range final.Content {
		if t, ok := b.AsAny().(anthropic.BetaTextBlock); ok {
			textos = append(textos, t.Text)
		}
	}
	texto := strings.TrimSpace(strings.Join(textos, "\n"))
	if j := ExtrairJSON(texto); j != nil {
		if itens, ok := j["itens"].([]any); ok {
			for _, it := range itens {
				if m, ok := it.(map[string]any); ok {
					res.Itens = append(res.Itens, m)
				}
			}
		}
	}
	res.Resposta = strings.TrimSpace(reJSON.ReplaceAllString(texto, ""))
	res.Incompleto = final.StopReason == anthropic.BetaStopReasonToolUse || final.StopReason == anthropic.BetaStopReasonMaxTokens || final.StopReason == anthropic.BetaStopReasonPauseTurn
	return res, nil
}
