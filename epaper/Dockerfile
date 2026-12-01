# The e-paper on its own (README.md). From the project folder:
#   docker compose up -d --build epaper        (with the portal, port 8083)
#   docker build -t dailystar-epaper ./epaper  (the image alone)

# ---- Build stage ----
FROM golang:1.25-alpine AS builder

WORKDIR /src

# git for module fetching, ca-certificates for HTTPS.
RUN apk add --no-cache git ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY backend ./backend

# Static binaries, no CGO, so they run on a minimal final image: the server,
# and the tool that makes a reader's account (docker compose exec epaper
# /app/epaperuser -login <name> -password <password> -days 3650).
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/epaper ./backend/cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/epaperuser ./backend/cmd/epaperuser

# ---- Final stage ----
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /out/epaper /out/epaperuser /app/

# Its pages and files ship with it, where the server looks for them
# (frontend/templates, frontend/static: html/template loads them at start).
COPY frontend ./frontend

ENV PORT=8080
EXPOSE 8080

# DATABASE_URL, DS_EPAPER, the AI keys etc. come from the environment
# (docker-compose.yml; README.md lists them).
ENTRYPOINT ["/app/epaper"]
