package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baseball-sim/internal/api/ssetest"
	"baseball-sim/internal/config"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// ---------------------------------------------------------------- helpers

// envelopes builds a game's envelopes from..to: game_start, lineups,
// pitches, and game_end as seq n when end is set.
func envelopes(gameID string, from, to int64, end bool) []events.Envelope {
	var out []events.Envelope
	for seq := from; seq <= to; seq++ {
		t := events.TypePitch
		switch {
		case seq == 1:
			t = events.TypeGameStart
		case seq == 2:
			t = events.TypeLineupsAnnounced
		case seq == to && end:
			t = events.TypeGameEnd
		}
		info, _ := events.Lookup(t)
		ev := events.ExampleEvent(info, seq)
		ev.GameID = gameID
		ev.Narration = fmt.Sprintf("%s line %d", gameID, seq)
		out = append(out, ev)
	}
	return out
}

// memEvents is an in-memory EventReader.
type memEvents struct {
	mu     sync.Mutex
	status map[string]string
	log    map[string][]events.Envelope
}

func newMemEvents() *memEvents {
	return &memEvents{status: map[string]string{}, log: map[string][]events.Envelope{}}
}

func (m *memEvents) add(status string, evs ...events.Envelope) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range evs {
		m.log[e.GameID] = append(m.log[e.GameID], e)
		m.status[e.GameID] = status
	}
}

func (m *memEvents) setStatus(id, status string) {
	m.mu.Lock()
	m.status[id] = status
	m.mu.Unlock()
}

func (m *memEvents) GameStatus(_ context.Context, id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.status[id]
	if !ok {
		return "", store.ErrNotFound
	}
	return s, nil
}

func (m *memEvents) LastSeq(_ context.Context, id string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return int64(len(m.log[id])), nil
}

func (m *memEvents) ListEventsAfter(_ context.Context, id string, after int64, limit int) ([]events.Envelope, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	evs := m.log[id]
	from := min(int(after), len(evs))
	return slices.Clone(evs[from:min(from+limit, len(evs))]), nil
}

type streamEnv struct {
	hub *realtime.Hub
	evs *memEvents
	srv *httptest.Server
	h   http.Handler
}

type envOpts struct {
	hub         realtime.Options
	keepalive   time.Duration
	replayLimit int
	events      EventReader
}

func newStreamEnv(t *testing.T, o envOpts) *streamEnv {
	t.Helper()
	o.hub.Logger = discardLogger()
	e := &streamEnv{hub: realtime.NewHub(o.hub), evs: newMemEvents()}
	var reader EventReader = e.evs
	if o.events != nil {
		reader = o.events
	}
	e.h = New(Deps{
		Logger: discardLogger(), Hub: e.hub, Events: reader, StreamPoll: 10 * time.Millisecond,
		Config: config.Config{SSEKeepalive: orDefault(o.keepalive, time.Minute), SSEReplayLimit: o.replayLimit, SSEWriteTimeout: 5 * time.Second},
	})
	e.srv = httptest.NewServer(e.h)
	t.Cleanup(func() {
		e.hub.Close()
		e.srv.Close()
	})
	return e
}

func (e *streamEnv) publish(evs ...events.Envelope) {
	for _, ev := range evs {
		e.hub.Publish(ev)
	}
}

// open connects to path; cancel disconnects.
func (e *streamEnv) open(t *testing.T, path string, hdr map[string]string) (*ssetest.Reader, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, e.srv.URL+path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		cancel()
		t.Fatalf("status %d, content type %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	for k, want := range map[string]string{"Cache-Control": "no-cache", "X-Accel-Buffering": "no"} {
		if got := res.Header.Get(k); got != want {
			t.Errorf("%s: %q, want %q", k, got, want)
		}
	}
	t.Cleanup(func() {
		cancel()
		res.Body.Close()
	})
	rd := ssetest.NewReader(res.Body)
	if rec := next(t, rd); rec.Retry != "3000" {
		t.Fatalf("first record %+v, want retry: 3000", rec)
	}
	return rd, cancel
}

const wait = 5 * time.Second

func next(t *testing.T, rd *ssetest.Reader) ssetest.Record {
	t.Helper()
	rec, err := rd.NextEvent(wait)
	if err != nil {
		t.Fatalf("reading the stream: %v", err)
	}
	return rec
}

