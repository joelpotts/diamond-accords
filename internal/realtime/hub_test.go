package realtime_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/realtime"
)

// game builds a game's envelopes: game_start, lineups, then pitches,
// ending with game_end when end is true.
func game(id string, n int, end bool) []events.Envelope {
	var out []events.Envelope
	add := func(t events.Type) {
		info, _ := events.Lookup(t)
		ev := events.ExampleEvent(info, int64(len(out)+1))
		ev.GameID = id
		ev.Narration = fmt.Sprintf("%s line %d", id, len(out)+1)
		out = append(out, ev)
	}
	add(events.TypeGameStart)
	add(events.TypeLineupsAnnounced)
	for len(out) < n-1 {
		add(events.TypePitch)
	}
	if len(out) < n {
		if end {
			add(events.TypeGameEnd)
		} else {
			add(events.TypePitch)
		}
	}
	return out[:n]
}

func publishAll(h *realtime.Hub, evs []events.Envelope) {
	for _, ev := range evs {
		h.Publish(ev)
	}
}

// frameID reads a frame's id: line, or -1.
func frameID(f []byte) int64 {
	for _, line := range strings.Split(string(f), "\n") {
		if v, ok := strings.CutPrefix(line, "id: "); ok {
			n, _ := strconv.ParseInt(v, 10, 64)
			return n
		}
	}
	return -1
}

func frameEvent(f []byte) string {
	for _, line := range strings.Split(string(f), "\n") {
		if v, ok := strings.CutPrefix(line, "event: "); ok {
			return v
		}
	}
	return ""
}

