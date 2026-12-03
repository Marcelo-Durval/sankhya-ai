// Package bootstrap cria o primeiro usuário da instância.
package bootstrap

import (
	"database/sql"
	"errors"
	"os"
	"strings"

	"github.com/pocketbase/pocketbase/core"
)

// Register liga o seed do admin ao início do servidor. É idempotente: se o usuário já existe,
// não mexe (a senha pode ter sido trocada pela própria pessoa ou rotacionada pelo Hub).
func Register(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		if err := seedAdmin(app); err != nil {
			// não derruba o servidor: o superuser do PocketBase continua dando acesso a /_/
			app.Logger().Error("seed do admin falhou", "erro", err)
		}
		return se.Next()
	})
}

func seedAdmin(app core.App) error {
	email := strings.ToLower(strings.TrimSpace(os.Getenv("HUB_ADMIN_EMAIL")))
	username := strings.ToLower(strings.TrimSpace(os.Getenv("HUB_ADMIN_USERNAME")))
	password := os.Getenv("HUB_ADMIN_PASSWORD")
	if password == "" || (email == "" && username == "") {
		return nil
	}
	if email == "" {
		// o campo e-mail do PocketBase é obrigatório em coleções de autenticação
		email = username + "@sankhya-ia.local"
	}

	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return err
	}

	if _, err := app.FindAuthRecordByEmail(users, email); err == nil {
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	nome := strings.TrimSpace(os.Getenv("HUB_ADMIN_NAME"))
	if nome == "" {
		nome = "Administrador"
	}

	rec := core.NewRecord(users)
	rec.SetEmail(email)
	rec.SetPassword(password)
	rec.SetVerified(true)
	rec.Set("nome", nome)
	rec.Set("papel", "admin")
	rec.Set("ativo", true)
	if username != "" {
		rec.Set("username", username)
	}
	return app.Save(rec)
}
