package sankhya

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Avaliador mínimo das expressões de loadRecords usadas pelo cliente (só para o simulador):
// AND/OR, parênteses, UPPER(this.CAMPO), =, <>, >, <, >=, <=, LIKE, IN (?, …), parâmetros ? e
// literais 'x'. Datas (tipo D) comparam como data, números como número.

type condSim func(r map[string]string) bool

type parserSim struct {
	toks   []string
	pos    int
	params []map[string]string
	pi     int
}

func tokensSim(s string) []string {
	var out []string
	rs := []rune(s)
	for i := 0; i < len(rs); {
		c := rs[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case strings.ContainsRune("(),?", c):
			out = append(out, string(c))
			i++
		case c == '\'':
			j := i + 1
			for j < len(rs) && rs[j] != '\'' {
				j++
			}
			out = append(out, string(rs[i:min(j+1, len(rs))]))
			i = j + 1
		case strings.ContainsRune("=<>!", c):
			j := i + 1
			for j < len(rs) && strings.ContainsRune("=<>", rs[j]) {
				j++
			}
			out = append(out, string(rs[i:j]))
			i = j
		default:
			j := i
			for j < len(rs) && !unicode.IsSpace(rs[j]) && !strings.ContainsRune("(),?'=<>!", rs[j]) {
				j++
			}
			out = append(out, string(rs[i:j]))
			i = j
		}
	}
	return out
}

func compilarSim(expr string, params []map[string]string) (cond condSim, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("expressão não suportada pelo simulador: %v", r)
		}
	}()
	p := &parserSim{toks: tokensSim(expr), params: params}
	if len(p.toks) == 0 {
		return func(map[string]string) bool { return true }, nil
	}
	c := p.ou()
	if p.pos != len(p.toks) {
		panic("sobrou " + strings.Join(p.toks[p.pos:], " "))
	}
	return c, nil
}

func (p *parserSim) olhar() string {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}
	return ""
}
func (p *parserSim) pegar() string { t := p.olhar(); p.pos++; return t }
func (p *parserSim) esperar(t string) {
	if g := p.pegar(); !strings.EqualFold(g, t) {
		panic("esperado " + t + ", veio " + g)
	}
}

func (p *parserSim) ou() condSim {
	cs := []condSim{p.e()}
	for strings.EqualFold(p.olhar(), "OR") {
		p.pegar()
		cs = append(cs, p.e())
	}
	return func(r map[string]string) bool {
		for _, c := range cs {
			if c(r) {
				return true
			}
		}
		return false
	}
}

func (p *parserSim) e() condSim {
	cs := []condSim{p.fator()}
	for strings.EqualFold(p.olhar(), "AND") {
		p.pegar()
		cs = append(cs, p.fator())
	}
	return func(r map[string]string) bool {
		for _, c := range cs {
			if !c(r) {
				return false
			}
		}
		return true
	}
}

type valorSim struct{ v, tipo string }

func (p *parserSim) valor() valorSim {
	t := p.pegar()
	switch {
	case t == "?":
		if p.pi >= len(p.params) {
			panic("faltam parâmetros")
		}
		x := p.params[p.pi]
		p.pi++
		return valorSim{x["$"], x["type"]}
	case strings.HasPrefix(t, "'"):
		return valorSim{strings.Trim(t, "'"), "S"}
	}
	if _, err := strconv.ParseFloat(t, 64); err == nil {
		return valorSim{t, "I"}
	}
	panic("valor inesperado " + t)
}

func (p *parserSim) fator() condSim {
	if p.olhar() == "(" {
		p.pegar()
		c := p.ou()
		p.esperar(")")
		return c
	}
	upper := false
	if strings.EqualFold(p.olhar(), "UPPER") {
		p.pegar()
		p.esperar("(")
		upper = true
	}
	campo := strings.TrimPrefix(p.pegar(), "this.")
	if upper {
		p.esperar(")")
	}
	ler := func(r map[string]string) string {
		if upper {
			return strings.ToUpper(r[campo])
		}
		return r[campo]
	}
	op := strings.ToUpper(p.pegar())
	switch op {
	case "IN":
		p.esperar("(")
		var vs []valorSim
		for {
			vs = append(vs, p.valor())
			if p.olhar() == "," {
				p.pegar()
				continue
			}
			break
		}
		p.esperar(")")
		return func(r map[string]string) bool {
			for _, x := range vs {
				if compararSim(ler(r), x) == 0 {
					return true
				}
			}
			return false
		}
	case "LIKE":
		x := p.valor()
		partes := strings.Split(strings.Trim(x.v, "%"), "%")
		return func(r map[string]string) bool {
			v, i := ler(r), 0
			for _, pt := range partes {
				j := strings.Index(v[i:], pt)
				if j < 0 {
					return false
				}
				i += j + len(pt)
			}
			return true
		}
	case "=", "<>", "!=", ">", "<", ">=", "<=":
		x := p.valor()
		return func(r map[string]string) bool {
			c := compararSim(ler(r), x)
			switch op {
			case "=":
				return c == 0
			case "<>", "!=":
				return c != 0
			case ">":
				return c > 0
			case "<":
				return c < 0
			case ">=":
				return c >= 0
			}
			return c <= 0
		}
	}
	panic("operador " + op)
}

func compararSim(campo string, x valorSim) int {
	if x.tipo == "D" {
		a, b := paraData(campo), paraData(x.v)
		return a.Compare(b)
	}
	fa, ea := strconv.ParseFloat(campo, 64)
	fb, eb := strconv.ParseFloat(x.v, 64)
	if ea == nil && eb == nil {
		switch {
		case fa < fb:
			return -1
		case fa > fb:
			return 1
		}
		return 0
	}
	return strings.Compare(campo, x.v)
}
