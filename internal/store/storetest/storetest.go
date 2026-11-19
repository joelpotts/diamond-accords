// Package storetest provides a migrated, throwaway database for tests.
package storetest

import (
	"context"
	"path/filepath"
	"testing"

	"baseball-sim/internal/store"
)

// New opens a fresh database file under t.TempDir(), applies every
// migration and closes it when the test ends. No Docker or running
// database is needed.
func New(t testing.TB) *store.Store {
	t.Helper()
	ctx := context.Background()
	s, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("storetest: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("storetest: close: %v", err)
		}
	})
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("storetest: %v", err)
	}
	return s
}
