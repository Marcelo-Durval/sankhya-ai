# Sankhya IA: SvelteKit (SPA) + binário Go com PocketBase embutido, em multi-stage.
# O contexto de build é a RAIZ do repositório (ver deploy/docker-compose.yml).

# ---------- Stage 1: frontend ----------
FROM node:22-alpine AS frontend-build
WORKDIR /app/frontend
COPY frontend/package.json frontend/package-lock.json* ./
RUN npm ci --no-audit --no-fund || npm install --no-audit --no-fund
COPY frontend/ ./
RUN npm run build
# adapter-static escreve em /app/frontend/build

# ---------- Stage 2: backend Go ----------
FROM golang:1.25-alpine AS backend-build
WORKDIR /src
COPY backend/go.mod backend/go.sum* ./
COPY backend/ ./
# Sem BuildKit (o Docker da VPS pode usar o builder clássico): nada de `RUN --mount`.
RUN go mod download && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/sankhyaia .

# ---------- Stage 3: imagem final ----------
FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget tzdata
WORKDIR /pb
COPY --from=backend-build /out/sankhyaia /usr/local/bin/sankhyaia
COPY --from=frontend-build /app/frontend/build /pb/pb_public
COPY deploy/entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod +x /usr/local/bin/entrypoint.sh
EXPOSE 8090
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
