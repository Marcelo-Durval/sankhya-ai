package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

const regraAuth = `@request.auth.id != ""`
const regraAdmin = `@request.auth.papel = "admin"`

// Estende a coleção `users` (já existe no PocketBase): nome, username, papel e ativo.
// Login por e-mail OU username. Papéis:
//   - admin:    tudo, inclusive conexão com o Sankhya, chave da IA, equipe e chaves de API;
//   - operador: processa orçamentos e cria solicitações de compra (pendentes de liberação);
//   - leitor:   só consulta (busca produtos e vê o histórico).
func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}

		users.Fields.Add(
			&core.TextField{Name: "nome", Max: 120},
			&core.TextField{Name: "username", Max: 60, Pattern: `^[a-z0-9._-]*$`},
			&core.SelectField{
				Name:      "papel",
				Required:  true,
				MaxSelect: 1,
				Values:    []string{"admin", "operador", "leitor"},
			},
			&core.BoolField{Name: "ativo"},
		)
		users.AddIndex("idx_users_username", true, "username", "username != ''")

		users.PasswordAuth.Enabled = true
		users.PasswordAuth.IdentityFields = []string{"email", "username"}
		// Usuário desativado não entra (o admin desativa em vez de apagar).
		users.AuthRule = ptr(`ativo = true`)

		users.ListRule = ptr(regraAuth)
		users.ViewRule = ptr(regraAuth)
		users.CreateRule = ptr(regraAdmin)
		users.UpdateRule = ptr(`(id = @request.auth.id && @request.body.papel:isset = false && @request.body.ativo:isset = false) || ` + regraAdmin)
		users.DeleteRule = ptr(regraAdmin + ` && id != @request.auth.id`)

		return app.Save(users)
	}, nil)
}

func ptr(s string) *string { return &s }