func frameData(t *testing.T, f []byte, v any) {
	t.Helper()
	for _, line := range strings.Split(string(f), "\n") {
		if d, ok := strings.CutPrefix(line, "data: "); ok {
			if err := json.Unmarshal([]byte(d), v); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("no data line")
}

// drain reads every queued frame without blocking.
func drain(s *realtime.Subscriber) (frames [][]byte, closed bool) {
	for {
		select {
		case f, ok := <-s.C:
			if !ok {
				return frames, true
			}
			frames = append(frames, f)
		default:
			return frames, false
		}
	}
}

func TestEncodeFrame(t *testing.T) {
	seq := int64(183)
	if got := string(realtime.EncodeFrame("play", &seq, []byte(`{"a":1}`))); got != "id: 183\nevent: play\ndata: {\"a\":1}\n\n" {
		t.Errorf("with id: %q", got)
	}
	if got := string(realtime.EncodeFrame("play", nil, []byte(`{}`))); got != "event: play\ndata: {}\n\n" {
		t.Errorf("without id: %q", got)
	}
	if got := string(realtime.EncodeFrame("x", nil, []byte("a\nb"))); got != "event: x\ndata: a\ndata: b\n\n" {
		t.Errorf("newline: %q", got)
	}
}

func TestPublishNeverBlocks(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	evs := game("G", 2, false)
	publishAll(h, evs)
	sub, _, err := h.SubscribeGame("G", 2) // never reads
	if err != nil {
		t.Fatal(err)
	}
	info, _ := events.Lookup(events.TypePitch)
	start := time.Now()
	for i := range 10_000 {
		ev := events.ExampleEvent(info, int64(3+i))
		ev.GameID = "G"
		h.Publish(ev)
	}
	// Typically ~10ms. Blocking on the reader that never reads would take
	// forever, so the limit only needs to be far below that: it's loose
	// enough for `go test ./...` running every package at once.
	limit := time.Second
	if raceEnabled {
		limit *= 5
	}
	if d := time.Since(start); d > limit {
		t.Errorf("10,000 publishes took %v", d)
	}
	frames, closed := drain(sub)
	if len(frames) != 256 || !closed {
		t.Fatalf("slow subscriber got %d frames, closed %v", len(frames), closed)
	}
	if h.Stats().SlowDisconnects != 1 {
		t.Errorf("stats %+v", h.Stats())
	}
}

func TestEncodeOnceSameBytes(t *testing.T) {
	for _, n := range []int{1, 1000} {
		var calls atomic.Int64
		h := realtime.NewHub(realtime.Options{Encode: func(v any) ([]byte, error) {
			calls.Add(1)
			return json.Marshal(v)
		}})
		publishAll(h, game("G", 3, false))
		var subs []*realtime.Subscriber
		for range n {
			s, _, _ := h.SubscribeGame("G", 3)
			l, _ := h.SubscribeLive(nil)
			subs = append(subs, s, l)
		}
		info, _ := events.Lookup(events.TypePitch)
		ev := events.ExampleEvent(info, 4)
		ev.GameID = "G"
		before := calls.Load()
		h.Publish(ev)
		if got := calls.Load() - before; got != 2 {
			t.Fatalf("%d subscribers: %d encodes for one event, want 2", n, got)
		}
		// Every game subscriber got the same backing array; so did every
		// live subscriber.
		var game0, live0 []byte
		for i, s := range subs {
			f := <-s.C
			first := &game0
			if i%2 == 1 {
				first = &live0
			}
			if *first == nil {
				*first = f
			} else if &(*first)[0] != &f[0] {
				t.Fatalf("subscriber %d got a different copy", i)
			}
		}
	}
}

func TestSlowSubscriberDoesNotAffectOthers(t *testing.T) {
	h := realtime.NewHub(realtime.Options{SubscriberBuffer: 4})
	evs := game("G", 50, false)
	publishAll(h, evs[:2])
	slow, _, _ := h.SubscribeGame("G", 2)
	fast, _, _ := h.SubscribeGame("G", 2)
	var got []int64
	for _, ev := range evs[2:] {
		h.Publish(ev)
		f := <-fast.C
		got = append(got, frameID(f))
	}
	for i, s := range got {
		if s != int64(i+3) {
			t.Fatalf("fast subscriber frame %d has seq %d", i, s)
		}
	}
	if frames, closed := drain(slow); !closed || len(frames) != 4 || slow.CloseReason() != realtime.ReasonSlow {
		t.Fatalf("slow subscriber: %d frames, closed %v (%q)", len(frames), closed, slow.CloseReason())
	}
}

func TestResume(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	publishAll(h, game("G", 600, false))

	_, b, err := h.SubscribeGame("G", 150)
	if err != nil || b.FromDB != nil || len(b.Frames) != 450 || frameID(b.Frames[0]) != 151 || frameID(b.Frames[449]) != 600 {
		t.Fatalf("resume from 150: %v, fromDB %v, %d frames", err, b.FromDB, len(b.Frames))
	}
	_, b, _ = h.SubscribeGame("G", 50)
	if b.FromDB == nil || *b.FromDB != (realtime.SeqRange{After: 50, UpTo: 100}) ||
		len(b.Frames) != 500 || frameID(b.Frames[0]) != 101 {
		t.Fatalf("resume from 50: fromDB %v, %d frames", b.FromDB, len(b.Frames))
	}
	_, b, _ = h.SubscribeGame("G", 600)
	if b.FromDB != nil || len(b.Frames) != 0 {
		t.Fatalf("up to date: %+v", b)
	}
	if _, _, err := h.SubscribeGame("nope", -1); !errors.Is(err, realtime.ErrGameNotLive) {
		t.Fatalf("unknown game: %v", err)
	}
}

func TestGameSnapshot(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	evs := game("G", 80, false)
	publishAll(h, evs)
	_, b, _ := h.SubscribeGame("G", -1)
	if len(b.Frames) != 1 || frameEvent(b.Frames[0]) != "snapshot" || frameID(b.Frames[0]) != 80 {
		t.Fatalf("snapshot frames %q", b.Frames)
	}
	var snap struct {
		State  events.StateSnapshot `json:"state"`
		Events []events.Envelope    `json:"events"`
		Status string               `json:"status"`
	}
	frameData(t, b.Frames[0], &snap)
	if len(snap.Events) != 50 || snap.Events[0].Seq != 31 || snap.Events[49].Seq != 80 || snap.Status != "live" ||
		snap.State != evs[79].State {
		t.Fatalf("snapshot: %d events from %d, status %s", len(snap.Events), snap.Events[0].Seq, snap.Status)
	}
}

// Subscribing while the game publishes never loses or repeats a seq.
func TestBacklogHandoff(t *testing.T) {
	n := 1000
	if testing.Short() {
		n = 200
	}
	for i := range n {
		h := realtime.NewHub(realtime.Options{SubscriberBuffer: 1024})
		evs := game("G", 60, false)
		publishAll(h, evs[:2])
		done := make(chan struct{})
		go func() {
			publishAll(h, evs[2:])
			close(done)
		}()
		after := int64(i % 3) // 0, 1 or 2: whatever the browser last saw
		sub, b, err := h.SubscribeGame("G", after)
		if err != nil {
			t.Fatal(err)
		}
		<-done
		frames, _ := drain(sub)
		next := after + 1
		for _, f := range append(b.Frames, frames...) {
			if s := frameID(f); s != next {
				t.Fatalf("iteration %d: seq %d, want %d", i, s, next)
			}
			next++
		}
		if next != 61 {
			t.Fatalf("iteration %d: stopped at %d", i, next-1)
		}
	}
}

func TestLiveFilterSnapshotAndSlot(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	team := func(id string) realtime.TeamInfo {
		return realtime.TeamInfo{ID: id, Abbrev: strings.ToUpper(id), Colors: [2]string{"#000", "#fff"}}
	}
	for _, g := range []string{"G1", "G2", "G3"} {
		h.Describe(g, realtime.GameInfo{Away: team(g + "a"), Home: team(g + "h")})
		publishAll(h, game(g, 9, false))
	}
	h.PublishSlot(realtime.SlotInfo{StartsAt: "2026-04-01T19:00:00Z"})

	sub, snapFrame := h.SubscribeLive([]string{"G1", "G3"})
	var snap realtime.LiveSnapshot
	frameData(t, snapFrame, &snap)
	if len(snap.Games) != 2 || snap.Games[0].G != "G1" || snap.Games[1].G != "G3" || snap.Slot == nil {
		t.Fatalf("snapshot %+v", snap)
	}
	g1 := snap.Games[0]
	if len(g1.Lines) != 5 || g1.Lines[4] != "G1 line 9" || g1.LastSeq != 9 || g1.Away.Abbrev != "G1A" || g1.Status != "live" {
		t.Fatalf("G1 tile %+v", g1)
	}

	for _, g := range []string{"G1", "G2", "G3"} {
		info, _ := events.Lookup(events.TypePitch)
		ev := events.ExampleEvent(info, 10)
		ev.GameID = g
		h.Publish(ev)
	}
	frames, _ := drain(sub)
	var gotGames []string
	for _, f := range frames {
		var s realtime.Summary
		frameData(t, f, &s)
		gotGames = append(gotGames, s.G)
		if frameID(f) != -1 {
			t.Error("live frames carry no id")
		}
	}
	if strings.Join(gotGames, ",") != "G1,G3" {
		t.Fatalf("filtered live frames for %v", gotGames)
	}
}

func TestEventNames(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	sub, _ := h.SubscribeLive(nil)
	publishAll(h, game("G", 4, true))
	frames, _ := drain(sub)
	var names []string
	for _, f := range frames {
		names = append(names, frameEvent(f))
	}
	if got := strings.Join(names, ","); got != "game_start,play,play,game_end" {
		t.Fatalf("event names %s", got)
	}
}

func TestGraceAndFinalTiles(t *testing.T) {
	now := time.Date(2026, 4, 1, 19, 0, 0, 0, time.UTC)
	h := realtime.NewHub(realtime.Options{Now: func() time.Time { return now }})
	h.Describe("G", realtime.GameInfo{ScheduledAt: "2026-04-01T19:00:00Z"}) // a scheduled game
	publishAll(h, game("G", 10, true))
	sub, _, err := h.SubscribeGame("G", 10)
	if err != nil {
		t.Fatalf("within grace: %v", err)
	}
	now = now.Add(3 * time.Minute)
	h.Sweep()
	if _, closed := drain(sub); !closed || sub.CloseReason() != realtime.ReasonEnded {
		t.Errorf("subscriber not closed when the topic ended (%q)", sub.CloseReason())
	}
	if _, _, err := h.SubscribeGame("G", 10); !errors.Is(err, realtime.ErrGameNotLive) {
		t.Fatalf("after grace: %v", err)
	}

	// The Final tile stays on the Live Board until the next slot.
	_, snapFrame := h.SubscribeLive(nil)
	var snap realtime.LiveSnapshot
	frameData(t, snapFrame, &snap)
	if len(snap.Games) != 1 || snap.Games[0].Status != "final" {
		t.Fatalf("final tile: %+v", snap.Games)
	}
	h.PublishSlot(realtime.SlotInfo{StartsAt: "2026-04-01T20:00:00Z"})
	_, snapFrame = h.SubscribeLive(nil)
	frameData(t, snapFrame, &snap)
	if len(snap.Games) != 0 {
		t.Fatalf("final tile survived the next slot: %+v", snap.Games)
	}
}

func TestClose(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	publishAll(h, game("G", 3, false))
	g, _, _ := h.SubscribeGame("G", 3)
	l, _ := h.SubscribeLive(nil)
	select {
	case <-h.Done():
		t.Fatal("Done closed before Close")
	default:
	}
	h.Close()
	for _, s := range []*realtime.Subscriber{g, l} {
		if _, closed := drain(s); !closed || s.CloseReason() != realtime.ReasonShutdown {
			t.Fatalf("subscriber open after Close (%q)", s.CloseReason())
		}
	}
	<-h.Done()
	h.Close()                           // twice is fine
	publishAll(h, game("G2", 3, false)) // no panic, no effect
	h.PublishSlot(realtime.SlotInfo{})
	if late, _ := h.SubscribeLive(nil); late != nil {
		if _, closed := drain(late); !closed {
			t.Fatal("subscriber after Close is open")
		}
	}
	h.Unsubscribe(g) // harmless after close
}

// 15 games publishing at once, 50 Live viewers: every viewer sees every
// game's events in order. (1,000 events a game; 200 with -short, which CI
// runs under the slow race detector.)
func TestConcurrentGames(t *testing.T) {
	perGame := 1000
	if testing.Short() {
		perGame = 200
	}
	h := realtime.NewHub(realtime.Options{SubscriberBuffer: 20_000})
	var subs []*realtime.Subscriber
	for range 50 {
		s, _ := h.SubscribeLive(nil)
		subs = append(subs, s)
	}
	var wg sync.WaitGroup
	for g := range 15 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			publishAll(h, game(fmt.Sprintf("G%02d", g), perGame, false))
		}()
	}
	wg.Wait()
	for i, s := range subs {
		frames, closed := drain(s)
		if closed || len(frames) != 15*perGame {
			t.Fatalf("viewer %d: %d frames, closed %v", i, len(frames), closed)
		}
		last := map[string]int64{}
		for _, f := range frames {
			var sum realtime.Summary
			frameData(t, f, &sum)
			if sum.Seq != last[sum.G]+1 {
				t.Fatalf("viewer %d: %s seq %d after %d", i, sum.G, sum.Seq, last[sum.G])
			}
			last[sum.G] = sum.Seq
		}
	}
}

