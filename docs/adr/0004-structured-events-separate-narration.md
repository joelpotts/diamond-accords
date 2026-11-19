# 0004. Structured events, separate narration layer

- **Status:** Accepted
- **Date:** recorded 2026-11-10 (decided in the plan)
- **Plan refs:** §2 (D4), §9.1–9.4

## Context

Play-by-play text is what viewers read, and it will be rewritten many times. Analytics need machine-readable facts. If the engine wrote sentences, improving the text would mean re-simulating, and analysis would mean parsing English.

## Decision

The engine emits only **structured events**. A separate **narrator** (`internal/narration`) turns them into text from YAML templates in `content/narration/`, chosen by context tags (§9.2) with a seeded `narration` RNG stream. The text and tags are stored alongside the event (`narration`, `tags`), not inside its payload.

## Consequences

- Text can be improved and re-rendered for stored games without re-simulating. The template library has its own version, a hash of its content (`narration.Library.Version`), separate from the engine version.
- Narration never changes outcomes: the narrator reads events and can't feed back into the engine.
- Analysis and the UI use the structured payloads; the Parquet export (E6.6) carries both.
- Templates are validated when loaded, and tests check that the shipped content loads and that fallback lines cover what the engine emits (`internal/narration/narration_test.go`). Writers edit YAML without touching Go. `NARRATION_HOT_RELOAD` reloads it in dev.
- Two places to change when a new event type is added: the engine and the templates.

## Alternatives considered

- **Text generated in the engine:** simplest at first, but text changes become engine changes (and engine version bumps), and analytics lose structure.
- **An LLM narrator:** varied text, but non-deterministic, slow and costly per event. It could be layered on later as another renderer of the same events.
