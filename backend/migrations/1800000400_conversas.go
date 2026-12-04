package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// conversas: a tela "Converse com a IA". Cada pessoa só vê as suas. Criadas e alteradas só pela
// rota /api/sankhya/chat (mensagens, gravações pendentes de confirmação e anexos).
func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		c := core.NewBaseCollection("conversas")
		c.Fields.Add(
			&core.RelationField{Name: "usuario", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			&core.TextField{Name: "titulo", Max: 200},
			&core.JSONField{Name: "mensagens", MaxSize: 8 << 20},
			&core.JSONField{Name: "pendente", MaxSize: 1 << 20},
			&core.SelectField{Name: "status", Required: true, MaxSelect: 1, Values: []string{"pronto", "processando", "aguardando", "erro"}},
			&core.TextField{Name: "erro", Max: 4000},
			&core.SelectField{Name: "ambiente", MaxSelect: 1, Values: []string{"simulado", "sankhya"}},
			&core.FileField{
				Name:      "anexos",
				MaxSelect: 200,
				MaxSize:   20 << 20,
				Protected: true,
				MimeTypes: []string{"application/pdf", "image/png", "image/jpeg", "image/webp", "image/gif", "text/csv", "text/plain", "text/tab-separated-values"},
			},
			&core.JSONField{Name: "uso", MaxSize: 1 << 12},
		)
		autodates(c)
		c.AddIndex("idx_conversas_usuario", false, "usuario, updated", "")
		dono := "@request.auth.id != '' && usuario = @request.auth.id"
		c.ListRule = ptr(dono)
		c.ViewRule = ptr(dono)
		c.DeleteRule = ptr(dono)
		return app.Save(c)
	}, func(app core.App) error {
		return apagar(app, "conversas")
	})
}