func TestOutOfOrderIsDropped(t *testing.T) {
	h := realtime.NewHub(realtime.Options{Logger: discard()})
	evs := game("G", 5, false)
	publishAll(h, evs)
	h.Publish(evs[2]) // a repeat
	_, b, _ := h.SubscribeGame("G", 0)
	if len(b.Frames) != 5 || frameID(b.Frames[4]) != 5 {
		t.Fatalf("%d frames", len(b.Frames))
	}
}

func TestUnsubscribe(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	publishAll(h, game("G", 2, false))
	s, _, _ := h.SubscribeGame("G", 2)
	h.Unsubscribe(s)
	h.Unsubscribe(s)
	if st := h.Stats(); st.GameSubscribers != 0 {
		t.Fatalf("stats %+v", st)
	}
	if _, closed := drain(s); !closed {
		t.Fatal("not closed")
	}
}

func discard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func BenchmarkPublish_500Subs(b *testing.B) {
	h := realtime.NewHub(realtime.Options{SubscriberBuffer: 1 << 20})
	evs := game("G", 2, false)
	publishAll(h, evs)
	for range 250 {
		_, _, _ = h.SubscribeGame("G", 2)
		h.SubscribeLive(nil)
	}
	info, _ := events.Lookup(events.TypePitch)
	ev := events.ExampleEvent(info, 0)
	ev.GameID = "G"
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		ev.Seq = int64(3 + i)
		h.Publish(ev)
	}
}

