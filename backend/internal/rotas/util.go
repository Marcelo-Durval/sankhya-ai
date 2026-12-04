package rotas

import (
	"encoding/base64"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Marcelo-Durval/sankhya-ai/internal/config"
	"github.com/Marcelo-Durval/sankhya-ai/internal/ferramentas"
	"github.com/Marcelo-Durval/sankhya-ai/internal/ia"
	"github.com/Marcelo-Durval/sankhya-ai/internal/sankhya"
)

var (
	reCaminho = regexp.MustCompile(`^/[A-Za-z0-9/_.-]{1,80}$`)
	reNumero  = regexp.MustCompile(`^\d{1,10}$`)
)

func envOrigem() string { return os.Getenv("APP_ORIGIN") }

func decodificarBase64(s string) ([]byte, error) {
	if i := strings.Index(s, ";base64,"); i >= 0 && strings.HasPrefix(s, "data:") {
		s = s[i+8:]
	}
	s = strings.TrimSpace(s)
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}

// tituloDe gera um título curto para a lista de orçamentos.
func tituloDe(texto string, arq *ia.Arquivo) string {
	if arq != nil && arq.Nome != "" {
		return cortar(arq.Nome, 120)
	}
	t := strings.Join(strings.Fields(texto), " ")
	if t == "" {
		return "Orçamento"
	}
	return cortar(t, 80)
}

func cortar(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

// mensagemErroIA deixa o erro da IA legível para quem está na tela.
func mensagemErroIA(err error) string {
	var ee *ia.ErroEntrada
	switch {
	case errors.As(err, &ee):
		return ee.Msg
	case errors.Is(err, ia.ErrRecusa):
		return "A IA recusou processar este conteúdo."
	}
	m := err.Error()
	switch {
	case strings.Contains(m, "401"), strings.Contains(m, "authentication_error"):
		return "Chave da API da Anthropic inválida. Confira em Configurações → IA."
	case strings.Contains(m, "429"), strings.Contains(m, "rate_limit"):
		return "Limite de uso da API da Anthropic atingido. Tente de novo em instantes."
	case strings.Contains(m, "529"), strings.Contains(m, "overloaded"):
		return "A API da Anthropic está sobrecarregada. Tente de novo em instantes."
	case strings.Contains(m, "context deadline exceeded"):
		return "O processamento passou do tempo limite (15 min). Divida o orçamento em partes."
	}
	return cortar("Falha ao processar: "+m, 500)
}

// modoStatus descreve o modo de operação para a tela (operações com o estado efetivo).
func modoStatus(m config.Modo) map[string]any {
	ops := map[string]bool{}
	for _, op := range ferramentas.Operacoes {
		v, ok := m.Operacoes[op]
		ops[op] = !ok || v
	}
	return map[string]any{"gravacao": m.Gravacao, "operacoes": ops, "somente_leitura": !m.Gravacao}
}

func validarPadroes(p *sankhya.Padroes) error {
	for _, x := range []*string{&p.CodTipOper, &p.CodTipVenda, &p.CodEmp, &p.CodParc, &p.CodCenCus, &p.CodNat, &p.CodVend, &p.CodLocalOrig} {
		*x = strings.TrimSpace(*x)
		if *x != "" && !reNumero.MatchString(*x) {
			return errors.New("Os códigos (TOP, empresa, parceiro, local…) devem ser numéricos.")
		}
	}
	p.TipMov = strings.ToUpper(strings.TrimSpace(p.TipMov))
	if len(p.TipMov) > 1 {
		return errors.New("TIPMOV é uma letra (ex.: J para solicitação). Deixe vazio para ler da TOP.")
	}
	return nil
}

var reCampo = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,29}$`)

func validarCadastro(p *sankhya.PadroesCadastro) error {
	p.CodGrupoProd, p.CodVol, p.UsoProd = strings.TrimSpace(p.CodGrupoProd), strings.ToUpper(strings.TrimSpace(p.CodVol)), strings.ToUpper(strings.TrimSpace(p.UsoProd))
	if p.CodGrupoProd != "" && !reNumero.MatchString(p.CodGrupoProd) {
		return errors.New("O grupo de produto deve ser numérico.")
	}
	if len(p.CodVol) > 6 || len(p.UsoProd) > 1 {
		return errors.New("Unidade até 6 letras; uso do produto é uma letra (ex.: C = consumo, R = revenda).")
	}
	extras := map[string]string{}
	for k, v := range p.Extras {
		k = strings.ToUpper(strings.TrimSpace(k))
		if k == "" {
			continue
		}
		if !reCampo.MatchString(k) || slices.Contains([]string{"CODPROD", "DESCRPROD", "ATIVO"}, k) {
			return errors.New("Campo extra inválido: " + k)
		}
		extras[k] = strings.TrimSpace(v)
	}
	if len(extras) > 20 {
		return errors.New("No máximo 20 campos extras.")
	}
	p.Extras = extras
	return nil
}
