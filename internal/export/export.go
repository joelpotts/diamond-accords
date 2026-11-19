// Package export writes a season's (or a game's, or the exhibitions')
// stored data as Parquet files for analysis in DuckDB or pandas (E6.6,
// §12.3). It streams: rows are read a game at a time and written in
// batches, so memory stays bounded whatever the season's size, and each
// read is a short query (a long read would stop SQLite checkpointing the
// WAL while it ran).
package export

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/compress"
	"github.com/parquet-go/parquet-go/compress/snappy"
	"github.com/parquet-go/parquet-go/compress/zstd"
)

// Scope picks the games to export: one season, one game, or every
// exhibition.
type Scope struct {
	Season      string
	Game        string
	Exhibitions bool
}

// Dir is the scope's Hive-style directory: season=<id>, game=<id> or
// kind=exhibition.
func (s Scope) Dir() string {
	switch {
	case s.Season != "":
		return "season=" + s.Season
	case s.Game != "":
		return "game=" + s.Game
	default:
		return "kind=exhibition"
	}
}

func (s Scope) where() (string, any, error) {
	n := 0
	for _, set := range []bool{s.Season != "", s.Game != "", s.Exhibitions} {
		if set {
			n++
		}
	}
	if n != 1 {
		return "", nil, errors.New("export: choose exactly one of a season, a game or the exhibitions")
	}
	switch {
	case s.Season != "":
		return "season_id = ?", s.Season, nil
	case s.Game != "":
		return "id = ?", s.Game, nil
	default:
		return "kind = ?", "exhibition", nil
	}
}

// Tables that can be exported.
const (
	TableEvents = "events"
	TableGames  = "games"
	TableLines  = "lines"
)

// Options tune an export.
type Options struct {
	Out          string   // the output directory (the scope's directory goes inside)
	Tables       []string // TableEvents, TableGames, TableLines; empty: all
	RowGroupSize int64    // rows per Parquet row group; default 100,000
	Compression  string   // zstd (default) or snappy
	// IncludeSetup adds games.setup_snapshot, which holds hidden
	// attributes: for admin analysis only.
	IncludeSetup bool
}

// File is one written file.
type File struct {
	Table string
	Path  string
	Rows  int64
	Bytes int64
}

// Summary is what an export wrote.
type Summary struct {
	Games    int
	Files    []File
	Duration time.Duration
}

// batchRows is how many rows are handed to the Parquet writer at a time.
const batchRows = 10_000

