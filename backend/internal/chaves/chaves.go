// Package chaves gera e valida as chaves de API (acesso de sistemas e do Claude via MCP).
// Só o hash SHA-256 fica no banco; o valor aparece uma única vez, na criação.
package chaves

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

// Prefixo de toda chave (ajuda a reconhecer e a revogar quando vaza).
const Prefixo = "sk_sankhya_"

func hash(valor string) string {
	h := sha256.Sum256([]byte(valor))
	return hex.EncodeToString(h[:])
}

// Gerar cria a chave e devolve o valor (mostrado só agora) e o registro.
func Gerar(app core.App, nome, papel, criadoPor string) (string, *core.Record, error) {
	nome = strings.TrimSpace(nome)
	if nome == "" {
		nome = "Chave"
	}
	if papel != "leitor" {
		papel = "operador"
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	valor := Prefixo + base64.RawURLEncoding.EncodeToString(b)
	col, err := app.FindCollectionByNameOrId("chaves_api")
	if err != nil {
		return "", nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("nome", nome)
	rec.Set("prefixo", valor[:len(Prefixo)+5])
	rec.Set("hash", hash(valor))
	rec.Set("papel", papel)
	if criadoPor != "" {
		rec.Set("criado_por", criadoPor)
	}
	if err := app.Save(rec); err != nil {
		return "", nil, err
	}
	return valor, rec, nil
}

// Validar devolve o registro da chave (nil se inválida ou revogada).
func Validar(app core.App, valor string) *core.Record {
	valor = strings.TrimSpace(valor)
	if !strings.HasPrefix(valor, Prefixo) || len(valor) > 200 {
		return nil
	}
	rec, err := app.FindFirstRecordByData("chaves_api", "hash", hash(valor))
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			app.Logger().Error("chaves: falha na consulta", "erro", err)
		}
		return nil
	}
	// registra o último uso (no máximo uma escrita por minuto por chave)
	if time.Since(rec.GetDateTime("ultimo_uso").Time()) > time.Minute {
		rec.Set("ultimo_uso", types.NowDateTime())
		if err := app.UnsafeWithoutHooks().Save(rec); err != nil {
			app.Logger().Warn("chaves: não gravou ultimo_uso", "erro", err)
		}
	}
	return rec
}
