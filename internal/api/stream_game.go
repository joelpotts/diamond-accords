package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/store"
)

// EventReader is the stored game log as the game stream reads it
// (*store.Store).
type EventReader interface {
	// GameStatus returns store.ErrNotFound for an unknown game.
	GameStatus(ctx context.Context, gameID string) (string, error)
	LastSeq(ctx context.Context, gameID string) (int64, error)
	ListEventsAfter(ctx context.Context, gameID string, after int64, limit int) ([]events.Envelope, error)
}

var _ EventReader = (*store.Store)(nil)

const (
	dbPageSize     = 500 // events per stored-log read
	snapshotEvents = 50  // envelopes in a snapshot built from the store
	// statusCheckEvery: a stream waiting for its game to go live checks
	// the stored status every this many polls, in case the game ran
	// without the hub (fast mode) or was failed.
	statusCheckEvery = 10
)

// Resume paths, logged as "path".
const (
	pathSnapshot   = "snapshot"    // the hub's snapshot (no Last-Event-ID, or too far behind)
	pathRing       = "ring"        // the hub's ring had everything after Last-Event-ID
	pathDB         = "db"          // the stored log, then the ring
	pathDBSnapshot = "db+snapshot" // a snapshot built from the stored log (the game isn't in the hub)
)

// streamGame is GET /api/v1/stream/games/{id} (E5.4, §11.5): one game's
// full envelopes. Each frame's id is the event's seq, so the browser's
// EventSource resumes with Last-Event-ID after a drop, from the hub's ring
// or, for older events, the stored log: nothing is lost or repeated.
//
// A game the hub doesn't have (not started, ended a while ago, or in
// progress but not yet recovered after a restart) is served from the
// stored log; the stream then waits for the game to appear in the hub.
func (s *server) streamGame(w http.ResponseWriter, r *http.Request) {
	ctx, id := r.Context(), r.PathValue("id")
	after := lastEventID(r)
	g := &gameStream{server: s, ctx: ctx, id: id, sent: after}

	sub, backlog, err := s.deps.Hub.SubscribeGame(id, after)
	var status string
	if errors.Is(err, realtime.ErrGameNotLive) {
		status, err = s.deps.Events.GameStatus(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, r, httpx.NotFound("game not found"))
			return
		}
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if g.sse, err = s.startSSE(w, r); err != nil {
		if sub != nil {
			s.deps.Hub.Unsubscribe(sub)
		}
		httpx.WriteError(w, r, err)
		return
	}
	done := streamLog(r, "stream", "game", "game_id", id, "last_event_id", after)
	var reason string
	if sub != nil {
		reason = g.follow(sub, backlog)
	} else {
		reason = g.fromStore(status)
	}
	done(reason, "path", g.path)
}

// lastEventID reads the Last-Event-ID header, or ?lastEventId= (for curl).
// -1 when absent or not a seq: no resume.
func lastEventID(r *http.Request) int64 {
	v := r.Header.Get("Last-Event-ID")
	if v == "" {
		v = r.URL.Query().Get("lastEventId")
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return -1
	}
	return n
}

// gameStream is one game stream's state.
type gameStream struct {
	*server
	sse  *sseStream
	ctx  context.Context
	id   string
	sent int64 // the latest seq the client has; -1 for none yet
	path string
}

func (g *gameStream) replayLimit() int64 {
	return int64(orDefault(g.deps.Config.SSEReplayLimit, 1000))
}

// follow streams from a hub subscription: the backlog, then live frames.
func (g *gameStream) follow(sub *realtime.Subscriber, b realtime.Backlog) string {
	defer func() { g.deps.Hub.Unsubscribe(sub) }() // sub may be replaced below
	switch {
	case g.sent < 0:
		g.path = pathSnapshot
	case b.FromDB == nil:
		g.path = pathRing
	case b.FromDB.UpTo+int64(len(b.Frames))-g.sent > g.replayLimit():
		// Too far behind to replay: a snapshot instead. Subscribing again
		// is safe: the snapshot carries its own id.
		g.deps.Hub.Unsubscribe(sub)
		var err error
		if sub, b, err = g.deps.Hub.SubscribeGame(g.id, -1); err != nil {
			sub = nil
			return realtime.ReasonEnded // the topic expired just now; the client reconnects
		}
		g.path = pathSnapshot
	default:
		g.path = pathDB
		if reason := g.replayStored(b.FromDB.After, b.FromDB.UpTo); reason != "" {
			return reason
		}
	}
	if len(b.Frames) > 0 {
		if err := g.sse.write(bytes.Join(b.Frames, nil)); err != nil {
			return reasonWriteError
		}
	}
	if g.path == pathSnapshot {
		return g.sse.pump(g.ctx, sub, -1)
	}
	// The ring may be behind what the client has (a game being
	// republished from the start): skip what it already got.
	return g.sse.pump(g.ctx, sub, g.sent)
}