// Export writes the scope's tables under opts.Out/<scope dir>/. Each file
// is written as <name>.parquet.tmp and renamed when complete, so a failed
// or killed export leaves no partial .parquet file; leftover .tmp files are
// removed at the start of the next export into the same directory.
func Export(ctx context.Context, db *sql.DB, scope Scope, opts Options) (Summary, error) {
	start := time.Now()
	cond, arg, err := scope.where()
	if err != nil {
		return Summary{}, err
	}
	if opts.Out == "" {
		return Summary{}, errors.New("export: an output directory is required")
	}
	if opts.RowGroupSize <= 0 {
		opts.RowGroupSize = 100_000
	}
	codec, err := codecFor(opts.Compression)
	if err != nil {
		return Summary{}, err
	}
	tables := opts.Tables
	if len(tables) == 0 {
		tables = []string{TableGames, TableEvents, TableLines}
	}
	for _, t := range tables {
		if !slices.Contains([]string{TableEvents, TableGames, TableLines}, t) {
			return Summary{}, fmt.Errorf("export: unknown table %q (want events, games or lines)", t)
		}
	}

	dir := filepath.Join(opts.Out, scope.Dir())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Summary{}, err
	}
	if err := removeTmp(dir); err != nil {
		return Summary{}, err
	}

	ids, err := gameIDs(ctx, db, cond, arg)
	if err != nil {
		return Summary{}, err
	}
	if len(ids) == 0 {
		return Summary{}, fmt.Errorf("export: no games in %s", scope.Dir())
	}

	wopts := []parquet.WriterOption{parquet.Compression(codec), parquet.MaxRowsPerRowGroup(opts.RowGroupSize)}
	sum := Summary{Games: len(ids)}
	add := func(f File, err error) error {
		if err == nil {
			sum.Files = append(sum.Files, f)
		}
		return err
	}
	for _, t := range tables {
		switch t {
		case TableGames:
			if opts.IncludeSetup {
				err = add(writeTable(ctx, dir, "games", wopts, ids, func(ctx context.Context, id string, emit func(GameWithSetup) error) error {
					return eachGame(ctx, db, id, true, func(g GameWithSetup) error { return emit(g) })
				}))
			} else {
				err = add(writeTable(ctx, dir, "games", wopts, ids, func(ctx context.Context, id string, emit func(Game) error) error {
					return eachGame(ctx, db, id, false, func(g GameWithSetup) error { return emit(g.Game()) })
				}))
			}
		case TableEvents:
			err = add(writeTable(ctx, dir, "game_events", wopts, ids, func(ctx context.Context, id string, emit func(Event) error) error {
				return eachEvent(ctx, db, id, emit)
			}))
		case TableLines:
			if err = add(writeTable(ctx, dir, "batting_lines", wopts, ids, func(ctx context.Context, id string, emit func(BattingLine) error) error {
				return eachBattingLine(ctx, db, id, emit)
			})); err != nil {
				break
			}
			if err = add(writeTable(ctx, dir, "pitching_lines", wopts, ids, func(ctx context.Context, id string, emit func(PitchingLine) error) error {
				return eachPitchingLine(ctx, db, id, emit)
			})); err != nil {
				break
			}
			err = add(writeTable(ctx, dir, "fielding_lines", wopts, ids, func(ctx context.Context, id string, emit func(FieldingLine) error) error {
				return eachFieldingLine(ctx, db, id, emit)
			}))
		}
		if err != nil {
			return sum, err
		}
	}
	sum.Duration = time.Since(start)
	return sum, nil
}

func codecFor(name string) (compress.Codec, error) {
	switch name {
	case "", "zstd":
		return &zstd.Codec{}, nil
	case "snappy":
		return &snappy.Codec{}, nil
	}
	return nil, fmt.Errorf("export: compression %q: want zstd or snappy", name)
}

func removeTmp(dir string) error {
	tmps, err := filepath.Glob(filepath.Join(dir, "*.parquet.tmp"))
	if err != nil {
		return err
	}
	for _, f := range tmps {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	return nil
}

func gameIDs(ctx context.Context, db *sql.DB, cond string, arg any) ([]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT id FROM games WHERE "+cond+" ORDER BY id", arg)
	if err != nil {
		return nil, fmt.Errorf("export: games: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// writeTable writes one file: each game's rows, from read, in game order.
func writeTable[T any](ctx context.Context, dir, name string, wopts []parquet.WriterOption, ids []string,
	read func(ctx context.Context, id string, emit func(T) error) error) (File, error) {
	final := filepath.Join(dir, name+".parquet")
	tmp := final + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return File{}, err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(tmp)
		}
	}()
	w := parquet.NewGenericWriter[T](f, wopts...)
	batch := make([]T, 0, batchRows)
	var n int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if _, err := w.Write(batch); err != nil {
			return fmt.Errorf("export: %s: %w", name, err)
		}
		n += int64(len(batch))
		batch = batch[:0]
		return nil
	}
	emit := func(r T) error {
		batch = append(batch, r)
		if len(batch) == batchRows {
			return flush()
		}
		return nil
	}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return File{}, err
		}
		if err := read(ctx, id, emit); err != nil {
			return File{}, fmt.Errorf("export: %s of %s: %w", name, id, err)
		}
	}
	if err := flush(); err != nil {
		return File{}, err
	}
	if err := w.Close(); err != nil {
		return File{}, fmt.Errorf("export: %s: %w", name, err)
	}
	if err := f.Sync(); err != nil {
		return File{}, err
	}
	info, err := f.Stat()
	if err != nil {
		return File{}, err
	}
	if err := f.Close(); err != nil {
		return File{}, err
	}
	if err := os.Rename(tmp, final); err != nil {
		return File{}, err
	}
	ok = true
	return File{Table: name, Path: final, Rows: n, Bytes: info.Size()}, nil
}

// ---------------------------------------------------------------- rows

