package api

import (
	"net/http"
	"runtime"
	"syscall"
	"time"

	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/realtime"
)

// hubStats is implemented by realtime.Hub.
type hubStats interface{ Stats() realtime.Stats }

var started = time.Now()

// processStats is GET /admin/stats: the process and hub numbers the SSE
// load test (E5.6) samples. Prometheus metrics are E14.1.
type processStats struct {
	UptimeSeconds float64         `json:"uptimeSeconds"`
	Goroutines    int             `json:"goroutines"`
	HeapBytes     uint64          `json:"heapBytes"`   // live heap
	SysBytes      uint64          `json:"sysBytes"`    // from the OS, all Go memory
	MaxRSSBytes   int64           `json:"maxRssBytes"` // peak resident set
	CPUSeconds    float64         `json:"cpuSeconds"`  // user + system so far
	Hub           *realtime.Stats `json:"hub,omitempty"`
}

func (s *server) statsRoutes() {
	s.admin("GET /api/v1/admin/stats", s.adminStats)
}

func (s *server) adminStats(w http.ResponseWriter, _ *http.Request) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	out := processStats{
		UptimeSeconds: time.Since(started).Seconds(), Goroutines: runtime.NumGoroutine(),
		HeapBytes: m.HeapAlloc, SysBytes: m.Sys,
	}
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &ru) == nil {
		out.CPUSeconds = tv(ru.Utime) + tv(ru.Stime)
		out.MaxRSSBytes = maxRSSBytes(ru.Maxrss)
	}
	if hs, ok := s.deps.Hub.(hubStats); ok {
		st := hs.Stats()
		out.Hub = &st
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

func tv(t syscall.Timeval) float64 { return float64(t.Sec) + float64(t.Usec)/1e6 }
