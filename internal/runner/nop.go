package runner

import (
	"context"
	"time"

	"baseball-sim/internal/engine/events"
)

// NopSink stores nothing (headless mode).
type NopSink struct{}

// Append does nothing.
func (NopSink) Append(context.Context, events.Envelope) error { return nil }

// Flush does nothing.
func (NopSink) Flush(context.Context) error { return nil }

// CollectSink keeps every event in memory: headless mode when the caller
// wants the log (RunHeadless). Not safe for concurrent use; the runner
// goroutine is its only writer.
type CollectSink struct{ Events []events.Envelope }

// Append keeps the event.
func (s *CollectSink) Append(_ context.Context, env events.Envelope) error {
	s.Events = append(s.Events, env)
	return nil
}

// Flush does nothing.
func (s *CollectSink) Flush(context.Context) error { return nil }

// NopPublisher broadcasts nothing (fast and headless modes).
type NopPublisher struct{}

// Publish does nothing.
func (NopPublisher) Publish(events.Envelope) {}

// NopLifecycle records nothing (headless mode).
type NopLifecycle struct{}

// MarkInProgress does nothing.
func (NopLifecycle) MarkInProgress(context.Context, string, time.Time) error { return nil }

// Finalize does nothing.
func (NopLifecycle) Finalize(context.Context, GameResult) error { return nil }

// MarkFailed does nothing.
func (NopLifecycle) MarkFailed(context.Context, string, string) error { return nil }

// MarkAborted does nothing.
func (NopLifecycle) MarkAborted(context.Context, string) error { return nil }

var (
	_ EventSink = NopSink{}
	_ EventSink = (*CollectSink)(nil)
	_ Publisher = NopPublisher{}
	_ Lifecycle = NopLifecycle{}
)