// Event is a game_events row, plus convenience columns pulled from the
// state with json_extract.
type Event struct {
	GameID     string   `parquet:"game_id"`
	Seq        int64    `parquet:"seq"`
	Type       string   `parquet:"type"`
	Category   string   `parquet:"category"`
	Source     string   `parquet:"source"`
	Importance int64    `parquet:"importance"`
	Inning     int64    `parquet:"inning"`
	Half       string   `parquet:"half"` // T or B
	PitchOfPA  *int64   `parquet:"pitch_of_pa,optional"`
	Payload    string   `parquet:"payload"` // JSON
	State      string   `parquet:"state"`   // JSON
	Narration  *string  `parquet:"narration,optional"`
	DisplayMs  int64    `parquet:"display_ms"`
	Tags       []string `parquet:"tags,list"`
	CreatedAt  string   `parquet:"created_at"`

	SeasonID  *string `parquet:"season_id,optional"`
	BatterID  *string `parquet:"batter_id,optional"`
	PitcherID *string `parquet:"pitcher_id,optional"`
	Outs      int64   `parquet:"outs"`
	Balls     int64   `parquet:"balls"`
	Strikes   int64   `parquet:"strikes"`
	AwayScore int64   `parquet:"away_score"`
	HomeScore int64   `parquet:"home_score"`
}

const eventsQuery = `
SELECT e.game_id, e.seq, e.type, e.category, e.source, e.importance, e.inning, e.half, e.pitch_of_pa,
       e.payload, e.state, e.narration, e.display_ms, e.tags, e.created_at,
       g.season_id,
       json_extract(e.state, '$.batterId'), json_extract(e.state, '$.pitcherId'),
       coalesce(json_extract(e.state, '$.outs'), 0), coalesce(json_extract(e.state, '$.balls'), 0),
       coalesce(json_extract(e.state, '$.strikes'), 0),
       coalesce(json_extract(e.state, '$.score.away'), 0), coalesce(json_extract(e.state, '$.score.home'), 0)
FROM game_events e JOIN games g ON g.id = e.game_id
WHERE e.game_id = ?
ORDER BY e.seq`

func eachEvent(ctx context.Context, db *sql.DB, gameID string, emit func(Event) error) error {
	rows, err := db.QueryContext(ctx, eventsQuery, gameID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var e Event
		var tags string
		if err := rows.Scan(&e.GameID, &e.Seq, &e.Type, &e.Category, &e.Source, &e.Importance, &e.Inning, &e.Half,
			&e.PitchOfPA, &e.Payload, &e.State, &e.Narration, &e.DisplayMs, &tags, &e.CreatedAt,
			&e.SeasonID, &e.BatterID, &e.PitcherID, &e.Outs, &e.Balls, &e.Strikes, &e.AwayScore, &e.HomeScore); err != nil {
			return err
		}
		if e.Tags, err = decodeTags(tags); err != nil {
			return fmt.Errorf("event %d tags: %w", e.Seq, err)
		}
		if err := emit(e); err != nil {
			return err
		}
	}
	return rows.Err()
}

func decodeTags(s string) ([]string, error) {
	var tags []string
	if strings.TrimSpace(s) == "" {
		return []string{}, nil
	}
	if err := json.Unmarshal([]byte(s), &tags); err != nil {
		return nil, err
	}
	if tags == nil {
		tags = []string{}
	}
	return tags, nil
}

// Game is a games row without setup_snapshot (which holds hidden
// attributes). Seed is the uint64 seed bit-cast to int64, as stored:
// uint64(seed) recovers it.
type Game struct {
	ID            string  `parquet:"id"`
	SeasonID      *string `parquet:"season_id,optional"`
	Kind          string  `parquet:"kind"`
	GameDay       *int64  `parquet:"game_day,optional"`
	AwayTeamID    string  `parquet:"away_team_id"`
	HomeTeamID    string  `parquet:"home_team_id"`
	ScheduledAt   *string `parquet:"scheduled_at,optional"`
	Status        string  `parquet:"status"`
	Seed          int64   `parquet:"seed"`
	EngineVersion string  `parquet:"engine_version"`
	SchemaVersion int64   `parquet:"schema_version"`
	Hooks         string  `parquet:"hooks"`                // JSON
	FinalState    *string `parquet:"final_state,optional"` // JSON
	FailureReason *string `parquet:"failure_reason,optional"`
	AwayScore     *int64  `parquet:"away_score,optional"`
	HomeScore     *int64  `parquet:"home_score,optional"`
	Innings       *int64  `parquet:"innings,optional"`
	StartedAt     *string `parquet:"started_at,optional"`
	EndedAt       *string `parquet:"ended_at,optional"`
	CreatedAt     string  `parquet:"created_at"`
}

