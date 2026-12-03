// Package cripto cifra os segredos guardados no banco (credenciais do Sankhya e chave da IA)
// com a chave mestra da instância.
package cripto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
)

// ErrSemChaveMestra é devolvido quando SANKHYA_MASTER_KEY não está definida na instância.
var ErrSemChaveMestra = errors.New("SANKHYA_MASTER_KEY não está definida nesta instância")

func chaveMestra() ([]byte, error) {
	k := os.Getenv("SANKHYA_MASTER_KEY")
	if k == "" {
		return nil, ErrSemChaveMestra
	}
	h := sha256.Sum256([]byte(k))
	return h[:], nil
}

// Cifrar protege um segredo com AES-256-GCM; o resultado é base64(nonce || cifra).
func Cifrar(claro string) (string, error) {
	k, err := chaveMestra()
	if err != nil {
		return "", err
	}
	blk, err := aes.NewCipher(k)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(claro), nil)), nil
}

// Decifrar desfaz Cifrar. Falha se a chave mestra mudou ou o dado foi adulterado.
func Decifrar(cifrado string) (string, error) {
	k, err := chaveMestra()
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(cifrado)
	if err != nil {
		return "", err
	}
	blk, err := aes.NewCipher(k)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("segredo cifrado inválido")
	}
	claro, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", errors.New("não foi possível decifrar o segredo (a chave mestra mudou?)")
	}
	return string(claro), nil
}
