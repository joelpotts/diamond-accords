package api

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/realtime"
)

// StreamHub is the hub as the SSE streams use it (realtime.Hub).
type StreamHub interface {
	SubscribeLive(filter []string) (*realtime.Subscriber, []byte)
	SubscribeGame(gameID string, lastSeq int64) (*realtime.Subscriber, realtime.Backlog, error)
	Unsubscribe(*realtime.Subscriber)
	Done() <-chan struct{}
}

var _ StreamHub = (*realtime.Hub)(nil)

func (s *server) streamRoutes() {
	if s.deps.Hub == nil {
		return
	}
	s.stream("GET /api/v1/stream/live", s.streamLive)
	if s.deps.Events != nil {
		s.stream("GET /api/v1/stream/games/{id}", s.streamGame)
	}
}

// SSE stream framing (§11.3).
var (
	retryFrame     = []byte("retry: 3000\n\n") // browsers reconnect 3 s after a drop
	keepaliveFrame = []byte(": keepalive\n\n")
	shutdownFrame  = []byte(": shutdown\n\n")
)

// Why a stream ended (logged), besides the hub's realtime.Reason* values.
const (
	reasonClientGone = "client_gone" // the request context ended
	reasonWriteError = "write_error" // a write failed or passed its deadline
)

// sseStream writes one SSE response.
type sseStream struct {
	w            http.ResponseWriter
	rc           *http.ResponseController
	writeTimeout time.Duration
	keepalive    time.Duration
	hubDone      <-chan struct{}
}

// startSSE sends the stream's headers and the retry line. If the writer
// can't flush, nothing is written and it returns an error for a JSON 500.
//
// The route (s.stream) has already lifted the request's write deadline;
// each write here sets its own instead (SSE_WRITE_TIMEOUT), so a client
// that stops reading is cut off without limiting how long a stream lasts.
func (s *server) startSSE(w http.ResponseWriter, r *http.Request) (*sseStream, error) {
	st := &sseStream{
		w: w, rc: http.NewResponseController(w), hubDone: s.deps.Hub.Done(),
		writeTimeout: orDefault(s.deps.Config.SSEWriteTimeout, 10*time.Second),
		keepalive:    orDefault(s.deps.Config.SSEKeepalive, 20*time.Second),
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no") // nginx: don't buffer
	if r.ProtoMajor == 1 {
		h.Set("Connection", "keep-alive") // HTTP/2 has no Connection header
	}
	// Flushing sends the headers. Checked before any stream byte so a
	// writer that can't flush still gets a proper error response.
	if err := st.rc.Flush(); err != nil {
		for _, k := range []string{"Content-Type", "Cache-Control", "X-Accel-Buffering", "Connection"} {
			h.Del(k)
		}
		if errors.Is(err, http.ErrNotSupported) {
			return nil, errors.New("api: the response writer can't flush; SSE impossible")
		}
		return nil, err
	}
	if err := st.write(retryFrame); err != nil {
		return nil, err
	}
	return st, nil
}

// write sends b and flushes it, within the write timeout.
func (st *sseStream) write(b []byte) error {
	_ = st.rc.SetWriteDeadline(time.Now().Add(st.writeTimeout)) // fails only where deadlines don't exist (tests)
	if _, err := st.w.Write(b); err != nil {
		return err
	}
	return st.rc.Flush()
}

// shutdown tells the client the server is going away, best effort: it
// reconnects after its retry delay either way.
func (st *sseStream) shutdown() { _ = st.write(shutdownFrame) }

// pump forwards sub's frames, with a keepalive comment every interval,
// until the client goes, the hub closes the subscription or shuts down, or
// a write fails. It returns why.
//
// Game frames with an id <= skipThrough are dropped: the client already
// has them. That happens when a game is republished from the start while
// a viewer who has later events (from the store) waits for it, as crash
// recovery does. -1 forwards everything.
func (st *sseStream) pump(ctx context.Context, sub *realtime.Subscriber, skipThrough int64) string {
	keep := time.NewTicker(st.keepalive)
	defer keep.Stop()
	var frames <-chan []byte
	if sub != nil {
		frames = sub.C
	}
	for {
		select {
		case <-ctx.Done():
			return reasonClientGone
		case <-st.hubDone:
			st.shutdown()
			return realtime.ReasonShutdown
		case f, ok := <-frames:
			if !ok {
				reason := sub.CloseReason()
				if reason == realtime.ReasonShutdown {
					st.shutdown()
				}
				return reason
			}
			if skipThrough >= 0 {
				if seq, ok := frameSeq(f); ok && seq <= skipThrough {
					continue
				}
				skipThrough = -1 // seqs only go up: nothing later needs checking
			}
			if err := st.write(f); err != nil {
				return reasonWriteError
			}
		case <-keep.C:
			if err := st.write(keepaliveFrame); err != nil {
				return reasonWriteError
			}
		}
	}
}

// streamLog logs a stream's connect and returns the function that logs
// its end, with how long it lasted and why it ended.
func streamLog(r *http.Request, attrs ...any) func(reason string, more ...any) {
	log := httpx.Logger(r.Context()).With(attrs...)
	start := time.Now()
	log.Info("stream connected")
	return func(reason string, more ...any) {
		log.Info("stream disconnected", append([]any{
			"reason", reason, slog.Float64("duration_s", time.Since(start).Seconds()),
		}, more...)...)
	}
}

func orDefault[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

// frameSeq reads the id of a frame that starts with "id: <seq>\n".
func frameSeq(f []byte) (int64, bool) {
	rest, ok := bytes.CutPrefix(f, []byte("id: "))
	if !ok {
		return 0, false
	}
	line, _, ok := bytes.Cut(rest, []byte("\n"))
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(string(line), 10, 64)
	return n, err == nil
}
