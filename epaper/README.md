# The e-paper

The day's newspaper, page by page (`/epaper`), as The Daily Star's own
e-paper shows it: the Dhaka Edition and its supplements set on the Star's
page plans, the story beside the page, search, PDF, InDesign pages, and the
readers' panel (sign-in, plans, profile, favourites).

An edition is one of three kinds:

- the **Daily Star edition** (`DS_EPAPER=true`, this copy only): every story
  the Star's website published the day before, whole, made at midnight; an
  AI night editor chooses the front page and checks the edition;
- a **copy of the hosted site's** (`EN_MIRROR`);
- the copy's **own**, made from the English portal's stories.

## Folders

| Folder | What |
|---|---|
| `backend/domain` | the rules: editions and pages, the Star's stories and desks, the layouts, the page plans, drawing the pages, readers and plans |
| `backend/repository` | the database: editions, plans, reads, the Star's stories, the AI editor's notes, readers |
| `backend/gateway` | the world outside: the Star's website, epbeta's page plans, photos made smaller, email, Google and Facebook |
| `backend/usecase` | what the e-paper does: reading the site, the midnight edition, the AI editor, the English edition, the hosted copy, what the pages show, the readers |
| `backend/handler` | routes under `/epaper`, the pages, the readers' cookies and forms |
| `backend/cmd/epaperuser` | a reader account made by hand (`go run ./epaper/backend/cmd/epaperuser -login <name> -password <password>`) |
| `frontend/templates` | the e-paper, the readers' panel, FAQs, 404 |
| `frontend/static` | `epaper.js`, `epaper.css`, `account.css`, the Denton fonts, logos (served at `/epaper/static`) |
| `indd-bridge/` | the InDesign bridge: a page as a `.indd` file, on Windows with InDesign |
| `docs/DS_EPAPER.md` | how the Daily Star edition is made and checked |

## Tables

`en_editions`, `ds_editions`, `en_print_plans`, `en_epaper_reads`,
`ds_stories`, `ds_ranks`, `ds_editor_notes`, `en_readers`,
`en_reader_sessions`, `en_subscriptions`, `en_reset_tokens`,
`en_reader_favs`.
