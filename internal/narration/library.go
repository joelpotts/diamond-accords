package narration

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/engine/events"
)

// Severity of a diagnostic.
type Severity uint8

// Severities.
const (
	SevError Severity = iota
	SevWarning
)

// Diagnostic is one problem found while loading templates.
type Diagnostic struct {
	Severity Severity
	File     string
	Line     int
	Key      string
	LineIdx  int // index in the entry's text list; -1 for the entry itself
	Msg      string
}

func (d Diagnostic) String() string {
	where := fmt.Sprintf("%s:%d", d.File, d.Line)
	if d.Key != "" {
		where += " " + d.Key
		if d.LineIdx >= 0 {
			where += fmt.Sprintf("[%d]", d.LineIdx)
		}
	}
	sev := "error"
	if d.Severity == SevWarning {
		sev = "warning"
	}
	return fmt.Sprintf("%s: %s: %s", where, sev, d.Msg)
}

// ErrInvalid is returned (wrapped) when templates have errors.
var ErrInvalid = errors.New("narration: invalid templates")

// Line is one template line.
type Line struct {
	ID   string // <key>#<entryIdx>.<lineIdx>@<file>, stable for anti-repetition
	Text string
	tmpl *template.Template
}

// Entry is one key's lines with an optional filter and weight.
type Entry struct {
	Key    string
	When   map[string][]string // tag -> allowed values; empty: always applies
	Weight float64
	Lines  []Line
	File   string
	Pos    int // entry index in its file
}

// Matches reports whether the entry's filter accepts tags: for every tag
// in the filter, at least one of the event's values is allowed.
func (e *Entry) Matches(tags Tags) bool {
	for tag, allowed := range e.When {
		if !slices.ContainsFunc(tags[tag], func(v string) bool { return slices.Contains(allowed, v) }) {
			return false
		}
	}
	return true
}

// Library is a loaded, validated, immutable set of templates.
type Library struct {
	byKey   map[string][]*Entry
	version string
}

// Entries returns the entries for a key, in file then position order.
func (l *Library) Entries(key string) []*Entry { return l.byKey[key] }

