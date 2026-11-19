package api

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"baseball-sim/internal/api/ssetest"
	"baseball-sim/internal/config"
	"baseball-sim/internal/realtime"
)

// realServer serves h with the production timeouts (NewHTTPServer), the
// read and write ones scaled down to d.
func realServer(t *testing.T, h http.Handler, d time.Duration) *httptest.Server {
	t.Helper()
	ts := httptest.NewUnstartedServer(h)
	cfg := NewHTTPServer("", h)
	cfg.ReadTimeout, cfg.WriteTimeout = d, d
	ts.Config = cfg
	ts.Start()
	t.Cleanup(ts.Close)
	return ts
}

// A stream outlives the server's read and write timeouts many times over.
func TestStreamOutlivesServerTimeouts(t *testing.T) {
	timeout, run := 300*time.Millisecond, 2*time.Second
	if !testing.Short() {
		timeout, run = 2*time.Second, 10*time.Second
	}
	hub := realtime.NewHub(realtime.Options{Logger: discardLogger()})
	defer hub.Close()
	h := New(Deps{Logger: discardLogger(), Hub: hub, Events: newMemEvents(), Config: config.Config{SSEWriteTimeout: time.Second}})
	ts := realServer(t, h, timeout)

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		seq := int64(0)
		for {
			select {
			case <-stop:
				return
			case <-time.After(50 * time.Millisecond):
				seq++
				hub.Publish(envelopes("G1", seq, seq, false)[0])
			}
		}
	}()

	res, err := http.Get(ts.URL + "/api/v1/stream/live")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	rd := ssetest.NewReader(res.Body)
	start := time.Now()
	n := 0
	for time.Since(start) < run {
		rec, err := rd.Next(time.Second)
		if err != nil {
			t.Fatalf("after %v and %d events: %v", time.Since(start), n, err)
		}
		if rec.Event == "play" || rec.Event == "game_start" {
			n++
		}
	}
	if n < int(run/(100*time.Millisecond)) {
		t.Fatalf("%d events in %v", n, run)
	}
}

// Normal routes keep the server's write deadline.
func TestNormalRoutesKeepTheWriteTimeout(t *testing.T) {
	s := &server{log: discardLogger(), mux: http.NewServeMux()}
	s.handle("GET /slow", func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(600 * time.Millisecond)
		_, _ = w.Write([]byte(strings.Repeat("x", 1<<20)))
	})
	ts := realServer(t, chain(s, s.log), 200*time.Millisecond)
	res, err := http.Get(ts.URL + "/slow")
	if err == nil {
		_, err = io.ReadAll(res.Body)
		res.Body.Close()
	}
	if err == nil {
		t.Fatal("a response past the write timeout arrived whole")
	}
}

// bigHub streams huge frames to one Live subscriber until unsubscribed.
type bigHub struct {
	done chan struct{}
	once sync.Once
}

func (b *bigHub) SubscribeLive([]string) (*realtime.Subscriber, []byte) {
	ch := make(chan []byte)
	frame := realtime.EncodeFrame("play", nil, []byte(`"`+strings.Repeat("x", 256<<10)+`"`))
	go func() {
		for {
			select {
			case ch <- frame:
			case <-b.done:
				return
			}
		}
	}()
	return &realtime.Subscriber{C: ch}, realtime.EncodeFrame("snapshot", nil, []byte(`{"games":[],"slot":null}`))
}

func (b *bigHub) SubscribeGame(string, int64) (*realtime.Subscriber, realtime.Backlog, error) {
	return nil, realtime.Backlog{}, realtime.ErrGameNotLive
}
func (b *bigHub) Unsubscribe(*realtime.Subscriber) { b.once.Do(func() { close(b.done) }) }
func (b *bigHub) Done() <-chan struct{}            { return make(chan struct{}) }

// A client that stops reading (its socket buffers fill) is cut off after
// the per-write timeout, and the handler returns.
func TestStalledClientIsCutOff(t *testing.T) {
	hub := &bigHub{done: make(chan struct{})}
	h := New(Deps{Logger: discardLogger(), Hub: hub, Events: newMemEvents(), Config: config.Config{SSEWriteTimeout: 200 * time.Millisecond}})
	ts := realServer(t, h, time.Minute)

	conn, err := net.Dial("tcp", ts.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetReadBuffer(4 << 10) // fill sooner
	}
	_, _ = conn.Write([]byte("GET /api/v1/stream/live HTTP/1.1\r\nHost: x\r\n\r\n"))
	line, _ := bufio.NewReader(conn).ReadString('\n')
	if !strings.Contains(line, "200") {
		t.Fatalf("status line %q", line)
	}
	// Now read nothing.
	select {
	case <-hub.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the handler didn't give up on a client that stopped reading")
	}
}

// Shutdown with many open streams returns at once (the hub closes them),
// and their goroutines go away.
func TestShutdownWithOpenStreams(t *testing.T) {
	base := runtime.NumGoroutine()
	hub := realtime.NewHub(realtime.Options{Logger: discardLogger()})
	h := New(Deps{Logger: discardLogger(), Hub: hub, Events: newMemEvents()})
	srv := NewHTTPServer("", h)
	srv.RegisterOnShutdown(hub.Close)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()

	client := &http.Client{Transport: &http.Transport{MaxConnsPerHost: 0, MaxIdleConnsPerHost: 100}}
	var bodies []io.ReadCloser
	for range 50 {
		res, err := client.Get("http://" + ln.Addr().String() + "/api/v1/stream/live")
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, res.Body)
	}
	waitFor(t, func() bool { return hub.Stats().LiveSubscribers == 50 })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	start := time.Now()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("shutdown took %v with 50 streams open", d)
	}
	for _, b := range bodies {
		got, _ := io.ReadAll(b)
		if !strings.Contains(string(got), ": shutdown") {
			t.Fatalf("a stream ended without the shutdown comment: %q", got)
		}
		b.Close()
	}
	client.CloseIdleConnections()
	waitFor(t, func() bool { return runtime.NumGoroutine() <= base+5 })
}

func TestStreamHeaders(t *testing.T) {
	hub := realtime.NewHub(realtime.Options{Logger: discardLogger()})
	defer hub.Close()
	ts := realServer(t, New(Deps{Logger: discardLogger(), Hub: hub, Events: newMemEvents()}), time.Minute)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/stream/live", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	res, err := http.DefaultTransport.RoundTrip(req) // no transparent gunzip
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.Header.Get("Content-Encoding") != "" || res.Header.Get("Cache-Control") != "no-cache" || res.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("headers %v", res.Header)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("timed out")
}

func TestAdminStats(t *testing.T) {
	hub := realtime.NewHub(realtime.Options{Logger: discardLogger()})
	defer hub.Close()
	hub.Publish(envelopes("G1", 1, 1, false)[0])
	ts := testServer{h: New(Deps{Logger: discardLogger(), Hub: hub, Events: newMemEvents(), Config: config.Config{AdminToken: "t"}})}
	if rec := ts.do(http.MethodGet, "/api/v1/admin/stats", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without the token: %d", rec.Code)
	}
	st := decode[processStats](t, ts.do(http.MethodGet, "/api/v1/admin/stats", map[string]string{"Authorization": "Bearer t"}))
	if st.Goroutines == 0 || st.MaxRSSBytes == 0 || st.CPUSeconds <= 0 || st.Hub == nil || st.Hub.EventsPublished != 1 {
		t.Fatalf("stats %+v", st)
	}
}
