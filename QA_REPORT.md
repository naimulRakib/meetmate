# MeetMate QA report

Tested 30 December 2026 on one computer (Apple M4, 16 GB, macOS 15.5) with temporary databases.
`./data/meetmate.db` was never opened. The list below was finished before any fix was started.

Severity: **High** breaks a safety, privacy or delivery promise. **Medium** hurts normal use.
**Low** is listed and left.

## Problems

| ID | Severity | Problem | Status |
|---|---|---|---|
| H1 | High | Ordinary words switch off the under-18 filter | open |
| H2 | High | Two people who should match can wait for ever | open |
| H3 | High | Messages written while offline are lost | open |
| H4 | High | Text of deleted reports can still be read in the database file | open |
| H5 | High | Deleting your data straight after abuse avoids the block, report and under-18 count | needs the owner's decision |
| H6 | High | Go 1.26.1 has known security holes that this code reaches | open |
| M1 | Medium | A database error looks like being signed out | open |
| M2 | Medium | An unknown error code crashes the Verify screen | open |
| M3 | Medium | On small screens or at 200% zoom the main Home button is off screen | open |
| M4 | Medium | A new message pulls you away from older ones you are reading | open |
| M5 | Medium | Dev mode starts even with a public https address | open |
| M6 | Medium | With `TRUST_PROXY=1`, admin buttons fail over a local tunnel | open |
| M7 | Medium | If both press Next, one of them is told the other left | open |
| M8 | Medium | The key of someone who never returns is kept without limit | needs the owner's decision |
| L1 | Low | A message made only of invisible characters arrives blank | open |
| L2 | Low | The public server has no time limit for reading a request body | open |
| L3 | Low | People of a blocked campus cannot delete their data in the app | open |
| L4 | Low | Text such as "am.in" is refused as a link | open |
| L5 | Low | After a server restart an open chat ends as "অপরজন চলে গেছে" | open |
| L6 | Low | The page cache keeps files of old versions | open |
| L7 | Low | Marking a warning as read, or "check again", fails silently when offline | open |
| L8 | Low | `npm audit`: 6 problems (2 high) in build tools only; 0 in what users receive | open |

### H1 Under-18 filter
Steps: send "im 16, looking for friends". Expected: not delivered, chat ends. Got: delivered.
Also delivered: "I'm 16. when are you free?", "i am 15 years old and i was bored", "amar boyos 16, dhaka theke",
"ami 16 bochor, ctg theke bolchi", "আমার বয়স ১৬, ঢাকা থেকে বলছি", "আমি ১৫ বছর, তোমার আগে কেউ নেই", "im sixteen for real".
Cause: a word such as "for", "when" or "থেকে" anywhere in the message cancels the match.

### H2 Matching
Steps: 40 people of one campus wait for "other campuses"; two more of that campus choose "all campuses".
Expected: those two match. Got: not matched after 10 simulated minutes.
Cause: the 40 can never match them, but fill all 32 places the search looks at.

### H3 Offline messages
Steps: lose the connection, write 15 messages, reconnect. Expected: 15 arrive. Got: 8 arrive, 7 disappear, and the text of
only one is given back. Cause: all are sent at once and the server's rate limit refuses the rest.

### H4 Deleted reports
Steps: make a report, run the 90-day cleanup, search the database file for the message. Got: transcript and note still there.
Cause: SQLite leaves deleted rows in free pages unless `secure_delete` is on.

### H5 Delete straight after abuse
Steps: B abuses A and deletes their data; A then blocks or reports. Got: the block list stays empty and the report points to
nobody. In the same way, one under-18 statement is forgotten, so the second never leads to a hold.
A fix means keeping something for longer after "Delete my data", which changes a privacy rule.

### H6 Go version
`govulncheck ./...` finds 37 standard library problems reachable from this code. The last ones are fixed in Go 1.26.12.

### M1 Database errors
Steps: make the sessions table unreadable. `/api/me` answers `{"verified":false}`, joining answers `unauthorized`, and the page says
"signed out"; Settings would say "deleted".

### M2 Unknown error
Steps: open the page on an address the server does not list and ask for a code. "Cannot read properties of undefined (reading 'replace')".

### M3 Small screens
320x568, and 1280x800 at 200% zoom: "Chat শুরু করো" needs scrolling. Nothing is clipped or overflows.

### M8 Unused passes
A pass whose 180 days are over stays in the database until its owner deletes it. The privacy policy gives no end date.

## What passed

| Check | Evidence |
|---|---|
| `go vet`, `go test -race ./...`, web build | all pass; 26.4 kB of JavaScript gzipped |
| Browser tests in Chrome, Firefox and WebKit | 16 of 16 and 10 of 10 in each |
| Screens at 320, 360, 390, 768 and 1280 px, Bangla and English | only M3; no clipped Bangla, overflow or weak contrast; no আপনি in the code |
| Security script | 47 of 51: origins, forged and expired sessions, other people's rooms, replayed and broken frames, code guessing, resend abuse, admin login, CSRF, path traversal, logs. The 4 others are in the table above |
| Refuses to start without a key, mail sender, https address or operator, and with pprof outside dev mode | exit code 1 each |
| Mail server down | clear error, address not logged, may retry at once |
| Database locked, disk full | chats go on, the report fails cleanly and works afterwards |
| Slow 3G | usable in 4.4 s with a busy label |
| 500 messages, processor slowed 4 times | 16.6 ms a frame on average, 19 ms at worst |
| 100 chats in a row | browser memory 2.5 to 3.0 MB |
| Keyboard, reduced motion, page language | every stop named, nothing moves, language set |
| 10,000 simulated users | see [LOADTEST.md](LOADTEST.md) |

## Not tested
Real phones, real screen readers, a real mail server, real networks, a sleeping laptop, and attacks from many addresses at once.
Clock changes and opening hours over midnight are covered by unit tests only.
