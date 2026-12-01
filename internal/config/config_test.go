package config

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"
)

var allVars = []string{
	"APP_ENV", "HTTP_ADDR", "DATABASE_PATH", "LOG_LEVEL", "LOG_FORMAT", "ADMIN_TOKEN",
	"SIM_CONFIG_PATH", "RATINGS_CONFIG_PATH", "CONTENT_DIR", "LEAGUE_CONFIG_PATH", "CYCLE_CONFIG_PATH", "MAX_CONCURRENT_GAMES", "NARRATION_HOT_RELOAD",
}

// setEnv clears every config variable (so the developer's shell can't leak
// into the test), then sets the given ones. t.Setenv restores the original
// values when the test ends.
func setEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	for _, k := range allVars {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	for k, v := range vars {
		t.Setenv(k, v)
	}
}

func TestLoad(t *testing.T) {
	both := Requirements{DB: true, AdminToken: true}
	tests := []struct {
		name    string
		env     map[string]string
		req     Requirements
		check   func(t *testing.T, c Config)
		wantErr []string // substrings that must all appear in the error
	}{
		{
			name: "dev defaults",
			req:  both,
			check: func(t *testing.T, c Config) {
				want := Config{
					Env: "dev", HTTPAddr: ":8080", DatabasePath: "data/baseball.db",
					LogLevel: "info", LogFormat: "text",
					SimConfigPath: "config/sim.yaml", RatingsConfigPath: "config/ratings.yaml",
					ContentDir: "content", LeagueConfigPath: "config/league.yaml", CycleConfigPath: "config/cycle.default.yaml", MaxConcurrentGames: 50,
					NarrationRepeatWindow: 20, NarrationColorChance: 0.3,
					RunnerPacing: RunnerPacing{
						PitchMs: 1000, BIPMs: 1500, BIPImportantBonusMs: 1000, HomeRunMs: 3000, GameEndMs: 3000,
						InningEndMs: 2500, DefaultMs: 1000, MinorMs: 500, CustomDefaultMs: 2000,
						MaxDelayMs: 30000, MaxTotalDelayMs: 120000,
					},
					SSEKeepalive: 20 * time.Second, SSEReplayLimit: 1000, SSEWriteTimeout: 10 * time.Second,
					DemoPace: 1, HubSubscriberBuffer: 256, HubRingSize: 500,
					SchedulerPollInterval: 10 * time.Second, ShutdownTimeout: 25 * time.Second,
				}
				if c != want {
					t.Errorf("got  %+v\nwant %+v", c, want)
				}
				if c.Level() != slog.LevelInfo {
					t.Errorf("Level() = %v", c.Level())
				}
			},
		},
		{
			name: "test env defaults to json logs",
			env:  map[string]string{"APP_ENV": "test"},
			check: func(t *testing.T, c Config) {
				if c.LogFormat != "json" || c.DatabasePath != DefaultDatabasePath {
					t.Errorf("got format %q path %q", c.LogFormat, c.DatabasePath)
				}
			},
		},
		{
			name: "overrides",
			env: map[string]string{
				"HTTP_ADDR": ":9090", "DATABASE_PATH": "/var/lib/bb.db", "LOG_LEVEL": "warn",
				"LOG_FORMAT": "json", "MAX_CONCURRENT_GAMES": "7", "CONTENT_DIR": "x",
			},
			check: func(t *testing.T, c Config) {
				if c.HTTPAddr != ":9090" || c.DatabasePath != "/var/lib/bb.db" || c.LogFormat != "json" ||
					c.MaxConcurrentGames != 7 || c.ContentDir != "x" || c.Level() != slog.LevelWarn {
					t.Errorf("got %+v", c)
				}
			},
		},
		{
			name:    "prod names every missing variable",
			env:     map[string]string{"APP_ENV": "prod"},
			req:     both,
			wantErr: []string{"DATABASE_PATH", "ADMIN_TOKEN"},
		},
		{
			name: "prod without requirements (simcli)",
			env:  map[string]string{"APP_ENV": "prod"},
			check: func(t *testing.T, c Config) {
				if c.DatabasePath != "" {
					t.Errorf("prod must not default DATABASE_PATH, got %q", c.DatabasePath)
				}
			},
		},
		{
			name: "prod fully configured",
			env:  map[string]string{"APP_ENV": "prod", "DATABASE_PATH": "/data/bb.db", "ADMIN_TOKEN": "t"},
			req:  both,
		},
		{
			name: "all invalid values reported together",
			env: map[string]string{
				"APP_ENV": "staging", "LOG_LEVEL": "loud", "LOG_FORMAT": "xml", "MAX_CONCURRENT_GAMES": "0",
				"NARRATION_REPEAT_WINDOW": "-1", "NARRATION_REPEAT_PENALTY": "2", "NARRATION_COLOR_CHANCE": "-0.1",
				"RUNNER_PACING_PITCH_MS": "-5", "SSE_KEEPALIVE": "0s", "SSE_REPLAY_LIMIT": "0", "SSE_WRITE_TIMEOUT": "-1s",
				"DEMO_GAMES": "-1", "DEMO_PACE": "-1", "HUB_SUBSCRIBER_BUFFER": "0", "HUB_RING_SIZE": "0", "TLS_CERT_FILE": "c.pem",
			},
			wantErr: []string{"APP_ENV", "LOG_LEVEL", "LOG_FORMAT", "MAX_CONCURRENT_GAMES",
				"NARRATION_REPEAT_WINDOW", "NARRATION_REPEAT_PENALTY", "NARRATION_COLOR_CHANCE", "RUNNER_PACING_PITCH_MS -5",
				"SSE_KEEPALIVE", "SSE_REPLAY_LIMIT", "SSE_WRITE_TIMEOUT", "DEMO_GAMES", "DEMO_PACE",
				"HUB_SUBSCRIBER_BUFFER", "HUB_RING_SIZE", "TLS_CERT_FILE and TLS_KEY_FILE"},
		},
		{
			name:    "parse errors and invalid values reported together",
			env:     map[string]string{"MAX_CONCURRENT_GAMES": "lots", "LOG_LEVEL": "loud"},
			wantErr: []string{`MAX_CONCURRENT_GAMES: strconv.ParseInt: parsing "lots"`, "LOG_LEVEL"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setEnv(t, tt.env)
			c, err := Load(tt.req)
			if len(tt.wantErr) > 0 {
				if err == nil {
					t.Fatalf("want error, got config %+v", c)
				}
				for _, s := range tt.wantErr {
					if !strings.Contains(err.Error(), s) {
						t.Errorf("error %q does not mention %s", err, s)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if tt.check != nil {
				tt.check(t, c)
			}
		})
	}
}

func TestRedaction(t *testing.T) {
	c := Config{Env: "prod", AdminToken: "hunter2", DatabasePath: "/data/bb.db"}

	if r := c.Redacted(); r.AdminToken != "***" || r.DatabasePath != c.DatabasePath {
		t.Errorf("Redacted() = %+v", r)
	}
	if c.AdminToken != "hunter2" {
		t.Error("Redacted must not modify the receiver")
	}
	if (Config{}).Redacted().AdminToken != "" {
		t.Error("an unset token should stay empty, not become ***")
	}

	// Logging the Config itself goes through LogValue, so the token is masked
	// even when the call site forgets to call Redacted().
	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("server starting", "config", c)
	if strings.Contains(buf.String(), "hunter2") {
		t.Fatalf("token leaked: %s", buf.String())
	}
	var line struct {
		Config map[string]any `json:"config"`
	}
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if line.Config["admin_token"] != "***" || line.Config["database_path"] != "/data/bb.db" {
		t.Errorf("logged config = %v", line.Config)
	}
}
