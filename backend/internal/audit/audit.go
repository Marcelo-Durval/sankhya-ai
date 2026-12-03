// Package audit grava a trilha de auditoria. A coleção `auditoria` tem createRule = null: só o
// servidor escreve (por aqui), nunca o cliente pela API.
package audit

import (
	"github.com/pocketbase/pocketbase/core"
)

// Log registra uma ação. Falhas de auditoria são logadas, mas não interrompem a operação.
func Log(app core.App, ator, acao, entidade, entidadeID string, detalhe map[string]any) {
	col, err := app.FindCollectionByNameOrId("auditoria")
	if err != nil {
		app.Logger().Error("auditoria: coleção ausente", "erro", err)
		return
	}
	rec := core.NewRecord(col)
	rec.Set("ator", ator)
	rec.Set("acao", acao)
	rec.Set("entidade", entidade)
	rec.Set("entidade_id", entidadeID)
	rec.Set("detalhe", detalhe)
	if err := app.Save(rec); err != nil {
		app.Logger().Error("auditoria: falha ao gravar", "erro", err)
	}
}
