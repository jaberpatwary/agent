# Shared

What the two portals (`bangla/`, `english/`) both use.

| Folder | What |
|---|---|
| `config` | the settings, read from `.env` and the environment |
| `database` | the connection to the one Postgres database (each portal makes its own tables) |
| `ai` | the AI gateway: Gemini, Groq, Cohere, Cloudflare in turn, with quotas and cooldowns |
| `imagestore` | photos kept on our side (and backed up in the database) |
| `rss` | reading feeds and story pages |
