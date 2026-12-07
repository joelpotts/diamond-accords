package multiseason

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/league"
	"baseball-sim/internal/offseason"
)

// CheckCaps checks E19.1's caps after season's Reveal (season number n),
// from the database: every attribute raise in its ledger stays at or below
// min(the player's version-1 value + 15, the attribute's max) (a swap's
// other side may exceed it, as E19.1 allows, but never raises it); no
// rostered player has more than 3 abilities or 5 pitches; no player holds
// two pieces in one slot. Each violation names the season and the player.
func CheckCaps(ctx context.Context, conn *sql.DB, season string, n int) ([]string, error) {
	var out []string
	caps := offseason.DefaultCaps
	type attrs struct {
		Attrs map[string]int `json:"attrs"`
	}
	err := query(ctx, conn, `
SELECT c.player_id, c.before, c.after, v.attrs
FROM offseason_changes c
JOIN player_attributes v ON v.player_id = c.player_id AND v.version = 1
WHERE c.season_id = ? AND c.kind = 'attributes' AND c.player_id IS NOT NULL
ORDER BY c.seq`, []any{season}, func(r *sql.Rows) error {
		var player, beforeJSON, afterJSON, genJSON string
		if err := r.Scan(&player, &beforeJSON, &afterJSON, &genJSON); err != nil {
			return err
		}
		var before, after attrs
		var generated map[string]int
		if err := json.Unmarshal([]byte(beforeJSON), &before); err != nil {
			return fmt.Errorf("player %s before: %w", player, err)
		}
		if err := json.Unmarshal([]byte(afterJSON), &after); err != nil {
			return fmt.Errorf("player %s after: %w", player, err)
		}
		if err := json.Unmarshal([]byte(genJSON), &generated); err != nil {
			return fmt.Errorf("player %s version 1: %w", player, err)
		}
		for _, key := range sortedKeys(after.Attrs) {
			a, b := after.Attrs[key], before.Attrs[key]
			def, ok := domain.AttrByKey(key)
			if !ok {
				out = append(out, fmt.Sprintf("season %d: player %s: unknown attribute %q", n, player, key))
				continue
			}
			ceil := min(generated[key]+caps.AttrGrowth, def.Max)
			switch {
			case a > def.Max:
				out = append(out, fmt.Sprintf("season %d: player %s: %s %d, above its max %d", n, player, key, a, def.Max))
			case a > b && a > ceil:
				out = append(out, fmt.Sprintf("season %d: player %s: %s raised %d -> %d, above min(generated %d + %d, max %d) = %d",
					n, player, key, b, a, generated[key], caps.AttrGrowth, def.Max, ceil))
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("multiseason: caps: %w", err)
	}

	for _, c := range []struct {
		what, table string
		cap         int
	}{{"abilities", "player_abilities", caps.Abilities}, {"pitches", "player_pitches", caps.Pitches}} {
		err := query(ctx, conn, `
SELECT re.player_id, count(*) FROM roster_entries re JOIN `+c.table+` t ON t.player_id = re.player_id
WHERE re.season_id = ? GROUP BY re.player_id HAVING count(*) > ? ORDER BY re.player_id`,
			[]any{league.CurrentRosterSeason, c.cap}, func(r *sql.Rows) error {
				var player string
				var k int
				if err := r.Scan(&player, &k); err != nil {
					return err
				}
				out = append(out, fmt.Sprintf("season %d: player %s: %d %s, cap %d", n, player, k, c.what, c.cap))
				return nil
			})
		if err != nil {
			return nil, fmt.Errorf("multiseason: caps: %w", err)
		}
	}
	err = query(ctx, conn, `
SELECT holder_player_id, slot, count(*) FROM gear
WHERE holder_player_id IS NOT NULL AND retired_into IS NULL
GROUP BY holder_player_id, slot HAVING count(*) > 1 ORDER BY holder_player_id, slot`, nil, func(r *sql.Rows) error {
		var player, slot string
		var k int
		if err := r.Scan(&player, &slot, &k); err != nil {
			return err
		}
		out = append(out, fmt.Sprintf("season %d: player %s: %d pieces in the %s slot", n, player, k, slot))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("multiseason: caps: %w", err)
	}
	return out, nil
}

func sortedKeys(m map[string]int) []string { return slices.Sorted(maps.Keys(m)) }
