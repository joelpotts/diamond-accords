---
name: feature-development
description: Implement a backlog story from stories/ (e.g. E11.4 or stories/E11-04-scheduler-service.md) end to end in this repo - on a feature branch with Conventional Commits, following the project's Go and Vue conventions, validated with the same checks as CI (tests, race, lint, sqlc, determinism, golden files, calibration), with the story, docs and backlog updated. Also covers writing a new story for the backlog. Use when the user asks to "implement E11.4", "build this story", "do the next story", "write a story for X", or similar. Not for writing a tutorial the user types themselves (that is story-to-guide).
argument-hint: <story file or ID, e.g. E11-04 or stories/E11-04-...md>
---

# Implement a story

You implement one story completely: code, tests, docs and backlog bookkeeping, verified with the same checks CI runs. The user reviews the result; they don't type it.

## 1. Understand the story before writing code

1. Resolve the story: `ls stories/<ID>-*.md` (IDs like `E11-04`; `E2b-03` exists too).
2. Read the whole story, including every **"Revised <date>"** note in its Context. Revisions override the text below them; the newest wins.
3. Read `stories/README.md`: the **Definition of Done** and the **working assumptions** (they override the plan and older stories).
4. Read only the plan sections the story cites (`baseball-sim-architecture-plan.md`, `§x.y`) and the ADRs it touches (`docs/adr/`). For anything with names, flavour or world content, read the relevant parts of `lore.md` and `ability-catalog.md`.
5. Check the **Depends on** stories are Done and read the code they produced. Build on the code as it is (real names and signatures), not on what an older story or guide proposed. If a dependency is missing, stop and say so.
6. Read the docs for the area (`docs/*.md`, e.g. `league.md`, `events.md`, `api.md`, `testing.md`, `calibration.md`, `generation.md`, `narration.md`).
7. Find every reader of what you change before changing it (`grep -rn` over `internal cmd content web/src web/e2e docs`). Fields are often used in places the story doesn't mention: narration templates, simcli output, test fixtures, the web.

If something is genuinely ambiguous (a product decision, not an implementation detail), ask the user with concrete options before building, one compact question with a recommended option first. Decide implementation details yourself and record them.

### Product rules that keep coming up

These are decided; don't reopen them, and check your design against them:

- **Fully random, goofy:** no archetypes, no optimisation, no manager AI; 9-player teams, a fixed lineup, the pitcher bats. Guard tests `TestNoRoleBasedStats` and `TestNothingIsOptimised` must keep passing.
- **Reference the lore, never explain it** (`lore.md` §0.3):
  - **Allowed:** narration and UI copy may mention corpo names, drop a slogan, or make a lore joke with no context ("Another day of perfect May weather"). They may also state how things are: the pitcher always bats; it never rains.
  - **Never:** the reason or backstory ("...because we banned rain after the Drizzle Incident", "...because of the Iron Arm Clause"), or a glossary or tooltip that defines a lore term.
  - **The data stays behind the scenes:** factions and origins are design data, never in API responses, event payloads or the DB. Public names may carry a brand (a team called *OmniDyne Ironclads*), but no field ever says "faction".
- **No lore character names** in generated content or narration (Kragg, Chet Spectrum…; the list is in `docs/generation.md`). Narration is one neutral voice.
- **Simple, static UI:** text and images, no animations or transitions. That includes `animate-pulse` loading skeletons: use plain grey blocks.
- **No stadium features:** parks have only fences, factors, dome and wind. **Abilities are boons only.** **Flavor events hit every player on both teams.** **No rain, no heat;** wind is the only weather.
- **`Team.City` is the first part of the team's name** (a sponsor, subsidiary or district), not a place. A narration line that needs a place uses `.Park`.
- **Neutral pronouns** (they/them) for players and anyone else in comments, docs and text.

## 2. Branch

Work on a feature branch from an up-to-date `main`, never directly on `main`.

```sh
git status                                  # what's uncommitted, and on which branch
git switch main && git pull --ff-only
git switch -c feat/e11-04-scheduler-service
git log --oneline -1                        # confirm the base really is main's tip
```

