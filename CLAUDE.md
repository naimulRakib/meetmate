# MeetMate

Anonymous 1-to-1 text chat for verified university students in Bangladesh, 18+.
Motto: "নাম নেই, ক্যাম্পাস আছে।" This repo holds **phases 1 to 3** (2 = safety, 3 = safety gaps and load test). Claude never deploys:
the owner does, with `deploy/GUIDE.md`. Do not start phase 4.

Before adding features, run the existing tests and builds; fix failures and say so first.

## Hard rules
- No accounts, passwords, names or profiles.
- One campus email code on first use, then a cookie. Returning users reach matching in one tap.
- Chat messages live only in server RAM. Never in the database, logs or localStorage.
- Never store or log a raw email address or OTP. Only exception: dev mode prints the OTP in the terminal.
- Runs fully on the owner's computer, and unchanged on one rented Linux server (owner's decision, 2026-12-31).
  No Docker, no other cloud service except the mail provider.
- Design target for later: 10,000 concurrent WebSockets on 2 vCPU / 4 GB RAM.

## Stack
- Go, `github.com/coder/websocket`, SQLite via `modernc.org/sqlite`. File `./data/meetmate.db`, WAL, foreign keys on.
- All database code behind one small Go interface (PostgreSQL later, without touching matcher or chat).
- Preact + Vite + TypeScript, installable PWA, under 100 KB JS gzipped.
- One command starts everything. The Go server also serves the built frontend.
- `.env.example` included. `.env` and `./data` are git-ignored.