// GameWithSetup is a games row with setup_snapshot (--include-setup).
type GameWithSetup struct {
	ID            string  `parquet:"id"`
	SeasonID      *string `parquet:"season_id,optional"`
	Kind          string  `parquet:"kind"`
	GameDay       *int64  `parquet:"game_day,optional"`
	AwayTeamID    string  `parquet:"away_team_id"`
	HomeTeamID    string  `parquet:"home_team_id"`
	ScheduledAt   *string `parquet:"scheduled_at,optional"`
	Status        string  `parquet:"status"`
	Seed          int64   `parquet:"seed"`
	EngineVersion string  `parquet:"engine_version"`
	SchemaVersion int64   `parquet:"schema_version"`
	Hooks         string  `parquet:"hooks"`
	FinalState    *string `parquet:"final_state,optional"`
	FailureReason *string `parquet:"failure_reason,optional"`
	AwayScore     *int64  `parquet:"away_score,optional"`
	HomeScore     *int64  `parquet:"home_score,optional"`
	Innings       *int64  `parquet:"innings,optional"`
	StartedAt     *string `parquet:"started_at,optional"`
	EndedAt       *string `parquet:"ended_at,optional"`
	CreatedAt     string  `parquet:"created_at"`
	SetupSnapshot string  `parquet:"setup_snapshot"` // JSON, with hidden attributes
}

// Game drops the setup snapshot.
func (g GameWithSetup) Game() Game {
	return Game{
		ID: g.ID, SeasonID: g.SeasonID, Kind: g.Kind, GameDay: g.GameDay, AwayTeamID: g.AwayTeamID, HomeTeamID: g.HomeTeamID,
		ScheduledAt: g.ScheduledAt, Status: g.Status, Seed: g.Seed, EngineVersion: g.EngineVersion, SchemaVersion: g.SchemaVersion,
		Hooks: g.Hooks, FinalState: g.FinalState, FailureReason: g.FailureReason, AwayScore: g.AwayScore, HomeScore: g.HomeScore,
		Innings: g.Innings, StartedAt: g.StartedAt, EndedAt: g.EndedAt, CreatedAt: g.CreatedAt,
	}
}

func eachGame(ctx context.Context, db *sql.DB, id string, withSetup bool, emit func(GameWithSetup) error) error {
	setup := "''"
	if withSetup {
		setup = "setup_snapshot"
	}
	row := db.QueryRowContext(ctx, `
SELECT id, season_id, kind, game_day, away_team_id, home_team_id, scheduled_at, status, seed, engine_version,
       schema_version, hooks, final_state, failure_reason, away_score, home_score, innings, started_at, ended_at,
       created_at, `+setup+`
FROM games WHERE id = ?`, id)
	var g GameWithSetup
	if err := row.Scan(&g.ID, &g.SeasonID, &g.Kind, &g.GameDay, &g.AwayTeamID, &g.HomeTeamID, &g.ScheduledAt, &g.Status,
		&g.Seed, &g.EngineVersion, &g.SchemaVersion, &g.Hooks, &g.FinalState, &g.FailureReason, &g.AwayScore, &g.HomeScore,
		&g.Innings, &g.StartedAt, &g.EndedAt, &g.CreatedAt, &g.SetupSnapshot); err != nil {
		return err
	}
	return emit(g)
}