// envelope checks a game-stream record: id = seq, the event name matches
// the type, and data parses as that envelope.
func envelope(t *testing.T, rec ssetest.Record) events.Envelope {
	t.Helper()
	var env struct {
		Seq  int64       `json:"seq"`
		Type events.Type `json:"type"`
	}
	if err := json.Unmarshal([]byte(rec.Data), &env); err != nil {
		t.Fatalf("data %q: %v", rec.Data, err)
	}
	if !rec.HasID || rec.ID != strconv.FormatInt(env.Seq, 10) {
		t.Fatalf("record id %q for seq %d", rec.ID, env.Seq)
	}
	want := map[events.Type]string{events.TypeGameStart: "game_start", events.TypeGameEnd: "game_end"}[env.Type]
	if want == "" {
		want = "play"
	}
	if rec.Event != want {
		t.Fatalf("seq %d (%s): event %q, want %q", env.Seq, env.Type, rec.Event, want)
	}
	return events.Envelope{Seq: env.Seq, Type: env.Type}
}

// seqs reads n game-stream records and returns their seqs.
func seqs(t *testing.T, rd *ssetest.Reader, n int) []int64 {
	t.Helper()
	out := make([]int64, n)
	for i := range out {
		out[i] = envelope(t, next(t, rd)).Seq
	}
	return out
}

func wantSeqs(t *testing.T, got []int64, from, to int64) {
	t.Helper()
	if int64(len(got)) != to-from+1 {
		t.Fatalf("%d events, want %d..%d", len(got), from, to)
	}
	for i, s := range got {
		if s != from+int64(i) {
			t.Fatalf("event %d is seq %d, want %d", i, s, from+int64(i))
		}
	}
}

type gameSnap struct {
	State  *events.StateSnapshot `json:"state"`
	Events []json.RawMessage     `json:"events"`
	Status string                `json:"status"`
}

