package store_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/store"
)

// BenchmarkEventWriter inserts b.N realistic envelopes in batches of 500
// (the §19.2 target is >= 5,000 events/sec):
//
//	go test -bench=EventWriter -benchtime=100000x ./internal/store
func BenchmarkEventWriter(b *testing.B) {
	s, away, home := gameStore(b)
	createGame(b, s, gameParams("G", away, home))
	evs := envs("G", 1, b.N)
	// Real envelopes are ~1-2 KB once narration, colour and payload grow
	// (E4b); pad the narration to be in that range.
	long := strings.Repeat("Rivera drives one into the gap, and it rolls all the way to the wall. ", 9)
	for i := range evs {
		evs[i].Narration = long
	}
	size := 0
	for _, ev := range evs[:min(len(evs), 100)] {
		j, _ := json.Marshal(ev)
		size += len(j)
	}
	w := store.NewEventWriter(s, "G", store.WriterOptions{FlushEvery: 500})
	ctx := context.Background()

	b.ResetTimer()
	start := time.Now()
	for _, ev := range evs {
		if err := w.Append(ctx, ev); err != nil {
			b.Fatal(err)
		}
	}
	if err := w.Flush(ctx); err != nil {
		b.Fatal(err)
	}
	b.StopTimer()
	b.ReportMetric(float64(b.N)/time.Since(start).Seconds(), "events/sec")
	b.ReportMetric(float64(size)/float64(min(len(evs), 100)), "bytes/event")
	if n, _ := s.R.CountEvents(ctx, "G"); n != int64(b.N) {
		b.Fatalf("%d rows, want %d", n, b.N)
	}
}
