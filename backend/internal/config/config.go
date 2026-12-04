// Package config lê o registro único de `configuracoes` (conexão com o Sankhya, padrões da
// solicitação, IA e segredos cifrados) e monta o cliente Sankhya da instância.
package config

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/pocketbase/pocketbase/core"

	"github.com/Marcelo-Durval/sankhya-ai/internal/cripto"
	"github.com/Marcelo-Durval/sankhya-ai/internal/sankhya"
)

// Conexao: parte não secreta da conexão (Configurações → Sankhya).
type Conexao struct {
	BaseURL  string `json:"base_url"`
	Auth     string `json:"auth"` // oauth | legado
	AuthPath string `json:"auth_path"`
	ClientID string `json:"client_id"`
	Usuario  string `json:"usuario"`
}

// SegredoSankhya fica cifrado em configuracoes.sankhya_segredo.
type SegredoSankhya struct {
	Token        string `json:"token"`
	ClientSecret string `json:"client_secret"`
	AppKey       string `json:"appkey"`
	Senha        string `json:"senha"`
}

// IA: modelo e esforço (a chave fica cifrada em ia_segredo).
type IA struct {
	Modelo  string `json:"modelo"`
	Esforco string `json:"esforco"`
}

// Carregar devolve o registro único de configurações.
func Carregar(app core.App) (*core.Record, error) {
	recs, err := app.FindRecordsByFilter("configuracoes", "", "created", 1, 0)
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, errors.New("registro de configurações ausente")
	}
	return recs[0], nil
}

// LerConexao interpreta configuracoes.sankhya com padrões seguros.
func LerConexao(cfg *core.Record) Conexao {
	c := Conexao{}
	_ = cfg.UnmarshalJSONField("sankhya", &c)
	if c.Auth != "legado" {
		c.Auth = "oauth"
	}
	if strings.TrimSpace(c.BaseURL) == "" {
		c.BaseURL = "https://api.sankhya.com.br"
	}
	return c
}

// LerPadroes interpreta configuracoes.solicitacao.
func LerPadroes(cfg *core.Record) sankhya.Padroes {
	p := sankhya.Padroes{}
	_ = cfg.UnmarshalJSONField("solicitacao", &p)
	return p
}

// Modo de operação: Gravacao=false é SOMENTE LEITURA (padrão). Com gravação ligada, Operacoes
// pode desligar operações específicas (chave ausente = permitida).
type Modo struct {
	Gravacao  bool            `json:"gravacao"`
	Operacoes map[string]bool `json:"operacoes,omitempty"`
}

// Permite diz se a operação de escrita está liberada.
func (m Modo) Permite(op string) bool {
	if !m.Gravacao {
		return false
	}
	v, ok := m.Operacoes[op]
	return !ok || v
}

// LerModo interpreta configuracoes.modo (ausente/inválido = somente leitura).
func LerModo(cfg *core.Record) Modo {
	m := Modo{}
	_ = cfg.UnmarshalJSONField("modo", &m)
	return m
}

// LerRequisicao interpreta configuracoes.requisicao.
func LerRequisicao(cfg *core.Record) sankhya.Padroes {
	p := sankhya.Padroes{}
	_ = cfg.UnmarshalJSONField("requisicao", &p)
	return p
}

// LerCadastro interpreta configuracoes.cadastro.
func LerCadastro(cfg *core.Record) sankhya.PadroesCadastro {
	p := sankhya.PadroesCadastro{}
	_ = cfg.UnmarshalJSONField("cadastro", &p)
	return p
}

// LerCompras interpreta configuracoes.compras.
func LerCompras(cfg *core.Record) sankhya.Compras {
	p := sankhya.Compras{}
	_ = cfg.UnmarshalJSONField("compras", &p)
	return p
}

// LerIA interpreta configuracoes.ia.
func LerIA(cfg *core.Record) IA {
	i := IA{}
	_ = cfg.UnmarshalJSONField("ia", &i)
	if i.Modelo == "" {
		i.Modelo = envOr("IA_MODELO", "claude-opus-5-5")
	}
	switch i.Esforco {
	case "low", "medium", "high", "xhigh", "max":
	default:
		i.Esforco = envOr("IA_ESFORCO", "medium")
	}
	return i
}

func decifrarJSON(cfg *core.Record, campo string, dest any) error {
	raw := cfg.GetString(campo)
	if raw == "" {
		return nil
	}
	claro, err := cripto.Decifrar(raw)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(claro), dest)
}

func cifrarJSON(cfg *core.Record, campo string, v any) error {
	b, _ := json.Marshal(v)
	cifrado, err := cripto.Cifrar(string(b))
	if err != nil {
		return err
	}
	cfg.Set(campo, cifrado)
	return nil
}

