// Sankhya IA — busca códigos de produto e cria solicitações de compra no Sankhya a partir de
// orçamentos, com IA (Claude via API) ou com o Claude conectado direto às ferramentas (MCP/API).
// Um único binário: PocketBase como biblioteca + migrations em Go + frontend SvelteKit (pb_public).
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/plugins/migratecmd"

	"github.com/Marcelo-Durval/sankhya-ai/bootstrap"
	"github.com/Marcelo-Durval/sankhya-ai/internal/rotas"
	_ "github.com/Marcelo-Durval/sankhya-ai/migrations"
)

func main() {
	app := pocketbase.New()

	var publicDir string
	app.RootCmd.PersistentFlags().StringVar(&publicDir, "publicDir", envOr("PB_PUBLIC_DIR", "./pb_public"), "pasta com o frontend estático")
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		if !se.Router.HasRoute(http.MethodGet, "/{path...}") {
			se.Router.GET("/{path...}", apis.Static(os.DirFS(publicDir), true))
		}
		return se.Next()
	})

	// Schema versionado em Go (migrations/); o painel /_/ não gera migrations.
	migratecmd.MustRegister(app, app.RootCmd, migratecmd.Config{Automigrate: false})

	// 1º usuário (admin) a partir de HUB_ADMIN_* — o SaaS Hub entrega esse acesso ao cliente.
	bootstrap.Register(app)
	rotas.Register(app)

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}

func envOr(chave, padrao string) string {
	if v := os.Getenv(chave); v != "" {
		return v
	}
	return padrao
}
