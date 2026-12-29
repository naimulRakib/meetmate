# Phase 1 plan

Rules are in [CLAUDE.md](CLAUDE.md).

## Step 1: design (stop for OK after this)
1. Tokens, fonts, icons, card.
2. Home, Waiting, Chat with fake data, Bangla and English.
3. Screenshots at 360, 390, 1280; review and fix.

## Step 2: build (after OK)
1. Config, `.env`, store interface, SQLite schema.
2. Domain parsing, OTP, sessions, email senders, with tests.
3. Matcher, with tests and a 10,000-user benchmark.
4. WebSocket rooms: acks, filters, limits, reconnect, shutdown.
5. Verify, Preferences, Settings screens; connect everything; PWA.
6. Browser test, screenshots of every screen, README, report.
