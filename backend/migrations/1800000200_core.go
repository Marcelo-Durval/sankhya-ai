package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

func autodates(c *core.Collection) {
	c.Fields.Add(
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
}

// Núcleo: configuracoes (singleton), auditoria, chaves de API e orçamentos processados.
func init() {
	m.Register(func(app core.App) error {
		// --- configuracoes: um único registro. O Hub preenche nome_empresa no 1º deploy (pos_config).
		//   sankhya:     conexão (URL do gateway, tipo de autenticação, caminho, client_id/usuário)
		//   solicitacao: padrões da solicitação de compra (TOP, empresa, parceiro, centro de resultado…)
		//   ia:          modelo e esforço do modo IA
		//   sankhya_segredo / ia_segredo: cifrados com SANKHYA_MASTER_KEY (nunca saem pela API)
		cfg := core.NewBaseCollection("configuracoes")
		cfg.Fields.Add(
			&core.TextField{Name: "nome_empresa", Max: 160},
			&core.FileField{
				Name:      "logo",
				MaxSelect: 1,
				MaxSize:   2 << 20,
				MimeTypes: []string{"image/png", "image/jpeg", "image/webp"},
				Thumbs:    []string{"200x80f"},
			},
			&core.JSONField{Name: "sankhya", MaxSize: 1 << 16},
			&core.JSONField{Name: "solicitacao", MaxSize: 1 << 16},
			&core.JSONField{Name: "ia", MaxSize: 1 << 16},
			&core.TextField{Name: "sankhya_segredo", Max: 8000, Hidden: true},
			&core.TextField{Name: "ia_segredo", Max: 4000, Hidden: true},
		)
		autodates(cfg)
		cfg.ListRule = ptr(regraAuth)
		cfg.ViewRule = ptr(regraAuth)
		cfg.UpdateRule = ptr(regraAdmin)
		if err := app.Save(cfg); err != nil {
			return err
		}
		seed := core.NewRecord(cfg)
		seed.Set("nome_empresa", "")
		seed.Set("sankhya", types.JSONRaw(`{"base_url":"https://api.sankhya.com.br","auth":"oauth"}`))
		seed.Set("solicitacao", types.JSONRaw(`{"codemp":"1","codvend":"0","codlocalorig":"0"}`))
		seed.Set("ia", types.JSONRaw(`{"modelo":"claude-opus-5-5","esforco":"medium"}`))
		if err := app.Save(seed); err != nil {
			return err
		}

		// --- auditoria: escrita só pelo servidor (createRule = nil); leitura só admin
		aud := core.NewBaseCollection("auditoria")
		aud.Fields.Add(
			&core.TextField{Name: "ator", Max: 120},
			&core.TextField{Name: "acao", Required: true, Max: 120},
			&core.TextField{Name: "entidade", Max: 80},
			&core.TextField{Name: "entidade_id", Max: 40},
			&core.JSONField{Name: "detalhe", MaxSize: 1 << 18},
		)
		autodates(aud)
		aud.ListRule = ptr(regraAdmin)
		aud.ViewRule = ptr(regraAdmin)
		if err := app.Save(aud); err != nil {
			return err
		}

		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}

		// --- chaves_api: acesso de sistemas e do Claude (MCP) às funções. Só o hash é guardado; o
		// valor aparece uma vez, na criação (rota /api/sankhya/chaves). Revogar = apagar.
		ch := core.NewBaseCollection("chaves_api")
		ch.Fields.Add(
			&core.TextField{Name: "nome", Required: true, Max: 80},
			&core.TextField{Name: "prefixo", Max: 24},
			&core.TextField{Name: "hash", Required: true, Max: 128, Hidden: true},
			&core.SelectField{Name: "papel", Required: true, MaxSelect: 1, Values: []string{"operador", "leitor"}},
			&core.RelationField{Name: "criado_por", CollectionId: users.Id, MaxSelect: 1},
			&core.DateField{Name: "ultimo_uso"},
		)
		autodates(ch)
		ch.AddIndex("idx_chaves_hash", true, "hash", "")
		ch.ListRule = ptr(regraAdmin)
		ch.ViewRule = ptr(regraAdmin)
		ch.DeleteRule = ptr(regraAdmin)
		if err := app.Save(ch); err != nil {
			return err
		}

		// --- orcamentos: cada orçamento enviado à IA, com o resultado (processado em segundo plano;
		// a tela acompanha pelo realtime). Criado só pela rota /api/sankhya/orcamentos.
		orc := core.NewBaseCollection("orcamentos")
		orc.Fields.Add(
			&core.RelationField{Name: "usuario", CollectionId: users.Id, MaxSelect: 1},
			&core.TextField{Name: "origem", Max: 120},
			&core.TextField{Name: "titulo", Max: 200},
			&core.SelectField{Name: "modo", Required: true, MaxSelect: 1, Values: []string{"buscar", "criar"}},
			&core.TextField{Name: "texto", Max: 200000},
			&core.TextField{Name: "instrucoes", Max: 2000},
			&core.FileField{
				Name:      "arquivo",
				MaxSelect: 1,
				MaxSize:   20 << 20,
				Protected: true,
				MimeTypes: []string{"application/pdf", "image/png", "image/jpeg", "image/webp", "image/gif", "text/csv", "text/plain", "text/tab-separated-values"},
			},
			&core.SelectField{Name: "status", Required: true, MaxSelect: 1, Values: []string{"processando", "concluido", "erro"}},
			&core.SelectField{Name: "ambiente", MaxSelect: 1, Values: []string{"simulado", "sankhya"}},
			&core.TextField{Name: "resposta", Max: 100000},
			&core.JSONField{Name: "itens", MaxSize: 1 << 20},
			&core.JSONField{Name: "solicitacoes", MaxSize: 1 << 16},
			&core.JSONField{Name: "uso", MaxSize: 1 << 12},
			&core.TextField{Name: "erro", Max: 4000},
		)
		autodates(orc)
		orc.AddIndex("idx_orcamentos_created", false, "created", "")
		orc.ListRule = ptr(regraAuth)
		orc.ViewRule = ptr(regraAuth)
		orc.DeleteRule = ptr(regraAdmin)
		return app.Save(orc)
	}, func(app core.App) error {
		return apagar(app, "orcamentos", "chaves_api", "auditoria", "configuracoes")
	})
}

func apagar(app core.App, nomes ...string) error {
	for _, nome := range nomes {
		if c, err := app.FindCollectionByNameOrId(nome); err == nil {
			if err := app.Delete(c); err != nil {
				return err
			}
		}
	}
	return nil
}
