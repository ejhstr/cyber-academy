// Package store owns the SQLite database: schema, settings and backups.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

const schema = `
CREATE TABLE IF NOT EXISTS settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- Unified vulnerability table: one row per CVE (or GHSA without CVE).
CREATE TABLE IF NOT EXISTS vulns (
  id          TEXT PRIMARY KEY,
  source      TEXT NOT NULL,          -- nvd | ghsa
  title       TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  published   TEXT NOT NULL DEFAULT '',
  modified    TEXT NOT NULL DEFAULT '',
  score       REAL,
  severity    TEXT NOT NULL DEFAULT '',
  vector      TEXT NOT NULL DEFAULT '',
  cwes        TEXT NOT NULL DEFAULT '[]', -- JSON array of ints
  products    TEXT NOT NULL DEFAULT '[]', -- JSON array of "vendor product"
  refs        TEXT NOT NULL DEFAULT '[]', -- JSON array of {url,tags}
  patch       INTEGER NOT NULL DEFAULT 0,
  status      TEXT NOT NULL DEFAULT ''    -- NVD vulnStatus
);
CREATE INDEX IF NOT EXISTS vulns_published ON vulns(published);
CREATE INDEX IF NOT EXISTS vulns_score ON vulns(score);

CREATE TABLE IF NOT EXISTS kev (
  cve        TEXT PRIMARY KEY,
  vendor     TEXT, product TEXT, name TEXT,
  date_added TEXT, due TEXT, ransomware TEXT,
  action     TEXT, notes TEXT, description TEXT
);

CREATE TABLE IF NOT EXISTS ghsa (
  id       TEXT PRIMARY KEY,
  cve      TEXT,
  json     TEXT NOT NULL,
  updated  TEXT
);
CREATE INDEX IF NOT EXISTS ghsa_cve ON ghsa(cve);

CREATE TABLE IF NOT EXISTS exploits (
  edb_id    INTEGER NOT NULL,
  cve       TEXT NOT NULL,
  title     TEXT, published TEXT, type TEXT, platform TEXT, verified INTEGER,
  PRIMARY KEY (edb_id, cve)
);
CREATE INDEX IF NOT EXISTS exploits_cve ON exploits(cve);

CREATE TABLE IF NOT EXISTS feed_state (
  source   TEXT PRIMARY KEY,
  last_run TEXT, last_ok TEXT, cursor TEXT,
  error    TEXT, items INTEGER
);

-- Lab runtime state (flags are regenerated on every reset).
CREATE TABLE IF NOT EXISTS lab_state (
  lab_id        TEXT PRIMARY KEY,
  status        TEXT NOT NULL DEFAULT 'stopped',
  flags         TEXT NOT NULL DEFAULT '{}', -- JSON {flag_id: value}
  started_at    TEXT, last_activity TEXT,
  resets        INTEGER NOT NULL DEFAULT 0,
  hints_unlocked INTEGER NOT NULL DEFAULT 0
);

-- Every point gained or lost is a ledger row; totals are sums.
CREATE TABLE IF NOT EXISTS points (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  at     TEXT NOT NULL,
  lab_id TEXT NOT NULL,
  kind   TEXT NOT NULL, -- flag | question | finding | hint | reset; *_sol = found after surrendering (0 pts)
  ref    TEXT NOT NULL,
  delta  INTEGER NOT NULL,
  area   TEXT NOT NULL DEFAULT ''
);

-- Exam reports written by the user, checked against the lab's expected findings.
CREATE TABLE IF NOT EXISTS reports (
  lab_id  TEXT PRIMARY KEY,
  text    TEXT NOT NULL DEFAULT '',
  updated TEXT NOT NULL
);

-- Placement test: one row per answered question of the current session.
CREATE TABLE IF NOT EXISTS placement_answers (
  session TEXT NOT NULL,
  qid     TEXT NOT NULL,
  area    TEXT NOT NULL,
  tier    INTEGER NOT NULL,
  correct INTEGER NOT NULL,
  at      TEXT NOT NULL,
  PRIMARY KEY (session, qid)
);

-- Certification prep: one row per practice session or exam simulation. Items keep the
-- question order and each question's option permutation, so a resumed attempt shows the
-- options exactly as before. Answers are stored as ORIGINAL option indices.
CREATE TABLE IF NOT EXISTS exam_attempts (
  id        TEXT PRIMARY KEY,
  exam      TEXT NOT NULL,
  mode      TEXT NOT NULL,               -- practice | sim
  domain    TEXT NOT NULL DEFAULT '',    -- practice filter ('' = mixed)
  status    TEXT NOT NULL DEFAULT 'active', -- active | done | abandoned
  started   TEXT NOT NULL,
  deadline  TEXT NOT NULL DEFAULT '',    -- sim only: the clock never stops (unless the exam is pausable)
  finished  TEXT NOT NULL DEFAULT '',
  items     TEXT NOT NULL,               -- JSON [{q, p:[perm]}]
  answers   TEXT NOT NULL DEFAULT '{}',  -- JSON {qid: [original indices]}
  flags     TEXT NOT NULL DEFAULT '{}',  -- JSON {qid: true} marked for review
  score     INTEGER NOT NULL DEFAULT 0,
  total     INTEGER NOT NULL DEFAULT 0,
  by_domain TEXT NOT NULL DEFAULT '{}',  -- JSON {domain: [right, total]}
  texts     TEXT NOT NULL DEFAULT '{}',  -- JSON {qid: "typed answer"} (practical exams)
  left_sec  INTEGER NOT NULL DEFAULT 0,  -- seconds left while a pausable simulation is paused
  paused    INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS exam_attempts_exam ON exam_attempts(exam, mode, status);

-- Per-question history across attempts: drives "unseen first" and
-- "wrong answers come back until you get them right".
CREATE TABLE IF NOT EXISTS exam_seen (
  exam    TEXT NOT NULL,
  qid     TEXT NOT NULL,
  seen    INTEGER NOT NULL DEFAULT 0,
  correct INTEGER NOT NULL DEFAULT 0,
  last_ok INTEGER NOT NULL DEFAULT 0,
  last_at TEXT NOT NULL,
  PRIMARY KEY (exam, qid)
);

CREATE TABLE IF NOT EXISTS activity (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  at     TEXT NOT NULL,
  kind   TEXT NOT NULL,
  lab_id TEXT NOT NULL DEFAULT '',
  detail TEXT NOT NULL DEFAULT ''
);
`

