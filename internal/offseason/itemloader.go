package offseason

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"

	"go.yaml.in/yaml/v3"
)

// ItemCatalog is the loaded, validated data items.
type ItemCatalog struct {
	byID map[string]*dataItem
}

var (
	itemKeys   = map[string]bool{"id": true, "name": true, "description": true, "kind": true, "pool": true, "tags": true, "faction": true, "origin": true, "version": true, "target": true, "effects": true, "changes": true}
	targetKeys = map[string]bool{"pick": true, "among": true, "stat": true, "attr": true, "order": true, "count": true, "fallback": true, "requires_scaled": true}
	changeKeys = map[string]bool{"target": true, "effects": true}
	effectKeys = map[string]bool{"attr": true, "add": true}
)

// itemUnknownKeys reports keys an item, its target or its effects have
// that the format doesn't, with line numbers.
func itemUnknownKeys(n *yaml.Node) []error {
	check := func(n *yaml.Node, allowed map[string]bool, path string) []error {
		if n.Kind != yaml.MappingNode {
			return nil
		}
		var errs []error
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i]; !allowed[k.Value] {
				errs = append(errs, fmt.Errorf("line %d: unknown key %s%s", k.Line, path, k.Value))
			}
		}
		return errs
	}
	errs := check(n, itemKeys, "")
	if n.Kind != yaml.MappingNode {
		return errs
	}
	// targetAndEffects checks a mapping's target and effects (the item's
	// own, or one change's).
	targetAndEffects := func(n *yaml.Node, path string) []error {
		var errs []error
		for i := 0; i+1 < len(n.Content); i += 2 {
			switch k, v := n.Content[i], n.Content[i+1]; k.Value {
			case "target":
				errs = append(errs, check(v, targetKeys, path+"target.")...)
			case "effects":
				for _, e := range v.Content {
					errs = append(errs, check(e, effectKeys, path+"effects.")...)
				}
			}
		}
		return errs
	}
	errs = append(errs, targetAndEffects(n, "")...)
	for i := 0; i+1 < len(n.Content); i += 2 {
		if k, v := n.Content[i], n.Content[i+1]; k.Value == "changes" {
			for j, ch := range v.Content {
				path := fmt.Sprintf("changes[%d].", j+1)
				errs = append(errs, check(ch, changeKeys, path)...)
				if ch.Kind == yaml.MappingNode {
					errs = append(errs, targetAndEffects(ch, path)...)
				}
			}
		}
	}
	return errs
}

// LoadItems reads every *.yaml file in fsys's root (content/items) and
// validates each data item. Every problem is reported together, each as
// "file:line id: message".
func LoadItems(fsys fs.FS) (*ItemCatalog, error) {
	names, err := fs.Glob(fsys, "*.yaml")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	c := &ItemCatalog{byID: map[string]*dataItem{}}
	where := map[string]string{}
	var errs []error
	for _, name := range names {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if len(doc.Content) == 0 {
			continue
		}
		list := doc.Content[0]
		if list.Kind != yaml.SequenceNode {
			errs = append(errs, fmt.Errorf("%s:%d: want a list of items", name, list.Line))
			continue
		}
		for _, node := range list.Content {
			at := fmt.Sprintf("%s:%d", name, node.Line)
			var d ItemDef
			problems := itemUnknownKeys(node)
			if err := node.Decode(&d); err != nil {
				problems = append(problems, err)
			} else {
				d.normalize()
				if err := d.validate(); err != nil {
					problems = append(problems, err)
				}
			}
			if prev, dup := where[d.ID]; dup && d.ID != "" {
				problems = append(problems, fmt.Errorf("duplicate id (also at %s)", prev))
			}
			if len(problems) > 0 {
				errs = append(errs, fmt.Errorf("%s %s: %w", at, d.ID, errors.Join(problems...)))
				continue
			}
			where[d.ID] = at
			c.byID[d.ID] = newDataItem(&d)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("offseason: invalid items:\n%w", err)
	}
	return c, nil
}

// IDs lists the data items, sorted.
func (c *ItemCatalog) IDs() []string { return slices.Sorted(maps.Keys(c.byID)) }
