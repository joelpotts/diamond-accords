package store_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

func TestOpenMigratePing(t *testing.T) {
	s := storetest.New(t)
	if err := s.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := s.R.GetSchemaInfo(context.Background(), "created_by")
	if err != nil || got != "E0.5" {
		t.Fatalf("schema_info created_by = %q, %v", got, err)
	}
}

// pragmas reads the settings on one specific connection.
func pragmas(t *testing.T, c *sql.Conn) (journal string, fk, queryOnly int) {
	t.Helper()
	ctx := context.Background()
	for q, dst := range map[string]any{
		"PRAGMA journal_mode": &journal,
		"PRAGMA foreign_keys": &fk,
		"PRAGMA query_only":   &queryOnly,
	} {
		if err := c.QueryRowContext(ctx, q).Scan(dst); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return journal, fk, queryOnly
}

func TestPragmasOnEveryConnection(t *testing.T) {
	ctx := context.Background()
	reader, writer := storetest.New(t).Handles()

	if n := writer.Stats().MaxOpenConnections; n != 1 {
		t.Errorf("writer MaxOpenConnections = %d, want 1", n)
	}

	// Hold several reader connections at once so the pool must open
	// distinct ones; a pragma set once after Open would be missing on all
	// but the first.
	var conns []*sql.Conn
	for range 4 {
		c, err := reader.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		conns = append(conns, c)
	}
	for i, c := range conns {
		j, fk, qo := pragmas(t, c)
		if j != "wal" || fk != 1 || qo != 1 {
			t.Errorf("reader conn %d: journal_mode=%s foreign_keys=%d query_only=%d", i, j, fk, qo)
		}
	}

	wc, err := writer.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer wc.Close()
	if j, fk, qo := pragmas(t, wc); j != "wal" || fk != 1 || qo != 0 {
		t.Errorf("writer: journal_mode=%s foreign_keys=%d query_only=%d", j, fk, qo)
	}
}

func TestReaderCannotWrite(t *testing.T) {
	s := storetest.New(t)
	err := s.R.SetSchemaInfo(context.Background(), db.SetSchemaInfoParams{Key: "k", Value: "v"})
	if err == nil {
		t.Fatal("write through the reader pool succeeded; want query_only error")
	}
}

func TestWriteTx(t *testing.T) {
	ctx := context.Background()
	s := storetest.New(t)

	t.Run("commit", func(t *testing.T) {
		err := s.WriteTx(ctx, func(q *db.Queries) error {
			return q.SetSchemaInfo(ctx, db.SetSchemaInfoParams{Key: "season", Value: "exhibition"})
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := s.R.GetSchemaInfo(ctx, "season"); err != nil || got != "exhibition" {
			t.Fatalf("after commit: %q, %v", got, err)
		}
	})

	t.Run("rollback on error", func(t *testing.T) {
		boom := errors.New("boom")
		err := s.WriteTx(ctx, func(q *db.Queries) error {
			if err := q.SetSchemaInfo(ctx, db.SetSchemaInfoParams{Key: "season", Value: "changed"}); err != nil {
				return err
			}
			return boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want boom", err)
		}
		if got, _ := s.R.GetSchemaInfo(ctx, "season"); got != "exhibition" {
			t.Fatalf("rolled-back write is visible: %q", got)
		}
	})

	t.Run("readers are not blocked by an open write", func(t *testing.T) {
		// WAL: readers see the last committed state while a write
		// transaction is in progress, instead of waiting for it.
		err := s.WriteTx(ctx, func(q *db.Queries) error {
			if err := q.SetSchemaInfo(ctx, db.SetSchemaInfoParams{Key: "season", Value: "uncommitted"}); err != nil {
				return err
			}
			got, err := s.R.GetSchemaInfo(ctx, "season")
			if err != nil {
				return err
			}
			if got != "exhibition" {
				t.Errorf("reader saw %q mid-transaction, want the committed value", got)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestMigrateIsIdempotentAndReversible(t *testing.T) {
	ctx := context.Background()
	s := storetest.New(t) // already migrated once

	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	p, err := s.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	if pending, err := p.HasPending(ctx); err != nil || pending {
		t.Fatalf("HasPending = %v, %v", pending, err)
	}

	if _, err := p.DownTo(ctx, 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := s.R.GetSchemaInfo(ctx, "created_by"); err == nil || !strings.Contains(err.Error(), "no such table") {
		t.Fatalf("after down, schema_info still readable: %v", err)
	}

	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if err := s.Ping(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestOpenUnwritablePath(t *testing.T) {
	// A regular file where a directory should be: MkdirAll cannot succeed,
	// whatever the user's permissions (unlike chmod, this also fails as root).
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(context.Background(), filepath.Join(blocker, "baseball.db"))
	if err == nil {
		s.Close()
		t.Fatal("want error")
	}
	if !strings.HasPrefix(err.Error(), "store: ") {
		t.Errorf("error not wrapped by store: %v", err)
	}
}
