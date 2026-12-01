# Bangla news aggregator

The whole project as the hosted site (Render) runs it: one program, one
Postgres database, one Docker project (app, db, n8n), three sites:

| Site | Address (local) | Folder |
|---|---|---|
| The Bangla news portal (and its admin) | http://localhost:8082/ , /admin | [`bangla/`](bangla/README.md) |
| The English portal | http://localhost:8082/en/ | [`english/`](english/README.md) |
| The e-paper, made from the English portal's stories | http://localhost:8082/epaper | [`epaper/`](epaper/README.md) |

What the portals use is in [`shared/`](shared/README.md).

## The folders

```
.
├── bangla/              the Bangla portal
│   ├── backend/         its Go code, in layers (below)
│   ├── frontend/        its pages (templates) and files (static)
│   ├── n8n/             the AI news desk's workflow
│   ├── tools/           one-off scripts (go run bangla/tools/<file>.go)
│   ├── seed-images/     photos shipped with the Docker image
│   └── docs/
├── english/             the English portal
│   ├── backend/
│   └── frontend/
├── epaper/              the e-paper
│   ├── backend/
│   ├── frontend/
│   └── indd-bridge/     pages as InDesign files (runs on Windows)
├── shared/              config, database, AI gateway, photo cache, feed reader
├── cmd/server/          the server: puts the three sites together
├── docker/, scripts/, docs/
└── Dockerfile, docker-compose.yml, Makefile, render.yaml, Jenkinsfile
```

## The layers (clean architecture)

Every site's `backend/` is built the same way. Each layer uses only the
layers below it, so the rules never depend on the database or the web:

```
handler      the web side: routes, pages, forms, cookies          (HTTP in, HTML/JSON out)
   │
usecase      what the site does: the steps of each job             (no SQL, no HTTP)
   │
repository   the database: every query                            (Postgres through GORM)
gateway      the world outside: other websites                     (e-paper)
   │
domain       the rules and the things they are about               (plain Go)
```

`cmd/server/main.go` (with `sites.go`) is where the pieces are made and
joined: the database, then each site's repositories, usecases and
handlers.

## Running it

```
make start         # database, portal and n8n (Docker)
make stop          # stop them (no AI tokens used)
go test ./...      # the tests
```

Settings are in `.env` (see `.env.example`); never commit `.env`.

## Hosting

Render builds the `Dockerfile` from the `main` branch. Its n8n service is
built from `bangla/n8n` (it was `n8n/` before this layout: change the
service's root directory on Render when this layout reaches `main`).