// Keys returns every key, sorted.
func (l *Library) Keys() []string {
	keys := make([]string, 0, len(l.byKey))
	for k := range l.byKey {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Version identifies the template content: a hash of the sorted file names
// and contents. Record it with a game so re-narration can tell whether the
// text would match.
func (l *Library) Version() string { return l.version }

// Render executes a line.
func (l *Library) Render(line Line, data TemplateData) (string, error) {
	var b strings.Builder
	if err := line.tmpl.Execute(&b, data); err != nil {
		return "", err
	}
	return b.String(), nil
}

// Load reads every *.yaml file in fsys's root, validates everything and
// returns the library with any warnings. On any error it returns nil, all
// diagnostics and an error wrapping ErrInvalid.
func Load(fsys fs.FS) (*Library, []Diagnostic, error) {
	names, err := fs.Glob(fsys, "*.yaml")
	if err != nil {
		return nil, nil, err
	}
	slices.Sort(names)
	lib := &Library{byKey: map[string][]*Entry{}}
	var diags []Diagnostic
	h := sha256.New()
	for _, name := range names {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, nil, err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", name, len(data))
		h.Write(data)
		entries, ds := parseFile(name, data)
		diags = append(diags, ds...)
		for _, e := range entries {
			lib.byKey[e.Key] = append(lib.byKey[e.Key], e)
		}
	}
	lib.version = hex.EncodeToString(h.Sum(nil))[:16]

	nErr := 0
	for _, d := range diags {
		if d.Severity == SevError {
			nErr++
		}
	}
	if nErr > 0 {
		return nil, diags, fmt.Errorf("%w: %d errors", ErrInvalid, nErr)
	}
	return lib, diags, nil
}

var entryFields = []string{"key", "when", "weight", "text"}

func parseFile(name string, data []byte) ([]*Entry, []Diagnostic) {
	var diags []Diagnostic
	fail := func(line int, key string, idx int, format string, args ...any) {
		diags = append(diags, Diagnostic{SevError, name, line, key, idx, fmt.Sprintf(format, args...)})
	}
	warn := func(line int, key string, format string, args ...any) {
		diags = append(diags, Diagnostic{SevWarning, name, line, key, -1, fmt.Sprintf(format, args...)})
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		fail(0, "", -1, "%v", err)
		return nil, diags
	}
	if len(doc.Content) == 0 {
		return nil, nil // empty file
	}
	root := doc.Content[0]
	if root.Kind != yaml.SequenceNode {
		fail(root.Line, "", -1, "want a list of entries")
		return nil, diags
	}

	var entries []*Entry
	for pos, item := range root.Content {
		if item.Kind != yaml.MappingNode {
			fail(item.Line, "", -1, "entry %d: want a mapping", pos)
			continue
		}
		e := &Entry{Weight: 1, File: name, Pos: pos}
		fields := map[string]*yaml.Node{}
		for i := 0; i+1 < len(item.Content); i += 2 {
			k := item.Content[i]
			if !slices.Contains(entryFields, k.Value) {
				fail(k.Line, "", -1, "unknown field %q (want one of %s)", k.Value, strings.Join(entryFields, ", "))
				continue
			}
			fields[k.Value] = item.Content[i+1]
		}
		if n, ok := fields["key"]; !ok || n.Kind != yaml.ScalarNode || n.Value == "" {
			fail(item.Line, "", -1, "entry %d: missing key", pos)
			continue
		}
		e.Key = fields["key"].Value
		evType, known := keyType(e.Key)
		if !known || !validKeyShape(e.Key) {
			fail(item.Line, e.Key, -1, "unknown key %q: not an event key, color, fallback.<type>, custom.<subtype>, ability.<id>.trigger, flavor.<id>[.end], gear.<slot>[.stolen] or team_ability.<id>.active", e.Key)
			continue
		}
		if sub, ok := strings.CutPrefix(e.Key, "custom."); ok && !slices.Contains(events.CustomSubtypes, sub) ||
			strings.HasPrefix(e.Key, "ability.") || strings.HasPrefix(e.Key, "flavor.") || strings.HasPrefix(e.Key, "team_ability.") {
			warn(item.Line, e.Key, "no current custom subtype or ability uses this key yet")
		}

		if n, ok := fields["weight"]; ok {
			w, err := strconv.ParseFloat(n.Value, 64)
			if err != nil || !(w > 0) {
				fail(n.Line, e.Key, -1, "weight %q: want a number > 0", n.Value)
			}
			e.Weight = w
		}
		if n, ok := fields["when"]; ok {
			if strings.HasPrefix(e.Key, "fallback.") {
				fail(n.Line, e.Key, -1, "fallbacks can't have a when filter: they must always apply")
			}
			e.When = parseWhen(n, func(line int, format string, args ...any) { fail(line, e.Key, -1, format, args...) })
		}

		textNode, ok := fields["text"]
		var texts []*yaml.Node
		switch {
		case !ok:
		case textNode.Kind == yaml.ScalarNode:
			texts = []*yaml.Node{textNode}
		case textNode.Kind == yaml.SequenceNode:
			texts = textNode.Content
		}
		if len(texts) == 0 {
			fail(item.Line, e.Key, -1, "no text lines")
			continue
		}
		fixture, _ := Fixture(evType)
		for i, tn := range texts {
			if tn.Kind != yaml.ScalarNode || strings.TrimSpace(tn.Value) == "" {
				fail(tn.Line, e.Key, i, "empty text line")
				continue
			}
			id := fmt.Sprintf("%s#%d.%d@%s", e.Key, pos, i, path.Base(name))
			tmpl, err := template.New(id).Funcs(Helpers).Option("missingkey=error").Parse(tn.Value)
			if err != nil {
				fail(tn.Line, e.Key, i, "parse: %v", err)
				continue
			}
			// Placeholder check: render against everything this event
			// type provides. Unknown fields, people not in the event and
			// missing payload keys all fail here.
			var out strings.Builder
			if err := tmpl.Execute(&out, fixture); err != nil {
				fail(tn.Line, e.Key, i, "%v (fields available to %s events: see narration.Fixture)", err, evType)
				continue
			}
			if s := out.String(); strings.Contains(s, "<no value>") || strings.Contains(s, "<nil>") {
				fail(tn.Line, e.Key, i, "renders an empty value: %q", s)
				continue
			}
			e.Lines = append(e.Lines, Line{ID: id, Text: tn.Value, tmpl: tmpl})
		}
		entries = append(entries, e)
	}
	return entries, diags
}

// validKeyShape checks the namespaced key forms.
func validKeyShape(key string) bool {
	parts := strings.Split(key, ".")
	switch parts[0] {
	case "ability":
		return len(parts) == 3 && parts[1] != "" && parts[2] == "trigger"
	case "custom":
		// "custom" alone covers every custom event; "custom.<subtype>" one.
		return len(parts) == 1 || len(parts) == 2 && parts[1] != ""
	case "flavor":
		// flavor.<id> and, after a pause, flavor.<id>.end (E10.4).
		return len(parts) == 2 && parts[1] != "" || len(parts) == 3 && parts[1] != "" && parts[2] == "end"
	case "team_ability":
		// team_ability.<id>.active (E21.3).
		return len(parts) == 3 && parts[1] != "" && parts[2] == "active"
	case "gear":
		// gear.<slot> and gear.<slot>.stolen (E20.3): the gear moments
		// hook names exactly these, so they never warn.
		slot := len(parts) >= 2 && slices.Contains(GearSlots, parts[1])
		return slot && (len(parts) == 2 || len(parts) == 3 && parts[2] == "stolen")
	}
	return true
}

// parseWhen reads a filter: tag -> value or list of values, every tag and
// value checked against TagSchema.
func parseWhen(n *yaml.Node, fail func(line int, format string, args ...any)) map[string][]string {
	if n.Kind != yaml.MappingNode {
		fail(n.Line, "when: want a mapping of tag to values")
		return nil
	}
	schema := TagSchema()
	when := map[string][]string{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		tag, vals := n.Content[i], n.Content[i+1]
		allowed, ok := schema[tag.Value]
		if !ok {
			fail(tag.Line, "when: unknown tag %q (known: %s)", tag.Value, strings.Join(sortedKeys(schema), ", "))
			continue
		}
		var list []*yaml.Node
		switch vals.Kind {
		case yaml.ScalarNode:
			list = []*yaml.Node{vals}
		case yaml.SequenceNode:
			list = vals.Content
		default:
			fail(vals.Line, "when.%s: want a value or a list", tag.Value)
			continue
		}
		for _, v := range list {
			if !slices.Contains(allowed, v.Value) {
				fail(v.Line, "when.%s: unknown value %q (allowed: %s)", tag.Value, v.Value, strings.Join(allowed, ", "))
				continue
			}
			when[tag.Value] = append(when[tag.Value], v.Value)
		}
	}
	return when
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