// replayStored sends the stored events (after, upTo], in pages, and moves
// g.sent to upTo. It returns a reason to end the stream, or "".
//
// Events the runner hasn't flushed yet (E6.2) are only ever the newest,
// which the hub's ring holds, so (after, upTo] is normally all stored. If
// it isn't, the stream ends rather than leave a gap; the client reconnects
// from what it has.
func (g *gameStream) replayStored(after, upTo int64) string {
	for g.sent = after; g.sent < upTo; {
		evs, err := g.deps.Events.ListEventsAfter(g.ctx, g.id, g.sent, int(min(upTo-g.sent, dbPageSize)))
		if err != nil || len(evs) == 0 {
			httpx.Logger(g.ctx).Warn("game stream: stored events missing", "game_id", g.id,
				"after", g.sent, "up_to", upTo, "err", err)
			return "db_incomplete"
		}
		var page bytes.Buffer
		for _, env := range evs {
			if env.Seq != g.sent+1 {
				httpx.Logger(g.ctx).Warn("game stream: gap in stored events", "game_id", g.id, "want", g.sent+1, "got", env.Seq)
				return "db_incomplete"
			}
			f, err := realtime.EncodeGameFrame(env)
			if err != nil {
				httpx.Logger(g.ctx).Error("game stream: encode", "game_id", g.id, "seq", env.Seq, "err", err)
				return "db_incomplete"
			}
			page.Write(f)
			g.sent = env.Seq
		}
		if err := g.sse.write(page.Bytes()); err != nil {
			return reasonWriteError
		}
	}
	return ""
}

// fromStore serves a game the hub doesn't have: a snapshot or replay from
// the stored log, then, unless it's over, a wait for it to go live.
func (g *gameStream) fromStore(status string) string {
	latest, err := g.deps.Events.LastSeq(g.ctx, g.id)
	if err != nil {
		httpx.Logger(g.ctx).Error("game stream: last seq", "game_id", g.id, "err", err)
		return "db_error"
	}
	if g.sent < 0 || latest-g.sent > g.replayLimit() {
		g.path = pathDBSnapshot
		if reason := g.storedSnapshot(status, latest); reason != "" {
			return reason
		}
	} else {
		g.path = pathDB
		if reason := g.replayStored(g.sent, latest); reason != "" {
			return reason
		}
	}
	if !live(status) {
		return g.sse.pump(g.ctx, nil, -1) // over: keepalives until the client closes
	}
	return g.waitForHub()
}

// live reports whether a game with this stored status may still publish.
func live(status string) bool {
	return status == store.StatusScheduled || status == store.StatusInProgress
}

// storedSnapshot sends a snapshot built from the stored log: the state
// after the latest event (null before any) and the last 50 envelopes.
func (g *gameStream) storedSnapshot(status string, latest int64) string {
	evs, err := g.deps.Events.ListEventsAfter(g.ctx, g.id, max(latest-snapshotEvents, 0), snapshotEvents)
	if err != nil {
		httpx.Logger(g.ctx).Error("game stream: snapshot", "game_id", g.id, "err", err)
		return "db_error"
	}
	snap := realtime.GameSnapshot{Events: make([]json.RawMessage, 0, len(evs)), Status: snapshotStatus(status)}
	seq := int64(0)
	for _, env := range evs {
		b, err := json.Marshal(env)
		if err != nil {
			httpx.Logger(g.ctx).Error("game stream: encode", "game_id", g.id, "seq", env.Seq, "err", err)
			return "db_error"
		}
		snap.Events = append(snap.Events, b)
		seq = env.Seq
	}
	if n := len(evs); n > 0 {
		snap.State = &evs[n-1].State
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return "db_error"
	}
	if err := g.sse.write(realtime.EncodeFrame(realtime.EventSnapshot, &seq, data)); err != nil {
		return reasonWriteError
	}
	g.sent = seq
	return ""
}

// snapshotStatus is a stored status as a snapshot names it: in_progress is
// "live", like the hub's.
func snapshotStatus(status string) string {
	if status == store.StatusInProgress {
		return realtime.StatusLive
	}
	return status
}

// waitForHub polls the hub until the game goes live, then follows it from
// g.sent: a scheduled game starting, or an in-progress one being recovered
// after a restart. Every few polls it rechecks the stored status, in case
// the game ended without the hub.
func (g *gameStream) waitForHub() string {
	poll := time.NewTicker(orDefault(g.deps.StreamPoll, time.Second))
	defer poll.Stop()
	keep := time.NewTicker(g.sse.keepalive)
	defer keep.Stop()
	for polls := 1; ; polls++ {
		select {
		case <-g.ctx.Done():
			return reasonClientGone
		case <-g.sse.hubDone:
			g.sse.shutdown()
			return realtime.ReasonShutdown
		case <-keep.C:
			if err := g.sse.write(keepaliveFrame); err != nil {
				return reasonWriteError
			}
		case <-poll.C:
			// g.sent >= 0 here: fromStore sent a snapshot or a replay.
			sub, b, err := g.deps.Hub.SubscribeGame(g.id, g.sent)
			if err == nil {
				path := g.path
				reason := g.follow(sub, b)
				g.path = fmt.Sprintf("%s>%s", path, g.path)
				return reason
			}
			if polls%statusCheckEvery != 0 {
				continue
			}
			status, err := g.deps.Events.GameStatus(g.ctx, g.id)
			if err != nil || live(status) {
				continue
			}
			latest, err := g.deps.Events.LastSeq(g.ctx, g.id)
			if err != nil {
				return "db_error"
			}
			if reason := g.replayStored(g.sent, latest); reason != "" {
				return reason
			}
			return g.sse.pump(g.ctx, nil, -1)
		}
	}
}
