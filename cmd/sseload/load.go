package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"text/tabwriter"
	"time"

	"baseball-sim/internal/api/ssetest"
)

// Config is one load-test run (E5.6).
type Config struct {
	BaseURL    string        // e.g. http://localhost:8080
	Live       int           // Live stream viewers
	Game       int           // game stream viewers, spread over the live games
	Slow       int           // Live viewers that read the first snapshot, then nothing
	Duration   time.Duration // how long the clients stay connected
	Ramp       time.Duration // clients start evenly over this
	GamesFrom  string        // where to find the games for game viewers
	AdminToken string        // for /admin/stats; empty skips server stats
	StatsEvery time.Duration
	MinGames   int           // wait until this many games are live before starting
	Wait       time.Duration // how long to wait for them
	Client     *http.Client  // default: HTTP/1.1, no timeout, unlimited connections
}

// Counts are what a group of clients saw.
type Counts struct {
	Clients, Events, Gaps, Duplicates, Reconnects, Keepalives int64
	Bytes                                                     int64
	MinGamesSeen                                              int // Live: fewest distinct games any client saw
}

// Report is a run's result.
type Report struct {
	Games          int
	Elapsed        time.Duration
	Live, Game     Counts
	SlowCut        int // slow clients the server disconnected
	SlowStillOpen  int
	TTFS           []time.Duration // time to first snapshot, per client
	InterArrival   []time.Duration // between consecutive events of a game, per client
	Server         ServerStats
	ServerSampled  bool
	ConnectErrors  int64
	FirstConnError string
}

// ServerStats are /admin/stats over the run.
type ServerStats struct {
	CPUPercent      float64
	MaxRSSBytes     int64
	MaxGoroutines   int
	EndGoroutines   int
	MaxHeapBytes    uint64
	EventsPublished int64
	EncodesPerEvent float64
	SlowDisconnects int64
	MaxSubscribers  int
}

type adminStats struct {
	Goroutines  int     `json:"goroutines"`
	HeapBytes   uint64  `json:"heapBytes"`
	MaxRSSBytes int64   `json:"maxRssBytes"`
	CPUSeconds  float64 `json:"cpuSeconds"`
	Hub         *struct {
		GameSubscribers int   `json:"GameSubscribers"`
		LiveSubscribers int   `json:"LiveSubscribers"`
		SlowDisconnects int64 `json:"SlowDisconnects"`
		EventsPublished int64 `json:"EventsPublished"`
		PublishEncodes  int64 `json:"PublishEncodes"`
	} `json:"hub"`
}

type group struct {
	clients, events, gaps, dups, reconnects, keepalives, bytes atomic.Int64
	mu                                                         sync.Mutex
	minGames                                                   int
}

func (g *group) counts() Counts {
	return Counts{
		Clients: g.clients.Load(), Events: g.events.Load(), Gaps: g.gaps.Load(), Duplicates: g.dups.Load(),
		Reconnects: g.reconnects.Load(), Keepalives: g.keepalives.Load(), Bytes: g.bytes.Load(), MinGamesSeen: g.minGames,
	}
}

type countingReader struct {
	r io.Reader
	n *atomic.Int64
}

func (c countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}

type run struct {
	cfg     Config
	client  *http.Client
	live    group
	game    group
	mu      sync.Mutex
	ttfs    []time.Duration
	inter   []time.Duration
	connErr atomic.Int64
	firstE  atomic.Value
}

func (r *run) note(ttfs time.Duration, inter []time.Duration) {
	r.mu.Lock()
	if ttfs > 0 {
		r.ttfs = append(r.ttfs, ttfs)
	}
	r.inter = append(r.inter, inter...)
	r.mu.Unlock()
}

