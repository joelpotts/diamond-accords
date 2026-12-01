package config

import (
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// Environments.
const (
	EnvDev  = "dev"
	EnvTest = "test"
	EnvProd = "prod"
)

// DefaultDatabasePath is used outside prod when DATABASE_PATH is not set.
const DefaultDatabasePath = "data/baseball.db"

// Config is the process configuration, read from environment variables.
// Simulation constants and rating weights live in YAML files; Config only
// points at them.
type Config struct {
	Env               string `env:"APP_ENV" envDefault:"dev"`
	HTTPAddr          string `env:"HTTP_ADDR" envDefault:":8080"`
	DatabasePath      string `env:"DATABASE_PATH"`
	LogLevel          string `env:"LOG_LEVEL" envDefault:"info"`
	LogFormat         string `env:"LOG_FORMAT"`
	AdminToken        string `env:"ADMIN_TOKEN"`
	SimConfigPath     string `env:"SIM_CONFIG_PATH" envDefault:"config/sim.yaml"`
	RatingsConfigPath string `env:"RATINGS_CONFIG_PATH" envDefault:"config/ratings.yaml"`
	ContentDir        string `env:"CONTENT_DIR" envDefault:"content"`
	// LeagueConfigPath is the persistent league's file (E16.2): the server
	// seeds an empty database from it and checks a seeded one against it.
	LeagueConfigPath string `env:"LEAGUE_CONFIG_PATH" envDefault:"config/league.yaml"`
	// CycleConfigPath is the persistent league's weekly cycle (E16.4): when
	// each season starts and each weekend step runs.
	CycleConfigPath    string `env:"CYCLE_CONFIG_PATH" envDefault:"config/cycle.default.yaml"`
	MaxConcurrentGames int    `env:"MAX_CONCURRENT_GAMES" envDefault:"50"`
	// NarrationHotReload reloads content/narration on change (dev only).
	NarrationHotReload bool `env:"NARRATION_HOT_RELOAD" envDefault:"false"`
	// Narration selection (E4.3): how many recent lines count as repeats,
	// the weight multiplier for them (0 excludes them), and the chance of a
	// colour line.
	NarrationRepeatWindow  int     `env:"NARRATION_REPEAT_WINDOW" envDefault:"20"`
	NarrationRepeatPenalty float64 `env:"NARRATION_REPEAT_PENALTY" envDefault:"0"`
	NarrationColorChance   float64 `env:"NARRATION_COLOR_CHANCE" envDefault:"0.3"`
	// RunnerPacing is how long each event is shown at pace 1.0 (E3.1).
	RunnerPacing RunnerPacing `envPrefix:"RUNNER_PACING_"`
	// SSE streams (E5.3, E5.4): the keepalive comment interval, the most
	// events a resuming game stream replays before it sends a snapshot
	// instead, and the deadline for each write to a stream.
	SSEKeepalive    time.Duration `env:"SSE_KEEPALIVE" envDefault:"20s"`
	SSEReplayLimit  int           `env:"SSE_REPLAY_LIMIT" envDefault:"1000"`
	SSEWriteTimeout time.Duration `env:"SSE_WRITE_TIMEOUT" envDefault:"10s"`
	// The hub (E5.1, E5.5): frames queued per viewer before a slow one is
	// dropped, and frames kept per game for resuming.
	HubSubscriberBuffer int `env:"HUB_SUBSCRIBER_BUFFER" envDefault:"256"`
	HubRingSize         int `env:"HUB_RING_SIZE" envDefault:"500"`
	// TLS: both set serves HTTPS (and so HTTP/2) directly; both empty
	// serves plain HTTP for a reverse proxy to terminate TLS.
	// SPADir serves the web app from this directory (a built web/dist) instead
	// of the one embedded in the binary: for trying a production build
	// without rebuilding the binary (E14.3).
	SPADir      string `env:"SPA_DIR"`
	TLSCertFile string `env:"TLS_CERT_FILE"`
	TLSKeyFile  string `env:"TLS_KEY_FILE"`
	// Demo mode (dev only, `make demo`): keep DemoGames live exhibitions
	// between random teams running at DemoPace, so the UI always has games.
	DemoGames int     `env:"DEMO_GAMES" envDefault:"0"`
	DemoPace  float64 `env:"DEMO_PACE" envDefault:"1"`
	// The season scheduler (E11.4): how often it looks for due games, and
	// how late a game may start and still play live (0: the season's
	// slotLength); later than that it catches up in fast mode.
	SchedulerPollInterval time.Duration `env:"SCHEDULER_POLL_INTERVAL" envDefault:"10s"`
	// ShutdownTimeout is how long the whole shutdown sequence may take
	// after SIGTERM (E14.2): stop the scheduler, stop and flush every game,
	// close the streams, drain requests, close the database. Keep it under
	// the orchestrator's grace period (compose: 30s).
	ShutdownTimeout           time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"25s"`
	SchedulerCatchUpThreshold time.Duration `env:"SCHEDULER_CATCHUP_THRESHOLD" envDefault:"0s"`
}

// RunnerPacing holds the RUNNER_PACING_* display times, in milliseconds.
// runner.PacingConfig mirrors it field for field.
type RunnerPacing struct {
	PitchMs             int `env:"PITCH_MS" envDefault:"1000"`
	BIPMs               int `env:"BIP_MS" envDefault:"1500"`
	BIPImportantBonusMs int `env:"BIP_IMPORTANT_BONUS_MS" envDefault:"1000"`
	HomeRunMs           int `env:"HOME_RUN_MS" envDefault:"3000"`
	GameEndMs           int `env:"GAME_END_MS" envDefault:"3000"`
	InningEndMs         int `env:"INNING_END_MS" envDefault:"2500"`
	DefaultMs           int `env:"DEFAULT_MS" envDefault:"1000"`
	MinorMs             int `env:"MINOR_MS" envDefault:"500"`
	CustomDefaultMs     int `env:"CUSTOM_DEFAULT_MS" envDefault:"2000"`
	// Caps on custom events (E8.3): one event, and a game's in all.
	MaxDelayMs      int `env:"MAX_DELAY_MS" envDefault:"30000"`
	MaxTotalDelayMs int `env:"MAX_TOTAL_DELAY_MS" envDefault:"120000"`
}

// validate reports negative times.
func (p RunnerPacing) validate() error {
	var errs []error
	v := reflect.ValueOf(p)
	for i := range v.NumField() {
		if ms := v.Field(i).Int(); ms < 0 {
			tag := v.Type().Field(i).Tag.Get("env")
			errs = append(errs, fmt.Errorf("RUNNER_PACING_%s %d: must be 0 or more", tag, ms))
		}
	}
	return errors.Join(errs...)
}

// Requirements says which optional settings a command cannot run without.
// Commands differ: the server needs the database and an admin token in prod,
// simcli needs neither.
type Requirements struct {
	DB         bool // DATABASE_PATH must be set explicitly in prod
	AdminToken bool // ADMIN_TOKEN must be set in prod
}

// Load reads the environment, fills derived defaults and validates. On
// failure the error lists every problem, not just the first.
func Load(req Requirements) (Config, error) {
	var c Config
	// env.Parse keeps going past a bad value and fills every field it can,
	// so validation still runs on the rest and the operator sees all
	// problems in one go.
	unparsed, parseErr := parseErrors(env.Parse(&c))
	c.applyDefaults()
	if err := errors.Join(parseErr, c.validate(req, unparsed)); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return c, nil
}

// parseErrors rewrites the library's errors to name the environment
// variable (MAX_CONCURRENT_GAMES) rather than the Go field
// (MaxConcurrentGames), since the variable is what the operator has to fix.
// It also returns the variables that failed to parse, so validate doesn't
// report them a second time.
func parseErrors(err error) (map[string]bool, error) {
	unparsed := map[string]bool{}
	var agg env.AggregateError
	if !errors.As(err, &agg) {
		return unparsed, err
	}
	t := reflect.TypeFor[Config]()
	var errs []error
	for _, e := range agg.Errors {
		var pe env.ParseError
		if errors.As(e, &pe) {
			if f, ok := t.FieldByName(pe.Name); ok {
				key := f.Tag.Get("env")
				unparsed[key] = true
				errs = append(errs, fmt.Errorf("%s: %w", key, pe.Err))
				continue
			}
		}
		errs = append(errs, e)
	}
	return unparsed, errors.Join(errs...)
}

// applyDefaults fills settings whose default depends on APP_ENV.
func (c *Config) applyDefaults() {
	if c.LogFormat == "" {
		if c.Env == EnvDev {
			c.LogFormat = "text"
		} else {
			c.LogFormat = "json"
		}
	}
	// Prod must name its database file explicitly, so a misconfigured
	// container never silently writes a fresh database somewhere else.
	if c.DatabasePath == "" && c.Env != EnvProd {
		c.DatabasePath = DefaultDatabasePath
	}
}

func (c Config) validate(req Requirements, unparsed map[string]bool) error {
	var errs []error
	if !slices.Contains([]string{EnvDev, EnvTest, EnvProd}, c.Env) {
		errs = append(errs, fmt.Errorf("APP_ENV %q: want dev, test or prod", c.Env))
	}
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(c.LogLevel)); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL %q: want debug, info, warn or error", c.LogLevel))
	}
	if c.LogFormat != "text" && c.LogFormat != "json" {
		errs = append(errs, fmt.Errorf("LOG_FORMAT %q: want text or json", c.LogFormat))
	}
	if !unparsed["MAX_CONCURRENT_GAMES"] && c.MaxConcurrentGames < 1 {
		errs = append(errs, fmt.Errorf("MAX_CONCURRENT_GAMES %d: must be at least 1", c.MaxConcurrentGames))
	}
	if !unparsed["NARRATION_REPEAT_WINDOW"] && c.NarrationRepeatWindow < 0 {
		errs = append(errs, fmt.Errorf("NARRATION_REPEAT_WINDOW %d: must be 0 or more", c.NarrationRepeatWindow))
	}
	if !unparsed["NARRATION_REPEAT_PENALTY"] && !(c.NarrationRepeatPenalty >= 0 && c.NarrationRepeatPenalty <= 1) {
		errs = append(errs, fmt.Errorf("NARRATION_REPEAT_PENALTY %v: want 0 to 1", c.NarrationRepeatPenalty))
	}
	if !unparsed["NARRATION_COLOR_CHANCE"] && !(c.NarrationColorChance >= 0 && c.NarrationColorChance <= 1) {
		errs = append(errs, fmt.Errorf("NARRATION_COLOR_CHANCE %v: want 0 to 1", c.NarrationColorChance))
	}
	if !unparsed["SCHEDULER_POLL_INTERVAL"] && c.SchedulerPollInterval <= 0 {
		errs = append(errs, fmt.Errorf("SCHEDULER_POLL_INTERVAL %v: must be more than 0", c.SchedulerPollInterval))
	}
	if !unparsed["SHUTDOWN_TIMEOUT"] && c.ShutdownTimeout <= 0 {
		errs = append(errs, fmt.Errorf("SHUTDOWN_TIMEOUT %v: must be more than 0", c.ShutdownTimeout))
	}
	if !unparsed["SCHEDULER_CATCHUP_THRESHOLD"] && c.SchedulerCatchUpThreshold < 0 {
		errs = append(errs, fmt.Errorf("SCHEDULER_CATCHUP_THRESHOLD %v: must be 0 (the season's slotLength) or more", c.SchedulerCatchUpThreshold))
	}
	if !unparsed["SSE_KEEPALIVE"] && c.SSEKeepalive <= 0 {
		errs = append(errs, fmt.Errorf("SSE_KEEPALIVE %v: must be more than 0", c.SSEKeepalive))
	}
	if !unparsed["SSE_REPLAY_LIMIT"] && c.SSEReplayLimit < 1 {
		errs = append(errs, fmt.Errorf("SSE_REPLAY_LIMIT %d: must be at least 1", c.SSEReplayLimit))
	}
	if !unparsed["SSE_WRITE_TIMEOUT"] && c.SSEWriteTimeout <= 0 {
		errs = append(errs, fmt.Errorf("SSE_WRITE_TIMEOUT %v: must be more than 0", c.SSEWriteTimeout))
	}
	if !unparsed["DEMO_GAMES"] && (c.DemoGames < 0 || (!unparsed["MAX_CONCURRENT_GAMES"] && c.DemoGames > c.MaxConcurrentGames)) {
		errs = append(errs, fmt.Errorf("DEMO_GAMES %d: want 0 to MAX_CONCURRENT_GAMES (%d)", c.DemoGames, c.MaxConcurrentGames))
	}
	if !unparsed["DEMO_PACE"] && !(c.DemoPace >= 0) {
		errs = append(errs, fmt.Errorf("DEMO_PACE %v: must be 0 or more", c.DemoPace))
	}
	if !unparsed["HUB_SUBSCRIBER_BUFFER"] && c.HubSubscriberBuffer < 1 {
		errs = append(errs, fmt.Errorf("HUB_SUBSCRIBER_BUFFER %d: must be at least 1", c.HubSubscriberBuffer))
	}
	if !unparsed["HUB_RING_SIZE"] && c.HubRingSize < 1 {
		errs = append(errs, fmt.Errorf("HUB_RING_SIZE %d: must be at least 1", c.HubRingSize))
	}
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		errs = append(errs, errors.New("TLS_CERT_FILE and TLS_KEY_FILE: set both or neither"))
	}
	if c.Env == EnvProd && c.DemoGames > 0 {
		errs = append(errs, errors.New("DEMO_GAMES: must be 0 in prod (demo games are for trying the UI)"))
	}
	if err := c.RunnerPacing.validate(); err != nil {
		errs = append(errs, err)
	}
	if c.Env == EnvProd && c.NarrationHotReload {
		errs = append(errs, errors.New("NARRATION_HOT_RELOAD: must be false in prod (it changes text mid-game)"))
	}
	if c.Env == EnvProd {
		var missing []string
		if req.DB && c.DatabasePath == "" {
			missing = append(missing, "DATABASE_PATH")
		}
		if req.AdminToken && c.AdminToken == "" {
			missing = append(missing, "ADMIN_TOKEN")
		}
		if len(missing) > 0 {
			errs = append(errs, fmt.Errorf("missing required variables in prod: %s", strings.Join(missing, ", ")))
		}
	}
	return errors.Join(errs...)
}

// Level returns the parsed log level. Only valid after Load succeeded.
func (c Config) Level() slog.Level {
	var lvl slog.Level
	_ = lvl.UnmarshalText([]byte(c.LogLevel))
	return lvl
}

// Redacted returns a copy that is safe to log: secrets are masked.
func (c Config) Redacted() Config {
	if c.AdminToken != "" {
		c.AdminToken = "***"
	}
	return c
}

// LogValue makes Config safe to pass straight to slog: whatever the call
// site does, the logged value is the redacted one.
func (c Config) LogValue() slog.Value {
	r := c.Redacted()
	return slog.GroupValue(
		slog.String("env", r.Env),
		slog.String("http_addr", r.HTTPAddr),
		slog.String("database_path", r.DatabasePath),
		slog.String("log_level", r.LogLevel),
		slog.String("log_format", r.LogFormat),
		slog.String("admin_token", r.AdminToken),
		slog.String("sim_config_path", r.SimConfigPath),
		slog.String("ratings_config_path", r.RatingsConfigPath),
		slog.String("content_dir", r.ContentDir),
		slog.Int("max_concurrent_games", r.MaxConcurrentGames),
		slog.Duration("shutdown_timeout", r.ShutdownTimeout),
		slog.Bool("narration_hot_reload", r.NarrationHotReload),
		slog.Int("narration_repeat_window", r.NarrationRepeatWindow),
		slog.Float64("narration_repeat_penalty", r.NarrationRepeatPenalty),
		slog.Float64("narration_color_chance", r.NarrationColorChance),
		slog.Any("runner_pacing", r.RunnerPacing),
		slog.Duration("sse_keepalive", r.SSEKeepalive),
		slog.Int("sse_replay_limit", r.SSEReplayLimit),
		slog.Duration("sse_write_timeout", r.SSEWriteTimeout),
		slog.Int("hub_subscriber_buffer", r.HubSubscriberBuffer),
		slog.Int("hub_ring_size", r.HubRingSize),
		slog.String("spa_dir", r.SPADir),
		slog.String("tls_cert_file", r.TLSCertFile),
		slog.String("tls_key_file", r.TLSKeyFile),
		slog.Int("demo_games", r.DemoGames),
		slog.Float64("demo_pace", r.DemoPace),
	)
}

var _ slog.LogValuer = Config{}
