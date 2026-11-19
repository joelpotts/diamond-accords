package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/store/db"
)

// EventRow is one game_events row.
type EventRow = db.GameEvent

// Stored half-inning values (the column is 'T' or 'B').
var (
	halfToDB   = map[events.Half]string{events.Top: "T", events.Bottom: "B"}
	halfFromDB = map[string]events.Half{"T": events.Top, "B": events.Bottom}
)

// EnvelopeToRow converts an envelope to its row. Every envelope field has a
// column, so RowToEnvelope gives the identical envelope back. An empty
// narration is stored as NULL and no tags as [].
func EnvelopeToRow(env events.Envelope) (EventRow, error) {
	half, ok := halfToDB[env.SimTime.Half]
	if !ok {
		return EventRow{}, fmt.Errorf("store: event %d: half %q", env.Seq, env.SimTime.Half)
	}
	payload, err := json.Marshal(env.Payload)
	if err != nil {
		return EventRow{}, fmt.Errorf("store: event %d payload: %w", env.Seq, err)
	}
	state, err := json.Marshal(env.State)
	if err != nil {
		return EventRow{}, fmt.Errorf("store: event %d state: %w", env.Seq, err)
	}
	tags := []byte("[]")
	if len(env.Tags) > 0 {
		if tags, err = json.Marshal(env.Tags); err != nil {
			return EventRow{}, fmt.Errorf("store: event %d tags: %w", env.Seq, err)
		}
	}
	var narration *string
	if env.Narration != "" {
		narration = &env.Narration
	}
	pitchOfPA := int64(env.SimTime.PitchOfPA)
	return EventRow{
		GameID: env.GameID, Seq: env.Seq, Type: string(env.Type), Category: string(env.Category),
		Source: env.Source, Importance: int64(env.Importance),
		Inning: int64(env.SimTime.Inning), Half: half, PitchOfPa: &pitchOfPA,
		Payload: string(payload), State: string(state), Narration: narration,
		DisplayMs: int64(env.DisplayMs), Tags: string(tags),
	}, nil
}

// RowToEnvelope converts a row back to its envelope, decoding the payload
// into the registered Go type for its event type.
func RowToEnvelope(row EventRow) (events.Envelope, error) {
	half, ok := halfFromDB[row.Half]
	if !ok {
		return events.Envelope{}, fmt.Errorf("store: game %s event %d: half %q", row.GameID, row.Seq, row.Half)
	}
	t := events.Type(row.Type)
	payload, err := events.DecodePayload(t, []byte(row.Payload))
	if err != nil {
		return events.Envelope{}, fmt.Errorf("store: game %s event %d: %w", row.GameID, row.Seq, err)
	}
	env := events.Envelope{
		GameID: row.GameID, Seq: row.Seq, Type: t, Category: events.Category(row.Category),
		Importance: int(row.Importance), Payload: payload, Source: row.Source, DisplayMs: int(row.DisplayMs),
		SimTime: events.SimTime{Inning: int(row.Inning), Half: half},
	}
	if row.PitchOfPa != nil {
		env.SimTime.PitchOfPA = int(*row.PitchOfPa)
	}
	if row.Narration != nil {
		env.Narration = *row.Narration
	}
	if err := json.Unmarshal([]byte(row.State), &env.State); err != nil {
		return events.Envelope{}, fmt.Errorf("store: game %s event %d state: %w", row.GameID, row.Seq, err)
	}
	if err := json.Unmarshal([]byte(row.Tags), &env.Tags); err != nil {
		return events.Envelope{}, fmt.Errorf("store: game %s event %d tags: %w", row.GameID, row.Seq, err)
	}
	if len(env.Tags) == 0 {
		env.Tags = nil // the envelope's "none"
	}
	return env, nil
}

// InsertEventParams turns a row into the single-row insert's arguments.
func InsertEventParams(row EventRow) db.InsertGameEventParams {
	return db.InsertGameEventParams{
		GameID: row.GameID, Seq: row.Seq, Type: row.Type, Category: row.Category, Source: row.Source,
		Importance: row.Importance, Inning: row.Inning, Half: row.Half, PitchOfPa: row.PitchOfPa,
		Payload: row.Payload, State: row.State, Narration: row.Narration, DisplayMs: row.DisplayMs, Tags: row.Tags,
	}
}

// ListEventsAfter returns up to limit envelopes of a game with seq > after,
// in order. after = 0 starts at game_start.
func (s *Store) ListEventsAfter(ctx context.Context, gameID string, after int64, limit int) ([]events.Envelope, error) {
	rows, err := s.R.ListEventsAfter(ctx, db.ListEventsAfterParams{GameID: gameID, After: after, Limit: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("store: list events of %s: %w", gameID, err)
	}
	out := make([]events.Envelope, len(rows))
	for i, row := range rows {
		if out[i], err = RowToEnvelope(row); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GameStatus returns a game's status (StatusScheduled, ...), or
// ErrNotFound.
func (s *Store) GameStatus(ctx context.Context, gameID string) (string, error) {
	g, err := s.R.GetGame(ctx, gameID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("store: game %s: %w", gameID, ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("store: game %s: %w", gameID, err)
	}
	return g.Status, nil
}

// LastSeq returns the seq of a game's latest stored event, 0 when it has
// none.
func (s *Store) LastSeq(ctx context.Context, gameID string) (int64, error) {
	n, err := s.R.GetLastSeq(ctx, gameID)
	if err != nil {
		return 0, fmt.Errorf("store: last seq of %s: %w", gameID, err)
	}
	return n, nil
}

// FirstSeqOfInning returns the seq of an inning's first event, 0 when the
// inning hasn't been reached.
func (s *Store) FirstSeqOfInning(ctx context.Context, gameID string, inning int) (int64, error) {
	n, err := s.R.FirstSeqOfInning(ctx, db.FirstSeqOfInningParams{GameID: gameID, Inning: int64(inning)})
	if err != nil {
		return 0, fmt.Errorf("store: first seq of inning %d of %s: %w", inning, gameID, err)
	}
	return n, nil
}
