// Command dbtool backs up and checks the SQLite database file (E14.4). It
// exists because the server image is distroless and has no sqlite3 CLI.
//
//	dbtool backup [--db path] <dest>   a consistent copy, made while the server runs
//	dbtool check <path>                PRAGMA integrity_check
//
// See docs/ops/backup-restore.md.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // the database/sql driver

	"baseball-sim/internal/config"
)

func main() { os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr)) }

const usage = `usage: dbtool <command>

commands:
  backup [--db path] <dest>   VACUUM INTO a new file (never overwrites); --db defaults to $DATABASE_PATH
  check <path>                run PRAGMA integrity_check; exit 1 unless the result is ok`

// Exit codes: 0 ok, 1 the check failed or the command did, 2 usage.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	var err error
	switch args[0] {
	case "backup":
		err = cmdBackup(ctx, args[1:], stdout, stderr)
	case "check":
		err = cmdCheck(ctx, args[1:], stdout, stderr)
	case "-h", "--help", "help":
		fmt.Fprintln(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "dbtool: unknown command %q\n%s\n", args[0], usage)
		return 2
	}
	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		return 0
	case errors.As(err, new(usageError)):
		fmt.Fprintln(stderr, "dbtool:", err)
		return 2
	}
	fmt.Fprintln(stderr, "dbtool:", err)
	return 1
}

type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

// openReadOnly opens a database file that this process can't write.
func openReadOnly(path string) (*sql.DB, error) {
	if info, err := os.Stat(path); err != nil {
		return nil, err
	} else if info.IsDir() {
		return nil, fmt.Errorf("%s is a directory", path)
	}
	q := url.Values{"mode": {"ro"}, "_pragma": {"busy_timeout(10000)"}}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Opaque: path, RawQuery: q.Encode()}).String())
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return db, nil
}

// integrityCheck runs PRAGMA integrity_check and returns what it reported
// other than "ok" (none when the database is sound).
func integrityCheck(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA integrity_check`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var problems []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		if s != "ok" {
			problems = append(problems, s)
		}
	}
	return problems, rows.Err()
}

func cmdCheck(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("dbtool check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return usageError{"check wants one database path"}
	}
	path := fs.Arg(0)
	db, err := openReadOnly(path)
	if err != nil {
		return err
	}
	defer db.Close()
	problems, err := integrityCheck(ctx, db)
	if err != nil {
		return fmt.Errorf("check %s: %w", path, err)
	}
	if len(problems) > 0 {
		return fmt.Errorf("check %s: integrity_check reported %d problems, the first: %s", path, len(problems), problems[0])
	}
	fmt.Fprintf(stdout, "%s: ok\n", path)
	return nil
}

func cmdBackup(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("dbtool backup", flag.ContinueOnError)
	fs.SetOutput(stderr)
	src := os.Getenv("DATABASE_PATH")
	if src == "" {
		src = config.DefaultDatabasePath
	}
	fs.StringVar(&src, "db", src, "the database to back up (default $DATABASE_PATH or "+config.DefaultDatabasePath+")")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return usageError{"backup wants one destination path"}
	}
	dest := fs.Arg(0)
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("backup: %s already exists; refusing to overwrite it", dest)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	// Written under another name and renamed when complete and checked, so
	// a killed backup never leaves a file that looks like a snapshot.
	tmp := dest + ".partial"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	db, err := openReadOnly(src)
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	defer db.Close()
	// VACUUM INTO reads one consistent snapshot, so it doesn't stop the
	// server's writer, and it brings the committed contents of the -wal file
	// along. SQLite takes the destination as an SQL string.
	if _, err := db.ExecContext(ctx, `VACUUM INTO '`+strings.ReplaceAll(tmp, `'`, `''`)+`'`); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("backup %s: %w", src, err)
	}
	snap, err := openReadOnly(tmp)
	if err == nil {
		var problems []string
		problems, err = integrityCheck(ctx, snap)
		snap.Close()
		if err == nil && len(problems) > 0 {
			err = fmt.Errorf("integrity_check reported %s", problems[0])
		}
	}
	if err != nil {
		os.Remove(tmp)
		return fmt.Errorf("backup: the snapshot of %s failed its check: %w", src, err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	info, err := os.Stat(dest)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "backup: %s -> %s (%d bytes, integrity ok)\n", src, dest, info.Size())
	return nil
}
