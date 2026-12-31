package store

// Migrations run in order, each once; PRAGMA user_version counts them. Never
// edit one that has shipped: add a new one.
var migrations = []string{schema1, schema2, schema3, schema4, schema5}

// erasedSince is the version from which deletions overwrite their data.
const erasedSince = 4

// Phase 1.
const schema1 = `
CREATE TABLE IF NOT EXISTS campuses (
  id     INTEGER PRIMARY KEY,
  domain TEXT NOT NULL UNIQUE,
  name   TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'new'
);
CREATE TABLE IF NOT EXISTS passes (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  email_hmac     BLOB NOT NULL UNIQUE,
  campus_id      INTEGER NOT NULL REFERENCES campuses(id),
  verified_until INTEGER,
  banned_until   INTEGER
);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash BLOB PRIMARY KEY,
  pass_id    INTEGER NOT NULL REFERENCES passes(id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_pass ON sessions(pass_id);
CREATE TABLE IF NOT EXISTS blocks (
  low_id  INTEGER NOT NULL REFERENCES passes(id) ON DELETE CASCADE,
  high_id INTEGER NOT NULL REFERENCES passes(id) ON DELETE CASCADE,
  PRIMARY KEY (low_id, high_id),
  CHECK (low_id < high_id)
);
CREATE INDEX IF NOT EXISTS blocks_high ON blocks(high_id);
CREATE TABLE IF NOT EXISTS reports (
  id          INTEGER PRIMARY KEY,
  reporter_id INTEGER REFERENCES passes(id) ON DELETE SET NULL,
  reported_id INTEGER REFERENCES passes(id) ON DELETE SET NULL,
  reason      TEXT NOT NULL,
  transcript  TEXT NOT NULL DEFAULT '',
  status      TEXT NOT NULL DEFAULT 'open',
  created_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS reports_open ON reports(created_at) WHERE status = 'open';
`

// Phase 2: safety.
const schema2 = `
ALTER TABLE reports ADD COLUMN note TEXT NOT NULL DEFAULT '';
ALTER TABLE reports ADD COLUMN room_id TEXT NOT NULL DEFAULT '';
ALTER TABLE reports ADD COLUMN urgent INTEGER NOT NULL DEFAULT 0;
ALTER TABLE reports ADD COLUMN resolved_at INTEGER;
CREATE UNIQUE INDEX reports_once ON reports(reporter_id, room_id) WHERE room_id <> '';
CREATE INDEX reports_queue ON reports(urgent, created_at) WHERE status = 'open';
CREATE INDEX reports_reported ON reports(reported_id, created_at);
CREATE INDEX reports_reporter ON reports(reporter_id, created_at);
CREATE INDEX reports_age ON reports(created_at);

-- Every restriction is a ban row: an admin's ('ban'), three reports ('auto'),
-- or two under-18 statements ('hold'). passes.banned_until is what is enforced.
CREATE TABLE bans (
  id         INTEGER PRIMARY KEY,
  pass_id    INTEGER NOT NULL REFERENCES passes(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL,
  reason     TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  ends_at    INTEGER NOT NULL,
  lifted_at  INTEGER
);
CREATE INDEX bans_pass ON bans(pass_id, ends_at);

CREATE TABLE appeals (
  id          INTEGER PRIMARY KEY,
  ban_id      INTEGER NOT NULL UNIQUE REFERENCES bans(id) ON DELETE CASCADE,
  text        TEXT NOT NULL,
  status      TEXT NOT NULL DEFAULT 'open',
  created_at  INTEGER NOT NULL,
  resolved_at INTEGER
);
CREATE INDEX appeals_open ON appeals(created_at) WHERE status = 'open';

CREATE TABLE warnings (
  id         INTEGER PRIMARY KEY,
  pass_id    INTEGER NOT NULL REFERENCES passes(id) ON DELETE CASCADE,
  reason     TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  seen_at    INTEGER
);
CREATE INDEX warnings_pass ON warnings(pass_id);

-- Only that something happened, never what was said.
CREATE TABLE events (
  id         INTEGER PRIMARY KEY,
  pass_id    INTEGER NOT NULL REFERENCES passes(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE INDEX events_pass ON events(pass_id, kind);

CREATE TABLE audit (
  id         INTEGER PRIMARY KEY,
  action     TEXT NOT NULL,
  target     TEXT NOT NULL,
  reason     TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE INDEX audit_age ON audit(created_at);

-- Daily totals with no person attached.
CREATE TABLE stats (
  day   TEXT NOT NULL,
  name  TEXT NOT NULL,
  value INTEGER NOT NULL,
  PRIMARY KEY (day, name)
);
`

// Phase 3: who made each block, and what is remembered of a deleted pass.
// Older blocks cannot be attributed, so they count as made by both: nobody
// sheds one by deleting.
const schema3 = `
ALTER TABLE blocks ADD COLUMN by_low INTEGER NOT NULL DEFAULT 1;
ALTER TABLE blocks ADD COLUMN by_high INTEGER NOT NULL DEFAULT 1;
ALTER TABLE passes ADD COLUMN kept_until INTEGER;
`

// No new columns: reaching version 4 makes migrate rebuild the file once, which
// erases what earlier versions deleted.
const schema4 = `SELECT 1;`

// Two people who both asked to talk again. The id is random: the page turns it
// into a made-up name that both see. A block ends it for good.
const schema5 = `
CREATE TABLE pairs (
  id      INTEGER PRIMARY KEY,
  low_id  INTEGER NOT NULL REFERENCES passes(id) ON DELETE CASCADE,
  high_id INTEGER NOT NULL REFERENCES passes(id) ON DELETE CASCADE,
  last_at INTEGER NOT NULL,
  UNIQUE (low_id, high_id),
  CHECK (low_id < high_id)
);
CREATE INDEX pairs_high ON pairs(high_id);
CREATE TRIGGER pairs_blocked AFTER INSERT ON blocks BEGIN
  DELETE FROM pairs WHERE low_id = new.low_id AND high_id = new.high_id;
END;
`