// BattingLine is a batting_lines row.
type BattingLine struct {
	GameID       string `parquet:"game_id"`
	PlayerID     string `parquet:"player_id"`
	TeamID       string `parquet:"team_id"`
	BattingOrder int64  `parquet:"batting_order"`
	Position     string `parquet:"position"`
	PA           int64  `parquet:"pa"`
	AB           int64  `parquet:"ab"`
	R            int64  `parquet:"r"`
	H            int64  `parquet:"h"`
	D2B          int64  `parquet:"d2b"`
	D3B          int64  `parquet:"d3b"`
	HR           int64  `parquet:"hr"`
	RBI          int64  `parquet:"rbi"`
	BB           int64  `parquet:"bb"`
	SO           int64  `parquet:"so"`
	HBP          int64  `parquet:"hbp"`
	SB           int64  `parquet:"sb"`
	CS           int64  `parquet:"cs"`
	SF           int64  `parquet:"sf"`
	SH           int64  `parquet:"sh"`
	LOB          int64  `parquet:"lob"`
}

func eachBattingLine(ctx context.Context, db *sql.DB, id string, emit func(BattingLine) error) error {
	rows, err := db.QueryContext(ctx, `
SELECT game_id, player_id, team_id, batting_order, position, pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf, sh, lob
FROM batting_lines WHERE game_id = ? ORDER BY team_id, batting_order`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var l BattingLine
		if err := rows.Scan(&l.GameID, &l.PlayerID, &l.TeamID, &l.BattingOrder, &l.Position, &l.PA, &l.AB, &l.R, &l.H,
			&l.D2B, &l.D3B, &l.HR, &l.RBI, &l.BB, &l.SO, &l.HBP, &l.SB, &l.CS, &l.SF, &l.SH, &l.LOB); err != nil {
			return err
		}
		if err := emit(l); err != nil {
			return err
		}
	}
	return rows.Err()
}

// PitchingLine is a pitching_lines row.
type PitchingLine struct {
	GameID   string  `parquet:"game_id"`
	PlayerID string  `parquet:"player_id"`
	TeamID   string  `parquet:"team_id"`
	Outs     int64   `parquet:"outs"`
	BF       int64   `parquet:"bf"`
	H        int64   `parquet:"h"`
	R        int64   `parquet:"r"`
	ER       int64   `parquet:"er"`
	BB       int64   `parquet:"bb"`
	SO       int64   `parquet:"so"`
	HBP      int64   `parquet:"hbp"`
	HR       int64   `parquet:"hr"`
	Pitches  int64   `parquet:"pitches"`
	Strikes  int64   `parquet:"strikes"`
	Decision *string `parquet:"decision,optional"`
}

func eachPitchingLine(ctx context.Context, db *sql.DB, id string, emit func(PitchingLine) error) error {
	rows, err := db.QueryContext(ctx, `
SELECT game_id, player_id, team_id, outs, bf, h, r, er, bb, so, hbp, hr, pitches, strikes, decision
FROM pitching_lines WHERE game_id = ? ORDER BY team_id`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var l PitchingLine
		if err := rows.Scan(&l.GameID, &l.PlayerID, &l.TeamID, &l.Outs, &l.BF, &l.H, &l.R, &l.ER, &l.BB, &l.SO, &l.HBP,
			&l.HR, &l.Pitches, &l.Strikes, &l.Decision); err != nil {
			return err
		}
		if err := emit(l); err != nil {
			return err
		}
	}
	return rows.Err()
}

// FieldingLine is a fielding_lines row.
type FieldingLine struct {
	GameID   string `parquet:"game_id"`
	PlayerID string `parquet:"player_id"`
	TeamID   string `parquet:"team_id"`
	Position string `parquet:"position"`
	PO       int64  `parquet:"po"`
	A        int64  `parquet:"a"`
	E        int64  `parquet:"e"`
	DP       int64  `parquet:"dp"`
}

func eachFieldingLine(ctx context.Context, db *sql.DB, id string, emit func(FieldingLine) error) error {
	rows, err := db.QueryContext(ctx, `
SELECT game_id, player_id, team_id, position, po, a, e, dp
FROM fielding_lines WHERE game_id = ? ORDER BY team_id, player_id, position`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var l FieldingLine
		if err := rows.Scan(&l.GameID, &l.PlayerID, &l.TeamID, &l.Position, &l.PO, &l.A, &l.E, &l.DP); err != nil {
			return err
		}
		if err := emit(l); err != nil {
			return err
		}
	}
	return rows.Err()
}