type Store struct {
	DB       *sql.DB
	dataDir  string
	backupMu sync.Mutex
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dataDir, dbName)
	db, err := open(path, "_journal_mode=WAL&_busy_timeout=10000&_foreign_keys=on&_synchronous=NORMAL")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	_ = os.Chmod(path, 0o600) // older versions left it readable, and relied on the folder
	// additive migrations for databases created by older versions
	for _, m := range []string{
		`ALTER TABLE lab_state ADD COLUMN run_since TEXT`,                          // when the lab was last started (exam clock)
		`ALTER TABLE lab_state ADD COLUMN elapsed INTEGER NOT NULL DEFAULT 0`,      // running seconds accumulated before run_since
		`ALTER TABLE lab_state ADD COLUMN surrendered TEXT`,                        // when the user gave up (solution revealed)
		`ALTER TABLE exam_attempts ADD COLUMN texts TEXT NOT NULL DEFAULT '{}'`,    // typed answers (practical exams)
		`ALTER TABLE exam_attempts ADD COLUMN left_sec INTEGER NOT NULL DEFAULT 0`, // clock of a paused simulation
		`ALTER TABLE exam_attempts ADD COLUMN paused INTEGER NOT NULL DEFAULT 0`,
		// every scored item counts once (older versions forgot findings: drop duplicates first)
		`DROP INDEX IF EXISTS points_once`,
		`DELETE FROM points WHERE kind <> 'reset' AND id NOT IN (SELECT MIN(id) FROM points WHERE kind <> 'reset' GROUP BY lab_id, kind, ref)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS points_once_v2 ON points(lab_id, kind, ref) WHERE kind <> 'reset'`,
	} {
		if _, err := db.Exec(m); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return nil, fmt.Errorf("migrate: %w", err)
		}
	}
	return &Store{DB: db, dataDir: dataDir}, nil
}

