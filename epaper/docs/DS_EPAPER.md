# The Daily Star e-paper from the website (local only)

The e-paper at `http://localhost:8083/epaper` can be made from The Daily
Star's own website instead of the copy's sources. Every story the site
published the day before is printed whole, on its desk's pages, set like the
Star's printed pages (the page plans read from epbeta), ready at midnight.

It runs only on this computer. Nothing of it is pushed to Render.

## Turning it on

`docker-compose.yml` sets `DS_EPAPER: "${DS_EPAPER:-true}"` for the
e-paper's own container. Rebuild and start it:

```
docker compose up -d --build epaper
```

With `DS_EPAPER=false` the e-paper is the copy's own (or the hosted site's,
with `EN_MIRROR`), as before.

## What happens when

| When (Dhaka time) | What |
|---|---|
| every 20 minutes | the site's Google News sitemap (`googlenews.xml`) is read for new stories; the home page's order is noted (it ranks the stories; the site shows no read counts); a desk with few stories of the last week has its section pages read |
| 23:30 | the day's stories are read again, as the site has them last |
| 00:00 | the last new stories are read and the edition is laid out |
| when epbeta has the day's paper (small hours) | the edition is laid out again on the day's own page plans |

A computer that was off at midnight makes the edition as soon as it is on.

## How an edition is laid out

- **Desks.** Each story goes to the desk whose pages print it (national,
  city, district, world, editorial, opinion, arts, sport, business, health,
  slow reads, law, books, Star features, youth, lifestyle, weekend, photo,
  tech). Every desk has its page every day; a desk with nothing new prints
  its latest stories, dated.
- **Pages.** Front, its continuation page, the news pages, city, district,
  international, editorial, opinion, art & entertainment, the weekly desks,
  the continuation pages, sport, back; then Business, Rising Star and
  Lifestyle, each with its continuation pages.
- **Whole stories.** What a box cannot hold goes on in the continuation
  pages ("SEE PAGE 23 COL 4" → "FROM PAGE 5"). Nothing is cut.
- **No gaps.** A box with room takes another story under its own; the last
  continuation page ends on older stories (dated) or slightly larger type.
- **No ads.** The site's ads, "Read more" cards and banners are left out.

## The AI night editor

When the edition is laid out, an AI editor (the e-paper's AI gateway,
`backend/gateway/ai`, with the portal's keys: Gemini, then Groq, Cohere,
Cloudflare, whichever answers) does three things
an editor does:

1. **Desks.** A story whose desk the rules only guessed (city, district,
   national or world, from its words) is put on its desk.
2. **Front and back pages.** From the day's 36 most counted stories it
   chooses the front page, the lead first, and the back page.
3. **A last read.** It reads the laid-out pages and notes what an editor
   would fix: the same news twice, a story on the wrong page, what is not
   news. The notes do not change the edition.

Its work is kept (`ds_editor_notes`), so laying the edition out again asks
it nothing. With no answer from the AI the edition is laid out by the rules
alone. It is a few calls a night. `DS_AI_EDITOR=false` turns it off.

