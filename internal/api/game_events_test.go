package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"baseball-sim/internal/store/storetest"
)

type rawPage struct {
	GameID     string            `json:"gameId"`
	Events     []json.RawMessage `json:"events"`
	NextAfter  *int64            `json:"nextAfter"`
	HasMore    bool              `json:"hasMore"`
	GameStatus string            `json:"gameStatus"`
}

func TestEventLogPaging(t *testing.T) {
	e := newGamesEnv(t)
	evts := storetest.FinishedGame(t, e.st, "EX-F", e.teams[0], e.teams[1], 42)
	var all []json.RawMessage
	after, pages := int64(0), 0
	for {
		start := time.Now()
		p := decode[rawPage](t, e.get(t, fmt.Sprintf("/api/v1/games/EX-F/events?after=%d&limit=200", after), nil))
		if d := time.Since(start); pages == 0 {
			t.Logf("first 200-event page in %v", d)
		}
		if p.GameStatus != "final" || p.GameID != "EX-F" {
			t.Fatalf("page %+v", p)
		}
		if len(p.Events) == 0 {
			if p.HasMore || p.NextAfter != nil {
				t.Fatalf("empty page: hasMore %v nextAfter %v", p.HasMore, p.NextAfter)
			}
			break
		}
		pages++
		all = append(all, p.Events...)
		if want := min(200, len(evts)-int(after)); len(p.Events) != want || *p.NextAfter != after+int64(want) {
			t.Fatalf("page %d: %d events, nextAfter %d", pages, len(p.Events), *p.NextAfter)
		}
		if p.HasMore != (*p.NextAfter < int64(len(evts))) {
			t.Fatalf("page %d: hasMore %v at %d of %d", pages, p.HasMore, *p.NextAfter, len(evts))
		}
		after = *p.NextAfter
	}
	if wantPages := (len(evts) + 199) / 200; pages != wantPages || len(all) != len(evts) {
		t.Fatalf("%d pages, %d events; want %d pages, %d events", pages, len(all), wantPages, len(evts))
	}
	// Each event is the envelope as published live, byte for byte.
	for i, raw := range all {
		want, _ := json.Marshal(evts[i])
		if string(raw) != string(want) {
			t.Fatalf("event %d:\n%s\n%s", i+1, raw, want)
		}
	}
}

func TestEventLogValidation(t *testing.T) {
	e := newGamesEnv(t)
	storetest.FinishedGame(t, e.st, "EX-F", e.teams[0], e.teams[1], 42)
	ts := testServer{h: e.h}
	for _, q := range []string{"limit=0", "limit=5000", "after=-1", "after=abc", "inning=0", "inning=x"} {
		wantError(t, ts.do(http.MethodGet, "/api/v1/games/EX-F/events?"+q, nil), http.StatusBadRequest, "bad_request")
	}
	wantError(t, ts.do(http.MethodGet, "/api/v1/games/nope/events", nil), http.StatusNotFound, "not_found")
}

func TestEventLogInningAndCaching(t *testing.T) {
	e := newGamesEnv(t)
	evts := storetest.FinishedGame(t, e.st, "EX-F", e.teams[0], e.teams[1], 42)
	rec := e.get(t, "/api/v1/games/EX-F/events?inning=7&limit=5", nil)
	p := decode[rawPage](t, rec)
	var first struct {
		Seq     int64 `json:"seq"`
		SimTime struct{ Inning int }
	}
	_ = json.Unmarshal(p.Events[0], &first)
	if first.SimTime.Inning != 7 || evts[first.Seq-2].SimTime.Inning != 6 {
		t.Fatalf("inning=7 starts at seq %d (inning %d)", first.Seq, first.SimTime.Inning)
	}
	if empty := decode[rawPage](t, e.get(t, "/api/v1/games/EX-F/events?inning=30", nil)); len(empty.Events) != 0 || empty.HasMore {
		t.Fatalf("an inning never reached: %+v", empty)
	}

	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=86400" {
		t.Fatalf("Cache-Control %q", cc)
	}
	etag := rec.Header().Get("ETag")
	if again := e.get(t, "/api/v1/games/EX-F/events?inning=7&limit=5", map[string]string{"If-None-Match": etag}); again.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match: %d", again.Code)
	}

	e.partialGame(t, "EX-P", 2, 3, 50, "2026-04-01T19:00:00Z")
	live := e.get(t, "/api/v1/games/EX-P/events", nil)
	if p := decode[rawPage](t, live); len(p.Events) != 50 || p.HasMore || live.Header().Get("Cache-Control") != "no-store" || live.Header().Get("ETag") != "" {
		t.Fatalf("in progress: %d events, %s", len(p.Events), live.Header())
	}
}
