# InDesign bridge: e-paper pages as `.indd`

The e-paper's **Id** button (in the tool bar) downloads the page on screen as
an Adobe InDesign document (`.indd`). The button is there only when the
e-paper is opened on the computer it runs on
(`http://localhost:8083/epaper` or `127.0.0.1:8083`); the hosted site
(bangla-news-portal.onrender.com) does not show it. Only InDesign itself can
write a `.indd`, so the file is made on that Windows computer, by the
InDesign installed there:

```
e-paper page in the browser ──(page layout, JSON)──▶ indd-bridge.exe on 127.0.0.1:8095
                                                         │ downloads the photos
                                                         │ runs page.jsx in InDesign (COM)
browser saves  DailyStar_<date>_P<n>_<PAGE>.indd ◀───────┘ InDesign saves the .indd
```

The browser sends each frame's place and size, its text, type faces and
sizes, the photos and the rules, exactly as the page is drawn. InDesign
builds one A3 page (297 × 420 mm, six columns) with real, editable text
frames (columns, justified text, pull quotes between rules), placed photos
and drawn rules.

## Setting up a computer

1. Adobe InDesign must be installed (tested with InDesign CC 2018, 13.1).
2. Build the bridge once (or copy `indd-bridge.exe` from IT), in the
   `epaper` folder:

   ```
   go build -o indd-bridge/indd-bridge.exe ./indd-bridge
   ```

3. Start it and keep it running while using the e-paper (double-click
   `indd-bridge.exe`, or start it from `start-indd-bridge.bat` in the Windows
   Startup folder to run it at sign-in).
4. Open the e-paper on this computer (`http://localhost:8083/epaper`), go to
   a page, press **Id**.

Options: `-addr` (default `127.0.0.1:8095`), `-origins` (more e-paper sites
allowed besides `http://localhost:8083` and `http://127.0.0.1:8083`),
`-save <folder>` (keep a copy of every file made).

## How long it takes

- InDesign already open: about 4–6 seconds a page.
- InDesign closed: it has to open first (about 10 seconds on this computer),
  so the first page takes about 13–16 seconds. To save that wait the
  e-paper asks the bridge to open InDesign as soon as the pointer comes to the
  **Id** button, and, once the button has been used in that browser, as soon
  as the e-paper opens. InDesign is left open afterwards.
- Photos are fetched from the outlets' sites once and kept for a week
  (`%LOCALAPPDATA%\DailyStar\indd-bridge\photos`); a site that takes more
  than 10 seconds leaves its photo frame grey rather than hold up the page.
- While the page is made, the e-paper shows what is happening and the
  seconds gone; the bridge logs each page's timings to
  `%LOCALAPPDATA%\DailyStar\indd-bridge\bridge.log`.

## The page as it is on screen

The `.indd` is the page as the e-paper draws it, and stays so wherever it is
opened:

- **Lines**: every line of text ends where it ends on screen (a forced line
  break; a word the browser hyphenated keeps its hyphen), and InDesign adds
  no hyphens of its own. Justified lines only widen their word spaces, as a
  browser does, and a word alone on its line stays at the left.
- **Photos** are kept inside the `.indd` (embedded), not linked, so they are
  there on any computer, at any time.
- **Stacking**: a box set over another (a quote, an inset photo) is over it
  in InDesign too, on its white ground, hiding what it hides on screen.
- A teaser the e-paper cuts short ends in "…" as on screen.

## Fonts

The pages are set in the e-paper's faces: **Denton Condensed Test**
(headlines, the site's own web font), **Tinos** (text) and **Fira Sans Extra
Condensed** (the front page's teasers); Denton holds letters and figures
only, so quotes, colons, brackets and dashes in a headline come from
**Georgia**, as in the browser (Georgia and Times New Roman come with
Windows). An `.indd` cannot carry its fonts, so install them once on every
computer that makes or opens the pages, then restart InDesign:

- **No script there**: copy the font pack `DailyStar e-paper fonts.zip` to
  the computer (one is on the Desktop of the computer that runs the bridge),
  right-click it > *Extract All*, select all the fonts > right-click >
  *Install* (no administrator needed). The pack says so inside, in English
  and Bangla.
- **Or** run `powershell -ExecutionPolicy Bypass -File install-fonts.ps1`,
  which turns the site's Denton web fonts in `epaper/frontend/static/fonts` into
  TrueType, fetches Tinos and Fira from Google Fonts and installs them for
  this Windows user. `install-fonts.ps1 -Zip <file.zip>` makes the font pack.

A page opened before its fonts are installed shows them as missing (pink)
and InDesign sets the text in a stand-in, so lines may run long meanwhile.
Its frames and line breaks are fixed, so once the fonts are installed and
the page is opened again (unsaved), it is as on the e-paper.
Where a face is missing when the bridge makes a page, it uses Times New
Roman / Arial Narrow, narrowed; the page then no longer matches the screen
exactly.

## Notes

- The bridge listens on 127.0.0.1 only and answers only the e-paper opened
  on this computer; it runs nothing but the page script it carries.
- Photos come from the outlets' sites ("Photo: Collected"); check the rights
  before printing them.
- A story cut short on the e-paper is cut short in the frame too, so InDesign
  may show the red overset mark on long stories: the rest of the text is in
  the frame, ready to be flowed on.