- Name: `<type>/<story-id>-<slug>` in lower case, e.g. `feat/e11-04-scheduler-service`, `fix/e7-05-card-404`, `docs/e1-07-lore-names-story`. The type matches the main commit type (section 3).
- **If `git switch main` fails** because your own uncommitted changes conflict, stash just those paths (`git stash push -m <msg> <paths>`), switch, pull, branch, then `git stash pop`. Don't create the branch until the switch has succeeded: a chained command can silently branch from the wrong base. If the uncommitted changes aren't yours, stop and ask.
- **Two stories that edit the same lines** (asked for together, e.g. "implement E24.1 and E24.2"): stack them. Branch the second from the first's last commit, and in the report give the second's compare URL against its parent (`.../compare/feat/e24-01-clutch...feat/e24-02-rattled`) with "merge the first, then retarget the second to `main`".
- **Unmerged sibling branches:** earlier stories may still be unmerged. Base the new branch on `main` unless the story needs their code. Avoid editing files they touch when you can (they usually share `stories/README.md` and test fixtures). Check with `git merge-tree --write-tree branch-a branch-b` that two branches merge cleanly, and say so in the report.
- **Commits and pushes:** when the user asks you to implement a story, commit locally on the feature branch at the end. Never push, merge or open a PR unless asked. `gh` is not installed: when asked for a PR, push and give the compare URL `https://github.com/joelpotts/i-miss-blaseball/compare/main...<branch>`.
- **Don't touch `.claude/skills/` in a story's commits.** Skill changes go on their own branch (e.g. `docs/feature-development-skill`; check `git branch` first, an old merged branch may hold the name) when the user asks for them.

## 3. Commits: Conventional Commits

```
<type>(<scope>): <summary in the imperative, lower case, no full stop>

<body: what and why, wrapped at 72>

Refs: E11.4

Co-Authored-By: <the attribution line the session gives you>
```

- **Types:** `feat` (new behaviour), `fix` (bug), `refactor` (no behaviour change), `perf`, `test` (tests only), `docs` (docs/stories only), `build` (Makefile, Docker, deps), `ci` (workflows), `chore` (other housekeeping), `style` (formatting only).
- **Scope:** the package or area: `league`, `schedule`, `engine`, `gen`, `store`, `api`, `narration`, `realtime`, `runner`, `simcli`, `web`, `live-board`, `stories`, ... Keep it short.
- **Breaking changes:** `feat(league)!: ...` plus a `BREAKING CHANGE:` footer (e.g. a config key removed, an API field renamed, a stored format changed).
- Small, coherent commits that **each build and pass tests**. Typical: `feat(api): ...`, then `feat(web): ...`, then `docs(stories): mark E12.4 done`. If goldens depend on two changes at once (say generator names and narration templates), keep both in one commit rather than leave a red commit.
- Generated files (`internal/store/db`, golden files, `web/src/types/events*.ts`, `web/src/test/fixtures/game.ndjson`) go in the same commit as the change that produced them.
- A baseline test written before a change (section 4, "prove only X changed") gets its own commit, before the change.
- Write long messages with a heredoc (`git commit -q -F - <<'EOF' ... EOF`).

## 4. Implement

Write the code and its tests together. Prefer the smallest design that meets the acceptance criteria, and match the surrounding code.

### Go conventions

