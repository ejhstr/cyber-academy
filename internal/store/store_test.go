package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupKeepsUserDataOnly(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO vulns(id,source) VALUES('CVE-2026-0001','nvd')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO points(at,lab_id,kind,ref,delta) VALUES('x','f01','flag','a',10)`); err != nil {
		t.Fatal(err)
	}
	// scoring is idempotent: the same item can never be counted twice
	if _, err := st.DB.Exec(`INSERT INTO points(at,lab_id,kind,ref,delta) VALUES('y','f01','flag','a',10)`); err == nil {
		t.Fatal("duplicate scoring row accepted")
	}
	name, err := st.Backup(3)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite3", name)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var vulns, pts int
	_ = db.QueryRow(`SELECT COUNT(*) FROM vulns`).Scan(&vulns)
	_ = db.QueryRow(`SELECT COUNT(*) FROM points`).Scan(&pts)
	if vulns != 0 || pts != 1 {
		t.Fatalf("backup has %d vulns (want 0) and %d points (want 1)", vulns, pts)
	}
}

// A service that was killed leaves the log of its last changes next to the database. A restored
// backup must not meet it: SQLite would write those changes over it, and find a damaged file.
func TestRestore(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2000 { // the backup leaves these out, so its pages are in other places
		if _, err := st.DB.Exec(`INSERT INTO vulns(id,source) VALUES(?,'nvd')`, fmt.Sprintf("CVE-2026-%05d", i)); err != nil {
			t.Fatal(err)
		}
	}
	_ = st.SetSetting("marker", "in the backup")
	_ = st.SetSetting("news_last_refresh", Now())
	backup, err := st.Backup(3)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting("marker", "after the backup")
	if _, err := os.Stat(filepath.Join(dir, "academy.db-wal")); err != nil {
		t.Fatal("no log to test with: ", err)
	}
	// st stays open, like in a service that was killed

	broken := filepath.Join(t.TempDir(), "broken.db")
	if err := os.WriteFile(broken, []byte("SQLite format 3\x00 and then nothing good"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{broken, filepath.Join(dir, "missing.db")} {
		if _, err := Restore(dir, bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if st.Setting("marker", "") != "after the backup" {
		t.Fatal("a refused restore changed the database")
	}

	old, err := Restore(dir, backup)
	if err != nil {
		t.Fatal(err)
	}
	setting := func(key string) string {
		s, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		return s.Setting(key, "")
	}
	if got := setting("marker"); got != "in the backup" {
		t.Errorf("after the restore: %q", got)
	}
	if setting("news_last_refresh") != "" {
		t.Error("the news would stay empty until the next refresh")
	}
	// and back again: the replaced database kept its last changes
	if _, err := Restore(dir, old); err != nil {
		t.Fatal(err)
	}
	if got := setting("marker"); got != "after the backup" {
		t.Errorf("after undoing the restore: %q", got)
	}
}