// Run runs the load test until cfg.Duration has passed (or ctx ends).
func Run(ctx context.Context, cfg Config) (Report, error) {
	if cfg.Client == nil {
		cfg.Client = &http.Client{Transport: &http.Transport{
			MaxConnsPerHost: 0, MaxIdleConnsPerHost: 1024, DisableCompression: true,
			ForceAttemptHTTP2: false,
		}}
	}
	if cfg.StatsEvery <= 0 {
		cfg.StatsEvery = 5 * time.Second
	}
	if cfg.GamesFrom == "" {
		cfg.GamesFrom = "/api/v1/games/live"
	}
	r := &run{cfg: cfg, client: cfg.Client}

	games, err := r.waitForGames(ctx)
	if err != nil {
		return Report{}, err
	}
	if cfg.Game > 0 && len(games) == 0 {
		return Report{}, fmt.Errorf("no live games at %s for the game viewers", cfg.GamesFrom)
	}

	ctx, cancel := context.WithTimeout(ctx, cfg.Ramp+cfg.Duration)
	defer cancel()
	start := time.Now()

	var server ServerStats
	sampled := false
	statsDone := make(chan struct{})
	go func() {
		defer close(statsDone)
		if cfg.AdminToken != "" {
			server, sampled = r.sampleServer(ctx)
		}
	}()

	total := cfg.Live + cfg.Game + cfg.Slow
	step := time.Duration(0)
	if total > 1 {
		step = cfg.Ramp / time.Duration(total)
	}
	var wg sync.WaitGroup
	slowCut, slowOpen := atomic.Int64{}, atomic.Int64{}
	i := 0
	launch := func(f func()) {
		delay := step * time.Duration(i)
		i++
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case <-time.After(delay):
				f()
			case <-ctx.Done():
			}
		}()
	}
	for range cfg.Live {
		launch(func() { r.liveClient(ctx) })
	}
	for n := range cfg.Game {
		id := games[n%len(games)]
		launch(func() { r.gameClient(ctx, id) })
	}
	for range cfg.Slow {
		launch(func() {
			if r.slowClient(ctx) {
				slowCut.Add(1)
			} else {
				slowOpen.Add(1)
			}
		})
	}
	wg.Wait()
	cancel()
	<-statsDone

	rep := Report{
		Games: len(games), Elapsed: time.Since(start), Live: r.live.counts(), Game: r.game.counts(),
		SlowCut: int(slowCut.Load()), SlowStillOpen: int(slowOpen.Load()),
		TTFS: r.ttfs, InterArrival: r.inter, Server: server, ServerSampled: sampled,
		ConnectErrors: r.connErr.Load(),
	}
	if e, ok := r.firstE.Load().(string); ok {
		rep.FirstConnError = e
	}
	return rep, nil
}

