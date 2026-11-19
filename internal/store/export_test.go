package store

import "database/sql"

// Handles exposes the raw handles to the store_test package. Files ending
// in _test.go are compiled only for tests, so this is not part of the API.
func (s *Store) Handles() (reader, writer *sql.DB) { return s.reader, s.writer }

// HasPreparedEventInsert reports whether the full-chunk insert was prepared.
func (s *Store) HasPreparedEventInsert() bool { return s.preparedFullChunk() != nil }

// SetFinishFault injects a failure at a FinishGame/ResetFailedGame step
// ("lines", "standings", "reset"); nil clears it.
func SetFinishFault(f func(step string) error) { finishFault = f }
