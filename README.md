# MeetMate

Anonymous 1-to-1 text chat for verified university students in Bangladesh, 18+.
নাম নেই, ক্যাম্পাস আছে। This is not an official app of any university.

Built so far: chat (phase 1), safety (phase 2), and closing safety gaps plus a load
test (phase 3), and what is needed to put it on a server.

## You need

- [Go](https://go.dev/dl/) 1.26 or newer. The project needs 1.26.12, which has security fixes; an older Go downloads it by itself
- [Node.js](https://nodejs.org/) 22.12 or newer (includes npm)
- An internet connection the first time, to download packages

No database server, Docker or C compiler is needed to run it.

## Run it

One command, from the project folder. It is the same on every system.

**macOS** (Terminal)

    cd "path/to/meet mate"
    go run ./tools/start

**Linux** (shell)

    cd "path/to/meet mate"
    go run ./tools/start

**Windows** (PowerShell)

    cd "C:\path\to\meet mate"
    go run ./tools/start

The first run creates `.env` with a new secret key, installs the web packages,
builds the page and starts the server. It prints something like:

    DEV MODE: codes are printed here.
    On this computer: http://localhost:8080
    On your phone (same Wi-Fi): http://192.168.0.10:8080

Verification codes appear in that terminal (dev mode). Stop with Ctrl+C. Open
chats get up to 5 minutes to finish; press Ctrl+C again to quit at once.

To chat with yourself, use two different browsers (or one normal and one private
window) and two different addresses, such as `a@du.ac.bd` and `b@du.ac.bd`.

**Phone:** use the LAN address. If it does not load, allow the program through your
computer's firewall (Windows asks on first run). Over plain `http` a phone cannot
install the app or use the service worker; that needs `https`.

## Admin pages

They are off until you set a password. After the first run (which creates
`.env`), in the project folder:

    go run ./tools/admin-password

It asks twice for at least 12 characters and writes only an Argon2id hash to
`.env`. Restart the server and open <http://127.0.0.1:8081>. Run it again to
change the password; a restart also signs every admin out.

Queue: `J`/`K` move, `Enter` opens. Access keys (`Alt`/`Ctrl+Option` + key):
`Q` queue, `A` appeals, `C` campuses, `T` totals, `L` audit log.

The page updates by itself and shows the open count in the tab title. Press
**Turn on sound and notifications** once to be alerted to threats and under-18
reports. Keep a tab open: nothing alerts you when no admin page is open (the
server only prints a line in its terminal). After a reload a browser may stay
silent until you click the page.

Each decision closes only the report you opened. An under-18 hold ends only with
**End the under-18 hold** or an accepted appeal.

## The optional camera check

After choosing "ছেলে" or "মেয়ে" in Settings a person can tap "Camera দিয়ে দেখো".
They blink twice and a small trained model guesses man or woman. About 4 MB is loaded from this
server on the first tap, and it all runs in their browser: no picture is sent or stored. If the guess
matches, a tick is turned on, and "মেয়ে ✓" is added to the tag the other person sees at the top of a chat, such as `Student | মেয়ে ✓`. Only
that yes or no goes to the server, and only into its memory. No check, no tick.

- A tick is a guess, not proof. A video, a fake camera or a changed page can fool it, and its accuracy
  on Bangladeshi students has not been measured.
- Browsers give the camera only to https and localhost. On the phone link (`http://192.168...`)
  the page explains that and nothing else changes.
- Model files and licences are in `web/public/face/`.

## What the chat can do

Emoji, 24 built-in GIFs, replies, reactions, take back, "seen", and longer messages (Shift+Enter for a
new line). Tap a message for its actions. GIFs come from this server, so no outside service learns who
chats; credits are in `web/public/CREDITS.txt`. Photos, files and voice are left out on purpose:
nobody could check them before a stranger sees them.

**Who sees the campus.** Someone from the same campus always does. Others see "Student", unless both turned on
"অন্য campus-কেও আমার campus দেখাও".

**Rapid fire.** The smile button, then **Game**: 8 topics with 12 questions each. Any question can be skipped. To
change them edit `internal/ask/questions.json` (Bangla, English) and restart. Add new ones at the end of a topic.

**Talk again.** After 3 messages from each side both can press "আবার কথা বলব". Only if both do, they get the same made-up
name on Home and can look for each other for 90 days. Both must be on the site at the same time to meet.

**A picture to share.** Tap your own message, then "ছবি বানাও". It holds your line and the game's question, never
the other person's words or a campus. It is drawn in the browser and not sent to the server.

**Screenshots cannot be blocked on a website.** The chat is covered for 5 seconds when a computer's
screenshot keys are pressed, is covered in the background, and cannot be copied or printed the usual
way. Phone screenshots and photos of a screen still work. Only a native app can block them, and not
on every phone.

## Opening hours and who runs it

In `.env`, then restart:

    OPEN_HOURS=21:00-23:00
    OPEN_TIMEZONE=Asia/Dhaka
    OPERATOR_NAME=
    CONTACT_EMAIL=

Leave `OPEN_HOURS` empty to stay open all day. A window may cross midnight. Fill
in the operator's real name and contact; they appear in the footer and legal
pages, and the server will not start outside dev mode without them.

Leave `ADMIN_ADDR` on `127.0.0.1`. The server does not stop you changing it, and
the pages have no TLS.

## Things you can edit

| File | What | Takes effect |
|---|---|---|
| `config/filter/mild.txt` | delivered hidden, tap to read | in a few seconds |
| `config/filter/severe.txt` | not delivered | in a few seconds |
| `config/filter/underage.txt`, `underage-except.txt` | under-18 statements and harmless look-alikes | in a few seconds |
| `config/filter/scam.txt` | money, OTP and PIN scams: not delivered | in a few seconds |
| `config/filter/caution.txt` | delivered with a "be careful" line | in a few seconds |
| `config/emergency.json` | emergency numbers | after a restart |
| `web/src/legal.ts` | rules, privacy, terms (**drafts**, see `LEGAL_TODO.md`) | after a restart |

The word lists are a small starter set. Expect misses and extend them.

## Database

`./data/meetmate.db`. Before a new version changes its layout, the server copies
it to `meetmate.db.backup-v<old version>-<time>` beside it and prints the path.
To go back: stop the server, delete `meetmate.db-wal` and `meetmate.db-shm`, put
the copy in place of `meetmate.db`, and run the older code. Cleanup runs every
hour and removes backups older than 30 days. Deleted data is overwritten in the
file, not only unlinked.

## Test it

    go test ./...
    go test -run xxx -bench . -benchmem ./internal/match

`go test -race ./...` also works on macOS (with the Xcode command line tools) and
Linux (with gcc). On Windows the race detector needs a C compiler such as
MinGW-w64 and `CGO_ENABLED=1`.

Browser test and screenshots need Google Chrome installed:

    cd web
    npm ci
    npm run build
    npm test         # the blink counter
    npm run e2e      # chat flow, reports and bans, camera check, new chat features, talking again, the game, three cells, light and dark (about 6 min)
    npm run shots    # every screen with layout and contrast checks (several minutes)

After `npx playwright install firefox webkit`, put `BROWSER=firefox` or
`BROWSER=webkit` in front to use those. `SIZES=320x568,768x1024` checks other
sizes, `THEME=dark` checks the dark look, and `PORT_OFFSET=1000` lets two runs go side by side.

[QA_REPORT.md](QA_REPORT.md) lists what was found and fixed;
[HUMAN_TEST.md](HUMAN_TEST.md) is a 20-minute test for six people with phones.

Screenshots go to `screenshots/app/` (360, 390, 1280 px) and `screenshots/safety/`
(360 and 390 px, admin at 1280 px), in Bangla and English.

## Load test

macOS or Linux. It builds the server, runs it on a temporary database with
`GOMAXPROCS=2` and `GOMEMLIMIT=2500MiB`, and drives simulated users over
loopback. It never opens `./data/meetmate.db`. Build the page once first
(`cd web && npm ci && npm run build`).

    go run ./tools/loadtest -short     # 1,000 users, 2 minutes
    go run ./tools/loadtest -full      # every stage, over 2 hours

Results go to `loadtest-results/`; [LOADTEST.md](LOADTEST.md) records what was
measured here and what it cannot prove. It uses ports 8490 and 8491.

For profiles of a running server in dev mode, set `PPROF_ADDR=127.0.0.1:6060`.
Any other address, or production mode, stops the server from starting.

## Going online

[deploy/GUIDE.md](deploy/GUIDE.md) goes step by step from a new Linux server to a running site. In short:

    go run ./tools/package      # makes dist/meetmate-linux-arm64.tar.gz

Copy that file to the server and run `sudo ./install.sh` there. It sets these for you; `.env` on the server holds them:

| Setting | On your computer | Online |
|---|---|---|
| `MEETMATE_DEV` | `1` | remove it |
| `TEST_LOGIN` | `1` shows a button to enter without a mail | remove it; the server will not start with it |
| `EMAIL_HMAC_KEY` | made for you | a new secret of 32+ characters; back it up, never change it |
| `APP_ORIGIN` | not needed | `https://your-domain` |
| `LISTEN_ADDR` | `:8080` | `127.0.0.1:8080` behind a reverse proxy |
| `TRUST_PROXY` | not set | `1`, only behind your own proxy |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM` | not set | your mail provider (465 = TLS, otherwise STARTTLS) |
| `DB_PATH` | `./data/meetmate.db` | somewhere that is backed up |
| `DAILY_BACKUP` | optional | `1`: a copy of the database for every day, kept 30 days |
| `FILTER_DIR` | `./config/filter` | where your word lists live |
| `ADMIN_ADDR` | `127.0.0.1:8081` | the same; reach it through an SSH tunnel |
| `ADMIN_PASSWORD_HASH` | set by the tool | a new, strong password |
| `OPERATOR_NAME`, `CONTACT_EMAIL` | optional | required |
| `OPEN_HOURS`, `OPEN_TIMEZONE` | empty | as you choose |

Over the tunnel use Chrome or Firefox for the admin pages: outside dev mode the
login cookie is Secure, and Safari does not keep such a cookie on `127.0.0.1`.

With both `MEETMATE_DEV=1` and an `https` origin the server refuses to start.
Without `MEETMATE_DEV=1` it refuses to start unless there is a key, a mail
sender and an `https` origin. It speaks plain HTTP, so a reverse proxy must add
TLS and pass WebSocket upgrades for `/ws`. Raise the open-file limit
(`ulimit -n`) well above the expected number of connections.

## For very many people: cells

One server holds about 10,000 people at once. For more, run several complete
MeetMates side by side, called cells. Each has its own database, matcher and
chats, and they never talk to each other, so ten cells hold ten times as many.
A person's cell follows from their pass key: the same mail always reaches the
same cell, so bans, blocks and reports still hold. A small program without any
data, the front door, sends each request to the right cell.

Try three cells on your own computer (settings come from `.env`):

    go run ./tools/cells -n 3

Then open http://localhost:8080. The databases are in `data/cells/`. The admin
pages are on ports 8181, 8182 and 8183.

One server stays the normal way. Cells have a price:

- **People only meet others in their own cell.** Use few, full cells, or "আমার campus" finds nobody at a small university.
- Each cell has its own admin page and report queue, blocked campuses, online count and limits per IP address.
- Everyone signed in before the change from one server to cells must verify once more.

Online, each cell is a server with its own `.env`; every cell and front door
shares the same `EMAIL_HMAC_KEY`:

| Setting | Where | Value |
|---|---|---|
| `CELLS` | each cell | how many cells there are |
| `CELL` | each cell | its number, from 0; never use one twice |
| `CELL_URL` | each cell | its public chat address, such as `wss://c0.example.com` |
| `COOKIE_DOMAIN` | each cell | `example.com`, so the cookie also reaches `c0.example.com` |
| `TRUST_PROXY` | each cell | `1`; only the front door and your TLS proxy may reach its port |
| `FRONT_ADDR` | front door | address to listen on |
| `CELL_ADDRS` | front door | every cell's private address in order, such as `http://10.0.0.1:8080,http://10.0.0.2:8080` |
| `CELL_SOCKETS` | front door | `wss://*.example.com`, the chat addresses the page may use |

With `COOKIE_DOMAIN` every subdomain receives the login cookie, so host nothing
else under that domain. Start the front door with `go run ./cmd/front`. It keeps nothing, so several
copies can run. Without `CELL_URL` and `CELL_SOCKETS` the chats also pass
through the front door, which is fine for a few cells but not for many.

To go from 1 cell to 4, stop the server and divide its database (the old file
is not changed). Later, only multiples work: 4 to 8 or 12, every cell each time.

    go run ./tools/split -db data/meetmate.db -cell 0 -cells 1 -into 4 -out data/cells

## Layout

    cmd/meetmate      the server
    cmd/front         the front door, only with several cells
    tools/start       the one command
    internal/campus   which mail belongs to which campus
    internal/auth     pass keys, sessions, codes, IP limits
    internal/store    the only database code (SQLite behind one interface)
    internal/match    the matcher
    internal/filter   word filter and under-18 detection
    internal/chat     rooms over WebSocket
    internal/web      API and static files
    internal/admin    admin pages, on their own port
    internal/hours    opening hours
    internal/cell     which cell a person belongs to
    internal/front    sends requests to the right cell
    internal/alert    outside alerts for urgent reports
    tools/admin-password  sets the admin password
    tools/loadtest        the load test
    tools/cells           several cells on this computer
    tools/package         one file with everything a Linux server needs
    deploy/               the guide, install script and https settings
    tools/split           divides a database over more cells
    config/           word lists and emergency numbers
    web/              Preact app

Fonts: Anek Bangla, SIL Open Font License (`web/src/fonts/OFL-LICENSE.txt`).