func snapshot(t *testing.T, rec ssetest.Record, wantID int64) gameSnap {
	t.Helper()
	if rec.Event != "snapshot" || rec.ID != strconv.FormatInt(wantID, 10) {
		t.Fatalf("record %q id %q, want a snapshot with id %d", rec.Event, rec.ID, wantID)
	}
	var s gameSnap
	if err := json.Unmarshal([]byte(rec.Data), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// eventually polls cond until it holds or 2 s pass.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting: %s", what)
}

// ---------------------------------------------------------------- live stream

func TestLiveStream(t *testing.T) {
	e := newStreamEnv(t, envOpts{})
	e.publish(envelopes("G1", 1, 3, false)...)
	e.publish(envelopes("G2", 1, 3, false)...)

	rd, _ := e.open(t, "/api/v1/stream/live", nil)
	rec := next(t, rd)
	var snap realtime.LiveSnapshot
	if err := json.Unmarshal([]byte(rec.Data), &snap); err != nil || rec.Event != "snapshot" || rec.HasID {
		t.Fatalf("snapshot record %+v: %v", rec, err)
	}
	if len(snap.Games) != 2 || snap.Games[0].G != "G1" || snap.Games[1].G != "G2" || snap.Games[0].LastSeq != 3 || snap.Slot != nil {
		t.Fatalf("snapshot %+v", snap)
	}

	// Interleaved games, and game_start / game_end by name.
	e.publish(envelopes("G1", 4, 4, false)...)
	e.publish(envelopes("G3", 1, 1, false)...)
	e.publish(envelopes("G2", 4, 4, true)...)
	for _, want := range []struct{ g, event string }{{"G1", "play"}, {"G3", "game_start"}, {"G2", "game_end"}} {
		rec := next(t, rd)
		var s struct {
			G string `json:"g"`
		}
		_ = json.Unmarshal([]byte(rec.Data), &s)
		if rec.HasID || rec.Event != want.event || s.G != want.g {
			t.Fatalf("record %+v, want %s from %s with no id", rec, want.event, want.g)
		}
	}
}

func TestLiveFilter(t *testing.T) {
	e := newStreamEnv(t, envOpts{})
	for _, g := range []string{"G1", "G2", "G3"} {
		e.publish(envelopes(g, 1, 2, false)...)
	}
	rd, _ := e.open(t, "/api/v1/stream/live?games=G1,%20G2%20,G1,,", nil)
	var snap realtime.LiveSnapshot
	_ = json.Unmarshal([]byte(next(t, rd).Data), &snap)
	if len(snap.Games) != 2 || snap.Games[0].G != "G1" || snap.Games[1].G != "G2" {
		t.Fatalf("filtered snapshot %+v", snap.Games)
	}
	e.publish(envelopes("G3", 3, 3, false)...)
	e.publish(envelopes("G2", 3, 3, false)...)
	if rec := next(t, rd); !json.Valid([]byte(rec.Data)) || !contains(rec.Data, `"g":"G2"`) {
		t.Fatalf("got %s, want G2's event (G3 is filtered out)", rec.Data)
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func TestLiveFilterParsing(t *testing.T) {
	if f := liveFilter(""); f != nil {
		t.Errorf("empty: %v", f)
	}
	if f := liveFilter(" , ,"); f != nil {
		t.Errorf("blank IDs: %v", f)
	}
	if f := liveFilter("a, b ,a"); !slices.Equal(f, []string{"a", "b"}) {
		t.Errorf("dedupe: %v", f)
	}
	var many []byte
	for i := range 80 {
		many = fmt.Appendf(many, "g%d,", i)
	}
	if f := liveFilter(string(many)); len(f) != maxLiveFilter {
		t.Errorf("cap: %d IDs", len(f))
	}
}

func TestLiveReconnectGetsFreshSnapshot(t *testing.T) {
	e := newStreamEnv(t, envOpts{})
	e.publish(envelopes("G1", 1, 2, false)...)
	rd, cancel := e.open(t, "/api/v1/stream/live", nil)
	next(t, rd)
	cancel()
	e.publish(envelopes("G1", 3, 9, false)...)
	rd, _ = e.open(t, "/api/v1/stream/live", nil)
	var snap realtime.LiveSnapshot
	_ = json.Unmarshal([]byte(next(t, rd).Data), &snap)
	if len(snap.Games) != 1 || snap.Games[0].LastSeq != 9 {
		t.Fatalf("snapshot after reconnect %+v", snap.Games)
	}
}

func TestKeepalive(t *testing.T) {
	e := newStreamEnv(t, envOpts{keepalive: 50 * time.Millisecond})
	e.evs.add(store.StatusFinal, envelopes("F", 1, 3, true)...)
	for _, path := range []string{"/api/v1/stream/live", "/api/v1/stream/games/F"} {
		rd, _ := e.open(t, path, nil)
		next(t, rd) // the snapshot
		start := time.Now()
		for range 3 {
			rec, err := rd.Next(time.Second)
			if err != nil || !rec.IsComment() || rec.Comment != "keepalive" {
				t.Fatalf("%s: %+v %v, want a keepalive", path, rec, err)
			}
		}
		if d := time.Since(start); d > 300*time.Millisecond {
			t.Errorf("%s: 3 keepalives took %v at a 50ms interval", path, d)
		}
	}
}

// blockingWriter is a ResponseWriter whose writes block, after the first
// `free` ones, until release is closed: a client that stopped reading.
type blockingWriter struct {
	hdr     http.Header
	free    int32
	writes  atomic.Int32
	release chan struct{}
}

func (w *blockingWriter) Header() http.Header { return w.hdr }
func (w *blockingWriter) WriteHeader(int)     {}
func (w *blockingWriter) Flush()              {}
func (w *blockingWriter) Write(b []byte) (int, error) {
	if w.writes.Add(1) > w.free {
		<-w.release
	}
	return len(b), nil
}

func TestSlowLiveClientIsDropped(t *testing.T) {
	e := newStreamEnv(t, envOpts{hub: realtime.Options{SubscriberBuffer: 4}})
	good, _ := e.open(t, "/api/v1/stream/live", nil)
	next(t, good)

	// retry and snapshot get through; then the client stops reading.
	slow := &blockingWriter{hdr: http.Header{}, free: 2, release: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		e.h.ServeHTTP(slow, httptest.NewRequest(http.MethodGet, "/api/v1/stream/live", nil).WithContext(ctx))
		close(done)
	}()
	eventually(t, "slow client subscribed", func() bool { return e.hub.Stats().LiveSubscribers == 2 })

	for i, ev := range envelopes("G1", 1, 20, false) {
		e.publish(ev)
		if rec := next(t, good); !contains(rec.Data, fmt.Sprintf(`"seq":%d`, i+1)) {
			t.Fatalf("good client got %s", rec.Data)
		}
	}
	if st := e.hub.Stats(); st.SlowDisconnects != 1 || st.LiveSubscribers != 1 {
		t.Fatalf("stats %+v: want the slow client dropped", st)
	}
	close(slow.release)
	select {
	case <-done:
	case <-time.After(wait):
		t.Fatal("slow client's handler didn't return")
	}
}

func TestCancelUnsubscribes(t *testing.T) {
	e := newStreamEnv(t, envOpts{})
	e.publish(envelopes("G1", 1, 2, false)...)
	_, cancelLive := e.open(t, "/api/v1/stream/live", nil)
	_, cancelGame := e.open(t, "/api/v1/stream/games/G1", nil)
	if st := e.hub.Stats(); st.LiveSubscribers != 1 || st.GameSubscribers != 1 {
		t.Fatalf("stats %+v", st)
	}
	cancelLive()
	cancelGame()
	start := time.Now()
	eventually(t, "subscribers gone", func() bool {
		st := e.hub.Stats()
		return st.LiveSubscribers == 0 && st.GameSubscribers == 0
	})
	if d := time.Since(start); d > 100*time.Millisecond {
		t.Logf("unsubscribed after %v (want under 100ms)", d)
	}
}

// plainWriter is a ResponseWriter that can't flush.
type plainWriter struct {
	hdr  http.Header
	code int
	body []byte
}

func (w *plainWriter) Header() http.Header         { return w.hdr }
func (w *plainWriter) WriteHeader(c int)           { w.code = c }
func (w *plainWriter) Write(b []byte) (int, error) { w.body = append(w.body, b...); return len(b), nil }

func TestNoFlusherIs500(t *testing.T) {
	e := newStreamEnv(t, envOpts{})
	e.publish(envelopes("G1", 1, 2, false)...)
	for _, path := range []string{"/api/v1/stream/live", "/api/v1/stream/games/G1"} {
		w := &plainWriter{hdr: http.Header{}}
		e.h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.code != http.StatusInternalServerError || w.hdr.Get("Content-Type") != "application/json" || !json.Valid(w.body) {
			t.Fatalf("%s: %d %q %s", path, w.code, w.hdr.Get("Content-Type"), w.body)
		}
	}
	if st := e.hub.Stats(); st.LiveSubscribers+st.GameSubscribers != 0 {
		t.Fatalf("subscribers left: %+v", st)
	}
}

// ---------------------------------------------------------------- game stream

func TestGameSnapshotThenLive(t *testing.T) {
	e := newStreamEnv(t, envOpts{})
	e.publish(envelopes("G1", 1, 60, false)...)
	rd, _ := e.open(t, "/api/v1/stream/games/G1", nil)
	snap := snapshot(t, next(t, rd), 60)
	if len(snap.Events) != 50 || snap.Status != "live" || snap.State == nil {
		t.Fatalf("snapshot: %d events, status %s", len(snap.Events), snap.Status)
	}
	e.publish(envelopes("G1", 61, 70, true)...)
	wantSeqs(t, seqs(t, rd, 10), 61, 70) // ends with game_end
}

func TestGameResumeFromRing(t *testing.T) {
	e := newStreamEnv(t, envOpts{})
	rdA := func() *ssetest.Reader {
		e.publish(envelopes("G1", 1, 1, false)...)
		rd, _ := e.open(t, "/api/v1/stream/games/G1", map[string]string{"Last-Event-ID": "0"})
		return rd
	}()
	e.publish(envelopes("G1", 2, 100, false)...)
	got := seqs(t, rdA, 100)

	// Disconnect, 50 more, reconnect where it left off.
	e.publish(envelopes("G1", 101, 150, false)...)
	rd, _ := e.open(t, "/api/v1/stream/games/G1", map[string]string{"Last-Event-ID": "100"})
	got = append(got, seqs(t, rd, 50)...)
	wantSeqs(t, got, 1, 150)
}

func TestGameResumeFromStoreAndRing(t *testing.T) {
	// The real store, as the runner leaves it: every event persisted.
	st, gameID := storedGame(t, 800, store.StatusInProgress)
	evs, _ := st.ListEventsAfter(context.Background(), gameID, 0, 1000)
	e := newStreamEnv(t, envOpts{hub: realtime.Options{RingSize: 500}, events: st})
	e.publish(evs...)

	rd, _ := e.open(t, "/api/v1/stream/games/"+gameID, map[string]string{"Last-Event-ID": "100"})
	var got []int64
	for range 700 {
		rec := next(t, rd)
		env := envelope(t, rec)
		// Frames from the store are byte-for-byte the live ones.
		want, _ := json.Marshal(evs[env.Seq-1])
		if rec.Data != string(want) {
			t.Fatalf("seq %d differs from the live envelope:\n%s\n%s", env.Seq, rec.Data, want)
		}
		got = append(got, env.Seq)
	}
	wantSeqs(t, got, 101, 800)
	// And it carries on live.
	more := envelopes(gameID, 801, 801, true)
	e.publish(more...)
	wantSeqs(t, seqs(t, rd, 1), 801, 801)
}

func TestGameGapOverReplayLimitGetsSnapshot(t *testing.T) {
	e := newStreamEnv(t, envOpts{hub: realtime.Options{RingSize: 100}, replayLimit: 200})
	evs := envelopes("G1", 1, 800, false)
	e.evs.add(store.StatusInProgress, evs...)
	e.publish(evs...)
	rd, _ := e.open(t, "/api/v1/stream/games/G1", map[string]string{"Last-Event-ID": "100"})
	snapshot(t, next(t, rd), 800)

	// The same without the hub: a snapshot from the store.
	e.evs.add(store.StatusFinal, envelopes("F", 1, 800, true)...)
	rd, _ = e.open(t, "/api/v1/stream/games/F", map[string]string{"Last-Event-ID": "100"})
	if s := snapshot(t, next(t, rd), 800); s.Status != "final" || len(s.Events) != 50 {
		t.Fatalf("stored snapshot: %s, %d events", s.Status, len(s.Events))
	}
}

func TestGameUnknownIs404(t *testing.T) {
	e := newStreamEnv(t, envOpts{})
	ts := testServer{h: e.h}
	wantError(t, ts.do(http.MethodGet, "/api/v1/stream/games/nope", nil), http.StatusNotFound, "not_found")
}

func TestFinalGameFromStore(t *testing.T) {
	e := newStreamEnv(t, envOpts{keepalive: 20 * time.Millisecond})
	e.evs.add(store.StatusFinal, envelopes("F", 1, 120, true)...)

	rd, _ := e.open(t, "/api/v1/stream/games/F", nil)
	snap := snapshot(t, next(t, rd), 120)
	if snap.Status != "final" || len(snap.Events) != 50 || snap.State == nil {
		t.Fatalf("snapshot %s, %d events", snap.Status, len(snap.Events))
	}
	var last struct{ Seq int64 }
	_ = json.Unmarshal(snap.Events[49], &last)
	if last.Seq != 120 {
		t.Fatalf("snapshot ends at %d", last.Seq)
	}
	if rec, err := rd.Next(time.Second); err != nil || !rec.IsComment() {
		t.Fatalf("after a final snapshot: %+v %v, want keepalives only", rec, err)
	}

	rd, _ = e.open(t, "/api/v1/stream/games/F?lastEventId=100", nil)
	wantSeqs(t, seqs(t, rd, 20), 101, 120)
}

// After a restart the hub is empty but the events are stored: a viewer
// resumes from the store, then from the hub once the game is recovered
// and republished, with no gap and no repeat.
func TestResumeAfterRestart(t *testing.T) {
	e := newStreamEnv(t, envOpts{})
	evs := envelopes("G1", 1, 320, false)
	e.evs.add(store.StatusInProgress, evs[:300]...)

	rd, _ := e.open(t, "/api/v1/stream/games/G1", map[string]string{"Last-Event-ID": "250"})
	got := seqs(t, rd, 50)
	// Recovery republishes the game from the start. The stream picks it up
	// while the ring is still behind the viewer (at 100 of its 300), so it
	// must skip what the viewer already has.
	e.publish(evs[:100]...)
	eventually(t, "the stream subscribes", func() bool { return e.hub.Stats().GameSubscribers == 1 })
	e.publish(evs[100:]...)
	got = append(got, seqs(t, rd, 20)...)
	wantSeqs(t, got, 251, 320)
}

func TestScheduledGameWaitsForStart(t *testing.T) {
	e := newStreamEnv(t, envOpts{})
	e.evs.setStatus("S1", store.StatusScheduled)
	rd, _ := e.open(t, "/api/v1/stream/games/S1", nil)
	snap := snapshot(t, next(t, rd), 0)
	if snap.Status != "scheduled" || snap.State != nil || snap.Events == nil || len(snap.Events) != 0 {
		t.Fatalf("scheduled snapshot %+v", snap)
	}
	e.publish(envelopes("S1", 1, 5, false)...)
	got := seqs(t, rd, 5)
	wantSeqs(t, got, 1, 5)
}

// A scheduled game that runs without the hub (fast mode) still reaches its
// viewers, from the store, once it's final.
func TestWaitingStreamNoticesGameEndedWithoutHub(t *testing.T) {
	e := newStreamEnv(t, envOpts{})
	e.evs.setStatus("S1", store.StatusScheduled)
	rd, _ := e.open(t, "/api/v1/stream/games/S1", nil)
	snapshot(t, next(t, rd), 0)
	e.evs.add(store.StatusFinal, envelopes("S1", 1, 30, true)...)
	wantSeqs(t, seqs(t, rd, 30), 1, 30)
}

// Viewers reconnect again and again while the game publishes; together
// they see every event exactly once, in order. Run with -race.
func TestReconnectWhilePublishing(t *testing.T) {
	const total = 2000
	// No snapshots: every reconnect must replay.
	e := newStreamEnv(t, envOpts{hub: realtime.Options{RingSize: 50}, replayLimit: 1 << 30})
	evs := envelopes("G1", 1, total, true)
	e.evs.add(store.StatusInProgress, evs[0])
	e.publish(evs[0])

	go func() {
		for _, ev := range evs[1:] {
			e.evs.add(store.StatusInProgress, ev) // stored before it's published, as the runner's buffer is short
			e.publish(ev)
			if ev.Seq%100 == 0 {
				time.Sleep(time.Millisecond)
			}
		}
	}()

	var got []int64
	for last := int64(0); last < total; {
		rd, cancel := e.open(t, "/api/v1/stream/games/G1", map[string]string{"Last-Event-ID": strconv.FormatInt(last, 10)})
		for range 1 + len(got)%173 { // read a few, then drop
			rec, err := rd.NextEvent(wait)
			if errors.Is(err, io.EOF) {
				break // the hub dropped a client that fell behind: it reconnects
			}
			if err != nil {
				t.Fatal(err)
			}
			s := envelope(t, rec).Seq
			got = append(got, s)
			last = s
			if last == total {
				break
			}
		}
		cancel()
	}
	wantSeqs(t, got, 1, total)
}

// storedGame creates a game in a real store with n stored events.
func storedGame(t *testing.T, n int64, status string) (*store.Store, string) {
	t.Helper()
	ctx := context.Background()
	st := storetest.New(t)
	teams := storetest.League(t, st, 2)
	const id = "EX-STREAM"
	if err := st.W.CreateGame(ctx, db.CreateGameParams{
		ID: id, Kind: "exhibition", AwayTeamID: teams[0], HomeTeamID: teams[1], Seed: 1,
		EngineVersion: "test", SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: "{}",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.W.UpdateGameStatus(ctx, db.UpdateGameStatusParams{Status: status, ID: id}); err != nil {
		t.Fatal(err)
	}
	for _, env := range envelopes(id, 1, n, false) {
		row, err := store.EnvelopeToRow(env)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.W.InsertGameEvent(ctx, store.InsertEventParams(row)); err != nil {
			t.Fatal(err)
		}
	}
	return st, id
}
