package league

import (
	"encoding/json"
	"strconv"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/store"
)

// AbilityRows are the abilities table: data abilities with their canonical
// definition (what games store), code abilities with their Meta as JSON
// (E9.2). cmd/seed and the server's boot (E16.2) upsert them before saving
// players.
func AbilityRows(c *abilities.Catalog, r *abilities.Registry) ([]store.Ability, error) {
	var rows []store.Ability
	for _, id := range r.IDs() {
		info, _ := r.Info(id)
		row := store.Ability{ID: id, Name: info.Name, Description: info.Description, Kind: info.Kind}
		if raw, ok := c.Definition(id); ok {
			d, _ := c.Get(id)
			row.Definition, row.Version = string(raw), int64(d.Version)
		} else {
			meta, _ := abilities.CodeMeta(id)
			raw, err := json.Marshal(meta)
			if err != nil {
				return nil, err
			}
			// The table's version is a number; a code ability's version is
			// a string, kept whole in its definition.
			row.Definition, row.Version = string(raw), 1
			if v, err := strconv.ParseInt(meta.Version, 10, 64); err == nil {
				row.Version = v
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}
