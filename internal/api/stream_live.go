package api

import (
	"net/http"
	"strings"

	"baseball-sim/internal/api/httpx"
)

// maxLiveFilter caps ?games=.
const maxLiveFilter = 50

// streamLive is GET /api/v1/stream/live (E5.3, §11.2): the Live Board's
// one feed. A snapshot of every active game first, then their summaries,
// interleaved. There is no resume: frames carry no id, so the browser never
// sends Last-Event-ID, and every reconnect starts with a fresh snapshot.
func (s *server) streamLive(w http.ResponseWriter, r *http.Request) {
	filter := liveFilter(r.URL.Query().Get("games"))
	sub, snapshot := s.deps.Hub.SubscribeLive(filter)
	defer s.deps.Hub.Unsubscribe(sub)

	st, err := s.startSSE(w, r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	done := streamLog(r, "stream", "live", "filter", len(filter))
	if err := st.write(snapshot); err != nil {
		done(reasonWriteError)
		return
	}
	done(st.pump(r.Context(), sub, -1))
}

// liveFilter parses ?games=a,b,c: trimmed, deduplicated, at most 50. Nil
// (no filter) when there are none.
func liveFilter(q string) []string {
	var out []string
	seen := map[string]bool{}
	for _, id := range strings.Split(q, ",") {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
		if len(out) == maxLiveFilter {
			break
		}
	}
	return out
}
