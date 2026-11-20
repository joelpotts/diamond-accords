package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baseball-sim/internal/store"
)

func dbtool(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(context.Background(), args, &out, &errOut)
	return out.String(), errOut.String(), code
}

func count(t *testing.T, path, table string) int {
	t.Helper()
	db, err := openReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// migrated is a database with the real schema and some seasons in it, still
// open for writing (the server's own store).
func migrated(t *testing.T) (*store.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "live.db")
	ctx := context.Background()
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"S1", "S2", "S3"} {
		if _, err := st.WriteDB().Exec(`INSERT INTO seasons (id, name, status) VALUES (?, ?, 'draft')`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	return st, path
}

// The snapshot has everything committed (some of it still in the -wal file),
// none of what a writer hasn't committed, and works while that writer's
// transaction is open.
func TestBackupWhileAWriterIsActive(t *testing.T) {
	st, path := migrated(t)
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Fatalf("the test wants committed data in the -wal file: %v", err)
	}

	ctx := context.Background()
	conn, err := st.WriteDB().Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO seasons (id, name, status) VALUES ('UNCOMMITTED', 'x', 'draft')`); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "sub", "snap.db")
	out, errOut, code := dbtool(t, "backup", "--db", path, dest)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(out, "integrity ok") {
		t.Errorf("output %q", out)
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		t.Fatal(err)
	}
	if got := count(t, dest, "seasons"); got != 3 {
		t.Errorf("the snapshot has %d seasons, want the 3 committed before it (not the open transaction's)", got)
	}
	if got := count(t, path, "seasons"); got != 4 {
		t.Errorf("the live database has %d seasons after the commit, want 4", got)
	}
	if _, errOut, code := dbtool(t, "check", dest); code != 0 {
		t.Errorf("the snapshot fails its check: exit %d %s", code, errOut)
	}
	if _, err := os.Stat(dest + ".partial"); err == nil {
		t.Error("a .partial file was left behind")
	}
}

func TestBackupRefusesToOverwrite(t *testing.T) {
	_, path := migrated(t)
	dest := filepath.Join(t.TempDir(), "snap.db")
	if err := os.WriteFile(dest, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, errOut, code := dbtool(t, "backup", "--db", path, dest)
	if code != 1 || !strings.Contains(errOut, "already exists") {
		t.Errorf("exit %d, %q", code, errOut)
	}
	if b, _ := os.ReadFile(dest); string(b) != "precious" {
		t.Error("the existing file was changed")
	}
}

func TestBackupOfAMissingDatabaseCreatesNothing(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "snap.db")
	missing := filepath.Join(t.TempDir(), "none.db")
	_, errOut, code := dbtool(t, "backup", "--db", missing, dest)
	if code != 1 || errOut == "" {
		t.Errorf("exit %d, %q", code, errOut)
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("backup created the source database")
	}
	if _, err := os.Stat(dest); err == nil {
		t.Error("backup created a destination")
	}
}

func TestBackupUsesDatabasePathByDefault(t *testing.T) {
	_, path := migrated(t)
	t.Setenv("DATABASE_PATH", path)
	dest := filepath.Join(t.TempDir(), "snap.db")
	if _, errOut, code := dbtool(t, "backup", dest); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if got := count(t, dest, "seasons"); got != 3 {
		t.Errorf("%d seasons", got)
	}
}

func TestCheckCatchesDamage(t *testing.T) {
	_, path := migrated(t)
	dest := filepath.Join(t.TempDir(), "snap.db")
	if _, _, code := dbtool(t, "backup", "--db", path, dest); code != 0 {
		t.Fatal("backup failed")
	}
	// Break a table's b-tree page: give the first one after the schema's an
	// invalid page type.
	b, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	page := int(b[16])<<8 | int(b[17]) // the page size, a 2-byte field at offset 16
	if page == 1 {
		page = 65536
	}
	broke := false
	for off := page; off < len(b) && !broke; off += page {
		switch b[off] {
		case 0x0d, 0x05, 0x0a, 0x02: // leaf and interior table and index pages
			b[off], broke = 0x99, true
		}
	}
	if !broke {
		t.Fatal("found no b-tree page to break")
	}
	bad := filepath.Join(t.TempDir(), "bad.db")
	if err := os.WriteFile(bad, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, errOut, code := dbtool(t, "check", bad); code != 1 || errOut == "" {
		t.Errorf("a damaged file: exit %d, %q", code, errOut)
	}
	notDB := filepath.Join(t.TempDir(), "x.db")
	if err := os.WriteFile(notDB, []byte("this is not a database, just text, long enough to be read as a header....."), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, code := dbtool(t, "check", notDB); code != 1 {
		t.Errorf("a text file: exit %d", code)
	}
	if _, _, code := dbtool(t, "check", filepath.Join(t.TempDir(), "missing.db")); code != 1 {
		t.Errorf("a missing file: exit %d", code)
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"nope"}, {"backup"}, {"check"}, {"check", "a", "b"}} {
		if _, errOut, code := dbtool(t, args...); code != 2 || errOut == "" {
			t.Errorf("%v: exit %d, %q", args, code, errOut)
		}
	}
	if out, _, code := dbtool(t, "--help"); code != 0 || !strings.Contains(out, "backup") {
		t.Errorf("--help: exit %d %q", code, out)
	}
}
