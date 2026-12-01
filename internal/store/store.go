// Package store owns all database access: sqlc-generated queries
// (internal/store/db), migrations, transactions and batch writers.
//
// The database is a single SQLite file. SQLite allows one writer at a time,
// so a Store holds two handles on the same file: a writer limited to one
// connection, through which every write goes, and a read-only reader pool.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver

	"baseball-sim/internal/store/db"
	"baseball-sim/migrations"
)

// driverName is what modernc.org/sqlite registers with database/sql. goose's
// dialect for the same database is called "sqlite3"; don't mix them up.
const driverName = "sqlite"

// Store is an open database. R runs queries on the reader pool; W runs them
// on the single writer connection. Multi-statement writes use WriteTx.
type Store struct {
	R *db.Queries
	W *db.Queries

	reader *sql.DB
	writer *sql.DB

	// The prepared full-chunk event insert (eventwriter.go), made on first use.
	insertMu   sync.Mutex
	insertStmt *sql.Stmt
}

// Pragmas applied to every connection. They go in the DSN rather than being
// run once after opening, because a pool opens new connections whenever it
// likes and per-connection settings such as foreign_keys are off by default.
var commonPragmas = []string{
	"foreign_keys(ON)",
	"busy_timeout(5000)",
	"synchronous(NORMAL)",
}

// dsn builds a modernc.org/sqlite connection string for path.
func dsn(path string, pragmas []string, extra url.Values) string {
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	for k, vs := range extra {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	return (&url.URL{Scheme: "file", Opaque: path, RawQuery: q.Encode()}).String()
}

// Open opens (creating if needed) the database file at path. It does not
// migrate; call Migrate for that.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("store: create directory for %s: %w", path, err)
	}

	// Writer: one connection, WAL mode, and BEGIN IMMEDIATE for transactions
	// so a write transaction takes the write lock up front instead of failing
	// with SQLITE_BUSY halfway through when it upgrades from a read.
	writer, err := sql.Open(driverName, dsn(path,
		append([]string{"journal_mode(WAL)"}, commonPragmas...),
		url.Values{"_txlock": {"immediate"}}))
	if err != nil {
		return nil, fmt.Errorf("store: open writer: %w", err)
	}
	writer.SetMaxOpenConns(1)
	// sql.Open is lazy; Ping makes it actually open the file, which also
	// switches it to WAL before any reader connects.
	if err := writer.PingContext(ctx); err != nil {
		writer.Close()
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}

	// Reader: a pool of connections that cannot write. WAL lets them read
	// while the writer commits.
	reader, err := sql.Open(driverName, dsn(path,
		append([]string{"query_only(ON)"}, commonPragmas...), nil))
	if err != nil {
		writer.Close()
		return nil, fmt.Errorf("store: open reader: %w", err)
	}
	if err := reader.PingContext(ctx); err != nil {
		writer.Close()
		reader.Close()
		return nil, fmt.Errorf("store: open %s for reading: %w", path, err)
	}

	return &Store{
		R:      db.New(reader),
		W:      db.New(writer),
		reader: reader,
		writer: writer,
	}, nil
}

// Close closes both handles.
func (s *Store) Close() error {
	var stmtErr error
	s.insertMu.Lock()
	if s.insertStmt != nil {
		stmtErr = s.insertStmt.Close()
		s.insertStmt = nil
	}
	s.insertMu.Unlock()
	return errors.Join(stmtErr, s.reader.Close(), s.writer.Close())
}

// Ping checks that both handles can run a query.
func (s *Store) Ping(ctx context.Context) error {
	if _, err := s.R.Ping(ctx); err != nil {
		return fmt.Errorf("store: ping reader: %w", err)
	}
	if _, err := s.W.Ping(ctx); err != nil {
		return fmt.Errorf("store: ping writer: %w", err)
	}
	return nil
}

// WriteTx runs fn in a transaction on the writer and commits if fn returns
// nil; otherwise it rolls back and returns fn's error.
//
// Inside fn, use only the *db.Queries it is given. The writer has a single
// connection and the transaction holds it, so calling s.W inside fn would
// wait forever for a connection that is never released.
func (s *Store) WriteTx(ctx context.Context, fn func(q *db.Queries) error) error {
	return s.writeTx(ctx, func(_ *sql.Tx, q *db.Queries) error { return fn(q) })
}

// WriteTxSQL is WriteTx that also hands fn the raw transaction, for
// hand-written SQL next to the generated queries (the weekly cycle's steps,
// E16.4). The same rule holds: inside fn, use only tx and q.
func (s *Store) WriteTxSQL(ctx context.Context, fn func(tx *sql.Tx, q *db.Queries) error) error {
	return s.writeTx(ctx, fn)
}

// writeTx is WriteTx that also hands fn the raw transaction, for the few
// statements inside the store that aren't generated queries.
func (s *Store) writeTx(ctx context.Context, fn func(tx *sql.Tx, q *db.Queries) error) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	if err := fn(tx, s.W.WithTx(tx)); err != nil {
		return errors.Join(err, rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	return nil
}

// readTx runs fn in a transaction on the reader pool. In WAL mode a read
// transaction sees one consistent snapshot, however many queries fn runs,
// even while the writer commits. It is always rolled back: it never writes.
func (s *Store) readTx(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin read: %w", err)
	}
	// A read transaction has nothing to commit; rolling back just ends it.
	defer func() { _ = tx.Rollback() }()
	return fn(s.R.WithTx(tx))
}

// ReadDB returns the read-only pool for ad-hoc queries in tests and tools.
// Application code should use the generated queries on R instead.
func (s *Store) ReadDB() *sql.DB { return s.reader }

// WriteDB returns the writer pool: for tests that need raw SQL to set up a
// state the queries can't make (and for migrations). Use the W queries
// otherwise.
func (s *Store) WriteDB() *sql.DB { return s.writer }

func rollback(tx *sql.Tx) error {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		return fmt.Errorf("store: rollback: %w", err)
	}
	return nil
}

// Migrations returns a goose provider for the embedded migrations, running
// on the writer. Migrate covers the common case; tools and tests use the
// provider for down and status.
func (s *Store) Migrations() (*goose.Provider, error) {
	p, err := goose.NewProvider(goose.DialectSQLite3, s.writer, migrations.FS)
	if err != nil {
		return nil, fmt.Errorf("store: migrations: %w", err)
	}
	return p, nil
}

// Migrate applies every pending migration. It is a no-op when the schema is
// up to date.
func (s *Store) Migrate(ctx context.Context) error {
	p, err := s.Migrations()
	if err != nil {
		return err
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("store: migrate: %w", err)
	}
	return nil
}
