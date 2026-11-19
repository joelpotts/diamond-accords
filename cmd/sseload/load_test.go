package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/api"
	"baseball-sim/internal/config"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/store"
)

// noEvents is a stored log with no games: every game here is in the hub.
type noEvents struct{}

func (noEvents) GameStatus(context.Context, string) (string, error) { return "", store.ErrNotFound }
func (noEvents) LastSeq(context.Context, string) (int64, error)     { return 0, nil }
func (noEvents) ListEventsAfter(context.Context, string, int64, int) ([]events.Envelope, error) {
	return nil, nil
}

// The smoke version of the load test: 50 Live and 10 game viewers, 3
// synthetic games replaying the recorded game, 15 s. Every healthy viewer
// gets every event exactly once. (The full run is `make loadtest`.)
func TestLoadSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("load smoke test: run without -short")
	}
	raw, err := os.ReadFile("../../web/src/test/fixtures/game.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	var recorded []events.Envelope
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var ev events.Envelope
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatal(err)
		}
		recorded = append(recorded, ev)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := realtime.NewHub(realtime.Options{Logger: log})
	h := api.New(api.Deps{Logger: log, Hub: hub, Events: noEvents{}, Config: config.Config{AdminToken: "t"}})
	ids := []string{"SYN-1", "SYN-2", "SYN-3"}
	mux := http.NewServeMux()
	mux.Handle("/", h)
	mux.HandleFunc("/test/games", func(w http.ResponseWriter, _ *http.Request) {
		var body struct {
			Games []map[string]string `json:"games"`
		}
		for _, id := range ids {
			body.Games = append(body.Games, map[string]string{"id": id})
		}
		_ = json.NewEncoder(w).Encode(body)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer hub.Close()

	// Publish the three games: the first events now (so they're live), the
	// rest at about 20 a second each.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	publish := func(i int) {
		for g, id := range ids {
			ev := recorded[(i+g*37)%len(recorded)] // a different point in each
			ev.GameID, ev.Seq = id, int64(i+1)
			hub.Publish(ev)
		}
	}
	publish(0)
	go func() {
		for i := 1; ctx.Err() == nil; i++ {
			publish(i)
			time.Sleep(50 * time.Millisecond)
		}
	}()

	rep, err := Run(context.Background(), Config{
		BaseURL: srv.URL, Live: 50, Game: 10, Duration: 15 * time.Second, Ramp: 2 * time.Second,
		GamesFrom: "/test/games", AdminToken: "t", StatsEvery: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	rep.Print(&out)
	t.Log("\n" + out.String())
	if rep.Live.Clients != 50 || rep.Game.Clients != 10 || rep.ConnectErrors != 0 {
		t.Fatalf("clients: %d live, %d game, %d connect errors", rep.Live.Clients, rep.Game.Clients, rep.ConnectErrors)
	}
	if rep.Live.Gaps+rep.Live.Duplicates+rep.Game.Gaps+rep.Game.Duplicates != 0 {
		t.Fatal("healthy viewers saw gaps or duplicates")
	}
	if rep.Live.Events == 0 || rep.Game.Events == 0 || rep.Live.MinGamesSeen != 3 {
		t.Fatalf("events: %d live, %d game; fewest games seen %d", rep.Live.Events, rep.Game.Events, rep.Live.MinGamesSeen)
	}
	if !rep.ServerSampled || rep.Server.EncodesPerEvent != 2 {
		t.Fatalf("server stats %+v", rep.Server)
	}
}
