package narration

import (
	"bytes"
	"log/slog"
	"math/rand/v2"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
)

// LibrarySource serves the library to narrate with: a *Library itself
// (static), or a *Reloader (atomic pointer, hot reload in dev).
type LibrarySource interface{ Current() *Library }

// Current lets a library serve itself, for games without hot reload.
func (l *Library) Current() *Library { return l }

// Current returns the current library. Safe for concurrent use.
func (r *Reloader) Current() *Library { return r.cur.Load() }

// Options tune selection (config: NARRATION_REPEAT_WINDOW,
// NARRATION_REPEAT_PENALTY, NARRATION_COLOR_CHANCE).
type Options struct {
	RepeatWindow  int     // how many recent lines count as repeats; 0 disables anti-repetition
	RepeatPenalty float64 // weight multiplier for a recent line; 0 excludes it
	ColorChance   float64 // chance of a colour line when a specific one matches
	Logger        *slog.Logger
}

// DefaultOptions are the plan's defaults (§9.4).
func DefaultOptions() Options {
	return Options{RepeatWindow: 20, RepeatPenalty: 0, ColorChance: 0.3}
}

// Result is one event's narration.
type Result struct {
	Text    string // the line, plus "\n" and the colour line when there is one
	Color   string // the colour line alone, or ""
	ColorID string // the colour line's ID, or ""
	LineID  string // the main line's ID; "" for the last-resort text
	Key     string // the key the main line came from
	Tags    []string
	// Reused: every candidate main line was used within the repeat window,
	// so the least recently used one was taken. Content tests measure how
	// often that happens (E4b.1).
	Reused bool
}

// Narrator narrates one game. It is stateful (tagger context, repeat
// memory, RNG), so call Narrate for every event, in order, including
// during fast-forward: skipping one changes every line after it.
// Not safe for concurrent use; a game runs on one goroutine.
type Narrator struct {
	src    LibrarySource
	r      *rand.Rand
	dir    Directory
	opts   Options
	log    *slog.Logger
	tagger *Tagger
	gc     *GameContext
	recent recentLines

	// Scratch space reused on every call.
	buf     bytes.Buffer
	cands   []candidate
	weights []float64
}

// New returns a game's narrator. r must be the game's own narration stream
// (rng.New(seed).Stream(rng.Narration)), never one the engine draws from.
func New(lib LibrarySource, r *rand.Rand, dir Directory, opts Options) *Narrator {
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Narrator{
		src: lib, r: r, dir: dir, opts: opts, log: log,
		tagger: NewTagger(), gc: NewGameContext(dir),
		recent: newRecentLines(opts.RepeatWindow),
	}
}

// Narrate narrates env. prev is the state before it (the previous event's
// state; the zero value for the first event).
func (n *Narrator) Narrate(env events.Envelope, prev events.StateSnapshot) Result {
	lib := n.src.Current()
	n.recent.tick()
	tags := n.tagger.Tag(env, prev, n.gc)
	data := BuildData(env, prev, n.dir, tags)
	switch env.Type { // the pitch that ended it, for {{.Pitch.Kind}} and {{mph .Pitch.Mph}}
	case events.TypeStrikeout, events.TypeHomeRun, events.TypeHit:
		data.Pitch = n.gc.lastPitch
	}

	res := n.mainLine(lib, env, tags, &data)
	if c, id, ok := n.colorLine(lib, tags, &data); ok {
		res.Color, res.ColorID = c, id
		res.Text += "\n" + c
	}

	tagged := env // a copy: ApplyTo clones the tag slice, env stays untouched
	tags.ApplyTo(&tagged)
	res.Tags = tagged.Tags

	n.gc.Observe(env)
	return res
}

// mainLine picks and renders the event's line: the first candidate key with
// a matching entry, else the fallback, else a last-resort text. A line that
// fails to render (validation should make that impossible) is logged and
// replaced by the fallback.
func (n *Narrator) mainLine(lib *Library, env events.Envelope, tags Tags, data *TemplateData) Result {
	fallback := FallbackKey(env.Type)
	for _, key := range append(CandidateKeys(env), fallback) {
		cands := n.candidates(lib.Entries(key), tags, 0)
		if len(cands) == 0 {
			continue
		}
		line, reused := n.pick(cands)
		text, err := n.render(line, data)
		if err == nil {
			n.recent.use(line.ID)
			return Result{Text: text, LineID: line.ID, Key: key, Reused: reused}
		}
		n.log.Error("narration: render failed", "key", key, "line", line.ID, "seq", env.Seq, "err", err)
		if key == fallback {
			break
		}
		if res, ok := n.fallbackLine(lib, fallback, tags, data, env.Seq); ok {
			return res
		}
		break
	}
	n.log.Error("narration: no template", "type", env.Type, "fallback", fallback, "seq", env.Seq)
	return Result{Text: string(env.Type) + "."}
}

// fallbackLine is mainLine for the fallback key alone.
func (n *Narrator) fallbackLine(lib *Library, key string, tags Tags, data *TemplateData, seq int64) (Result, bool) {
	cands := n.candidates(lib.Entries(key), tags, 0)
	if len(cands) == 0 {
		return Result{}, false
	}
	line, reused := n.pick(cands)
	text, err := n.render(line, data)
	if err != nil {
		n.log.Error("narration: render failed", "key", key, "line", line.ID, "seq", seq, "err", err)
		return Result{}, false
	}
	n.recent.use(line.ID)
	return Result{Text: text, LineID: line.ID, Key: key, Reused: reused}, true
}

// colorLine maybe adds colour commentary. Only entries with a filter are
// eligible (no generic colour). When at least one matches, it rolls the
// chance (always one draw), then picks like mainLine.
func (n *Narrator) colorLine(lib *Library, tags Tags, data *TemplateData) (string, string, bool) {
	cands := n.candidates(lib.Entries(ColorKey), tags, 1)
	if len(cands) == 0 {
		return "", "", false
	}
	if n.r.Float64() >= n.opts.ColorChance {
		return "", "", false
	}
	line, _ := n.pick(cands)
	text, err := n.render(line, data)
	if err != nil {
		n.log.Error("narration: render failed", "key", ColorKey, "line", line.ID, "err", err)
		return "", "", false
	}
	n.recent.use(line.ID)
	return text, line.ID, true
}

// NarrateAll narrates a whole stored game from the start, as a replay
// would: same seed, library version, options and events give the same
// results.
func NarrateAll(lib *Library, seed uint64, dir Directory, opts Options, evs []events.Envelope) []Result {
	n := New(lib, rng.New(seed).Stream(rng.Narration), dir, opts)
	out := make([]Result, len(evs))
	var prev events.StateSnapshot
	for i, ev := range evs {
		out[i] = n.Narrate(ev, prev)
		prev = ev.State
	}
	return out
}
