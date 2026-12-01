# Bangla news aggregator

The news portal: one program, one Postgres database, one Docker project
(app, db, n8n).

| Site | Address (local) | Folder |
|---|---|---|
| The Bangla news portal (and its admin) | http://localhost:8082/ , /admin | [`bangla/`](bangla/README.md) |
| The English portal | http://localhost:8082/en/ | [`english/`](english/README.md) |

What the two portals use is in [`shared/`](shared/README.md). Their
"E-paper" links (`/epaper`) go to the address in `EPAPER_URL`
(http://localhost:8083 here).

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
├── shared/              config, database, AI gateway, photo cache, feed reader
├── cmd/server/          the server: puts the two portals together
├── docker/, scripts/, docs/
└── Dockerfile, docker-compose.yml, Makefile, render.yaml, Jenkinsfile
```

## The layers (clean architecture)

Every portal's `backend/` is built the same way. Each layer uses only the
layers below it, so the rules never depend on the database or the web:

```
handler      the web side: routes, pages, forms, cookies          (HTTP in, HTML/JSON out)
   │
usecase      what the site does: the steps of each job             (no SQL, no HTTP)
   │
repository   the database: every query                            (Postgres through GORM)
   │
domain       the rules and the things they are about               (plain Go)
```

`cmd/server/main.go` (with `sites.go`) is where the pieces are made and
joined: the database, then each portal's repositories, usecases and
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
service's root directory on Render when this layout reaches `main`), and
`EPAPER_URL` must be set there to the hosted e-paper's address.
