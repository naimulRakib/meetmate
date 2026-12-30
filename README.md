# MeetMate

Anonymous 1-to-1 text chat for verified university students in Bangladesh, 18+.
নাম নেই, ক্যাম্পাস আছে। This is not an official app of any university.

## You need

- [Go](https://go.dev/dl/) 1.26 or newer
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
    npm run e2e      # two users: verify, match, chat, drop, reconnect, Next
    npm run shots    # every screen at 360, 390, 1280 px in both languages

Screenshots go to `screenshots/app/`.

## Going online later

Not built or tried yet. These are the settings that change, all in `.env`:

| Setting | On your computer | Online |
|---|---|---|
| `MEETMATE_DEV` | `1` | remove it |
| `EMAIL_HMAC_KEY` | made for you | a new secret of 32+ characters; back it up, never change it |
| `APP_ORIGIN` | not needed | `https://your-domain` |
| `LISTEN_ADDR` | `:8080` | `127.0.0.1:8080` behind a reverse proxy |
| `TRUST_PROXY` | not set | `1`, only behind your own proxy |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM` | not set | your mail provider (465 = TLS, otherwise STARTTLS) |
| `DB_PATH` | `./data/meetmate.db` | somewhere that is backed up |

Without `MEETMATE_DEV=1` the server refuses to start unless there is a key, a mail
sender and an `https` origin. It speaks plain HTTP, so a reverse proxy must add
TLS and pass WebSocket upgrades for `/ws`. Raise the open-file limit
(`ulimit -n`) well above the expected number of connections.

## Layout

    cmd/meetmate      the server
    tools/start       the one command
    internal/campus   which mail belongs to which campus
    internal/auth     pass keys, sessions, codes, IP limits
    internal/store    the only database code (SQLite behind one interface)
    internal/match    the matcher
    internal/chat     rooms over WebSocket
    internal/web      API and static files
    web/              Preact app

Fonts: Anek Bangla, SIL Open Font License (`web/src/fonts/OFL-LICENSE.txt`).
