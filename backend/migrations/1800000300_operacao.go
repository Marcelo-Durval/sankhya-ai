package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// Modo de operação e cadastros de compras/almoxarifado em configuracoes:
//
//	modo:       {"gravacao": false, "operacoes": {...}}: começa em SOMENTE LEITURA; a gravação
//	            no Sankhya só é ligada pelo admin, com aviso, e pode ser limitada por operação
//	requisicao: padrões da requisição de material ao almoxarifado (TOP, local de origem…)
//	cadastro:   padrões do cadastro de produto (grupo, unidade, uso, campos extras)
//	compras:    TOPs consultadas como solicitação, pedido de compra e requisição
func init() {
	m.Register(func(app core.App) error {
		cfg, err := app.FindCollectionByNameOrId("configuracoes")
		if err != nil {
			return err
		}
		for _, n := range []string{"modo", "requisicao", "cadastro", "compras"} {
			if cfg.Fields.GetByName(n) == nil {
				cfg.Fields.Add(&core.JSONField{Name: n, MaxSize: 1 << 16})
			}
		}
		if err := app.Save(cfg); err != nil {
			return err
		}
		recs, err := app.FindAllRecords("configuracoes")
		if err != nil {
			return err
		}
		for _, r := range recs {
			r.Set("modo", types.JSONRaw(`{"gravacao":false}`))
			r.Set("requisicao", types.JSONRaw(`{"codemp":"1","codvend":"0"}`))
			r.Set("cadastro", types.JSONRaw(`{"codvol":"UN","usoprod":"C"}`))
			r.Set("compras", types.JSONRaw(`{}`))
			if err := app.Save(r); err != nil {
				return err
			}
		}
		return nil
	}, func(app core.App) error {
		cfg, err := app.FindCollectionByNameOrId("configuracoes")
		if err != nil {
			return err
		}
		for _, n := range []string{"modo", "requisicao", "cadastro", "compras"} {
			cfg.Fields.RemoveByName(n)
		}
		return app.Save(cfg)
	})
}
