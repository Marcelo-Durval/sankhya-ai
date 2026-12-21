package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// OAuth 2.1 do conector MCP (claude.ai, Claude Desktop/celular): a pessoa cola só a URL no Claude,
// entra com o próprio usuário desta aplicação e autoriza. Cada conexão age com o papel dessa pessoa.
//
//   - oauth_clientes: clientes registrados pelo próprio Claude (registro dinâmico, RFC 7591).
//     Só o servidor lê/grava (sem regras de API).
//   - oauth_conexoes: uma por autorização (tokens guardados só como hash). A pessoa vê e revoga
//     as próprias; o admin vê e revoga todas. Revogar = apagar.
func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}

		cli := core.NewBaseCollection("oauth_clientes")
		cli.Fields.Add(
			&core.TextField{Name: "client_id", Required: true, Max: 80},
			&core.TextField{Name: "nome", Max: 120},
			&core.JSONField{Name: "redirect_uris", MaxSize: 1 << 14},
			&core.TextField{Name: "segredo_hash", Max: 128, Hidden: true},
			&core.TextField{Name: "metodo_auth", Max: 40},
		)
		autodates(cli)
		cli.AddIndex("idx_oauth_clientes_id", true, "client_id", "")
		if err := app.Save(cli); err != nil {
			return err
		}

		regra := `@request.auth.id != "" && (usuario = @request.auth.id || @request.auth.papel = "admin")`
		con := core.NewBaseCollection("oauth_conexoes")
		con.Fields.Add(
			&core.RelationField{Name: "usuario", Required: true, CollectionId: users.Id, MaxSelect: 1, CascadeDelete: true},
			&core.TextField{Name: "client_id", Max: 80},
			&core.TextField{Name: "cliente_nome", Max: 120},
			&core.TextField{Name: "acesso_hash", Max: 128, Hidden: true},
			&core.TextField{Name: "renovacao_hash", Max: 128, Hidden: true},
			&core.DateField{Name: "acesso_expira"},
			&core.DateField{Name: "renovacao_expira"},
			&core.DateField{Name: "ultimo_uso"},
		)
		autodates(con)
		con.AddIndex("idx_oauth_conexoes_acesso", true, "acesso_hash", "")
		con.AddIndex("idx_oauth_conexoes_renovacao", true, "renovacao_hash", "")
		con.ListRule = ptr(regra)
		con.ViewRule = ptr(regra)
		con.DeleteRule = ptr(regra)
		return app.Save(con)
	}, func(app core.App) error {
		return apagar(app, "oauth_conexoes", "oauth_clientes")
	})
}
