package api

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"baseball-sim/internal/api/httpx"
)

// SPA headers (E14.3). The CSP lets the app load only from its own origin
// (and data: images, inline styles).
const (
	spaCSP          = "default-src 'self'; connect-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'"
	cacheImmutable  = "public, max-age=31536000, immutable"
	cacheRevalidate = "no-cache"
	cacheShort      = "public, max-age=3600"
)

// spaHandler serves the built Vue app from fsys (the contents of web/dist):
//
//   - a file that exists is served as it is; hashed files under /assets/ are
//     cached for a year, everything else is revalidated or cached for an hour;
//   - a path with no file and no extension is a front-end route (a history-mode
//     deep link such as /games/abc): it gets index.html;
//   - a missing file (it has an extension, or it's under /assets/) is a 404,
//     never index.html, so a stale script URL fails loudly;
//   - /api/, /metrics and /debug/ never fall back: they get the API's JSON 404.
func spaHandler(fsys fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean("/" + r.URL.Path)
		if reserved(p) {
			httpx.WriteError(w, r, httpx.NotFound("no route for %s %s", r.Method, r.URL.Path))
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", spaCSP)

		name := strings.TrimPrefix(p, "/")
		if name != "" && name != "index.html" {
			if info, err := fs.Stat(fsys, name); err == nil && !info.IsDir() {
				if strings.HasPrefix(p, "/assets/") {
					h.Set("Cache-Control", cacheImmutable)
				} else {
					h.Set("Cache-Control", cacheShort)
				}
				serveFile(w, r, fsys, name)
				return
			}
			if path.Ext(name) != "" || p == "/assets" || strings.HasPrefix(p, "/assets/") {
				h.Del("Cache-Control")
				httpx.WriteError(w, r, httpx.NotFound("no file %s", r.URL.Path))
				return
			}
		}
		h.Set("Cache-Control", cacheRevalidate)
		serveFile(w, r, fsys, "index.html")
	})
}

// reserved paths belong to the API and the operations endpoints.
func reserved(p string) bool {
	for _, prefix := range []string{"/api", "/metrics", "/debug"} {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

func serveFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, name string) {
	f, err := fsys.Open(name)
	if err != nil {
		httpx.WriteError(w, r, httpx.NotFound("no file %s", name))
		return
	}
	defer f.Close()
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		b, err := io.ReadAll(f)
		if err != nil {
			http.Error(w, "read error", http.StatusInternalServerError)
			return
		}
		rs = bytes.NewReader(b)
	}
	// The zero modtime sends no Last-Modified: assets are named by hash, and
	// index.html is revalidated by size and content on every deploy.
	http.ServeContent(w, r, name, time.Time{}, rs)
}

// noSPA is what / says when no front end is built or configured.
func noSPA(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "This server has no web app built in. For development run the Vite dev server (npm --prefix web run dev), or build the app and point SPA_DIR at web/dist (see docs/ops/deploy.md).\n")
}
