# The e-paper

> **Moved.** The e-paper now lives and runs in `E:\autonews\epaper`, its
> own project with its own Docker project and database (`make start`
> there). This folder keeps its code as it was when it moved, and is no
> longer built or run by this project's Docker; change the e-paper there.

The day's newspaper, page by page (`/epaper`), as The Daily Star's own
e-paper shows it: the Dhaka Edition and its supplements set on the Star's
page plans, the story beside the page, search, PDF, InDesign pages, and the
readers' panel (sign-in, plans, profile, favourites).

It is a project of its own: its own Go module (`epaper`, in `go.mod`), its
own server, Docker image and container, its own port (**8083** here). It
uses no code of the portal's; all it needs is a Postgres database.

An edition is one of three kinds:

- the **Daily Star edition** (`DS_EPAPER=true`, this copy only): every story
  the Star's website published the day before, whole, made at midnight; an
  AI night editor chooses the front page and checks the edition;
- a **copy of the hosted site's** (`EN_MIRROR`);
- the copy's **own**, made from the English portal's stories (read from the
  portal's `en_articles` table), every 20 minutes.

## Running it

With the portal (the project's `docker-compose.yml`, same database):

```
make start          # everything, the e-paper on http://localhost:8083/epaper
make epaper         # the e-paper alone (and the database)
make epaper-stop    # stop it; the portal runs on
make epaper-logs    # its log
```

Entirely on its own, with a database of its own (another computer, or no
portal at all; this folder is all it needs):

```
cd epaper
docker compose --env-file ../.env up -d --build    # http://localhost:8083/epaper
```

Without Docker (Go 1.25; the local database on `localhost:5433`):

```
cd epaper
go run ./backend/cmd/server        # http://localhost:8080/epaper (PORT to change)
go test ./...
```

Run one e-paper at a time on a database: two would both read the Star's
site and lay out the same edition.

A reader's account (the sign-in panel's), made by hand:

```
docker compose exec epaper /app/epaperuser -login <name> -password <password> -days 3650
cd epaper && go run ./backend/cmd/epaperuser -login <name> -password <password>
```

## Settings

| Setting | What |
|---|---|
| `PORT` | the port it listens on (8080; the container's is published as 8083) |
| `DATABASE_URL` | its Postgres (default: the local one, `localhost:5433`) |
| `DS_EPAPER` | `true`: the Daily Star edition, from thedailystar.net |
| `DS_AI_EDITOR` | `false`: no AI night editor |
| `EN_MIRROR` | without `DS_EPAPER`: the hosted site whose e-paper it copies |
| `EPAPER_PAYWALL`, `EPAPER_PAYMENT` | readers must sign in with a plan; `test`: a plan taken with no money |
| `GOOGLE_*`, `FACEBOOK_*`, `SMTP_*` | "Login with Google/Facebook", the email for a forgotten password |
| `GEMINI_*`, `GROQ_*`, `N8N_GROQ_MODEL`, `N8N_CHECK_MODEL`, `COHERE_*`, `CLOUDFLARE_*` | the AI night editor's models (the portal's keys) |
| `IMAGE_STORAGE_DIR` | its photos, made smaller (under `epaper/` there) |
| `PORTAL_URL` | where its "Home" link goes (the portal, `http://localhost:8082`) |

A `.env` in this folder, then the project's, is read when it runs without
Docker (`.env.example` lists every setting); `docker compose` in this
folder reads its `.env` too.

## Folders

| Folder | What |
|---|---|
| `backend/domain` | the rules: editions and pages, the Star's stories and desks, the English stories and sections, the layouts, the page plans, drawing the pages, readers and plans |
| `backend/repository` | the database: editions, plans, reads, the Star's stories, the AI editor's notes, the English stories, readers |
| `backend/gateway` | the world outside: the Star's website, epbeta's page plans, photos made smaller, email, Google and Facebook; `gateway/ai`, the AI models |
| `backend/usecase` | what the e-paper does: reading the site, the midnight edition, the AI editor, the English edition, the hosted copy, what the pages show, the readers |
| `backend/handler` | routes under `/epaper`, the pages, the readers' cookies and forms |
| `backend/cmd/server` | its server: settings (`config.go`), the pieces joined (`main.go`) |
| `backend/cmd/epaperuser` | a reader account made by hand |
| `frontend/templates` | the e-paper, the readers' panel, FAQs, 404 |
| `frontend/static` | `epaper.js`, `epaper.css`, `account.css`, the Denton fonts, logos (served at `/epaper/static`) |
| `indd-bridge/` | the InDesign bridge: a page as a `.indd` file, on Windows with InDesign |
| `docs/DS_EPAPER.md` | how the Daily Star edition is made and checked |

## Tables

`en_editions`, `ds_editions`, `en_print_plans`, `en_epaper_reads`,
`ds_stories`, `ds_ranks`, `ds_editor_notes`, `en_readers`,
`en_reader_sessions`, `en_subscriptions`, `en_reset_tokens`,
`en_reader_favs`; it reads `en_articles` (the English portal's, made by the
e-paper only on a database of its own).