## Design: premium, calm
Idea: a student ID card with the name line left blank. That card is the one memorable element.
Home shows it; while waiting a second blank card slides in; on a match the two meet edge to edge,
then open into the chat. Keep everything else quiet.
- Light and dark (owner's request). Follows the phone unless chosen in Settings; `public/theme.js` sets it before the
  first paint. Colours only as CSS variables, defined once for each theme. Dark: bg #0E1614, surface #18221F, ink #E4EBE8,
  green #45B28C, red #F2958C, the same marigold. Text on green or red is `--surface`. Admin pages stay light.
- bg #F7F9F8, surface #FFFFFF, ink #14231F, quiet #55645F, lines #DFE6E3, green #0E7C5A,
  marigold #F2B632 **only** for the card stamp and the online dot. One clear red for errors. No other hues.
- Anek Bangla for Bangla and English, self-hosted woff2, subset. Few sizes. Bangla body >= 17px, line-height 1.6.
- Space and alignment make hierarchy, not boxes. Thin lines before shadows. Radius 12px on controls.
  The card is the only raised object.
- Motion 150-250 ms, only to explain a change. The card meeting is the single special moment, under 700 ms.
  Respect prefers-reduced-motion.
- One line icon set, inline SVG.

**Do NOT use:** purple/blue gradients, glass or blur panels, glowing blobs, emoji as icons, a hero with three
feature cards, pill badges above headings, everything centered, cards inside cards, fake testimonials or
numbers, stock illustrations, sparkle icons, vague marketing lines.

Usability: one main action per screen, in the lower thumb area on phones. Touch targets >= 48px. WCAG AA.
Visible keyboard focus. Screen-reader labels; new messages announced politely. Chat input stays above the
phone keyboard, page never jumps. No blank or frozen state: every wait, error and empty state says what is
happening and what to do next, in plain Bangla. Bangla by default, English toggle. Short, warm, no blame.

## Screens and copy
- Bangla UI says তুমি everywhere, never আপনি.
- **Home:** blank card, motto, one button "Chat শুরু করো", one line "এখানে সবাই ভার্সিটির mail দিয়ে ঢোকে। তুমিও একবার
  যাচাই করো, তারপর শুধু আড্ডা।" (once verified: "এখানে সবাই ভার্সিটির mail দিয়ে ঢুকেছে।")
  Online count only when >= 100.
  Never say "Verified" or "যাচাই" on Home: the visitor may not be verified yet.
  Card campus line: "ক্যাম্পাস: আছে" / "Campus: Real". English motto: "No names. Real campus."
- **Verify** (first time): "তোমার ভার্সিটির mail" then "Code পাঠাও". Unticked checkbox "আমার বয়স ১৮+। Student যাচাইয়ের
  জন্য আমার mail ব্যবহারে সম্মতি দিচ্ছি।" Six-digit code: numeric keypad, paste works, submits when complete.
  Hint "Mail পাওনি? Spam folder দেখো।" Personal-mail error "এটা ভার্সিটির mail না। .ac.bd বা .edu.bd দিয়ে শেষ হয় এমন mail দাও।"
- **Preferences** (optional, remembered on device): "আমার campus", "সব campus", "অন্য campus". Interests:
  পড়াশোনা, ক্যারিয়ার, coding, গান, সিনেমা, বই, খেলা, gaming, ভ্রমণ, খাবার, রাত জাগা আড্ডা, শুধু শুনতে চাই.
  Optional "কথা বলতে চাই" (ছেলে, মেয়ে, যে কেউ) and "আমি" (ছেলে, মেয়ে, বলতে চাই না). Defaults: anyone, not said.
- **Invite:** a quiet text button "বন্ধুকে ডাকো" on Home and Waiting: share menu, or copies the link on plain http.
  Plain address only, no tracking.
- **Waiting:** "একজনকে খুঁজছি" and cancel. After 10 s with a narrower scope: "এখন কেউ নেই। সব campus-এ খুঁজব?"
  Then, 10 s later, with a gender wish: "এখন এমন কেউ নেই। যে কারো সাথে কথা বলবে?"
- **Chat:** header tag `BUET | মেয়ে ✓`. The campus only for the same campus or when both turned on `prefs.show` (default
  off), otherwise "Student" (owner's decision, 2026-12-31). The gender only after a camera check; never department or mail, one line saying what it rests on, and the Safety button. One icebreaker at the start, message
  list, input, Next, typing state, sent state. Partner leaves: "অপরজন চলে গেছে" + "নতুন কাউকে খুঁজি".
- **Settings:** language, preferences, "আমার data মুছুন" with a clear confirmation.
- **Footer:** "এটি কোনো বিশ্ববিদ্যালয়ের official app নয়।"

## Verification
- Lowercase and trim the email. Domain = part after the last "@". Drop everything from the first "+" in the
  local part, for every domain, before the pass key and OTP limits; the code goes to that address. Keep dots.
- Accept `(?:^|\.)([a-z0-9-]+)\.(ac|edu)\.bd$`. Campus id is the registrable part (ugrad.cse.buet.ac.bd -> buet.ac.bd).
- Also accept, with subdomains: northsouth.edu, aiub.edu, ewubd.edu, aust.edu, sust.edu, juniv.edu, iubat.edu, iut-dhaka.edu.
- Compare campuses by full id (bu.ac.bd != bu.edu.bd). `campus.Name` gives the short name for the tag; one not listed shows its
  domain, because two can share the same letters. Preferences and Settings show people their own tag; Verify says it before the mail is sent.
- Unknown campuses saved with status `new`. Refuse status `blocked`.
- OTP: 6 digits from crypto/rand, hashed in RAM, 5 min expiry, 5 attempts, 60 s resend wait, 5 per email per day.
  IP limits loose (a campus may share one IP).
- Pass key = HMAC-SHA256(EMAIL_HMAC_KEY, email). Key from `.env` only.
- Session: 256-bit random token in HttpOnly, Secure, SameSite=Lax cookie, 180 days. Store only its SHA-256.
- Email sender behind an interface: SMTP, and a dev sender for the terminal.

## Database
- campuses(id, domain unique, name, status)
- passes(id, email_hmac unique, campus_id, verified_until, banned_until)
- sessions(token_hash pk, pass_id, expires_at)
- blocks(low_id, high_id, pk both, check low_id < high_id)
- reports(id, reporter_id, reported_id, reason, transcript, status, created_at), partial index on created_at where status = 'open'
- Matcher respects blocks and banned_until.
- `secure_delete` is on and the write-ahead log is emptied at each cleanup: deleted text must leave the disk.
- A database error is "server"/"busy", never "unauthorized": the page treats that as signed out.
- Use new migrations, never edit old ones. The database is backed up before migrating.
- Each block records who made it. "Delete my data" removes sessions and the blocks that pass made.
  The pass key and campus stay 2 more minutes (`DeleteGrace`), so the last chat can still be blocked or reported.
  Blocks made by others against it, its under-18 events, warnings and bans, stay with the key (and campus) for
  1 year and return if the same email verifies again. With none of these it is erased after the 2 minutes. An active ban or open report keeps the pass until it is over
  (reports 90 days at most). Say this in the confirmation and the privacy policy.

## Matcher
- One goroutine owns all matching state; others use channels.
- Waiting users in a per-campus doubly linked list and a global one, map pass id -> node. Join/leave/cancel O(1).
- Gender and gender wish are self-declared. They live on the phone and in server RAM only: never in the
  database, logs, reports or admin pages, nor on the other person's screen without the camera tick. "Not said" meets only those who want anyone.
  Waiting lists are split by gender and wish, so a lopsided crowd starves nobody.
- The camera check is offered only in Settings, never on Preferences.
- Optional camera check (owner's request, `web/src/face/`): blink twice, then a guess of man or woman, compared
  with "আমি". Trained models are served from `/face/` and run only in the browser, loaded on tap. No picture,
  or measurement is ever sent, stored or logged. A match turns on a tick (`prefs.checked`, on the device): one yes/no
  goes with `join`, lives in server RAM, and the other person sees "মেয়ে ✓" in the tag (owner's decision, 2026-12-31).
  No check, no tick. Never in the database, logs, reports or admin pages. Always call it a guess, never "verified". Never use the model's age guess. Needs https or localhost.
- Both users' scopes and gender wishes must agree. "Other campuses" rotates across other campus queues so the own campus
  cannot fill the window and starve them.
- Interests: uint64 bitmask, overlap = popcount(a & b).
- Only people whose scope and campus fit are candidates, so those who never fit hide nobody.
- Check at most 32 longest-waiting candidates. Skip self, blocked pairs, anyone in either user's last 20 partners.
- First 3 s a user with interests needs 1 in common; after that any allowed partner.
  Score = overlap*10 + candidate's waiting seconds.
- Retry waiting users every 2 s using a min-heap of deadlines.
- Never widen a scope without asking.
- A pass is in only one queue or room at a time, across all tabs.

## Chat
- Also: emoji panel, 24 built-in GIFs sent by number (no outside service, no uploads, no voice), replies, six
  reactions, take back, seen, Shift+Enter. A taken-back message leaves both screens but stays in the ring buffer, and a
  report shows it marked. One message can be marked in a report.
- Scams (`config/filter/scam.txt`: money through bKash/Nagad/Rocket, OTP, PIN, prizes, betting) are not delivered;
  `caution.txt` delivers with a warning line. The same text more than 3 times in a row, or a long one in more than 5 chats
  in 10 min, is refused. 5 refused scams or threats in 10 min pause writing for 5 min. Only hashes, only in RAM.
- Rapid fire (owner's request): a Game tab beside GIF, `internal/ask/questions.json` shared by Go and the page. Only a
  number travels (category*100+place, 1 is skip), so add only at the end. Never ask who someone is (name, hall,
  department), nothing sexual, no self-harm, no insult to a belief. Every question can be skipped.
- Share picture (`sharecard.tsx`): only one's own line and the game's question, drawn in the browser, never uploaded.
- Screenshots cannot be blocked by a web page; never promise it. The page covers the chat on computer screenshot
  keys and in the background, and blocks copying and printing.
- Text only, max 1,000 chars. Block links and phone numbers, including Bangla digits. Token-bucket per connection.
- Client message ids, server acks, no duplicates on resend. Show a sent message instantly.
- The page sends from an outbox, in order and just under the server's rate; "rate" means try again later.
- Typing signal at most every 3 s. Ping every 25 s.
- On disconnect hold the room 30 s, reconnect automatically, then end.
- Last 50 messages per room in a RAM ring buffer, freed at the end.
- Next shows a 3 s "ফিরে যাও" undo before the chat really ends.
- Bounded send queue per connection; drop slow clients.
- Check WebSocket Origin. Render messages as text, never HTML.
- SIGTERM: stop new matches, tell users, wait up to 5 min, exit.

## Talk again
- Offered after 3 messages from each side, and while an ended chat can be reported. Stored only when both ask: `pairs(low_id, high_id,
  last_at)`. One who asks alone is never revealed. At most 20 each, erased 90 days after the last chat, or at once by
  "সরাও", a block or "Delete my data".
- The name is made up from the pair's number (`again.tsx`): changing or reordering the words renames everyone.
- Waiting for one person is outside the queue; the other sees it on Home. Never go on to someone else without asking.

## Safety (phase 2)
- A room's last-50 buffer stays 2 more minutes after it ends, then is freed. Written only if a report is sent.
- Safety button in the chat header opens a bottom sheet: "Block করো", "Report করো".
- Block ends the chat at once; the pair never matches again; the other only sees "অপরজন চলে গেছে".
- Reasons: হয়রানি, হুমকি বা বিপদ, অশ্লীল কথা, ১৮-র নিচে, spam বা bot, অন্য কিছু. Note up to 300 characters.
  Before sending: "Report করলে এই chat-এর শেষ ৫০টা message আমাদের team দেখবে।" Then block, thank, offer a new chat.
  Threat: show a 999 call button. After the other leaves: "এই chat report করো" for the 2 minutes.
- Transcript only from the server buffer, sides "Reporter"/"Reported". Only someone who was in the room,
  once. 10 reports per pass per day.
- 3 different passes reporting one pass within 24 h: 24 h suspension, top of the queue. A person decides.
- Filter: NFKC, zero-width removal, repeats, letter-number swaps, Aho-Corasick, whole words; Bangla,
  Banglish, English. Mild arrives hidden ("দেখতে চাপো"), severe is not delivered and the sender is told.
  Lists in `config/filter/*.txt`, reloaded without a restart.
- An exception ("when I was 16") excuses only its own phrase, never the rest of the message.
- Saying you are under 18: not delivered, chat ends; second time holds the pass until review. Record only
  the event. Never log message text, filtered or not.
- Admin steps: warning, 24 h, 7 days, 30 days, permanent. A ban closes connections and waiting in every tab.
  Banned page: reason type, end date, one appeal (500 characters). Never reveal who reported.
- Admin: separate server on ADMIN_ADDR (127.0.0.1:8081), not linked from the app. Argon2id password hash in
  `.env`, no default, login rate limit, HttpOnly SameSite=Strict 12 h cookie, CSRF on every action.
  Queue: threat and under-18, then suspended, then oldest; mark over 12 h. Audit every action with reason.
  Transcripts escaped, never sent outside. Daily totals only, no per-user tracking.
- Cleanup: reports 90 days, expired sessions at once, audit 1 year.
- Rules, privacy and terms (bn, en) are short, match the code, say chats are not end-to-end encrypted and a
  person reads reported ones, and stay marked "DRAFT: needs lawyer review". Questions go in LEGAL_TODO.md.
  Emergency numbers come from `config/emergency.json`.

## Dev mode (MEETMATE_DEV=1)
- Print OTPs in terminal, allow non-Secure cookie over http, allow the LAN address as Origin; print LAN URL at startup.
- Refuse to start in dev mode with an https APP_ORIGIN.
- `TEST_LOGIN=1` (owner's request) shows "Mail ছাড়া ঢোকো (শুধু test)" on Verify: a new pass each time on campus
  `test.invalid`. Dev mode only: the route does not exist otherwise, and production refuses to start with it.
- Without it keep every production rule; refuse to start with no real email sender or no EMAIL_HMAC_KEY.
- Every setting that changes when going online lives in `.env` and is listed in README "Going online".

## Done when
- `go test -race ./...` passes, covering domain parsing, OTP limits, scope agreement, blocks, no user in two rooms,
  no starvation for "other campus".
- Matcher benchmark with 10,000 waiting users.
- Browser test: two users verify, match, message, drop a connection, reconnect, press Next.
- Screenshots of every screen at 360, 390, 1280 px in Bangla and English; fix clipped Bangla, overflow,
  weak contrast and anything on the Do-NOT list.
- README with exact run commands for Windows, macOS, Linux.
- Final report: what passed, failed, and could not be tested.

## Decisions (simplest option, chosen without asking)
- Layout: `web/` frontend; Go code at the root (`cmd/`, `internal/`) in step 2.
- Fonts: the Bengali and Latin woff2 subsets from `@fontsource-variable/anek-bangla`, bundled by Vite.
- Type sizes: 15 (meta), 17 (body), 22 (title), 32 (display).
- Control borders use `--control-line` #75847E (a tint of ink, 3:1 on white). #DFE6E3 is for dividers only.
- Red is #B3261E.
- No router or state library. Text in one `i18n.ts`. Language kept in localStorage.
- Bangla mode shows Bangla digits.
- The card is portrait, so two fit side by side on a 360 px screen.
- Preferences are reached from Settings, so Home keeps its one button.
- Screenshots go to `screenshots/` (git-ignored); `npm run shots` in `web/` makes them.
- One command: `go run ./tools/start`. It writes `.env` (with a fresh key) on first run.
- Settings not in the spec: `LISTEN_ADDR`, `DB_PATH`, `WEB_DIR`, `TRUST_PROXY`.
- Outside dev mode `APP_ORIGIN` must be https.
- Home card stamp says "১৮+"; on Waiting it says "যাচাই".
- Default campus choice is "all". Widening from the Waiting screen lasts for that search only.
- A pass lasts 180 days, like its session.
- The newest tab wins; the older one offers to take over again.
- A recent-partner list lives in RAM, so it resets when the server restarts.
- Dev mode prints the code with the campus domain, never the address.
- IP limits: 600 code requests and 3,000 code checks per address per hour.
- "Online" counts people connected for searching or chatting, not visitors on Home.
- Links are matched by scheme, `www.` or a common ending; phone numbers by a Bangladeshi mobile
  pattern, 11+ digits, or `+` and 8+ digits.
- Screens are plain state, so the browser's back button leaves the app.
- A decision closes only the report the admin opened; the page lists the others. A warning lifts no ban.
  A ban replaces an automatic suspension and never shortens an earlier ban. Dismissing (or warning on) the
  last open report lifts an automatic 3-reporter suspension, never an under-18 hold.
- An under-18 hold ends only by "End the under-18 hold", an accepted appeal of it, or becomes permanent on
  the system's report, which stays open (and is never cleaned up) while the hold is undecided.
- After 90 days appeal text is blanked but the row stays, so one ban never gets two appeals.
- Warnings, events and finished bans are kept 1 year, database backups 30 days.
- Emergency numbers are built into the page, so a change needs a restart (which rebuilds).
- The safety and legal pages open from a shield button on Home, and from Settings and Verify.
- Admin is off until a password is set. Admin logins and failed logins are audited.
- Admin login limit: 5 per address and 20 in total per 15 minutes. Admin sessions live in RAM.

## Phase 3
- 30-day backups and 90-day appeal text stay; the privacy policy states both, including that deleted data can
  remain in backups for up to 30 days.
- The admin page updates within 10 s (server-sent events), counts open reports in the tab title, says when it
  has lost the server, and for threat and under-18 reports plays a sound and shows a notification if allowed.
- Outside alerts go through `alert.Notifier`, which takes no arguments: an alert can only say that an urgent
  report is waiting. Never add message text or user details.
- `OPEN_HOURS` + `OPEN_TIMEZONE` (default Asia/Dhaka), off by default. Closed: Home says when it opens, the
  server refuses matching; at closing no new matches, chats are warned and end after 10 minutes. Verify,
  Settings, reports and appeals keep working.
- `OPERATOR_NAME` and `CONTACT_EMAIL` show in footers and legal pages; required outside dev mode. Never invent them.
- pprof only in dev mode and only on 127.0.0.1. The load test uses its own temporary database, never
  `./data/meetmate.db`, and there is no login bypass in the server.

## Cells (owner's request: 1,000,000 at the same time)
- One server is the default and must keep working unchanged. More capacity = more cells: complete servers of about
  10,000 people, each with its own database, matcher and chats. No Redis, no shared database, no traffic between cells.
- The cell follows from the pass key (`internal/cell`), never from a choice: the same mail always reaches the same cell,
  so a ban, block or report cannot be escaped. A cell refuses a mail of another cell.
- People meet only inside their cell. Say so; use few, full cells.
- The front door (`cmd/front`) has no database and logs nothing about people. The session cookie starts with the cell tag.
- Cells grow only by multiples, with `tools/split`; it never changes the old file.
- Never claim 1,000,000 is proven. It needs about 100 rented servers and a real test on them.

## Going online (`deploy/`)
- `tools/package` builds one file for Linux; `install.sh` sets up or updates one Ubuntu server: systemd, Caddy for https,
  firewall. Settings only in `/opt/meetmate/.env`, written on the server, never in the package.
- `DAILY_BACKUP=1` copies the database next to it once a day; Cleanup removes copies after 30 days. The guide's copy on
  the owner's computer must follow the same 30 days.
- No visitor addresses in any log, including Caddy's. No swap and no crash dumps for the server: chats live in memory.
