# ---- Build stage ----
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Install git for module fetching and ca-certificates for HTTPS calls
# (AI APIs, RSS feeds) made at build/runtime.
RUN apk add --no-cache git ca-certificates

COPY go.mod ./
RUN go mod download

COPY . .

# Static binary, no CGO, so it runs on a minimal final image.
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/server ./cmd/server

# ---- Final stage ----
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

# Binary
COPY --from=builder /app/server /app/server

# Each site's pages and files must ship with the binary, at the same paths
# (html/template loads them from disk at startup): bangla/frontend,
# english/frontend, epaper/frontend.
COPY --from=builder /app/bangla/frontend ./bangla/frontend
COPY --from=builder /app/english/frontend ./english/frontend
COPY --from=builder /app/epaper/frontend ./epaper/frontend

# Photos of the stories already published. Hosts without a persistent disk
# (Render free) would otherwise lose every cached photo on each deploy.
COPY bangla/seed-images /app/data/images

ENV PORT=8080
EXPOSE 8080

# Render.com (and most PaaS) inject DATABASE_URL, JWT_SECRET, GROQ_API_KEY,
# GEMINI_API_KEY etc. as environment variables — see .env.example.
ENTRYPOINT ["/app/server"]
