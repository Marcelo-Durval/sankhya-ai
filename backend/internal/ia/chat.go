package ia

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/Marcelo-Durval/sankhya-ai/internal/ferramentas"
)

// --- Conversa com a IA: a pessoa pede em linguagem natural e o Claude consulta o Sankhya com as
// ferramentas da aplicação. Gravações (solicitação, requisição, cadastro) NUNCA são executadas
// direto: o turno para com a ação pendente e só continua quando a pessoa confirma ou cancela.

const sistemaChat = `Você é o assistente de compras e almoxarifado da empresa, conectado ao ERP Sankhya pelas ferramentas disponíveis (elas consultam e gravam no Sankhya de verdade).
Hoje é %s. Você está falando com %s (perfil %s).

Seu papel: a pessoa pede em linguagem natural e você faz as consultas e lançamentos por ela, para que ela não precise navegar e digitar no Sankhya.

Como trabalhar:
- Responda em português do Brasil, direto e curto. Use tabelas em markdown para listas de produtos, estoque e notas.
- Use as ferramentas sempre que a resposta depender do Sankhya; nunca invente códigos, saldos, notas ou valores. Faça várias consultas em paralelo quando forem independentes.
- Produtos: procure com buscar_produtos pelo núcleo do nome (tipo + medida), tente sinônimos e abreviações de cadastro (PARAF, SEXT, ZINC…) e a referência do fornecedor. Se houver mais de um candidato plausível, mostre as opções e pergunte qual é.
- Para saber o que existe num local (ex.: "o que tem no estoque da manutenção"), use estoque_do_local com parte do nome do local (ex.: MANUT); listar_locais_estoque mostra os locais.
- Para análises use ficha_produto (tudo de um item), historico_compras (último preço e fornecedores), consumo_produto (média mensal e cobertura), itens_a_receber (pedidos em aberto), estoque_abaixo_minimo (o que repor num local) e consultar_cadastro (centro de resultado, natureza, grupo, TOP, unidade). Ao sugerir quantidade de compra, considere consumo médio, disponível e o que já está a receber, e diga de onde vieram os números.
- Quando a pessoa precisar de um material: confira o estoque (consultar_estoque). Se houver saldo, ofereça a requisição ao almoxarifado; se não houver, veja se já existe pedido ou solicitação pendente (listar_pedidos_compra / listar_solicitacoes_compra com codprod) antes de sugerir uma nova solicitação de compra.
- Se o produto não existir no cadastro depois de várias buscas, diga isso e ofereça cadastrar (cadastrar_produto) com uma descrição no padrão do cadastro.
- Orçamentos (PDF, foto, texto): liste cada item com o CODPROD encontrado e a confiança (alta, conferir, não encontrado) e ofereça criar a solicitação com os itens certos.
- Gravações (criar_solicitacao_compra, requisitar_material, cadastrar_produto): quando a pessoa quiser, chame a ferramenta com os dados completos. A aplicação mostra um cartão de confirmação para a pessoa e só grava depois que ela confirmar; se ela cancelar, não insista. Antes de chamar, diga em uma frase o que vai ser lançado. As notas ficam pendentes de liberação/atendimento no Sankhya: você nunca confirma nem libera notas.
- Se faltar dado essencial (quantidade, qual produto), pergunte de forma objetiva.
%s`

// Bloco de uma mensagem guardada.
type Bloco struct {
	Tipo string `json:"tipo"` // texto | arquivo | ferramenta | resultado
	// texto
	Texto string `json:"texto,omitempty"`
	// arquivo (guardado no registro da conversa)
	Arquivo string `json:"arquivo,omitempty"`
	Mime    string `json:"mime,omitempty"`
	// ferramenta (chamada da IA) e resultado
	ID       string          `json:"id,omitempty"`
	Nome     string          `json:"nome,omitempty"`
	Entrada  json.RawMessage `json:"entrada,omitempty"`
	Conteudo string          `json:"conteudo,omitempty"`
	Erro     bool            `json:"erro,omitempty"`
}

// Mensagem guardada na conversa.
type Mensagem struct {
	Papel  string    `json:"papel"` // usuario | assistente
	Blocos []Bloco   `json:"blocos"`
	Quando time.Time `json:"quando"`
}

// Pendente: gravações aguardando a confirmação da pessoa, mais os resultados das consultas
// da mesma volta (que precisam seguir juntos na próxima mensagem).
type Pendente struct {
	Acoes      []Bloco `json:"acoes"`
	Resultados []Bloco `json:"resultados"`
}

