package realtime

import (
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/realtime/ring"
)

// ErrGameNotLive is returned by SubscribeGame for a game the hub has no
// topic for: not started, or ended longer ago than the grace period. The
// handler (E5.4) falls back to the stored log.
var ErrGameNotLive = errors.New("realtime: game is not live")

// Options tune a Hub. Zero values take the defaults.
type Options struct {
	SubscriberBuffer int           // frames queued per subscriber before it's dropped; default 256
	RingSize         int           // frames kept per game for resuming; default 500
	SnapshotEvents   int           // envelopes in a game snapshot; default 50
	LiveLines        int           // narration lines per Live Board tile; default 5
	Grace            time.Duration // how long an ended game's topic stays; default 2 min
	Now              func() time.Time
	// Encode marshals messages; tests count calls through it. Default
	// json.Marshal.
	Encode func(v any) ([]byte, error)
	Logger *slog.Logger
}

func (o *Options) defaults() {
	if o.SubscriberBuffer <= 0 {
		o.SubscriberBuffer = 256
	}
	if o.RingSize <= 0 {
		o.RingSize = 500
	}
	if o.SnapshotEvents <= 0 {
		o.SnapshotEvents = 50
	}
	if o.LiveLines <= 0 {
		o.LiveLines = 5
	}
	if o.Grace <= 0 {
		o.Grace = 2 * time.Minute
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Encode == nil {
		o.Encode = json.Marshal
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
}

// Subscriber receives encoded SSE frames on C. The hub closes C when the
// subscriber is dropped (too slow), unsubscribed, its game's topic ends, or
// the hub closes: the handler then ends the response, and the browser's
// EventSource reconnects.
type Subscriber struct {
	C <-chan []byte

	ch     chan []byte
	once   sync.Once
	reason string          // why C was closed; written before the close
	gameID string          // "" for a Live subscriber
	filter map[string]bool // Live: games wanted; nil = all
}

func (h *Hub) newSubscriber(gameID string, filter map[string]bool) *Subscriber {
	ch := make(chan []byte, h.opts.SubscriberBuffer)
	return &Subscriber{C: ch, ch: ch, gameID: gameID, filter: filter}
}

// Why a subscriber's channel was closed (CloseReason).
const (
	ReasonSlow         = "slow"         // its queue was full
	ReasonEnded        = "ended"        // its game's topic expired after the grace period
	ReasonShutdown     = "shutdown"     // the hub closed
	ReasonUnsubscribed = "unsubscribed" // Unsubscribe was called
)

// close closes the channel once, recording why. Callers remove the
// subscriber from its topic first, under the topic lock, so nothing sends
// on it afterwards.
func (s *Subscriber) close(reason string) {
	s.once.Do(func() {
		s.reason = reason
		close(s.ch)
	})
}

// CloseReason says why C was closed (ReasonSlow, ...). Only valid once a
// receive from C has reported it closed.
func (s *Subscriber) CloseReason() string { return s.reason }

// send queues a frame without blocking; false means the queue was full.
func (s *Subscriber) send(frame []byte) bool {
	select {
	case s.ch <- frame:
		return true
	default:
		return false
	}
}

// entry is one event in a game's ring: its SSE frame and its envelope JSON
// (for snapshots).
type entry struct {
	frame, data []byte
}

type gameTopic struct {
	mu      sync.Mutex
	subs    map[*Subscriber]struct{}
	ring    *ring.Buffer[entry]
	state   events.StateSnapshot
	status  string
	names   lineupNames
	endedAt time.Time
}

type liveTopic struct {
	mu     sync.Mutex
	subs   map[*Subscriber]struct{}
	latest map[string]*LiveGameView
	info   map[string]GameInfo
	slot   *SlotInfo
}

// Stats is a snapshot of the hub's counters (E14.1 exports them).
type Stats struct {
	GameSubscribers int
	LiveSubscribers int
	SlowDisconnects int64
	FramesEncoded   int64 // every encode, snapshots included
	ActiveGames     int
	// Published events, and the encodes Publish did for them: 2 per
	// event (envelope and summary) however many viewers there are.
	EventsPublished int64
	PublishEncodes  int64
}

// Hub fans events out to SSE viewers (§11.6). Runners Publish each
// narrated envelope; the game stream's handler (E5.4) subscribes to one
// game, the Live stream's (E5.3) to all of them. Each event is encoded once
// per topic and the same bytes go to every subscriber. Publishing never
// blocks: a subscriber whose queue is full is dropped, never the game.
// Safe for concurrent use.
type Hub struct {
	opts Options

	mu     sync.RWMutex
	games  map[string]*gameTopic
	closed bool
	done   chan struct{} // closed by Close
	live   *liveTopic

	slowDrops atomic.Int64
	encoded   atomic.Int64
	published atomic.Int64
	pubEnc    atomic.Int64
	lastSweep atomic.Int64 // unix nanos
}

// NewHub returns an empty hub.
func NewHub(opts Options) *Hub {
	opts.defaults()
	return &Hub{
		opts:  opts,
		games: map[string]*gameTopic{},
		done:  make(chan struct{}),
		live:  &liveTopic{subs: map[*Subscriber]struct{}{}, latest: map[string]*LiveGameView{}, info: map[string]GameInfo{}},
	}
}

func (h *Hub) encode(v any) []byte {
	b, err := h.opts.Encode(v)
	if err != nil {
		// Our own types always encode; this is a programming error.
		h.opts.Logger.Error("realtime: encode", "err", err)
		return []byte("null")
	}
	h.encoded.Add(1)
	return b
}

// Describe gives a game's teams and schedule for its Live Board tile.
// Call it before the game's first Publish.
func (h *Hub) Describe(gameID string, info GameInfo) {
	h.live.mu.Lock()
	h.live.info[gameID] = info
	if v := h.live.latest[gameID]; v != nil {
		v.Away, v.Home, v.ScheduledAt = info.Away, info.Home, info.ScheduledAt
	}
	h.live.mu.Unlock()
}

// Publish sends one narrated envelope to the game's subscribers and, as a
// summary, to the Live stream's. Never blocks. A no-op after Close.
func (h *Hub) Publish(env events.Envelope) {
	h.sweep()
	t := h.topic(env.GameID)
	if t == nil {
		return // closed
	}

	// The game topic: frame, ring, state, fan-out, all in publish order.
	t.mu.Lock()
	if latest := t.ring.LatestSeq(); latest != 0 && env.Seq != latest+1 {
		// A runner publishes each game's events once, in order; anything
		// else is a bug upstream. Drop it rather than corrupt the ring.
		t.mu.Unlock()
		h.opts.Logger.Error("realtime: event out of order; dropped", "game_id", env.GameID, "seq", env.Seq, "latest", latest)
		return
	}
	if p, ok := env.Payload.(events.LineupsAnnounced); ok {
		t.names = namesFrom(p)
	}
	data := h.encode(env)
	h.pubEnc.Add(1)
	h.published.Add(1)
	frame := gameFrame(env, data)
	t.ring.Push(env.Seq, entry{frame: frame, data: data})
	t.state = env.State
	if env.Type == events.TypeGameEnd {
		t.status, t.endedAt = StatusFinal, h.opts.Now()
	}
	h.fanOut(t.subs, frame, nil)
	summary := Summarize(env, t.names)
	t.mu.Unlock()

	// The Live topic: tile update and summary frame.
	l := h.live
	l.mu.Lock()
	v := l.latest[env.GameID]
	if v == nil {
		info := l.info[env.GameID]
		v = &LiveGameView{G: env.GameID, Status: StatusLive, Away: info.Away, Home: info.Home, ScheduledAt: info.ScheduledAt}
		l.latest[env.GameID] = v
	}
	v.S, v.LastSeq = summary.S, env.Seq
	if summary.Txt != "" {
		v.Lines = append(v.Lines, summary.Txt)
		if len(v.Lines) > h.opts.LiveLines {
			v.Lines = slices.Clone(v.Lines[len(v.Lines)-h.opts.LiveLines:])
		}
	}
	if env.Type == events.TypeGameEnd {
		v.Status = StatusFinal
	}
	var live any = summary
	if env.Type == events.TypeGameStart {
		// A game starting while a viewer is connected needs its tile's
		// teams, which otherwise only the snapshot carries.
		live = gameStartSummary{Summary: summary, Away: teamOrNil(v.Away), Home: teamOrNil(v.Home), ScheduledAt: v.ScheduledAt}
	}
	liveFrame := EncodeFrame(eventName(env.Type), nil, h.encode(live))
	h.pubEnc.Add(1)
	h.fanOut(l.subs, liveFrame, func(s *Subscriber) bool { return s.filter == nil || s.filter[env.GameID] })
	l.mu.Unlock()
}

// gameStartSummary is the Live stream's game_start: the summary plus the
// tile's teams and start time (absent when Describe wasn't called).
type gameStartSummary struct {
	Summary
	Away        *TeamInfo `json:"away,omitempty"`
	Home        *TeamInfo `json:"home,omitempty"`
	ScheduledAt string    `json:"scheduledAt,omitempty"`
}

func teamOrNil(t TeamInfo) *TeamInfo {
	if t.ID == "" {
		return nil
	}
	return &t
}

// Restore primes a game's topic after a restart (crash recovery, E3.4):
// recent are the last envelopes regenerated (in order), lineups the game's
// batting orders for display names. They go into the ring and the Live
// tile without being sent to anyone: viewers reconnect after a restart and
// get them from the snapshot, or resume from Last-Event-ID. A topic that
// already has events is left alone. A no-op after Close.
func (h *Hub) Restore(gameID string, lineups *events.LineupsAnnounced, recent []events.Envelope) {
	if len(recent) == 0 {
		return
	}
	t := h.topic(gameID)
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.ring.LatestSeq() != 0 {
		t.mu.Unlock()
		return
	}
	if lineups != nil {
		t.names = namesFrom(*lineups)
	}
	var lines []string
	for _, env := range recent {
		data := h.encode(env)
		t.ring.Push(env.Seq, entry{frame: gameFrame(env, data), data: data})
		t.state = env.State
		if env.Type == events.TypeGameEnd {
			t.status, t.endedAt = StatusFinal, h.opts.Now()
		}
		if txt := Summarize(env, t.names).Txt; txt != "" {
			lines = append(lines, txt)
		}
	}
	last := recent[len(recent)-1]
	summary := Summarize(last, t.names)
	status := t.status
	t.mu.Unlock()

	l := h.live
	l.mu.Lock()
	info := l.info[gameID]
	if len(lines) > h.opts.LiveLines {
		lines = lines[len(lines)-h.opts.LiveLines:]
	}
	if lines == nil {
		lines = []string{}
	}
	l.latest[gameID] = &LiveGameView{
		G: gameID, Status: status, Away: info.Away, Home: info.Home, ScheduledAt: info.ScheduledAt,
		S: summary.S, LastSeq: last.Seq, Lines: lines,
	}
	l.mu.Unlock()
}

// topic returns the game's topic, creating it on first use; nil after
// Close.
func (h *Hub) topic(gameID string) *gameTopic {
	h.mu.RLock()
	t, closed := h.games[gameID], h.closed
	h.mu.RUnlock()
	if closed {
		return nil
	}
	if t != nil {
		return t
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	if t = h.games[gameID]; t == nil {
		t = &gameTopic{subs: map[*Subscriber]struct{}{}, ring: ring.New[entry](h.opts.RingSize), status: StatusLive}
		h.games[gameID] = t
	}
	return t
}

// fanOut sends frame to every subscriber in subs that want accepts,
// dropping those whose queue is full. The caller holds the topic lock.
func (h *Hub) fanOut(subs map[*Subscriber]struct{}, frame []byte, want func(*Subscriber) bool) {
	for s := range subs {
		if want != nil && !want(s) {
			continue
		}
		if !s.send(frame) {
			delete(subs, s)
			s.close(ReasonSlow)
			h.slowDrops.Add(1)
		}
	}
}

// ---------------------------------------------------------------- subscribing

// SeqRange is the events (After, UpTo] a resuming viewer needs from the
// stored log, because the hub's ring no longer has them.
type SeqRange struct{ After, UpTo int64 }

// Backlog is what to send a new game subscriber before its live frames.
type Backlog struct {
	// FromDB, when not nil, must be fetched from the stored log and sent
	// first (E5.4).
	FromDB *SeqRange
	// Frames are encoded frames to send next, in order.
	Frames [][]byte
}

// SubscribeGame subscribes to one game's full envelopes. lastSeq is the
// browser's Last-Event-ID, or -1 for none:
//   - -1: the backlog is one snapshot frame (state plus the last
//     SnapshotEvents envelopes).
//   - covered by the ring: the frames after lastSeq.
//   - older than the ring: FromDB for the gap, then the whole ring.
//
// Registration and the backlog happen under the topic's lock, so live
// frames continue exactly where the backlog ends: no gap, no repeat.
func (h *Hub) SubscribeGame(gameID string, lastSeq int64) (*Subscriber, Backlog, error) {
	h.mu.RLock()
	t, closed := h.games[gameID], h.closed
	h.mu.RUnlock()
	if closed || t == nil {
		return nil, Backlog{}, ErrGameNotLive
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.status == StatusFinal && h.opts.Now().Sub(t.endedAt) > h.opts.Grace {
		return nil, Backlog{}, ErrGameNotLive
	}
	sub := h.newSubscriber(gameID, nil)
	t.subs[sub] = struct{}{}

	var b Backlog
	switch frames, ok := t.ring.Since(lastSeq); {
	case lastSeq < 0:
		b.Frames = [][]byte{h.gameSnapshot(t)}
	case ok:
		b.Frames = framesOf(frames)
	default:
		b.FromDB = &SeqRange{After: lastSeq, UpTo: t.ring.OldestSeq() - 1}
		b.Frames = framesOf(t.ring.All())
	}
	return sub, b, nil
}

func framesOf(es []entry) [][]byte {
	out := make([][]byte, len(es))
	for i, e := range es {
		out[i] = e.frame
	}
	return out
}

// gameSnapshot is the game stream's first frame for a viewer with no
// Last-Event-ID. Its id is the latest seq, so a reconnect resumes after it.
func (h *Hub) gameSnapshot(t *gameTopic) []byte {
	last := t.ring.Last(h.opts.SnapshotEvents)
	evs := make([]json.RawMessage, len(last))
	for i, e := range last {
		evs[i] = e.data
	}
	state := t.state
	data := h.encode(GameSnapshot{State: &state, Events: evs, Status: t.status})
	seq := t.ring.LatestSeq()
	return EncodeFrame(EventSnapshot, &seq, data)
}

// SubscribeLive subscribes to the Live stream: summaries of every active
// game, or only the given game IDs. It returns the snapshot frame to send
// first. After Close the subscriber's channel is already closed.
func (h *Hub) SubscribeLive(filter []string) (*Subscriber, []byte) {
	var want map[string]bool
	if len(filter) > 0 {
		want = map[string]bool{}
		for _, id := range filter {
			want[id] = true
		}
	}
	sub := h.newSubscriber("", want)
	h.mu.RLock()
	closed := h.closed
	h.mu.RUnlock()

	l := h.live
	l.mu.Lock()
	defer l.mu.Unlock()
	if closed {
		sub.close(ReasonShutdown)
	} else {
		l.subs[sub] = struct{}{}
	}
	snap := LiveSnapshot{Games: []LiveGameView{}, Slot: l.slot}
	for _, id := range slices.Sorted(maps.Keys(l.latest)) {
		if want == nil || want[id] {
			v := *l.latest[id]
			v.Lines = slices.Clone(v.Lines)
			if v.Lines == nil {
				v.Lines = []string{}
			}
			snap.Games = append(snap.Games, v)
		}
	}
	return sub, EncodeFrame(EventSnapshot, nil, h.encode(snap))
}

// LiveView returns a game's Live Board tile as of its latest event, if the
// hub has it (the REST game list overlays it on the stored state, E6.7).
func (h *Hub) LiveView(gameID string) (LiveGameView, bool) {
	h.live.mu.Lock()
	defer h.live.mu.Unlock()
	v := h.live.latest[gameID]
	if v == nil {
		return LiveGameView{}, false
	}
	out := *v
	out.Lines = slices.Clone(v.Lines)
	return out, true
}

// Unsubscribe removes a subscriber and closes its channel. Safe to call
// more than once, and after the hub dropped it.
func (h *Hub) Unsubscribe(s *Subscriber) {
	if s.gameID == "" {
		h.live.mu.Lock()
		delete(h.live.subs, s)
		h.live.mu.Unlock()
	} else {
		h.mu.RLock()
		t := h.games[s.gameID]
		h.mu.RUnlock()
		if t != nil {
			t.mu.Lock()
			delete(t.subs, s)
			t.mu.Unlock()
		}
	}
	s.close(ReasonUnsubscribed)
}

// PublishSlot announces the next game-day slot to every Live subscriber
// and keeps it for snapshots. It also clears the finished games' tiles: a
// new round is starting.
func (h *Hub) PublishSlot(slot SlotInfo) {
	h.mu.RLock()
	closed := h.closed
	h.mu.RUnlock()
	if closed {
		return
	}
	l := h.live
	l.mu.Lock()
	defer l.mu.Unlock()
	l.slot = &slot
	for id, v := range l.latest {
		if v.Status == StatusFinal {
			delete(l.latest, id)
			delete(l.info, id)
		}
	}
	h.fanOut(l.subs, EncodeFrame(EventSlot, nil, h.encode(slot)), nil)
}

// ---------------------------------------------------------------- lifecycle

// sweep removes ended games' topics after the grace period, closing their
// subscribers. Publish calls it, at most once a second.
func (h *Hub) sweep() {
	now := h.opts.Now()
	last := h.lastSweep.Load()
	if now.UnixNano()-last < int64(time.Second) || !h.lastSweep.CompareAndSwap(last, now.UnixNano()) {
		return
	}
	h.Sweep()
}

// Sweep removes the topics of games that ended more than Grace ago and
// closes their subscribers. A scheduled game's Final tile stays on the Live
// Board until the next slot; an ad-hoc game's (an exhibition: no
// ScheduledAt) goes with its topic, since no slot will ever clear it.
func (h *Hub) Sweep() {
	now := h.opts.Now()
	h.mu.Lock()
	var expired []*gameTopic
	var expiredIDs []string
	for id, t := range h.games {
		t.mu.Lock()
		if t.status == StatusFinal && now.Sub(t.endedAt) > h.opts.Grace {
			delete(h.games, id)
			expired = append(expired, t)
			expiredIDs = append(expiredIDs, id)
		}
		t.mu.Unlock()
	}
	h.mu.Unlock()
	if len(expiredIDs) > 0 {
		h.live.mu.Lock()
		for _, id := range expiredIDs {
			if v := h.live.latest[id]; v != nil && v.ScheduledAt == "" {
				delete(h.live.latest, id)
				delete(h.live.info, id)
			}
		}
		h.live.mu.Unlock()
	}
	for _, t := range expired {
		t.mu.Lock()
		for s := range t.subs {
			delete(t.subs, s)
			s.close(ReasonEnded)
		}
		t.mu.Unlock()
	}
}

// Close closes every subscriber (graceful shutdown, E5.5/E14.2). Publish,
// PublishSlot and Subscribe* do nothing afterwards.
func (h *Hub) Close() {
	h.mu.Lock()
	if !h.closed {
		close(h.done)
	}
	h.closed = true
	topics := slices.Collect(maps.Values(h.games))
	h.games = map[string]*gameTopic{}
	h.mu.Unlock()
	for _, t := range topics {
		t.mu.Lock()
		for s := range t.subs {
			delete(t.subs, s)
			s.close(ReasonShutdown)
		}
		t.mu.Unlock()
	}
	h.live.mu.Lock()
	for s := range h.live.subs {
		delete(h.live.subs, s)
		s.close(ReasonShutdown)
	}
	h.live.mu.Unlock()
}

// Done is closed when the hub closes: stream handlers that aren't
// subscribed to anything (a game that hasn't started) end then too.
func (h *Hub) Done() <-chan struct{} { return h.done }

// Stats returns the hub's counters.
func (h *Hub) Stats() Stats {
	st := Stats{
		SlowDisconnects: h.slowDrops.Load(), FramesEncoded: h.encoded.Load(),
		EventsPublished: h.published.Load(), PublishEncodes: h.pubEnc.Load(),
	}
	h.mu.RLock()
	topics := slices.Collect(maps.Values(h.games))
	h.mu.RUnlock()
	st.ActiveGames = len(topics)
	for _, t := range topics {
		t.mu.Lock()
		st.GameSubscribers += len(t.subs)
		t.mu.Unlock()
	}
	h.live.mu.Lock()
	st.LiveSubscribers = len(h.live.subs)
	h.live.mu.Unlock()
	return st
}
