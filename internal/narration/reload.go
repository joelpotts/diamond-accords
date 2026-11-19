package narration

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// Reloader serves the current library and, in dev, reloads it when the
// template files change. A valid change swaps the library atomically; an
// invalid one is reported and the previous library stays in place.
//
// Hot reload changes text mid-game, so "same template version, same text"
// only holds without it: dev only (NARRATION_HOT_RELOAD).
type Reloader struct {
	dir string
	cur atomic.Pointer[Library]
}

// NewReloader serves lib, loaded from dir.
func NewReloader(dir string, lib *Library) *Reloader {
	r := &Reloader{dir: dir}
	r.cur.Store(lib)
	return r
}

// Library returns the current library. Safe for concurrent use.
func (r *Reloader) Library() *Library { return r.cur.Load() }

// Run polls the directory every interval until ctx ends. report receives
// the outcome of every reload attempt (warnings too).
func (r *Reloader) Run(ctx context.Context, interval time.Duration, report func(diags []Diagnostic, err error)) {
	last := fingerprint(r.dir)
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		fp := fingerprint(r.dir)
		if fp == last {
			continue
		}
		last = fp
		lib, diags, err := Load(os.DirFS(r.dir))
		if err == nil {
			r.cur.Store(lib)
		}
		report(diags, err)
	}
}

// fingerprint summarizes the template files' names, sizes and modification
// times; any edit changes it.
func fingerprint(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "error: " + err.Error()
	}
	var parts []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s:%d:%d", e.Name(), info.Size(), info.ModTime().UnixNano()))
	}
	slices.Sort(parts)
	return strings.Join(parts, "|")
}