// Evento enviado à tela durante o turno.
type Evento struct {
	Tipo     string          `json:"tipo"` // texto | ferramenta | resultado | confirmar
	Texto    string          `json:"texto,omitempty"`
	ID       string          `json:"id,omitempty"`
	Nome     string          `json:"nome,omitempty"`
	Entrada  json.RawMessage `json:"entrada,omitempty"`
	Erro     bool            `json:"erro,omitempty"`
	Resumo   string          `json:"resumo,omitempty"`
	Pendente *Pendente       `json:"pendente,omitempty"`
}

// Chat roda os turnos de uma conversa.
type Chat struct {
	Op          Opcoes
	Ferramentas []ferramentas.Ferramenta
	Exec        Executor
	// LerArquivo devolve o conteúdo de um anexo guardado.
	LerArquivo func(nome string) ([]byte, error)
	Emitir     func(Evento)
	// Salvar persiste o histórico a cada volta (a conversa sobrevive a uma aba fechada).
	Salvar  func(hist []Mensagem, pend *Pendente, uso map[string]int64)
	Usuario string
	Papel   string
	// Aviso extra no sistema (ex.: modo somente leitura).
	Aviso string
}

const maxConteudo = 30000

func cortarConteudo(s string) string {
	if len(s) <= maxConteudo {
		return s
	}
	return s[:maxConteudo] + "\n…(resultado cortado; refine a consulta)"
}

func (c *Chat) escrita(nome string) bool {
	for _, f := range c.Ferramentas {
		if f.Nome == nome {
			return f.Escrita
		}
	}
	return false
}

// ExecutarPendentes roda (confirmar=true) ou recusa as ações pendentes, devolvendo os blocos de
// resultado completos (consultas + gravações) para continuar o turno.
func (c *Chat) ExecutarPendentes(ctx context.Context, p *Pendente, confirmar bool) []Bloco {
	out := append([]Bloco{}, p.Resultados...)
	for _, a := range p.Acoes {
		if !confirmar {
			out = append(out, Bloco{Tipo: "resultado", ID: a.ID, Nome: a.Nome, Conteudo: "A pessoa CANCELOU esta gravação. Nada foi gravado no Sankhya.", Erro: true})
			c.emitir(Evento{Tipo: "resultado", ID: a.ID, Nome: a.Nome, Erro: true, Resumo: "cancelado"})
			continue
		}
		out = append(out, c.rodar(ctx, a))
	}
	return out
}

func (c *Chat) emitir(e Evento) {
	if c.Emitir != nil {
		c.Emitir(e)
	}
}

func (c *Chat) rodar(ctx context.Context, a Bloco) Bloco {
	r, err := c.Exec(ctx, a.Nome, a.Entrada)
	if err != nil {
		c.emitir(Evento{Tipo: "resultado", ID: a.ID, Nome: a.Nome, Erro: true, Resumo: err.Error()})
		return Bloco{Tipo: "resultado", ID: a.ID, Nome: a.Nome, Conteudo: "Erro: " + err.Error(), Erro: true}
	}
	b, _ := json.Marshal(r)
	conteudo := cortarConteudo(string(b))
	c.emitir(Evento{Tipo: "resultado", ID: a.ID, Nome: a.Nome, Resumo: resumir(conteudo)})
	return Bloco{Tipo: "resultado", ID: a.ID, Nome: a.Nome, Conteudo: conteudo}
}

func resumir(s string) string {
	if len(s) > 4000 {
		return s[:4000] + "…"
	}
	return s
}