// A frame built from a stored envelope is the hub's live frame, byte for
// byte (E5.4 sends both on one stream).
func TestEncodeGameFrameMatchesHub(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	evs := game("G", 5, true)
	publishAll(h, evs)
	_, b, _ := h.SubscribeGame("G", 0)
	for i, ev := range evs {
		f, err := realtime.EncodeGameFrame(ev)
		if err != nil || string(f) != string(b.Frames[i]) {
			t.Fatalf("seq %d: %v\n%s\n%s", ev.Seq, err, f, b.Frames[i])
		}
	}
}

func TestUnsubscribeReason(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	publishAll(h, game("G", 2, false))
	s, _, _ := h.SubscribeGame("G", 2)
	h.Unsubscribe(s)
	if _, closed := drain(s); !closed || s.CloseReason() != realtime.ReasonUnsubscribed {
		t.Fatalf("closed %v, reason %q", closed, s.CloseReason())
	}
}

// A Live viewer who is connected when a game starts gets its teams with
// game_start; later events are plain summaries.
func TestLiveGameStartCarriesTeams(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	sub, _ := h.SubscribeLive(nil)
	away := realtime.TeamInfo{ID: "t_1", Abbrev: "PAN", Colors: [2]string{"#000000", "#ffffff"}}
	home := realtime.TeamInfo{ID: "t_2", Abbrev: "MEX", Colors: [2]string{"#111111", "#eeeeee"}}
	h.Describe("G", realtime.GameInfo{Away: away, Home: home, ScheduledAt: "2026-04-01T19:00:00Z"})
	publishAll(h, game("G", 2, false))
	publishAll(h, game("U", 1, false)) // never described
	frames, _ := drain(sub)
	var start struct {
		realtime.Summary
		Away, Home  *realtime.TeamInfo
		ScheduledAt string
	}
	frameData(t, frames[0], &start)
	if start.G != "G" || start.Seq != 1 || start.Away == nil || *start.Away != away || *start.Home != home || start.ScheduledAt != "2026-04-01T19:00:00Z" {
		t.Fatalf("game_start %+v", start)
	}
	for _, f := range frames[1:] {
		if s := string(f); strings.Contains(s, `"away"`) || strings.Contains(s, "scheduledAt") {
			t.Fatalf("unexpected team info in %s", s)
		}
	}
}