// LerSegredo decifra as credenciais do Sankhya (vazio se ainda não configuradas).
func LerSegredo(cfg *core.Record) (SegredoSankhya, error) {
	s := SegredoSankhya{}
	err := decifrarJSON(cfg, "sankhya_segredo", &s)
	return s, err
}

// GravarSegredo cifra e guarda as credenciais (não salva o registro).
func GravarSegredo(cfg *core.Record, s SegredoSankhya) error {
	return cifrarJSON(cfg, "sankhya_segredo", s)
}

// ChaveIA devolve a chave da API da Anthropic (tela > variável ANTHROPIC_API_KEY).
func ChaveIA(cfg *core.Record) string {
	var s struct {
		Chave string `json:"chave"`
	}
	if decifrarJSON(cfg, "ia_segredo", &s) == nil && s.Chave != "" {
		return s.Chave
	}
	return os.Getenv("ANTHROPIC_API_KEY")
}

// GravarChaveIA cifra a chave da IA ("" apaga). Não salva o registro.
func GravarChaveIA(cfg *core.Record, chave string) error {
	if chave == "" {
		cfg.Set("ia_segredo", "")
		return nil
	}
	return cifrarJSON(cfg, "ia_segredo", map[string]string{"chave": chave})
}

// MontarConfig junta conexão, segredos, padrões e campos (variáveis SANKHYA_CAMPOS_*).
func MontarConfig(cfg *core.Record) (sankhya.Config, error) {
	c := LerConexao(cfg)
	s, err := LerSegredo(cfg)
	if err != nil {
		return sankhya.Config{}, err
	}
	return sankhya.Config{
		BaseURL: c.BaseURL, Auth: c.Auth, AuthPath: c.AuthPath,
		Token: s.Token, ClientID: c.ClientID, ClientSecret: s.ClientSecret,
		AppKey: s.AppKey, Usuario: c.Usuario, Senha: s.Senha,
		CamposProduto:    lista(os.Getenv("SANKHYA_CAMPOS_PRODUTO")),
		CamposReferencia: lista(os.Getenv("SANKHYA_CAMPOS_REFERENCIA")),
		Solicitacao:      LerPadroes(cfg),
		Requisicao:       LerRequisicao(cfg),
		Cadastro:         LerCadastro(cfg),
		Compras:          LerCompras(cfg),
	}, nil
}

// Ambiente: "sankhya" com credenciais completas; senão "simulado".
func Ambiente(cfg *core.Record) string {
	sc, err := MontarConfig(cfg)
	if err == nil && sc.Completa() {
		return "sankhya"
	}
	return "simulado"
}

// TransportSankhya permite trocar o transporte HTTP do modo real (testes). nil = padrão.
var TransportSankhya http.RoundTripper

var cache struct {
	sync.Mutex
	chave    string
	cliente  *sankhya.Cliente
	simulado *sankhya.Simulado
}

// ReiniciarSimulador descarta o gateway simulado e o cliente em cache (testes).
func ReiniciarSimulador() {
	cache.Lock()
	defer cache.Unlock()
	cache.simulado, cache.cliente, cache.chave = nil, nil, ""
}

// Simulador devolve o gateway simulado da instância (o mesmo entre chamadas).
func Simulador() *sankhya.Simulado {
	cache.Lock()
	defer cache.Unlock()
	if cache.simulado == nil {
		cache.simulado = sankhya.NovoSimulado()
	}
	return cache.simulado
}

// Cliente monta (ou reaproveita, com o token) o cliente Sankhya conforme a configuração atual.
// Sem credenciais completas, devolve um cliente apontado para o gateway simulado.
func Cliente(cfg *core.Record) (*sankhya.Cliente, string, error) {
	sc, err := MontarConfig(cfg)
	if err != nil {
		return nil, "", err
	}
	ambiente := "sankhya"
	sim := Simulador()
	transport := TransportSankhya
	if !sc.Completa() {
		ambiente = "simulado"
		sc.BaseURL, sc.Auth, sc.AuthPath = "https://simulado.local", "oauth", ""
		sc.Token, sc.ClientID, sc.ClientSecret = "x", "x", "x"
		transport = sim
	}
	b, _ := json.Marshal(sc)
	chave := ambiente + string(b)
	cache.Lock()
	defer cache.Unlock()
	if cache.chave == chave && cache.cliente != nil {
		return cache.cliente, ambiente, nil
	}
	cli, err := sankhya.Novo(sc, transport)
	if err != nil {
		return nil, "", err
	}
	cache.chave, cache.cliente = chave, cli
	return cli, ambiente, nil
}

func lista(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func envOr(k, padrao string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return padrao
}