const dbName = "academy.db"

// open opens a database file. In its address a ? or a % of the path would mean something else.
func open(path, options string) (*sql.DB, error) {
	return sql.Open("sqlite3", "file:"+(&url.URL{Path: path}).EscapedPath()+"?"+options)
}

// Close writes the log of the last changes (academy.db-wal) into the database and removes it.
func (s *Store) Close() error { return s.DB.Close() }

func Now() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Store) Setting(key, def string) string {
	var v string
	if err := s.DB.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v); err != nil {
		return def
	}
	return v
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.DB.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func (s *Store) Log(kind, labID, detail string) {
	_, _ = s.DB.Exec(`INSERT INTO activity(at,kind,lab_id,detail) VALUES(?,?,?,?)`, Now(), kind, labID, detail)
}

func (s *Store) BackupDir() string { return filepath.Join(s.dataDir, "backups") }

// newsTables hold the vulnerability feeds: they are large (tens of MB) and re-downloaded
// automatically, so backups leave them out and keep only the user's own data.
var newsTables = []string{"vulns", "kev", "ghsa", "exploits", "feed_state"}

// Backup writes a consistent copy of the user's data (progress, reports, settings) and keeps
// the newest `keep` files. The previous backup of the same day is replaced only on success.
func (s *Store) Backup(keep int) (string, error) {
	s.backupMu.Lock()
	defer s.backupMu.Unlock()
	dir := s.BackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := filepath.Join(dir, "academy-"+time.Now().Format("20060102")+".db")
	tmp := name + ".tmp"
	_ = os.Remove(tmp)
	if _, err := s.DB.Exec(`VACUUM INTO ?`, tmp); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := stripNews(tmp); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, name); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	entries, _ := os.ReadDir(dir)
	var files []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "academy-") && strings.HasSuffix(e.Name(), ".db") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	for len(files) > keep {
		_ = os.Remove(filepath.Join(dir, files[0]))
		files = files[1:]
	}
	return name, nil
}

// stripNews empties the feed tables of a backup copy and compacts it.
func stripNews(path string) error {
	db, err := open(path, "_journal_mode=DELETE")
	if err != nil {
		return err
	}
	defer db.Close()
	for _, t := range newsTables {
		if _, err := db.Exec(`DELETE FROM ` + t); err != nil {
			return err
		}
	}
	// after a restore the news must be downloaded again at once
	if _, err := db.Exec(`DELETE FROM settings WHERE key LIKE 'news_last_%'`); err != nil {
		return err
	}
	_, err = db.Exec(`VACUUM`)
	return err
}

// BackupDaily runs Backup once per calendar day.
func (s *Store) BackupDaily() {
	today := time.Now().Format("2006-01-02")
	if s.Setting("last_backup", "") == today {
		return
	}
	if _, err := s.Backup(14); err != nil {
		log.Printf("daily backup failed: %v", err)
		return
	}
	_ = s.SetSetting("last_backup", today)
}

// Restore puts a backup in the place of the database, while no academy is running. The replaced
// database is kept: Restore returns its new path.
func Restore(dataDir, backup string) (string, error) {
	path := filepath.Join(dataDir, dbName)
	tmp := path + ".new"
	_ = os.Remove(tmp)
	if err := extract(backup, tmp); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("%s is not a good backup: %w", backup, err)
	}
	// The log of the last changes belongs to the old database and goes with it: next to the restored
	// one, SQLite would write those changes over it.
	old := filepath.Join(dataDir, "replaced-"+time.Now().Format("20060102-150405")+".db")
	for _, part := range []string{"-wal", "-shm", ""} {
		if err := os.Rename(path+part, old+part); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	return old, os.Rename(tmp, path)
}

// extract copies a database, once it has made sure that it is sound and one of ours.
func extract(from, to string) error {
	db, err := open(from, "mode=rw") // rw: do not create it
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return errors.New(result)
	}
	if _, err := db.Exec(`SELECT 1 FROM lab_state`); err != nil {
		return err
	}
	_, err = db.Exec(`VACUUM INTO ?`, to)
	return err
}