- **Toolchain:** `go.mod` pins `go 1.23.0` (the Docker image builds with Go 1.23). Range-over-int, `min`/`max`, `slices`, `maps`, `cmp` and range-over-func are fine; nothing newer than 1.23.
- **Layout:** a modular monolith (ADR 0009). `cmd/<tool>` for binaries (they do the I/O and wiring), `internal/<area>` for packages. Dependencies point one way; check the existing imports before adding one, and break cycles by moving a shared type down (e.g. `league.ScheduledGame` aliased in `schedule`) rather than with interfaces everywhere.
- **Purity:** `internal/engine/**`, `internal/hooks/**`, `internal/stats/**` and `internal/league/schedule/**` are pure: no `os`, `net`, `time.Now`/timers, `database/sql`, `log`, global `math/rand`, `crypto/rand`, or `store`/`runner`/`realtime`/`api` imports. Enforced by depguard/forbidigo in `.golangci.yml` and by purity tests. Pass clocks in (a `Clock` interface or a `now time.Time` argument) and use seeded `rng` streams (`internal/engine/rng`: `rng.New(seed).Stream("name")`, `rng.Hash64(seed, labels...)`). Each stage gets its own named stream. `internal/engine/enginetest` is pure too, so it carries built-in fixtures instead of reading `content/`.
- **Determinism and streams:** never iterate a map where order can reach the output; use `slices.Sorted(maps.Keys(m))`. Same seed and setup must give byte-identical output. Adding or removing a draw in a stream moves everything drawn after it: give new randomness its own named stream, and if you remove a draw that later ones depend on, keep it as a discarded draw with a comment saying why (`_ = r.IntN(3) // E1.7: kept so physics don't move`).
- **Errors:** return errors, wrap with `fmt.Errorf("pkg: context: %w", err)`, lower-case messages with the package prefix (`league: ...`), no trailing punctuation. Collect validation problems with `errors.Join` and name the offending file, key and entry (`teams.yaml: sponsor 3 (novacast): prefix "X" and mascot "Y" share the word "z"`). `panic` only for programmer errors (e.g. an embedded file that must parse).
- **Content files** (`content/abilities`, `content/flavor`, `content/names`, `content/narration`): YAML decoded with unknown keys rejected (`dec.KnownFields(true)` or the `unknownKeys` helper), validated on load with every problem reported, and a table-driven test with one case per rule. Write the validation before the content: it catches your own mistakes (it did, twice, in E1.7). Text lists: one entry per line, `#` comments, and order matters (picks are by index).
- **Types:** compile-time interface checks next to types that implement an interface (`var _ json.Marshaler = T{}`, `var _ Scheduler = schedulerFunc(nil)`). Pointer receivers when a method mutates. Options structs whose zero value means defaults (`withDefaults()`).
- **Docs in code:** every package has a doc comment; every exported name has a comment starting with its name. Comments explain why and the contract (units, ranges, what is frozen), not the obvious.
- **Database:** SQLite through `internal/store` (ADR 0008). Schema changes are new goose migrations (`make migrate-new name=...`, never edit an applied one); queries go in `queries/*.sql` and the Go code is generated with `make sqlc` (never hand-edit `internal/store/db`). All writes go through the single writer (`store.WriteTx`); multi-step writes are one transaction. Timestamps are RFC3339 UTC text, JSON is `TEXT` with `json_valid`, `uint64` seeds are bit-cast to `int64`. Never `SELECT *` from `games` in public reads (setup snapshots hold hidden attributes). sqlc types nullable `REAL` columns of views as non-null, so sqlc queries read tables and hand-written SQL reads views.
- **Config:** typed structs, defaults in embedded YAML under `config/`, unknown keys rejected, `Validate()` that reports every problem. Environment variables via `internal/config` (`DATABASE_PATH`, `HTTP_ADDR`, `CONTENT_DIR`, ...).
- **HTTP:** handlers in `internal/api`, DTOs in `internal/api/dto`, errors as `{"error": {"code", "message"}}`, documented in `docs/api.md`. Public endpoints never expose hidden attributes, lore factions or origins. **Adding a response field** means updating: the DTO, the exact-key tests in `internal/api` (e.g. `TestLeagueResponseKeys`; delete optional keys before comparing), `docs/api.md`, the web types in `web/src/types/api.ts`, and the cache header if freshness changes (`cached(w, seconds)`). Prefer enriching one response over making the client fire N requests (E12.4 put abilities and season lines on lineup entries).
- **Tests:** table-driven with `t.Run`, `t.Helper()` in helpers, property tests over many seeds and shapes (`testing.Short()` cuts the count), golden files with an `-update` flag, `storetest.New(t)` for a temp-file database (no Docker), fakes over mocks, a benchmark when the story states a time budget. Test the acceptance criteria literally and name them in the test.
- **Prove "only X changed":** when a story must leave something untouched (ratings, physics, schedules, events), first write a test that records it with the changing parts blanked, run it with `-update` on the **unchanged** code, and commit it on its own. After the change it must pass without `-update` (E1.7's `TestNamesNeverMoveAnything`). Much stronger than eyeballing a golden diff. For a new mechanic behind a constant, the cheap version: set the constant to its neutral value (E24.3's `form.maxSD: 0`), regenerate the engine goldens into a copy, and show they equal `main`'s apart from `engineVersion`. That proves a new rng stream moved nothing else. Note it in the PR.
- **Modifier reads have a side effect.** Every `Roster.Eff` read records the modifiers that changed the value, and the next event gets their `ability_active:<id>` / `team_active:<id>` tags (and debug entries). So read only where a roll uses the value: use `Roster.Peek` for engine bookkeeping (E24.2's rattled check), and don't compute a value in a view builder (`Game.pitchView` also builds the pickoff, steal and wild-pitch views) when only one model reads it; set it on that model's view (E24.2's `PitcherShift`).
- **Ability conditions on `event.*`** only see fields `effects.NewEventView` fills for that event type. Check its switch before writing `event.RunnerId == actor.ID` on a new event: `stolen_base` had no case, so Speed Demon's announcement never fired from E9.3 to E24.5.
- **Logging:** `log/slog` with key/value pairs, only outside pure packages.

