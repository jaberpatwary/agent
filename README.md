# Bangla news aggregator

Two programs, one Postgres database:

| Program | Site | Address (local) | Folder |
|---|---|---|---|
| The portal (`cmd/server`) | The Bangla news portal (and its admin) | http://localhost:8082/ , /admin | [`bangla/`](bangla/README.md) |
| | The English portal | http://localhost:8082/en/ | [`english/`](english/README.md) |
| The e-paper (its own Go module, image and container) | The e-paper (Daily Star edition, readers' panel) | http://localhost:8083/epaper | [`epaper/`](epaper/README.md) |

What the two portals use is in [`shared/`](shared/README.md). The e-paper
uses none of it: it runs on its own, and can be started, stopped and moved
without the portal. The portal's `/epaper` links take readers to it.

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
├── cmd/server/          the portal's server: puts the two portals together
├── epaper/              the e-paper: a project of its own
│   ├── go.mod           its own Go module ("epaper")
│   ├── backend/         its Go code, in layers; backend/cmd/server is its server
│   ├── frontend/
│   ├── indd-bridge/     pages as InDesign files (runs on Windows)
│   ├── docs/
│   └── Dockerfile, docker-compose.yml (alone, with its own database)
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
gateway      the world outside: other websites, email, sign-ins    (e-paper)
   │
domain       the rules and the things they are about               (plain Go)
```

`cmd/server/main.go` (with `sites.go`) is where the portal's pieces are
made and joined: the database, then each portal's repositories, usecases
and handlers. The e-paper's are joined in `epaper/backend/cmd/server`.

## Running it

```
make start         # database, portal, e-paper and n8n (Docker)
make stop          # stop everything (no AI tokens used)

make epaper        # the e-paper alone (and the database): http://localhost:8083/epaper
make epaper-stop   # stop the e-paper only
make epaper-logs   # its log

go test ./...                    # the portal's tests
cd epaper && go test ./...       # the e-paper's tests
```

Settings are in `.env` (see `.env.example`); never commit `.env`.

## Hosting

Render builds the `Dockerfile` from the `main` branch. Its n8n service is
built from `bangla/n8n` (it was `n8n/` before this layout: change the
service's root directory on Render when this layout reaches `main`). The
portal's image no longer holds the e-paper: when this layout reaches
`main`, the hosted e-paper needs a service of its own built from `epaper/`
(its `Dockerfile`), and the portal's `EPAPER_URL` set to that service's
address.
