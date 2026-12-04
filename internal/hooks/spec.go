package hooks

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Spec kinds.
const (
	KindGlobal  = "global"  // configured for every game: the wind, flavor events (E10)
	KindAbility = "ability" // a player's ability (E9)
	KindDebug   = "debug"   // test and debug hooks (exhibitions only)
	KindGear    = "gear"    // the gear moments of a game with Custom or Prototype gear (E20.3)
	KindTeam    = "team"    // a team's ability for the season (E21.3)
)

// Spec is how a game's hook is stored (E8.5, §8.6): enough to build the
// same hook again. Games store their specs, not live hooks, and hooks are
// always built from specs (BuildAll), for new games too, so a replay or a
// recovery builds exactly what the original game ran.
type Spec struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Factory  string `json:"factory"`  // a Register name, e.g. "gameevents.wind"
	Version  string `json:"version"`  // the factory's version when the game started
	Priority int    `json:"priority"` // the hook's Priority, checked when built
	// Definition names a data definition (an ability's or the flavor
	// events') stored with the game in setup_snapshot.definitions, so an
	// edited content file can't change a replay. DefinitionHash pins it.
	Definition     string         `json:"definition,omitempty"`
	DefinitionHash string         `json:"definitionHash,omitempty"`
	Params         map[string]any `json:"params,omitempty"` // JSON values
}

// ManifestFormat is the current games.hooks format.
const ManifestFormat = 1

// Manifest is games.hooks: the game's hook specs in dispatch order.
type Manifest struct {
	FormatVersion int    `json:"formatVersion"`
	Hooks         []Spec `json:"hooks"`
}

// NewManifest validates specs and orders them by (Priority, ID), with
// their params normalized to plain JSON values, so the stored form and
// its hash are stable.
func NewManifest(specs []Spec) (Manifest, error) {
	m := Manifest{FormatVersion: ManifestFormat, Hooks: make([]Spec, 0, len(specs))}
	var errs []error
	seen := map[string]bool{}
	for _, s := range specs {
		switch {
		case s.ID == "" || s.Factory == "" || s.Version == "":
			errs = append(errs, fmt.Errorf("hooks: spec %q: ID, factory and version are required", s.ID))
			continue
		case seen[s.ID]:
			errs = append(errs, fmt.Errorf("hooks: duplicate spec %q", s.ID))
			continue
		case s.Kind != KindGlobal && s.Kind != KindAbility && s.Kind != KindDebug && s.Kind != KindGear && s.Kind != KindTeam:
			errs = append(errs, fmt.Errorf("hooks: spec %q: kind %q", s.ID, s.Kind))
			continue
		}
		seen[s.ID] = true
		if len(s.Params) > 0 {
			norm, err := NormalizeJSON(s.Params)
			if err != nil {
				errs = append(errs, fmt.Errorf("hooks: spec %q: params: %w", s.ID, err))
				continue
			}
			s.Params = norm.(map[string]any)
		} else {
			s.Params = nil
		}
		m.Hooks = append(m.Hooks, s)
	}
	slices.SortFunc(m.Hooks, func(a, b Spec) int {
		return cmp.Or(cmp.Compare(a.Priority, b.Priority), strings.Compare(a.ID, b.ID))
	})
	return m, errors.Join(errs...)
}

// ParseManifest reads games.hooks. Games stored before E8.5 have "[]"
// (or nothing): no hooks.
func ParseManifest(raw string) (Manifest, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return Manifest{FormatVersion: ManifestFormat}, nil
	}
	var m Manifest
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("hooks: games.hooks: %w", err)
	}
	if m.FormatVersion != ManifestFormat {
		return Manifest{}, fmt.Errorf("%w: games.hooks format %d, this build reads %d", ErrHookSetMismatch, m.FormatVersion, ManifestFormat)
	}
	return m, nil
}

// JSON is the stored form. encoding/json sorts map keys at every level, so
// equal manifests give equal bytes.
func (m Manifest) JSON() (string, error) {
	if m.Hooks == nil {
		m.Hooks = []Spec{}
	}
	b, err := json.Marshal(m)
	return string(b), err
}

// Hash fingerprints the hook set: "sha256:<hex>" of its JSON. It's part of
// a game's determinism fingerprint (logged at start, stored in
// setup_snapshot.hookSetHash).
func (m Manifest) Hash() string {
	s, err := m.JSON()
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// DefinitionHash is "sha256:<hex>" of a definition's compacted JSON, so
// whitespace doesn't change it.
func DefinitionHash(raw json.RawMessage) (string, error) {
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return "", fmt.Errorf("hooks: definition: %w", err)
	}
	sum := sha256.Sum256(b.Bytes())
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