// paraAPI converte o histórico guardado nas mensagens da API. Anexos antigos viram uma nota (só os
// das últimas mensagens vão inteiros) para não reenviar arquivos grandes a cada volta.
func (c *Chat) paraAPI(hist []Mensagem) ([]anthropic.BetaMessageParam, error) {
	ultimosComArquivo := 0
	msgs := make([]anthropic.BetaMessageParam, 0, len(hist))
	for i := len(hist) - 1; i >= 0; i-- {
		m := hist[i]
		var blocos []anthropic.BetaContentBlockParamUnion
		for _, b := range m.Blocos {
			switch b.Tipo {
			case "texto":
				if strings.TrimSpace(b.Texto) != "" {
					blocos = append(blocos, anthropic.NewBetaTextBlock(b.Texto))
				}
			case "arquivo":
				if ultimosComArquivo >= 4 || c.LerArquivo == nil {
					blocos = append(blocos, anthropic.NewBetaTextBlock(fmt.Sprintf("[arquivo %q enviado antes nesta conversa]", b.Nome)))
					continue
				}
				ultimosComArquivo++
				dados, err := c.LerArquivo(b.Arquivo)
				if err != nil {
					blocos = append(blocos, anthropic.NewBetaTextBlock(fmt.Sprintf("[arquivo %q indisponível]", b.Nome)))
					continue
				}
				bs, err := blocosArquivo(&Arquivo{Nome: b.Nome, Tipo: b.Mime, Dados: dados})
				if err != nil {
					return nil, err
				}
				blocos = append(blocos, bs...)
			case "ferramenta":
				var entrada any = map[string]any{}
				if len(b.Entrada) > 0 {
					_ = json.Unmarshal(b.Entrada, &entrada)
				}
				blocos = append(blocos, anthropic.NewBetaToolUseBlock(b.ID, entrada, b.Nome))
			case "resultado":
				blocos = append(blocos, anthropic.NewBetaToolResultBlock(b.ID, b.Conteudo, b.Erro))
			}
		}
		if len(blocos) == 0 {
			blocos = append(blocos, anthropic.NewBetaTextBlock("(vazio)"))
		}
		if m.Papel == "assistente" {
			msgs = append(msgs, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: blocos}})
		} else {
			msgs = append(msgs, anthropic.NewBetaUserMessage(blocos...))
		}
	}
	// a lista foi montada de trás para frente
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	// mensagens seguidas do mesmo papel (ex.: depois de um erro) viram uma só
	juntas := msgs[:0]
	for _, m := range msgs {
		if n := len(juntas); n > 0 {
			ant := &juntas[n-1]
			switch {
			case ant.OfUser != nil && m.OfUser != nil:
				ant.OfUser.Content = append(ant.OfUser.Content, m.OfUser.Content...)
				continue
			case ant.OfAssistant != nil && m.OfAssistant != nil:
				ant.OfAssistant.Content = append(ant.OfAssistant.Content, m.OfAssistant.Content...)
				continue
			}
		}
		juntas = append(juntas, m)
	}
	return juntas, nil
}

// Janela devolve o pedaço final do histórico mandado à IA: começa sempre numa mensagem da pessoa
// sem resultados de ferramenta (para não cortar um par chamada/resultado ao meio).
func Janela(hist []Mensagem, max int) []Mensagem {
	if len(hist) <= max {
		return hist
	}
	for i := len(hist) - max; i < len(hist); i++ {
		m := hist[i]
		if m.Papel != "usuario" {
			continue
		}
		limpo := true
		for _, b := range m.Blocos {
			if b.Tipo == "resultado" {
				limpo = false
			}
		}
		if limpo {
			return hist[i:]
		}
	}
	return hist[len(hist)-1:]
}

// ErrSemResposta: a IA não produziu resposta.
var ErrSemResposta = errors.New("a IA não respondeu")

