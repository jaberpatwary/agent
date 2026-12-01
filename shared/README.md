# Shared

What the three sites (`bangla/`, `english/`, `epaper/`) all use.

| Folder | What |
|---|---|
| `config` | the settings, read from `.env` and the environment |
| `database` | the connection to the one Postgres database (each site makes its own tables) |
| `ai` | the AI gateway: Gemini, Groq, Cohere, Cloudflare in turn, with quotas and cooldowns |
| `imagestore` | photos kept on our side (and backed up in the database) |
| `rss` | reading feeds and story pages |
