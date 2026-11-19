# E<epic>.<n> — <Story title>

| Field | Value |
|---|---|
| **Epic** | E<epic> — <Epic name> |
| **Milestone** | M<n> |
| **Points** | <n> |
| **Depends on** | <story IDs, or "—"> |
| **Blocks** | <story IDs that need this, or "—"> |
| **Plan refs** | §x.y, §x.y |
| **Area** | backend / engine / frontend / infra / content |
| **Status** | To do / In progress / Done / Cancelled |

## User story

As a <role>, I want <capability> so that <benefit>.

## Context

<What an implementer needs to know without reading the whole plan: why this exists, where it fits in the architecture, relevant decisions (D1–D10), and constraints such as determinism, a pure engine, or no hidden attributes over the API. Restate key tables, formulas, types and snippets from the plan instead of only linking them.>

## Scope

- [ ] <Concrete task 1>
- [ ] <Concrete task 2>

## Out of scope

- <Things explicitly deferred, with the story that covers them>

## Technical notes

- **Packages / files:** `internal/...`, `web/src/...`
- **Interfaces / types:** <Go or TS signatures to implement or consume>
- **Config:** <YAML keys, env vars>
- **Gotchas:** <determinism, concurrency, performance>

## Acceptance criteria

- [ ] <Testable, observable criterion>
- [ ] <…>

## Test plan

- <Unit / integration / golden / E2E tests to add, and how to run them>

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
