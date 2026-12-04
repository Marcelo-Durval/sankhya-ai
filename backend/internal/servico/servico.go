// Package servico executa as ferramentas com controle de acesso por papel e auditoria — o mesmo
// caminho para a tela, a API REST, o MCP e o modo IA.
package servico

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/Marcelo-Durval/sankhya-ai/internal/audit"
	"github.com/Marcelo-Durval/sankhya-ai/internal/config"
	"github.com/Marcelo-Durval/sankhya-ai/internal/ferramentas"
)

// Acesso descreve quem está chamando.
type Acesso struct {
	Ator   string // e-mail do usuário ou "chave:<nome>"
	Papel  string // admin | operador | leitor
	Origem string // tela | api | mcp | ia
	// SomenteLeitura força o modo consulta (ex.: orçamento em modo "buscar").
	SomenteLeitura bool
}

// PermitirSQL: consultar_sql só com SANKHYA_PERMITIR_SQL=1.
func PermitirSQL() bool {
	v := os.Getenv("SANKHYA_PERMITIR_SQL")
	return v == "1" || v == "true" || v == "sim"
}

// Filtro de ferramentas para o acesso, já com o modo de operação da instância
// (somente leitura bloqueia toda escrita, para todos os papéis e caminhos).
func (a Acesso) Filtro(modo config.Modo) ferramentas.Filtro {
	return ferramentas.Filtro{
		PermitirSQL:    PermitirSQL(),
		SomenteLeitura: a.SomenteLeitura || a.Papel == "leitor",
		Bloqueada:      func(op string) bool { return !modo.Permite(op) },
	}
}

// FiltroApp lê o modo da configuração atual e monta o filtro.
func FiltroApp(app core.App, a Acesso) (ferramentas.Filtro, error) {
	cfg, err := config.Carregar(app)
	if err != nil {
		return ferramentas.Filtro{}, err
	}
	return a.Filtro(config.LerModo(cfg)), nil
}

// ErrSemPermissao: ferramenta de escrita chamada por quem só lê.
var ErrSemPermissao = errors.New("seu perfil não pode executar esta ação")

// ErrModoLeitura: a instância está em somente leitura (ou a operação está desligada).
var ErrModoLeitura = errors.New("a aplicação está em modo SOMENTE LEITURA para esta operação: o administrador libera a gravação em Configurações → Modo de operação")

// Executar roda a ferramenta. Devolve o resultado e o ambiente ("simulado" | "sankhya").
func Executar(ctx context.Context, app core.App, a Acesso, nome string, args json.RawMessage) (any, string, error) {
	cfg, err := config.Carregar(app)
	if err != nil {
		return nil, "", err
	}
	modo := config.LerModo(cfg)
	f, ok := ferramentas.Buscar(a.Filtro(modo), nome)
	if !ok {
		t, existe := ferramentas.PorNome(nome)
		switch {
		case !existe || (t.SQL && !PermitirSQL()):
			return nil, "", ferramentas.ErrIndisponivel
		case a.SomenteLeitura || a.Papel == "leitor":
			return nil, "", ErrSemPermissao
		default:
			return nil, "", ErrModoLeitura
		}
	}
	cli, ambiente, err := config.Cliente(cfg)
	if err != nil {
		return nil, "", err
	}
	inicio := time.Now()
	r, err := f.Executar(ctx, cli, args)
	if f.Escrita {
		det := map[string]any{"origem": a.Origem, "ambiente": ambiente, "args": json.RawMessage(args), "ms": time.Since(inicio).Milliseconds()}
		if err != nil {
			det["ok"], det["erro"] = false, err.Error()
		} else {
			det["ok"], det["resultado"] = true, r
		}
		audit.Log(app, a.Ator, nome, "sankhya", "", det)
	}
	return r, ambiente, err
}
