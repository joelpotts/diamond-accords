# E0.4 — Config & logging

| Field | Value |
|---|---|
| **Epic** | E0 — Project Foundation |
| **Milestone** | M1 |
| **Points** | 1 |
| **Depends on** | E0.1 |
| **Blocks** | E0.5, E0.7, E1.5, E3.1, E5.5, E11.1, E14.5 |
| **Plan refs** | §3 (Config, Logging), §18 (Logging), §19.2 (E0.4) |
| **Area** | backend |
| **Status** | Done |

## User story

As an operator, I want the server's settings to come from environment variables and its logs to be structured JSON so that the same binary runs in dev, CI and production, and logs can be filtered by game.

## Context

- **Config (§3):** environment variables, 12-factor style, using **`caarlos0/env`** or **`knadh/koanf`**. Pick `caarlos0/env` (v11) unless file layering is needed. Config lives in `internal/config` (§16).
- **Logging (§3, §18):** stdlib **`log/slog`**. Use the JSON handler in production and the text handler in dev. Standard attributes on game-related logs are `game_id`, `season_id` and `seq`.
- This is *process* configuration (addresses, DSNs, tokens, paths). Simulation constants live in `config/sim.yaml` (E2.10), and visible rating weights in `config/ratings.yaml` (E1.2). Process config only points at those files.
- Engine packages never log. They return errors and emit events. Logging belongs in the runner, API and commands.

**Revised 2026-11-06 (implemented):** storage moved to SQLite (README assumption 10), so `DATABASE_URL` became `DATABASE_PATH`: a file path, defaulting to `data/baseball.db` outside prod and required in prod. There is no DSN password to redact any more. Per-command requirements are passed to `config.Load(config.Requirements{DB, AdminToken})`; `simcli` passes none. `Config` implements `slog.LogValuer`, so logging the config value is always redacted. Logging lives in `internal/logging` (`logging.New(w, level, format)`), which does not import `config`. Library: `caarlos0/env` v11.4.1, which keeps `go 1.23` in go.mod. `deploy/.env.example` was not created (a local permission rule blocks writing `.env*` files); the variable list is in the repo README instead.

## Scope

- [x] `internal/config`: a `Config` struct loaded with `config.Load() (Config, error)`, which validates and fails fast with a message that lists *all* missing or invalid variables.
- [x] Initial variables (names proposed here; record the final list in README):

  | Env var | Default | Notes |
  |---|---|---|
  | `APP_ENV` | `dev` | `dev` / `test` / `prod`; drives defaults such as the log format |
  | `HTTP_ADDR` | `:8080` | server listen address |
  | `DATABASE_PATH` | `data/baseball.db` outside prod; required in prod for `server`, `seed` | SQLite file path |
  | `LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error` |
  | `LOG_FORMAT` | `text` in dev, `json` otherwise | |
  | `ADMIN_TOKEN` | none (required in prod) | bearer token for `/admin` (E0.7) |
  | `SIM_CONFIG_PATH` | `config/sim.yaml` | E2.10 |
  | `RATINGS_CONFIG_PATH` | `config/ratings.yaml` | E1.2 |
  | `CONTENT_DIR` | `content` | narration and ability YAML (E4.2, E9.1) |
  | `MAX_CONCURRENT_GAMES` | `50` | runner manager semaphore (§10.5, E3.2) |

- [x] `internal/logging`, or `config.NewLogger(cfg)`, which builds a `*slog.Logger` from the level and format and sets it with `slog.SetDefault`.
- [x] Helpers for consistent attributes: `logging.Game(id string) slog.Attr`, `logging.Season(id string) slog.Attr`, `logging.Seq(n int64) slog.Attr`. Keys are exactly `game_id`, `season_id` and `seq`.
- [x] `cmd/server` loads config and the logger at startup, logs a single `server starting` line with non-secret config, and exits non-zero on config errors.
- [ ] `deploy/.env.example` lists every variable. (Not done: blocked by a local permission rule; the list is in the repo README.)

## Out of scope

- Simulation constants file and version hash: E2.10.
- Ratings weights: E1.2.
- Request-logging middleware: E0.7.
- Metrics: E14.1.

## Technical notes

- **Packages / files:** `internal/config/config.go`, `internal/config/logging.go` (or `internal/logging`), `cmd/server/main.go`.
- **Interfaces / types:**
  ```go
  type Config struct {
      Env        string `env:"APP_ENV" envDefault:"dev"`
      HTTPAddr   string `env:"HTTP_ADDR" envDefault:":8080"`
      DatabasePath string `env:"DATABASE_PATH"`
      LogLevel   string `env:"LOG_LEVEL" envDefault:"info"`
      LogFormat  string `env:"LOG_FORMAT"`
      AdminToken string `env:"ADMIN_TOKEN"`
      // ...
  }
  func Load() (Config, error)
  func (c Config) Redacted() Config // for logging; masks AdminToken
  ```
- **Gotchas:** never log `ADMIN_TOKEN`. Requirements differ by command. `simcli` must run without `DATABASE_PATH`, so requirements are passed per command (`config.Requirements`).

## Acceptance criteria

- [x] With no env vars set, `cmd/server` in `APP_ENV=prod` exits non-zero and names every missing required variable (`DATABASE_PATH`, `ADMIN_TOKEN`) in one error.
- [x] `LOG_FORMAT=json` produces one JSON object per line with `time`, `level` and `msg` keys. `LOG_LEVEL=warn` suppresses info lines.
- [x] The `game_id`, `season_id` and `seq` attribute helpers exist and are covered by a test that inspects the JSON output.
- [x] The startup log line does not contain the admin token (tested with `Redacted()` and `LogValue`).
- [x] `simcli` builds and runs without `DATABASE_PATH` set.

## Test plan

- Table-driven unit tests for `Load()` using `t.Setenv`: defaults, overrides, invalid level, missing required vars per env.
- Logger test that writes to a `bytes.Buffer` with the JSON handler and asserts the keys.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