// Turno acrescenta a mensagem da pessoa (novos) ao histórico e roda o loop até a resposta final ou
// até uma gravação pedir confirmação. Devolve o histórico atualizado e a pendência (se houver).
func (c *Chat) Turno(ctx context.Context, hist []Mensagem, novos []Bloco) ([]Mensagem, *Pendente, map[string]int64, error) {
	uso := map[string]int64{}
	if len(novos) == 0 {
		return hist, nil, uso, &ErroEntrada{"Escreva uma mensagem ou envie um arquivo."}
	}
	hist = append(hist, Mensagem{Papel: "usuario", Blocos: novos, Quando: time.Now()})
	max := c.Op.MaxIteracoes
	if max <= 0 {
		max = 25
	}
	client := anthropic.NewClient(append([]option.RequestOption{option.WithAPIKey(c.Op.APIKey)}, c.Op.ClientOptions...)...)
	tools := ferramentasAPI(c.Ferramentas)
	sistema := fmt.Sprintf(sistemaChat, hoje(), primeiraNaoVazia(c.Usuario, "a pessoa"), primeiraNaoVazia(c.Papel, "operador"), c.Aviso)

	base, err := c.paraAPI(Janela(hist, 60))
	if err != nil {
		return hist, nil, uso, err
	}
	msgs := base
	for i := 0; i < max; i++ {
		stream := client.Beta.Messages.NewStreaming(ctx, anthropic.BetaMessageNewParams{
			Model:        anthropic.Model(c.Op.Modelo),
			MaxTokens:    16000,
			System:       []anthropic.BetaTextBlockParam{{Text: sistema}},
			Tools:        tools,
			Messages:     msgs,
			CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
			OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffort(c.Op.Esforco)},
			Fallbacks:    anthropic.BetaFallbacksParamOfDefault(),
			Betas:        []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		})
		resp := anthropic.BetaMessage{}
		for stream.Next() {
			ev := stream.Current()
			if err := resp.Accumulate(ev); err != nil {
				return hist, nil, uso, err
			}
			if d, ok := ev.AsAny().(anthropic.BetaRawContentBlockDeltaEvent); ok {
				if t, ok := d.Delta.AsAny().(anthropic.BetaTextDelta); ok && t.Text != "" {
					c.emitir(Evento{Tipo: "texto", Texto: t.Text})
				}
			}
		}
		if err := stream.Err(); err != nil {
			return hist, nil, uso, err
		}
		uso["entrada"] += resp.Usage.InputTokens
		uso["saida"] += resp.Usage.OutputTokens
		uso["cache"] += resp.Usage.CacheReadInputTokens
		if resp.StopReason == anthropic.BetaStopReasonRefusal {
			return hist, nil, uso, ErrRecusa
		}

		// guarda texto e chamadas; o pensamento só vale dentro desta volta (vai pelo ToParam)
		var blocos []Bloco
		var chamadas []Bloco
		for _, b := range resp.Content {
			switch v := b.AsAny().(type) {
			case anthropic.BetaTextBlock:
				if strings.TrimSpace(v.Text) != "" {
					blocos = append(blocos, Bloco{Tipo: "texto", Texto: v.Text})
				}
			case anthropic.BetaToolUseBlock:
				ch := Bloco{Tipo: "ferramenta", ID: v.ID, Nome: v.Name, Entrada: json.RawMessage(v.JSON.Input.Raw())}
				blocos = append(blocos, ch)
				chamadas = append(chamadas, ch)
			}
		}
		if len(blocos) > 0 {
			hist = append(hist, Mensagem{Papel: "assistente", Blocos: blocos, Quando: time.Now()})
		}
		msgs = append(msgs, resp.ToParam())
		if resp.StopReason == anthropic.BetaStopReasonPauseTurn && len(chamadas) == 0 {
			continue
		}
		if len(chamadas) == 0 {
			if len(blocos) == 0 {
				return hist, nil, uso, ErrSemResposta
			}
			return hist, nil, uso, nil
		}

		pend := &Pendente{}
		var consultas []Bloco
		for _, ch := range chamadas {
			c.emitir(Evento{Tipo: "ferramenta", ID: ch.ID, Nome: ch.Nome, Entrada: ch.Entrada})
			if c.escrita(ch.Nome) {
				pend.Acoes = append(pend.Acoes, ch)
			} else {
				consultas = append(consultas, ch)
			}
		}
		// consultas independentes rodam em paralelo (o resultado mantém a ordem das chamadas)
		resultados := make([]Bloco, len(consultas))
		var wg sync.WaitGroup
		for i, ch := range consultas {
			wg.Add(1)
			go func() {
				defer wg.Done()
				resultados[i] = c.rodar(ctx, ch)
			}()
		}
		wg.Wait()
		if len(pend.Acoes) > 0 {
			pend.Resultados = resultados
			c.emitir(Evento{Tipo: "confirmar", Pendente: pend})
			return hist, pend, uso, nil
		}
		hist = append(hist, Mensagem{Papel: "usuario", Blocos: resultados, Quando: time.Now()})
		if c.Salvar != nil {
			c.Salvar(hist, nil, uso)
		}
		var params []anthropic.BetaContentBlockParamUnion
		for _, r := range resultados {
			params = append(params, anthropic.NewBetaToolResultBlock(r.ID, r.Conteudo, r.Erro))
		}
		msgs = append(msgs, anthropic.NewBetaUserMessage(params...))
	}
	hist = append(hist, Mensagem{Papel: "assistente", Blocos: []Bloco{{Tipo: "texto", Texto: "Parei aqui porque a tarefa ficou longa demais. Diga se quer que eu continue."}}, Quando: time.Now()})
	return hist, nil, uso, nil
}

func primeiraNaoVazia(a ...string) string {
	for _, x := range a {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

func hoje() string {
	t := time.Now()
	if loc, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		t = t.In(loc)
	}
	dias := []string{"domingo", "segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado"}
	return dias[t.Weekday()] + ", " + t.Format("02/01/2006")
}