func (r *run) waitForGames(ctx context.Context) ([]string, error) {
	deadline := time.Now().Add(r.cfg.Wait)
	for {
		ids, err := r.liveGames(ctx)
		if err == nil && len(ids) >= r.cfg.MinGames {
			return ids, nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("only %d live games after %v, want %d", len(ids), r.cfg.Wait, r.cfg.MinGames)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func (r *run) liveGames(ctx context.Context) ([]string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.cfg.BaseURL+r.cfg.GamesFrom, nil)
	res, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var body struct {
		Games []struct {
			ID string `json:"id"`
		} `json:"games"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("%s: %w", r.cfg.GamesFrom, err)
	}
	var ids []string
	for _, g := range body.Games {
		ids = append(ids, g.ID)
	}
	return ids, nil
}

// open connects to a stream; nil on failure (counted).
func (r *run) open(ctx context.Context, path string, lastEventID int64) (*http.Response, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.cfg.BaseURL+path, nil)
	if lastEventID >= 0 {
		req.Header.Set("Last-Event-ID", strconv.FormatInt(lastEventID, 10))
	}
	res, err := r.client.Do(req)
	if err == nil && res.StatusCode != http.StatusOK {
		res.Body.Close()
		err = fmt.Errorf("%s: status %d", path, res.StatusCode)
	}
	if err != nil && ctx.Err() == nil {
		if r.connErr.Add(1) == 1 {
			r.firstE.Store(err.Error())
		}
	}
	return res, err
}

// reconnectWait is the browser's retry: 3000.
const reconnectWait = 3 * time.Second

func pause(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// liveClient watches the Live stream, checking each game's seq within a
// connection (a reconnect starts again from its snapshot).
func (r *run) liveClient(ctx context.Context) {
	g := &r.live
	g.clients.Add(1)
	seen := map[string]bool{}
	lastAt := map[string]time.Time{}
	var inter []time.Duration
	var ttfs time.Duration
	defer func() {
		g.mu.Lock()
		if g.minGames == 0 || len(seen) < g.minGames {
			g.minGames = len(seen)
		}
		g.mu.Unlock()
		r.note(ttfs, inter)
	}()
	for first := true; ctx.Err() == nil; first = false {
		began := time.Now()
		res, err := r.open(ctx, "/api/v1/stream/live", -1)
		if err != nil {
			if !pause(ctx, reconnectWait) {
				return
			}
			continue
		}
		if !first {
			g.reconnects.Add(1)
		}
		last := map[string]int64{}
		rd := ssetest.NewReader(countingReader{res.Body, &g.bytes})
		for {
			rec, err := rd.Next(time.Minute)
			if err != nil {
				break
			}
			switch {
			case rec.IsComment():
				g.keepalives.Add(1)
			case rec.Event == "snapshot":
				if first && ttfs == 0 {
					ttfs = time.Since(began)
				}
				var snap struct {
					Games []struct {
						G       string `json:"g"`
						LastSeq int64  `json:"lastSeq"`
					} `json:"games"`
				}
				_ = json.Unmarshal([]byte(rec.Data), &snap)
				for _, x := range snap.Games {
					last[x.G] = x.LastSeq
					seen[x.G] = true
				}
			case rec.Event == "play" || rec.Event == "game_start" || rec.Event == "game_end":
				var ev struct {
					G   string `json:"g"`
					Seq int64  `json:"seq"`
				}
				if json.Unmarshal([]byte(rec.Data), &ev) != nil {
					continue
				}
				g.events.Add(1)
				seen[ev.G] = true
				if prev, ok := last[ev.G]; ok {
					switch {
					case ev.Seq <= prev:
						g.dups.Add(1)
					case ev.Seq > prev+1:
						g.gaps.Add(1)
					}
				}
				last[ev.G] = ev.Seq
				now := time.Now()
				if t, ok := lastAt[ev.G]; ok {
					inter = append(inter, now.Sub(t))
				}
				lastAt[ev.G] = now
			}
		}
		res.Body.Close()
		if !pause(ctx, reconnectWait) {
			return
		}
	}
}

// gameClient watches one game's stream, resuming with Last-Event-ID: its
// seqs must be contiguous across reconnects.
func (r *run) gameClient(ctx context.Context, id string) {
	g := &r.game
	g.clients.Add(1)
	last := int64(-1)
	var lastAt time.Time
	var inter []time.Duration
	var ttfs time.Duration
	defer func() { r.note(ttfs, inter) }()
	for first := true; ctx.Err() == nil; first = false {
		began := time.Now()
		res, err := r.open(ctx, "/api/v1/stream/games/"+id, last)
		if err != nil {
			if !pause(ctx, reconnectWait) {
				return
			}
			continue
		}
		if !first {
			g.reconnects.Add(1)
		}
		rd := ssetest.NewReader(countingReader{res.Body, &g.bytes})
		for {
			rec, err := rd.Next(time.Minute)
			if err != nil {
				break
			}
			if rec.IsComment() {
				g.keepalives.Add(1)
				continue
			}
			seq, err := strconv.ParseInt(rec.ID, 10, 64)
			if !rec.HasID || err != nil {
				continue
			}
			if rec.Event == "snapshot" {
				if first && ttfs == 0 {
					ttfs = time.Since(began)
				}
				last = seq
				continue
			}
			g.events.Add(1)
			if last >= 0 {
				switch {
				case seq <= last:
					g.dups.Add(1)
				case seq > last+1:
					g.gaps.Add(1)
				}
			}
			last = seq
			now := time.Now()
			if !lastAt.IsZero() {
				inter = append(inter, now.Sub(lastAt))
			}
			lastAt = now
		}
		res.Body.Close()
		if !pause(ctx, reconnectWait) {
			return
		}
	}
}

// slowTransport gives each slow viewer its own connection with a tiny
// receive buffer, so a stalled viewer's buffers fill in about a minute at
// a Live stream's few KB/s (the OS would otherwise grow them to megabytes
// on localhost).
var slowTransport = &http.Transport{
	DisableCompression: true,
	DialContext: (&net.Dialer{Control: func(_, _ string, c syscall.RawConn) error {
		var serr error
		if err := c.Control(func(fd uintptr) {
			serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 2048)
		}); err != nil {
			return err
		}
		return serr
	}}).DialContext,
}

// slowClient reads the Live stream's first snapshot and then nothing. At
// the end it reports whether the server cut it off: draining what's
// buffered reaches the end only if the server closed the stream.
func (r *run) slowClient(ctx context.Context) bool {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.cfg.BaseURL+"/api/v1/stream/live", nil)
	res, err := (&http.Client{Transport: slowTransport}).Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	br := bufio.NewReader(res.Body)
	for blank := 0; blank < 2; { // retry, then the snapshot
		line, err := br.ReadString('\n')
		if err != nil {
			return true
		}
		if strings.TrimSpace(line) == "" {
			blank++
		}
	}
	<-ctx.Done()
	done := make(chan bool, 1)
	go func() {
		_, err := io.Copy(io.Discard, br)
		done <- err == nil || !strings.Contains(err.Error(), "context") // EOF or a reset: closed
	}()
	select {
	case closed := <-done:
		return closed
	case <-time.After(5 * time.Second):
		res.Body.Close() // still open
		return false
	}
}

func (r *run) sampleServer(ctx context.Context) (ServerStats, bool) {
	var first, last *adminStats
	var firstAt, lastAt time.Time
	var out ServerStats
	sample := func() {
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(sctx, http.MethodGet, r.cfg.BaseURL+"/api/v1/admin/stats", nil)
		req.Header.Set("Authorization", "Bearer "+r.cfg.AdminToken)
		res, err := r.client.Do(req)
		if err != nil {
			return
		}
		defer res.Body.Close()
		var s adminStats
		if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&s) != nil {
			return
		}
		if first == nil {
			first, firstAt = &s, time.Now()
		}
		last, lastAt = &s, time.Now()
		out.MaxGoroutines = max(out.MaxGoroutines, s.Goroutines)
		out.MaxRSSBytes = max(out.MaxRSSBytes, s.MaxRSSBytes)
		out.MaxHeapBytes = max(out.MaxHeapBytes, s.HeapBytes)
		if s.Hub != nil {
			out.MaxSubscribers = max(out.MaxSubscribers, s.Hub.LiveSubscribers+s.Hub.GameSubscribers)
		}
	}
	sample()
	t := time.NewTicker(r.cfg.StatsEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			sample()
			if first == nil || last == nil || last == first {
				return out, false
			}
			if wall := lastAt.Sub(firstAt).Seconds(); wall > 0 {
				out.CPUPercent = 100 * (last.CPUSeconds - first.CPUSeconds) / wall
			}
			out.EndGoroutines = last.Goroutines
			if first.Hub != nil && last.Hub != nil {
				out.EventsPublished = last.Hub.EventsPublished - first.Hub.EventsPublished
				out.SlowDisconnects = last.Hub.SlowDisconnects - first.Hub.SlowDisconnects
				if out.EventsPublished > 0 {
					out.EncodesPerEvent = float64(last.Hub.PublishEncodes-first.Hub.PublishEncodes) / float64(out.EventsPublished)
				}
			}
			return out, true
		case <-t.C:
			sample()
		}
	}
}

// Percentile returns the p-th percentile (0-100) of ds.
func Percentile(ds []time.Duration, p float64) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	s := slices.Clone(ds)
	slices.Sort(s)
	i := int(float64(len(s)-1) * p / 100)
	return s[i]
}

// Print writes the report as a table.
func (rep Report) Print(w io.Writer) {
	tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
	secs := rep.Elapsed.Seconds()
	fmt.Fprintf(tw, "games\t%d\telapsed\t%v\n", rep.Games, rep.Elapsed.Round(time.Second))
	fmt.Fprintln(tw, "\nclients\tconnected\tevents\tgaps\tduplicates\treconnects\tkeepalives\tMB in\tKB/s")
	for _, row := range []struct {
		name string
		c    Counts
	}{{"live", rep.Live}, {"game", rep.Game}} {
		c := row.c
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%.1f\t%.0f\n", row.name, c.Clients, c.Events, c.Gaps, c.Duplicates,
			c.Reconnects, c.Keepalives, float64(c.Bytes)/1e6, float64(c.Bytes)/1e3/secs)
	}
	fmt.Fprintf(tw, "\nlive clients' fewest games seen\t%d\n", rep.Live.MinGamesSeen)
	fmt.Fprintf(tw, "slow clients cut off\t%d (still open: %d)\n", rep.SlowCut, rep.SlowStillOpen)
	fmt.Fprintf(tw, "time to first snapshot p50 / p95\t%v / %v\n", Percentile(rep.TTFS, 50).Round(time.Millisecond), Percentile(rep.TTFS, 95).Round(time.Millisecond))
	fmt.Fprintf(tw, "inter-arrival p50 / p95 / p99\t%v / %v / %v\n", Percentile(rep.InterArrival, 50).Round(time.Millisecond),
		Percentile(rep.InterArrival, 95).Round(time.Millisecond), Percentile(rep.InterArrival, 99).Round(time.Millisecond))
	if rep.ConnectErrors > 0 {
		fmt.Fprintf(tw, "connect errors\t%d (first: %s)\n", rep.ConnectErrors, rep.FirstConnError)
	}
	if rep.ServerSampled {
		s := rep.Server
		fmt.Fprintf(tw, "\nserver CPU\t%.0f%% of a core\n", s.CPUPercent)
		fmt.Fprintf(tw, "server peak RSS / heap\t%.0f MB / %.0f MB\n", float64(s.MaxRSSBytes)/1e6, float64(s.MaxHeapBytes)/1e6)
		fmt.Fprintf(tw, "server goroutines max / end\t%d / %d\n", s.MaxGoroutines, s.EndGoroutines)
		fmt.Fprintf(tw, "hub: events published / encodes per event\t%d / %.2f\n", s.EventsPublished, s.EncodesPerEvent)
		fmt.Fprintf(tw, "hub: slow disconnects / peak subscribers\t%d / %d\n", s.SlowDisconnects, s.MaxSubscribers)
	}
	tw.Flush()
}
