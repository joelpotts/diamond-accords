// Package simcfg loads config/sim.yaml into engine.Constants. The engine
// can't read files (it is pure), so parsing happens here and the engine
// only ever sees the parsed struct.
package simcfg

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/engine"
)

// Load reads and validates the constants file at path.
func Load(path string) (engine.Constants, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return engine.Constants{}, fmt.Errorf("simcfg: %w", err)
	}
	return parse(data, path)
}

// LoadFS is Load for a file system (tests, embedded configs).
func LoadFS(fsys fs.FS, path string) (engine.Constants, error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return engine.Constants{}, fmt.Errorf("simcfg: %w", err)
	}
	return parse(data, path)
}

func parse(data []byte, path string) (engine.Constants, error) {
	fail := func(err error) (engine.Constants, error) {
		return engine.Constants{}, fmt.Errorf("simcfg: %s: %w", path, err)
	}

	// First pass: compare the document's keys with the struct, so unknown
	// and missing keys are reported by their full path ("pitch.zoneRat"),
	// which yaml's own strict mode doesn't do.
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fail(err)
	}
	if len(doc.Content) == 0 {
		return fail(errors.New("empty file"))
	}
	if errs := checkKeys(doc.Content[0], reflect.TypeFor[engine.Constants](), ""); len(errs) > 0 {
		return fail(errors.Join(errs...))
	}

	var c engine.Constants
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // backstop for anything checkKeys doesn't model
	if err := dec.Decode(&c); err != nil {
		return fail(err)
	}
	if err := c.Validate(); err != nil {
		return fail(err)
	}
	return c, nil
}

// checkKeys reports keys in node that t has no field for, and fields of t
// that node doesn't set. A missing key would otherwise silently be 0.
func checkKeys(node *yaml.Node, t reflect.Type, path string) []error {
	if t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Struct {
		if node.Kind != yaml.SequenceNode {
			return []error{fmt.Errorf("%s: want a list (line %d)", orRoot(path), node.Line)}
		}
		var errs []error
		for i, item := range node.Content {
			errs = append(errs, checkKeys(item, t.Elem(), fmt.Sprintf("%s[%d]", path, i))...)
		}
		return errs
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	if node.Kind != yaml.MappingNode {
		return []error{fmt.Errorf("%s: want a mapping (line %d)", orRoot(path), node.Line)}
	}
	fields := map[string]reflect.StructField{}
	var order []string // declaration order, for stable error output
	for i := range t.NumField() {
		f := t.Field(i)
		key, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		fields[key] = f
		order = append(order, key)
	}

	var errs []error
	seen := map[string]bool{}
	for i := 0; i+1 < len(node.Content); i += 2 {
		k, v := node.Content[i], node.Content[i+1]
		f, ok := fields[k.Value]
		if !ok {
			errs = append(errs, fmt.Errorf("%s: unknown key (line %d)", join(path, k.Value), k.Line))
			continue
		}
		seen[k.Value] = true
		errs = append(errs, checkKeys(v, f.Type, join(path, k.Value))...)
	}
	for _, key := range order {
		if !seen[key] {
			errs = append(errs, fmt.Errorf("%s: missing", join(path, key)))
		}
	}
	return errs
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func orRoot(path string) string {
	if path == "" {
		return "(root)"
	}
	return path
}
