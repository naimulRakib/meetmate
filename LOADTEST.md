# Load test

What this computer proved about 10,000 people at once, and what it could not.

**Computer:** Apple M4 (10 cores), 16 GB, macOS 15.5, on battery. The server was held to `GOMAXPROCS=2` and
`GOMEMLIMIT=2500MiB` to resemble 2 vCPU / 4 GB. The simulated users ran on the same computer, over loopback, against a temporary
database.

    go run ./tools/loadtest -short                                            # 1,000 users, 2 minutes
    go run ./tools/loadtest -full                                             # every stage, over 2 hours
    go run ./tools/loadtest -users 10000 -hold 10m -drop 3000 -slow 500       # the 10,000 stage below
    go run ./tools/loadtest -users 5000 -hold 3m -sigterm                     # stopping the server
    go run ./tools/loadtest -verify 500                                       # 500 people verifying in a minute

Everyone chats, sending about one message every 8 seconds, presses Next after about 2 minutes, and 1 in 100 chats is reported.
60% choose all campuses, 25% their own, 15% others. Nobody chooses a gender.

## Targets

| Target | Limit |
|---|---|
| Delay the server adds to a message, 95% of messages | under 50 ms |
| Time to a match for "সব campus" | median under 2 s, 95% under 8 s |
| Memory | under 2.5 GB, no steady growth |
| Messages lost, repeated or sent to the wrong room | 0, except in chats that really ended |
| People in two rooms | 0 |

The delay is only what the server adds on this computer. It is **not** what a user on a phone will feel.

## Results

30-minute stages, 30 December 2026, before the QA fixes:

| Users | Delay 95% / 99% | Match median / 95% ("সব campus") | Messages | Lost | Peak memory | Result |
|---|---|---|---|---|---|---|
| 1,000 | 0.6 / 1.2 ms | 1 ms / 2.0 s | 198,963 | 0 | 104 MiB | met |
| 5,000 | 1.0 / 4.4 ms | 1 ms / 0.3 s | 1,007,594 | 0 | 422 MiB | met |
| 10,000, 3,000 dropped, 500 slow | 4.4 / 8.3 ms | 1 ms / 0.2 s | 1,996,413 | **12** | 830 MiB | **failed**, see below |
| 12,000 | 5.5 / 9.6 ms | 1 ms / 0.1 s | 2,434,084 | 0 | 981 MiB | met |

After the QA fixes, which changed the matcher and the database settings:

| Users | Held | Delay 95% / 99% | Match median / 95% | Messages | Lost | Peak memory | Result |
|---|---|---|---|---|---|---|---|
| 10,000, 3,000 dropped, 500 slow | 10 min | 4.5 / 8.4 ms | 1 ms / 0.15 s | 669,398 | 0 | 825 MiB | met |
| 12,000 | 5 min | 4.5 / 9.1 ms | 1 ms / 0.1 s | 416,008 | 0 | 959 MiB | met |
| 5,000, then SIGTERM | 3 min | 1.0 / 4.3 ms | 1 ms / 0.24 s | 137,222 | **1** | 406 MiB | **failed**, see below |

The finished version, with the gender lists and the 2-minute deletion rule (still with nobody choosing a gender):

| Users | Held | Delay 95% / 99% | Match median / 95% | Messages | Lost | Peak memory | Result |
|---|---|---|---|---|---|---|---|
| 5,000, then SIGTERM | 3 min | 1.6 / 4.7 ms | 1 ms / 0.24 s | 136,426 | 0 | 405 MiB | met |
| 10,000, 3,000 dropped, 500 slow | 10 min | 4.8 / 8.7 ms | 1 ms / 0.15 s | 669,839 | 0 | 818 MiB | met |

With the new chat features, 31 December 2026. The simulated people also sent "seen" for every message, reacted to 1 in 5 and sent
a GIF 1 time in 10:

| Users | Held | Delay 95% / 99% | Match median / 95% | Messages | Lost | Peak memory | Result |
|---|---|---|---|---|---|---|---|
| 10,000, 3,000 dropped, 500 slow | 4 min | 4.0 / 8.1 ms | 1 ms / 0.13 s | 272,151 | 0 | 945 MiB | **failed**: the spam guard kept 123 MiB after everyone left |
| the same, after making the guard smaller | 4 min | 4.6 / 8.4 ms | 1 ms / 0.13 s | 271,846 | 0 | 926 MiB | met |

Memory was still rising slowly when the 4 minutes ended, so a longer run is needed to see where it levels off.

## Several cells at once

Three cells (see README, "For very many people") on this one computer, 31 December 2026, each with its own server, database and
8,000 people, all at the same time for 2 minutes:

| Cell | Delay 95% / 99% | Match median / 95% | Messages | Lost | Peak memory | Result |
|---|---|---|---|---|---|---|
| 1 | 4.0 / 7.3 ms | 0.4 ms / 0.14 s | 111,042 | 0 | 600 MiB | met |
| 2 | 4.1 / 7.3 ms | 0.4 ms / 0.13 s | 110,896 | 0 | 614 MiB | met |
| 3 | 4.0 / 7.4 ms | 0.3 ms / 0.14 s | 111,204 | 0 | 614 MiB | met |

Together: **24,000 people connected at once, 333,142 messages, none lost**, and no cell slowed the others down. The simulated people
connected straight to their cells, as `CELL_URL` arranges online. One
message was refused because it arrived just as its chat ended.

The front door alone, on all 10 cores with 200 requests at a time (`ab`, 60,000 each): 86,000 page loads and 24,000 session checks a
second, 0 failed, 95% within 5 and 17 ms, 35 MiB. All session checks were for one person, so one cell answered them.

    go run ./tools/loadtest -users 8000 -hold 2m -port 8490 -local-ports 19000 -out loadtest-results/a
    go run ./tools/loadtest -users 8000 -hold 2m -port 8590 -local-ports 29000 -out loadtest-results/b     # at the same time
    go run ./tools/loadtest -users 8000 -hold 2m -port 8690 -local-ports 39000 -out loadtest-results/c

## What 1,000,000 users means

The program can now be spread over up to 1,024 cells, and cells share nothing, so capacity should grow with their number. At 10,000
people each, **a million at the same time needs about 100 servers** of 2 vCPU / 4 GB, and some spare. That is a calculation. The
most ever connected in a test is 24,000, on one laptop. Do not advertise a million before a test on real servers.

Not tested: a wave of a million sign-ins, real networks and phones, one server failing among many, and sending codes to
a million mail addresses (the mail provider's limit will probably come first).

If 1% of a million *registered* people are online together, that is 10,000, and one server is enough.

## More about the single-server results

**Highest proven on one server: 12,000 people** for 30 minutes before the fixes and 5 minutes after them. The finished version was measured up to
10,000. An earlier try at this last run was thrown away because the laptop went to sleep.

Nobody was in two rooms, and nothing was repeated or misrouted, in any stage.

- **3,000 dropped at once:** all were connected again in 1.8 to 9.0 seconds. 2,876 of 2,932 who were chatting got the same chat back.
- **500 clients that barely read:** the server dropped them instead of storing more for them. Messages to those clients did not
  arrive (26,235 in the 30-minute stage); they are counted separately from lost ones.
- **500 verifications in a minute:** all succeeded. Asking for a code took 1.8 ms and using it 3.3 ms, for 95% of them.
- **SIGTERM with 5,000 connected:** all 5,000 were told, no new match was made, the server exited after its 5 minutes, and the
  database check was clean.

## The two failures

**12 messages at 10,000 users.** The server had accepted all 12, but each receiver was offline from before the message until the
chat ended. No server could have delivered them. The tool counted them as lost because it only looked at how long after the message
the chat ended. Now a message is excused only if one single absence of its receiver began within 2 seconds of the message and
outlasted the chat. If the receiver came back even once, it still counts as lost. `users_test.go` covers this. The 30-minute stage was
not repeated after the change; the 10-minute one was, and lost none.

**1 message at SIGTERM.** It was sent as the server closed after its 5 minutes, and was never confirmed. The tool marked a chat as
ended only when a user left it, not when the server stopped. Now it does both, with the same 2-second rule.

No target was lowered, and no speed problem was found that needed a fix.

## Matcher cost, before and after

| Benchmark, 10,000 waiting | Before QA | With the starvation fix | With gender lists |
|---|---|---|---|
| Join and match | 0.8 µs | 1.5 µs | 1.8 µs |
| Search and find nobody | 0.4 µs | 1.0 µs | 1.3 µs |
| Everyone tries again (every 2 s) | 4.2 ms | 10.5 ms | 13.6 ms |

It costs more and is still under 1% of one core here.

## What this does not prove

- Real networks, phones, mobile data, Cloudflare or any other proxy, TLS, and real mail delivery.
- A rented server. An M4 core is much faster than a typical vCPU, so 2 of them are not 2 vCPU. Test again on the real machine.
- `GOMEMLIMIT` is a goal for Go, not a hard limit like a 4 GB machine.
- Many days without a restart. The longest stage was 30 minutes.
- Uneven gender wishes with real people. With nine men looking for women for every woman, most men will wait however fast the
  server is. Only the search speed was measured.