### Vue / TypeScript conventions (`web/`)

- **Stack:** Vue 3 `<script setup lang="ts">`, Pinia setup stores, Vue Router, TanStack Vue Query for REST, Vite, Vitest, Playwright, Tailwind. Node 24.
- **Structure:** `src/api/` framework-free typed client (`apiGet`, `ApiError`, `STALE` times and functions in `league.ts`, query keys in `queryClient.ts`'s `qk`); `src/composables/useXxx.ts`; `src/stores/` with pure reducers split out; `src/game/` and `src/utils/` for pure helpers (`format.ts`: `avg`, `ip`, `ordinal`; `color.ts`: `readableTextColor`); `src/components/<area>/` and `src/views/`; `src/types/` (`events*.ts` is generated by `make generate`: never edit it).
- **Reuse before writing:** `useSeasonParam`/`useQueryParams` (`?season=` and other URL state), `SeasonPicker`, `NotFoundView` (takes `title`/`message`), `TeamChip`, `RatingBar` (an empty `label` drops the label for table cells), `AbilityBadge`/`AbilityList`, `ScheduleRow`, `StandingsTable`, `LeaderCard`. Tabs follow the `role="tablist"` pattern in `GameDetail.vue`/`TeamView.vue` (arrow keys, Home/End, `tabindex`, state in `?tab=`).
- **Components:** `defineOptions({ name: 'X' })`, typed `defineProps<...>()`/`defineEmits<...>()`, `computed` over watchers, `shallowRef`/`shallowReactive` for large immutable data, the `@/` alias, a short comment saying what the component is and which story it belongs to. Pure logic (sorting, filtering, formatting) goes in a `.ts` file next to the component so it can be unit-tested.
- **Heavy or optional pieces** load with `defineAsyncComponent(() => import(...))`. Check `npm --prefix web run build-only` shows them as their own chunk. Prefer a small hand-written SVG to a big chart library.
- **UI rules:** simple and static (section 1). Accessible: labels, `scope` on table headers, `aria-sort` on sortable columns, `aria-hidden` on decorative charts with the same data available as text. Tables scroll inside an `overflow-x-auto` wrapper; the page never scrolls sideways at 375 px.
- **Tests:**
  - `__tests__/*.spec.ts` next to the code. Mount with `global.plugins: [createAppRouter(createMemoryHistory()), queryPlugin()]` (from `@/test/queryPlugin`) and the Pinia instance when stores are involved. Push the route and `await router.isReady()` before mounting a view.
  - Stub `fetch` with a fixture function that records URLs (`leagueFetch(calls)`, `teamFetch(calls)` in `src/test/`). Assert the exact request URLs, and that none contain `/admin/`.
  - Let everything settle with a few `flushPromises()` rounds; async components need `await vi.waitFor(...)`.
  - A `?raw` import checks a file's source (e.g. that a component is imported only dynamically).
  - Fixtures in `src/test/` use **relative** imports (`'../types/api'`): the e2e tsconfig can't resolve `@/`, and Playwright specs import them too.
  - e2e in `web/e2e/*.spec.ts` with `page.route()` mocks. `smoke.spec.ts` checks every route's h1 with no API server, so update it when a page's heading changes.
- **Style:** Prettier formats, oxlint + ESLint lint. `npm --prefix web run format` and `lint` rewrite files, so **re-read a file before editing it after they run**. `prettier --check e2e` too: `check:format` covers only `src/`.

## 5. Validate

Run what applies after each meaningful step and everything before you report done. Fix the code, never weaken a test or a tolerance to make it pass.

### Always

```sh
gofmt -l cmd internal          # must print nothing (make fmt fixes)
go vet ./...
go build ./...
go test ./... -count=1         # full suite, includes slow tests (over 10 minutes: run it in the background)
go test -race -short -count=1 ./...
make lint                      # golangci-lint (purity rules) + web lint + prettier check, as CI
```

- **The full suite takes over 10 minutes** (more after a story adds big property tests): start it with `run_in_background` and wait for the notification, rather than a foreground command that hits the 10-minute tool limit.
- **Known flaky under load:** `TestAbilityQueries` (internal/games; a store flush timeout under the full race run), `TestRecoverFinalizesAnEndedGame` and `internal/runner`'s timing tests. Rerun a failure alone (`go test -race -short -count=1 ./<pkg> -run <Test>`) before calling it real, and name it as flaky in the report. Never run the race suite while calibration or an A/B runs in the background: the CPU load causes these.
- **Before calling a failure yours, run it on `main`** (`git worktree add <scratchpad>/main-x main`, the same command, `git worktree remove --force`). A failure on `main` too is pre-existing: report it, don't fix it in the story without asking, and don't loosen its tolerance (e.g. `TestAbilityReportSanity`'s short-mode WPA bound failed on `main` after E24.3).

### When the change touches...

| Area | Run | Notes |
|---|---|---|
| `queries/`, `migrations/` | `make sqlc`, then `make sqlc-check` | CI fails on a stale `internal/store/db`. |
| `internal/engine/**`, `config/sim.yaml`, hooks, abilities, flavor | `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1` | Same seed, same game; 10,000 random games with invariant checks. |
| Anything that changes how games play | `make calibrate-smoke` (CI gate: 2,000 games, seed 20260101); `make calibrate` (20,000) for the full report | Never change the seed to get a pass. |
| Something that must **not** change play | Compare `calibrate-smoke` with `main`'s: `git worktree add <scratchpad>/main-wt main`, run the same command in both, `diff` the tables, `git worktree remove --force` | "Passes" isn't "unchanged"; identical output is. |
| Engine behaviour on purpose | The checklist "Changing how games play" below | Bump `engine.CodeVersion` if code (not just `sim.yaml`) changed play. |
| Generated names or other text in events | engine and narration goldens, plus `go test ./internal/games -run TestWebFixture -update` (regenerates `web/src/test/fixtures/game.ndjson`, which the web replay tests use) | See "Reviewing golden diffs" below. |
| Event types | The checklist "Adding an event type" below | `make generate` alone isn't enough. |
| `content/abilities/`, `content/flavor/` | `make abilities-check`, `make flavor-check`, and the checklist "Adding abilities" below | `go run ./cmd/simcli abilities` / `flavor` show effects. |
| `content/names/`, `internal/domain/gen` | `go test ./internal/domain/gen -count=1`; `go run ./cmd/seed --dry-run --teams 20 --leagues 2 --divisions 2` | The dry run prints teams, parks and sponsors: read them aloud. |
| Narration templates | `go test ./internal/narration -count=1` (golden; `-update` on purpose) | The narration version is a content hash; it updates itself. |
| Golden files elsewhere | `go test ./<pkg> -run Golden -update` | Review the diff before keeping it. |
| A single game | `go run ./cmd/simcli game --seed 42 --box` | Every failure names a seed to reproduce. |
| Season / schedule | `go run ./cmd/simcli schedule --seed 7` | Balance, streaks, matchups. |
| `web/` | `npm --prefix web run type-check`, `test:unit -- --run`, `check:lint`, `check:format`, `build-only`, `test:e2e` | The same as CI's web job. |
| UI behaviour | Look at the page (below) | Don't just trust the tests. |
| SSE / realtime | `go test ./internal/realtime ./internal/api -count=1` | |
| Docker / deploy | `docker build -f deploy/Dockerfile.server .` | Catches language features newer than Go 1.23. |

### Changing how games play

Every story that changes play (E24.1-E24.3) broke the same things. Expect them:

- **Regenerate every game golden and review each:** `go test ./internal/engine -run Golden -update`; `go test ./internal/games -run 'TestWebFixture|TestGearlessGamesUnchanged' -update` (the web fixture `web/src/test/fixtures/game.ndjson` and `internal/games/testdata/gearless.golden`); `go test ./internal/narration -run TestNarrationGolden -update`; `committedVersion` in `internal/config/simcfg/load_test.go` (any constant change). Then the web unit tests: the replay tally is checked against the server's box score on the fixture game.
- **The golden "extras" game** (`golden_test.go`, `extras: true`) may stop going to extra innings: the update then refuses that seed. Find another with a throwaway test over seeds, change the seed in `goldenGames` with a comment, and delete the old file.
- **Fixed-seed statistical and non-vacuity tests** can fall over with new outcomes: `TestFieldingSpread`, `TestOffseasonStats` (needs a walk-off loss), `TestNoRepeatInASimulatedGame`, `TestExtractOnRealGames`. Fix them by sizing the sample from the standard error (measure the true value at a large N first), never by hunting for a passing seed or N, and record it.
- **A new game outcome can expose a real bug** elsewhere: the ability report's out counting (E24.2), the web tally's plate appearances and walk-off outs (E24.3). Read the failure as a possible bug before touching the test, and fix real ones in their own `fix(...)` commit.
- `make calibrate` before (on a `main` worktree) and after, the generated league (`simcli calibrate --league generated --games 20000`) and `simcli abilities-report --games 4000` (note any flag that changed) go in `docs/calibration.md`.

### Adding an event type

- `internal/engine/events`: the `Type` constant and payload in `payloads.go` (with `EventType()`), a `Catalog` entry in `catalog.go`, both lists in `events_test.go` (`allTypes`, `mvpTypes`), then `go test ./internal/engine/events -update` (envelope goldens; existing seqs move with the catalog order).
- `make generate` (docs/events.md, web types), `go test ./internal/realtime -run TestSummaryGoldens -update`.
- Narration: a case in `narration.BuildData` (which people the lines may name), a `fallback.<type>` line in `content/narration/fallback.yaml` (`TestFallbackCoverage`), and the content.
- `internal/engine/enginetest.Checker` replays the state from the events: an engine event emitted between plate appearances needs a rule there (E24.2: the engine has already reset the count).
- Placement: readers assume a PA-start hook's custom events sit right before `plate_appearance_start` (the ability report carries an announcement into the next PA). Emit a new PA-start engine event before the `PlateAppearanceStart` hooks, not between them and the PA.

### Adding abilities

New abilities trip tests far from `content/`:

- the counts and maps: `TestCatalog1Load` (data ability count), `TestScaledAbilitiesLoad` (what each scales with);
- the Glove Relic: every `owner: fielder` ability needs a decision in `internal/offseason/items/glove_relic.go` (`GloveFits` or `GloveEveryPosition`; `TestAbilityItemTables`);
- team abilities: the test awarders in `teamabilities_test.go` and the league test count grants, so a real awarder changes their expectations;
- `event.*` conditions need `effects.NewEventView` to fill the field (above).

When an A/B flags something the story's remedy can't fix (lowering an amount can't fix a sign: AvoidK alone raises K%), change the smallest thing that works, record why in the Revised note, and call it out in the report.

### Reviewing golden diffs

Don't just eyeball an `-update` diff; prove what changed:

- **NDJSON or JSON goldens:** a short Python script over `git show HEAD:<file>` and the new file that walks both objects and lists the keys whose values differ. The answer should be exactly the fields you meant to change (E1.7: `displayName`, `parkName`, `shortName`).
- **Narration golden:** compare the template IDs in brackets (`grep -o '^[0-9]* [a-z_]* \[[^]]*\]'` on both versions, then `diff`). Same templates in the same order means only text changed.
- Record what changed in the story's Revised note.

### Running the app safely

The user often has their own server on **:8080** with their real `data/baseball.db`. Never start anything on 8080, never send requests to their server, and never write to their database. (A curl to the wrong server once created and fast-forwarded a season in the user's league.)

- Check a port is free first: `lsof -iTCP:<port> -sTCP:LISTEN`. Use high ports, e.g. **18123** for the API and **5181** for Vite (Playwright's own Vite uses 5179).
- Use a temporary database in the scratchpad: `APP_ENV=dev DATABASE_PATH=<scratchpad>/x.db go run ./cmd/seed ...`, then `go run ./cmd/season --games 20 --slot 2m --pace 0` (fast mode) for finished games quickly.
- Start the server with `HTTP_ADDR=:18123`, and Vite with `VITE_API_TARGET=http://localhost:18123 npx vite --port 5181 --strictPort`, both as background commands.
- **Screenshots:** write a throwaway Playwright config and spec (`web/zz-*.config.ts` with `testMatch`, `baseURL` pointing at your Vite), save PNGs to the scratchpad at 375 and 1280 px, `Read` them, check `document.documentElement.scrollWidth - window.innerWidth <= 0`, and delete the throwaway files. With no server, mock the API with `page.route()` and the `src/test` fixtures instead.
- Stop what you started by port (`kill $(lsof -tiTCP:18123 -sTCP:LISTEN)`). Exit code 143 on the background task afterwards is that kill, not a failure.

### Shell notes (macOS, zsh)

- `sed -i ''` (BSD sed); unquoted globs in flags fail in zsh (`--include=*.go`: quote them, or use `grep -rn ... internal cmd | grep -v _test`).
- Never put a command that reads stdin before a heredoc in the same line (`cat > f; python3 - <<'EOF'`): `cat` waits on the terminal and the call hangs.
- Prefer the Edit tool for code changes. For many mechanical replacements across files, a small `python3` script with an `assert old in s` per replacement fails loudly instead of silently doing nothing.

Optionally run the `code-review` skill on the diff before handing over.

## 6. Update the story, docs and backlog

- **Story file:** set `Status` to `Done`, tick the scope and acceptance checkboxes that are met, and add at the top of its Context:
  `**Revised <YYYY-MM-DD> (implemented):** differences from the text below.` with bullets for every deviation (types, packages, signatures, behaviour, limits, content changes, measured numbers, things deliberately left out) and why. Never delete the original text; **story files never move** (rename titles inside the file, not the file).
- **`stories/README.md`:** update the story's status in its epic table; both places must agree. Add a line to the working assumptions when the story establishes a rule others must follow.
- **Other stories:** if the implementation changes what a later or open story relies on, add a short `> **Revised <date> (planned):** ...` note before its "User story".
- **Docs:** the area's doc in `docs/` (behaviour, config keys, commands, measured numbers; create one if the area has none, e.g. `docs/generation.md`), `docs/api.md` for endpoints and field meanings, `docs/events.md` via `make generate`, `docs/narration.md` for template fields, `cmd/simcli/README.md` for simcli changes, an ADR in `docs/adr/` for an architectural decision.

## 7. Report

Reply with:

- the branch and commits, and whether anything was pushed;
- what was built, in terms of what the user will see;
- what you ran and the results (test counts, lint, calibration, benchmarks), including anything you couldn't run and why, and pre-existing failures named as such;
- every deviation from the story, as recorded in its Revised note;
- anything the user must do to see it (e.g. reseed with `--reset`, which replaces their league), and how sibling branches merge;
- the recommended next story, in dependency order (the next unblocked story in the milestone).

## Writing a new story

When asked to write a story rather than implement one:

1. **Research first:** read the source material (e.g. `lore.md`) in full, the code that would change, and every reader of it (section 1, step 7). Check the memory of product decisions.
2. **Ask only genuine product questions** (one compact question, with options and previews where they help), e.g. what the first part of a team name should be. Everything else, decide and write down.
3. **File:** `stories/E<epic>-<nn>-<slug>.md`, copying an existing story's header table (Epic, Milestone, Points, Depends on, Blocks, Plan refs, Area, Status). Sections: User story, Context (a "Product decisions (already made)" list, "How it works today" with file paths and line numbers), Scope (numbered, concrete: file formats, the full content to ship, algorithms with worked examples), Out of scope, Technical notes (determinism, purity, what must not change), Acceptance criteria (testable), Test plan, Definition of Done link.
4. **Make it self-contained:** another agent should implement it without this conversation. Name exact files, functions, commands and the rules from section 1 that apply.
5. **Check the backlog:** read every open (`To do`, `In progress`) story for conflicts; add `Revised (planned)` notes to stories it changes, including done ones whose described behaviour it replaces. Add the row to `stories/README.md` with *(added)*.
6. Report with an audience line ("Written for: the implementing agent"), the key decisions, the stories touched, and offer to commit it on a `docs/...` branch.
