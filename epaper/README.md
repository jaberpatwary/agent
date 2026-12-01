# The e-paper

The day's newspaper, page by page (`/epaper`), made from the English
portal's stories (the news of many outlets) and set on the page plans of
The Daily Star's printed paper. This is the e-paper as the hosted site
(Render) runs it, in this project's layout.

- **Each night** after midnight (Dhaka) the day's edition is laid out from
  the stories of the day before, page by page, and its stories are given
  their full text; the Star's page plans of that day are fetched from its
  public e-paper (epbeta) once the paper is out.
- **A local copy** (`EN_MIRROR=<the hosted site>`, the default in
  `docker-compose.yml`) lays out none of its own: it takes the hosted site's
  editions, their stories and plans every 20 minutes (`/epaper/export`) and
  draws them with its own templates.

## Folders

| Folder | What |
|---|---|
| `backend/domain` | the rules: laying out an edition (`edition.go`), the Star's page plans (`print.go`, `plans.go`), drawing the pages (`draw.go`); `api.go` names what the other layers use |
| `backend/repository` | the database: editions, read counts, page plans, the English stories it prints |
| `backend/gateway` | the world outside: the Star's e-paper (epbeta), the hosted site (for a copy) |
| `backend/usecase` | what it does: the nightly edition and its full text (`editions.go`), the page plans (`plans.go`), the copy of the hosted site (`mirror.go`), what the pages show (`viewer.go`) |
| `backend/handler` | routes under `/epaper`, the pages, the template helpers |
| `frontend/templates` | the e-paper and its FAQ page |
| `frontend/static` | `epaper.js`, `epaper.css`, logos, the Denton fonts (served at `/epaper/static`) |
| `indd-bridge/` | the InDesign bridge: a page as a `.indd` file, on Windows with InDesign (the hosted site's code; the Id button is off here, as on the hosted site) |

The server (`cmd/server`, `sites.go`) joins it to the English portal: the
English feed reader's rounds make the edition (or, in a copy, the hosted
site's is taken).

## Tables

`en_editions`, `en_epaper_reads`, `en_print_plans`; it reads `en_articles`.
