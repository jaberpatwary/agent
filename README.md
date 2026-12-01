# Bangla news aggregator

The news portal: one program, one Postgres database, one Docker project
(app, db, n8n).

| Site | Address (local) | Folder |
|---|---|---|
| The Bangla news portal (and its admin) | http://localhost:8082/ , /admin | [`bangla/`](bangla/README.md) |
| The English portal | http://localhost:8082/en/ | [`english/`](english/README.md) |

What the two portals use is in [`shared/`](shared/README.md).

The **e-paper** is not part of this project any more: it is a project of its
own in `E:\autonews\epaper`, with its own Docker project
(`dailystar-epaper`: the e-paper and its own database) on
http://localhost:8083/epaper. The portal's `/epaper` links take readers
there (`EPAPER_URL`). The `epaper/` folder here keeps its code as it was
when it moved.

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
├── epaper/              the e-paper's code as it moved (it runs from E:\autonews\epaper)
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
and handlers.

## Running it

```
make start         # database, portal and n8n (Docker)
make stop          # stop them (no AI tokens used)
go test ./...      # the portal's tests
```

The e-paper starts and stops on its own: `make start` / `make stop` in
`E:\autonews\epaper`.

Settings are in `.env` (see `.env.example`); never commit `.env`.

## Hosting

Render builds the `Dockerfile` from the `main` branch. Its n8n service is
built from `bangla/n8n` (it was `n8n/` before this layout: change the
service's root directory on Render when this layout reaches `main`). The
portal's image no longer holds the e-paper: when this layout reaches
`main`, the hosted e-paper needs a service of its own (built from the
e-paper's project, its `Dockerfile`), and the portal's `EPAPER_URL` set to
that service's address.
