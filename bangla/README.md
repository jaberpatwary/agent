# The Bangla portal

The Bangla news site (`/`), its admin (`/admin`) and its AI news desk: RSS
feeds of Bangladesh's outlets are read, the stories checked and rewritten by
AI agents (run by n8n every 15 minutes), and published in The Daily Star's
Bangla site's layout.

## Folders

| Folder | What |
|---|---|
| `backend/domain` | the things the portal is about: articles, feeds, admins, the agents' runs and steps |
| `backend/repository` | the database: every query (`postgres.go` makes the tables, `Migrate`) |
| `backend/usecase` | articles, feeds, sign-in of admins, settings, AI usage |
| `backend/cron` | the feed worker: reads the feeds, clusters the same news, keeps photos |
| `backend/agentic` | the AI news desk's stages: plan → verify → write → review → decide |
| `backend/agent` | the rewriter and fact check the desk uses |
| `backend/handler` | the web side: public pages, admin, the n8n API (`router.go`) |
| `backend/cmd/news-worker` | one desk run without the web server (GitHub Actions) |
| `backend/cmd/gen` | makes `handler/blocks_gen.go` and the block templates from saved Daily Star pages |
| `backend/migrations` | the first SQL schema |
| `frontend/templates` | the pages (`public/`, `admin/`) |
| `frontend/static` | CSS, the PWA files, The Daily Star's look (`ds/`) |
| `n8n/` | the agentic desk's workflow (`autonews-agent.json`) and its image for Render |
| `tools/` | one-off scripts, each run on its own: `go run bangla/tools/<file>.go` |
| `seed-images/` | photos of published stories, copied into the Docker image |
| `docs/AGENTIC.md` | how the AI desk works |

## Tables

`articles`, `feed_sources`, `admin_users`, `app_settings`, `ai_usages`,
`seen_source_urls`, `news_journeys`, `agent_runs`, `agent_steps`,
`editor_feedbacks`, `article_versions`, `popular_stories`, `stored_images`.
