#!/bin/sh
# Boot do Sankhya IA (binário Go com PocketBase embutido).
#
# `set -eu`: qualquer falha ABORTA o boot — migration inválida derruba o container uma vez, com o
# erro no log, em vez de virar restart-loop silencioso.
set -eu

PB_DIR="${PB_DIR:-/pb/pb_data}"
PB_HTTP="${PB_HTTP:-0.0.0.0:8090}"
PB_PUBLIC_DIR="${PB_PUBLIC_DIR:-/pb/pb_public}"

mkdir -p "$PB_DIR"

# Chave mestra (cifra as credenciais do Sankhya e a chave da IA). Normalmente vem do Hub
# ({{segredo}}); se faltar, gera uma e guarda no volume de dados (sobrevive a reinícios e backups).
if [ -z "${SANKHYA_MASTER_KEY:-}" ]; then
  if [ ! -s "$PB_DIR/.master_key" ]; then
    echo "[sankhya-ia] SANKHYA_MASTER_KEY ausente: gerando uma em $PB_DIR/.master_key"
    head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n' > "$PB_DIR/.master_key"
    chmod 600 "$PB_DIR/.master_key"
  fi
  SANKHYA_MASTER_KEY="$(cat "$PB_DIR/.master_key")"
  export SANKHYA_MASTER_KEY
fi

if [ -n "${PB_ADMIN_EMAIL:-}" ] && [ -n "${PB_ADMIN_PASSWORD:-}" ]; then
  echo "[sankhya-ia] Garantindo superuser: ${PB_ADMIN_EMAIL}"
  sankhyaia superuser upsert "${PB_ADMIN_EMAIL}" "${PB_ADMIN_PASSWORD}" --dir "$PB_DIR"
fi

echo "[sankhya-ia] Aplicando migrations"
sankhyaia migrate up --dir "$PB_DIR"

echo "[sankhya-ia] Iniciando em ${PB_HTTP} (dados em ${PB_DIR})"
exec sankhyaia serve --http="$PB_HTTP" --dir="$PB_DIR" --publicDir="$PB_PUBLIC_DIR"
