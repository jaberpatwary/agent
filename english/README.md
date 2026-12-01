# The English portal

The English site (`/en`): The Daily Star's English site as a layout, filled
with stories from Bangladesh's English-language outlets, read from their
feeds every 20 minutes and rewritten in our words by the AI while the day's
rewrites last. The e-paper (`epaper/`) is made from these stories, around
the feed reader's rounds (`Ingest.Before`, `After`, `FullText`).

## Folders

| Folder | What |
|---|---|
| `backend/domain` | a story (`article.go`), the sections and how a story finds its section (`taxonomy.go`), Dhaka time |
| `backend/repository` | the stories table: every query the portal makes |
| `backend/usecase` | the pages' blocks (`portal.go`, `blocks_gen.go`) and the feed reader (`ingest.go`) |
| `backend/handler` | routes under `/en`, the pages, the template helpers |
| `backend/cmd/gen` | makes the page blocks and `chrome.html`/`blocks.html` from saved Daily Star pages |
| `frontend/templates` | the pages: home, section, story, today's news, search, 404 |
| `frontend/static` | `swallow.css` (the Star's look), `en.css`, `en.js`, fonts, logo |

## Tables

`en_articles` (the stories), `en_seen` (addresses already looked at).

## Settings

`EN_WORKER=true` reads the feeds (always in production), `EN_DAILY_REWRITES`
(the day's AI rewrites; 150 by default), `EN_CACHE_IMAGES=true` keeps the
photos here.
