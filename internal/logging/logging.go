// Package logging builds the process logger and holds the standard
// attribute helpers. Engine packages never log; the runner, API and
// commands do.
package logging

import (
	"io"
	"log/slog"
)

// Standard attribute keys. Use the helpers below rather than the raw keys so
// every log line spells them the same way.
const (
	KeyGame   = "game_id"
	KeySeason = "season_id"
	KeySeq    = "seq"
)

// New returns a logger writing to w. format is "json" or "text" (anything
// other than "json" gives text).
func New(w io.Writer, level slog.Level, format string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler
	if format == "json" {
		h = slog.NewJSONHandler(w, opts)
	} else {
		h = slog.NewTextHandler(w, opts)
	}
	return slog.New(h)
}

// Game is the game_id attribute.
func Game(id string) slog.Attr { return slog.String(KeyGame, id) }

// Season is the season_id attribute.
func Season(id string) slog.Attr { return slog.String(KeySeason, id) }

// Seq is the event sequence number attribute.
func Seq(n int64) slog.Attr { return slog.Int64(KeySeq, n) }