Its notes are at `http://localhost:8083/epaper/editor` (this computer only;
also in the e-paper's menu).

## Checking an edition

Each layout rule change bumps `DSEditionLayout` (epaper/backend/domain/dsedition.go),
so the day's edition is laid out again by itself on the next start.

`go test ./... -run 'DS|DeskOf|HomeOrder'` (in `epaper/`) checks the rules: every
story of the day once, every desk with a page, continuation pages present.

The e-paper itself can be checked in a browser: `window.EPerrors` stays
empty when every story is set whole.

## Sign-in panel

The e-paper opens with The Daily Star's sign-in panel (`/epaper/login`):
the readers' notice, the four plans (150, 350, 600 and 800 taka), sign in,
create an account, forgotten password. With `EPAPER_PAYWALL=true` (the
default here) the e-paper is shown only to a reader signed in with a
subscription; `EPAPER_PAYWALL=false` in `.env` opens it to all.

| Setting (`.env`) | What |
|---|---|
| `EPAPER_PAYMENT=test` | this copy has no payment gateway: a plan is taken by a test payment, no money taken |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | "Login with Google" (address back: `http://localhost:8083/epaper/auth/google/callback`) |
| `FACEBOOK_APP_ID`, `FACEBOOK_APP_SECRET` | "Login with Facebook" (address back: `.../epaper/auth/facebook/callback`) |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM` | the email that sends a forgotten password's link; without it the link is written in the e-paper's log (`docker compose logs epaper`) |

An account can also be made by hand (staff, a reader who paid otherwise),
with a username or an email and days of access:

```
docker compose exec epaper /app/epaperuser -login jaber -password <password> -days 3650
```

(or, without Docker, `go run ./backend/cmd/epaperuser ...` in `epaper/`).

Passwords are kept as bcrypt hashes; "Remember Me" keeps a reader signed in
for 30 days, else for the day. Every form carries a token against forged
requests; after eight wrong passwords an email waits 15 minutes.

### The reader's own panel

Signed in, the reader's name and a blue person icon end the e-paper's tool
bar. A click opens their panel from the right, as on The Daily Star's
e-paper: the round picture with the initial, the name, the email, **Change
Password**; then **MY PROFILE**, **MY FAVOURITE ARTICLES** and **LOGOUT**.

| Page | What |
|---|---|
| `/epaper/profile` | name, email, mobile, member since, how they sign in, every subscription (the one running in green); name and mobile can be changed |
| `/epaper/password` | the present password, then the new one twice; every other browser signed in to the account is signed out |
| `/epaper/favourites` | the stories saved with **Save as favourite** (♡, the Text View's last tool), the last first; each opens on its page of its edition, Remove takes it off |

Favourites are kept in `en_reader_favs` (a reader keeps 1,000 at most), with
the title, photo and page as they were saved.

## Code

The e-paper is built in layers (clean architecture): each layer only uses the
ones below it.

| Folder | What |
|---|---|
| `epaper/backend/domain` | the rules, with no database or web: editions and pages, The Daily Star's stories and their desks (`dsstory.go`), the English stories and their sections (`story.go`, `sections.go`), laying out the Daily Star edition (`dsedition.go`) and the English one (`english_edition.go`), the Star's page plans (`print.go`, `printplan.go`), drawing the pages (`draw.go`: `dsContinue`, `dsPhotos`), readers and plans (`reader.go`) |
| `epaper/backend/repository` | the database: editions, plans, reads (`edition_repo.go`), the Star's stories and the AI editor's notes (`dsstory_repo.go`), the English stories (`article_repo.go`), readers, sessions, subscriptions, favourites (`reader_repo.go`) |
| `epaper/backend/gateway` | the world outside: the Star's website (`dsweb.go`), epbeta's page plans (`epbeta.go`), photos made smaller (`images.go`), email (`mail.go`), Google and Facebook (`oauth.go`), the AI models (`ai/`) |
| `epaper/backend/usecase` | what the e-paper does: reading the site (`dsfetch.go`), the midnight edition (`dsedition.go`), the AI night editor (`editor.go`), the English edition (`editions.go`), the copy of the hosted site (`mirror.go`), what the pages show (`viewer.go`), the readers (`accounts.go`) |
| `epaper/backend/handler` | the web side: routes, pages, cookies and forms (`site.go`, `accounts.go`, `readerpages.go`) |
| `epaper/frontend/templates` | the pages: the e-paper (`en_epaper.html`), the readers' panel (`en_epaper_account.html`), FAQs, 404 |
| `epaper/frontend/static` | `epaper.js` (setting the text, the continuation pages), `epaper.css`, `account.css`, fonts, logos |
| `epaper/indd-bridge` | the InDesign bridge: pages as `.indd` |
| `epaper/backend/cmd/server` | the e-paper's own server: its settings and the pieces joined |
| `epaper/backend/cmd/epaperuser` | a reader account made by hand |