// An ad-hoc game's Final tile leaves the Live Board with its topic; a
// scheduled game's stays until the next slot.
func TestSweepDropsAdHocFinalTiles(t *testing.T) {
	now := time.Date(2026, 4, 1, 19, 0, 0, 0, time.UTC)
	h := realtime.NewHub(realtime.Options{Now: func() time.Time { return now }})
	h.Describe("S", realtime.GameInfo{ScheduledAt: "2026-04-01T19:00:00Z"})
	publishAll(h, game("S", 4, true))
	publishAll(h, game("X", 4, true)) // an exhibition: no Describe, no ScheduledAt
	now = now.Add(3 * time.Minute)
	h.Sweep()
	_, snapFrame := h.SubscribeLive(nil)
	var snap realtime.LiveSnapshot
	frameData(t, snapFrame, &snap)
	if len(snap.Games) != 1 || snap.Games[0].G != "S" {
		t.Fatalf("tiles after the sweep: %+v", snap.Games)
	}
}

// After a restart the hub is primed with the last envelopes: a new
// subscriber's snapshot has them, a resume from inside them works, and
// the Live tile is there; nothing is sent to anyone.
func TestRestore(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	live, _ := h.SubscribeLive(nil)
	evs := game("G", 120, false)
	h.Restore("G", nil, evs[70:]) // the last 50
	if frames, _ := drain(live); len(frames) != 0 {
		t.Fatalf("restore sent %d frames", len(frames))
	}
	_, b, err := h.SubscribeGame("G", -1)
	if err != nil {
		t.Fatal(err)
	}
	var snap struct {
		Events []struct{ Seq int64 }
	}
	frameData(t, b.Frames[0], &snap)
	if frameID(b.Frames[0]) != 120 || len(snap.Events) != 50 || snap.Events[0].Seq != 71 {
		t.Fatalf("snapshot id %d with %d events from %d", frameID(b.Frames[0]), len(snap.Events), snap.Events[0].Seq)
	}
	if _, b, _ := h.SubscribeGame("G", 100); len(b.Frames) != 20 || b.FromDB != nil {
		t.Fatalf("resume from 100: %d frames, FromDB %v", len(b.Frames), b.FromDB)
	}
	_, snapFrame := h.SubscribeLive(nil)
	var ls realtime.LiveSnapshot
	frameData(t, snapFrame, &ls)
	if len(ls.Games) != 1 || ls.Games[0].LastSeq != 120 || len(ls.Games[0].Lines) != 5 {
		t.Fatalf("live tile %+v", ls.Games)
	}
	// Live publishing carries on from there.
	h.Publish(game("G", 121, false)[120])
	if _, b, _ := h.SubscribeGame("G", 120); len(b.Frames) != 1 {
		t.Fatalf("after restore and publish: %d frames", len(b.Frames))
	}
	// A topic that has events already is left alone.
	h.Restore("G", nil, evs[:10])
	if _, b, _ := h.SubscribeGame("G", 120); len(b.Frames) != 1 {
		t.Fatal("restore replaced a live topic")
	}
}

// Publish encodes each event twice (envelope and summary), however many
// viewers; snapshots are counted apart.
func TestPublishEncodesTwicePerEvent(t *testing.T) {
	h := realtime.NewHub(realtime.Options{})
	for range 20 {
		h.SubscribeLive(nil)
	}
	publishAll(h, game("G", 1, false))
	for range 30 {
		_, _, _ = h.SubscribeGame("G", -1)
	}
	publishAll(h, game("G", 40, false)[1:])
	st := h.Stats()
	if st.EventsPublished != 40 || st.PublishEncodes != 80 || st.FramesEncoded <= st.PublishEncodes {
		t.Fatalf("stats %+v", st)
	}
}
