package simcfg

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/engine"
)

// Override sets one key of the constants file: Key is its path
// ("pitch.zoneRate.base", "bip.outcomes[10].hr",
// "bip.battedBall.quality.barrelLA"), Value is YAML ("0.48", "[0.3, 0.4]").
type Override struct {
	Key, Value string
}

func (o Override) String() string { return o.Key + "=" + o.Value }

// ParseOverride parses "key=value".
func ParseOverride(s string) (Override, error) {
	k, v, ok := strings.Cut(s, "=")
	k, v = strings.TrimSpace(k), strings.TrimSpace(v)
	if !ok || k == "" || v == "" {
		return Override{}, fmt.Errorf("simcfg: override %q: want key=value", s)
	}
	return Override{Key: k, Value: v}, nil
}

// LoadWithOverrides is Load with some keys replaced in memory (simcli
// calibrate --set, E13.2). The overrides are applied to the file's YAML
// and the result goes through the same parsing and validation as the file,
// so the engine version is the one the file would give with those values.
func LoadWithOverrides(path string, overrides []Override) (engine.Constants, error) {
	if len(overrides) == 0 {
		return Load(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return engine.Constants{}, fmt.Errorf("simcfg: %w", err)
	}
	data, err = ApplyOverrides(data, overrides)
	if err != nil {
		return engine.Constants{}, fmt.Errorf("simcfg: %s: %w", path, err)
	}
	return parse(data, path)
}

// ApplyOverrides returns the YAML document with the overrides applied. An
// unknown key is an error; the full checks happen when it's parsed.
func ApplyOverrides(data []byte, overrides []Override) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, errors.New("empty file")
	}
	var errs []error
	for _, o := range overrides {
		var val yaml.Node
		if err := yaml.Unmarshal([]byte(o.Value), &val); err != nil || len(val.Content) == 0 {
			errs = append(errs, fmt.Errorf("override %s: value isn't YAML", o))
			continue
		}
		target, err := find(doc.Content[0], o.Key, "")
		if err != nil {
			errs = append(errs, fmt.Errorf("override %s: %w", o, err))
			continue
		}
		*target = *val.Content[0]
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return yaml.Marshal(&doc)
}

// find walks a key path down from node. Mapping keys may contain dots
// ("params.bip.carry_ft.neutral"), so the longest key that matches wins;
// "[i]" indexes a list.
func find(node *yaml.Node, path, at string) (*yaml.Node, error) {
	if path == "" {
		return node, nil
	}
	if rest, ok := strings.CutPrefix(path, "["); ok {
		idx, after, ok := strings.Cut(rest, "]")
		i, err := strconv.Atoi(idx)
		if !ok || err != nil || node.Kind != yaml.SequenceNode {
			return nil, fmt.Errorf("%s: not a list index", at+"["+idx+"]")
		}
		if i < 0 || i >= len(node.Content) {
			return nil, fmt.Errorf("%s[%d]: out of range (%d items)", at, i, len(node.Content))
		}
		return find(node.Content[i], strings.TrimPrefix(after, "."), fmt.Sprintf("%s[%d]", at, i))
	}
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: unknown key %q", orRoot(at), path)
	}
	best := -1
	for i := 0; i+1 < len(node.Content); i += 2 {
		k := node.Content[i].Value
		if (path == k || strings.HasPrefix(path, k+".") || strings.HasPrefix(path, k+"[")) &&
			(best < 0 || len(k) > len(node.Content[best].Value)) {
			best = i
		}
	}
	if best < 0 {
		head, _, _ := strings.Cut(path, ".")
		return nil, fmt.Errorf("unknown key %s", join(at, head))
	}
	k := node.Content[best].Value
	return find(node.Content[best+1], strings.TrimPrefix(strings.TrimPrefix(path, k), "."), join(at, k))
}
