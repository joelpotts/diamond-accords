---
name: story-to-guide
description: Turn a backlog story from stories/ (e.g. stories/E1-02-visible-rating-derivation.md) into a hands-on development guide/tutorial in docs/guides/ that the user follows to implement the story themselves, explaining the language/framework features that are new to them and highlighting key takeaways. Use when the user asks to "make a guide/tutorial/walkthrough for E1.2", "turn this story into a tutorial", or similar.
argument-hint: <story file or ID, e.g. E1-02 or stories/E1-02-...md>
---

# Story → development guide

Produce a guide the user can follow to implement one story **by hand**. The user learns by typing the code. You verify that everything in the guide is correct **before** they see it.

## Reader

Unless the user says otherwise, the reader is an experienced full-stack developer (about 10 years, Python and Vue) who is new to Go. Assume general programming knowledge and teach only what differs in the story's stack:
- Go language and stdlib idioms for backend stories.
- The specific Vue 3 / Pinia / Vite / TypeScript features for frontend stories. The reader knows Vue, so go lighter there.
- Tooling (sqlc, goose, Docker, CI) for infra stories.

Where it helps, compare with Python. Don't explain loops, functions or what JSON is.

## Inputs to read first

1. The story file. Resolve an ID like `E1-02` with `ls stories/E1-02-*.md`.
2. The plan sections it cites (`baseball-sim-architecture-plan.md`, `§x.y`). Read only those sections.
3. `stories/README.md`: Definition of Done and working assumptions.
4. The current repo state of every package the story touches or depends on. Earlier stories may already be implemented by the user, so build on *their* code (names, signatures) and not on what an earlier guide proposed. If an earlier story the guide depends on is missing, say so and stop or ask.
5. Earlier guides in `docs/guides/`, so you don't re-teach concepts already covered. Link back to them instead, e.g. "receivers, see E1.1 guide Step 3".

## Process

### 1. Build the real implementation in the scratchpad, not in the repo

- Copy `go.mod` (plus `go.sum` and any already-implemented packages the story imports) into a fresh directory under the session scratchpad, e.g. `<scratchpad>/<story-id>/`. For frontend stories, copy `web/` without `node_modules` and run `npm ci` there, or symlink `node_modules`.
- Implement the **whole** story there: every file in the story's scope, plus tests covering every acceptance criterion.
- Run until clean: `gofmt -l .` (empty), `go vet ./...`, `go test -count=1 ./...`. For frontend: `npm run type-check`, `npm run lint`, `npm run test:unit -- --run`. Fix issues in the code, never by weakening a test.
- Do **not** write implementation code into the repo. The user types it. The only file you add to the repo is the guide.

### 2. Verify every claim the guide will make

For each pitfall or gotcha you plan to teach, reproduce it in a throwaway copy (`cp -r <impl> <scratchpad>/exp`), apply the breaking change, run the tests, and capture the **actual** error or output. Quote that real output in the guide. Delete the copy afterwards.

- Every "break it on purpose" exercise must actually fail as described. Check that the test data really exercises the case. For example, a nil-vs-empty exercise only works on a field the generator sometimes makes empty-but-non-nil.
- If a claim turns out to be false, drop it or correct it. Don't keep it with a hedge.

### 3. Write the guide

Path: `docs/guides/<ID>-<slug>-guide.md`, e.g. `docs/guides/E1-02-visible-rating-derivation-guide.md`. Use the story's filename slug.

Structure:

1. **Header:** one paragraph on what the reader builds, with a link to the story (`../../stories/<file>`). Add a time estimate and the instruction to type the code (not paste it) and run `go build ./...` after each file. Say the listings were compiled and tested, and with which toolchain version (`go version`).
2. **Step 0, orientation** (only for concepts new since the previous guides): a short Python → Go (or relevant stack) mapping table limited to what this story uses, plus a list of the files the reader will create.
3. **One step per file or cohesive unit**, in dependency order. Each step has:
   - The **complete** code listing for that file or section, copied exactly from the verified scratchpad implementation. No `...` elisions in code the reader must type. A long, repetitive block may be shown once in full, then the rest in one listing.
   - Bullets after the listing explaining the *stack-specific* features it uses, and why the design is shaped that way (performance, determinism, plan decisions such as D1–D10).
   - A `> **Key takeaways: <topic>**` blockquote with 3–5 bullets.
4. **Tests step:** full test listings, the idioms used (table-driven, `t.Run`, seeded `math/rand/v2`, golden files with `-update`, `t.Helper`), and a "Run them" block with the exact commands.
5. **"Break it on purpose" exercises:** 3–6 verified pitfalls from Process step 2, each with the change to make and the real failure it produces.
6. **Acceptance-criteria checklist:** a table mapping each AC in the story to the test or code that satisfies it, plus final commands (`gofmt -l .`, `go vet ./...`, `make test`).
7. **Deliberate deviations from the story**, if any, with the reason, phrased so the reader can paste them into a PR description.
8. **Summary:** a numbered list of the Go (or stack) ideas the story taught, then a link to the next story in dependency order.

Style:
- Concise and direct. Explain *why*, not just *what*. No emojis.
- Code listings must be byte-for-byte what passed the tests.
- Always include compile-time interface checks next to types that exist to satisfy an interface (`var _ json.Marshaler = Attributes{}`, `var _ encoding.TextUnmarshaler = (*Hand)(nil)`), and explain them. A misspelled method name such as `UnarshalText` otherwise compiles and fails only at runtime. This bit the reader in E1.1.
- Point out determinism hazards whenever they appear: map iteration order, global RNG, `time.Now()` in engine code.
- Use repo-relative markdown links for files.

### 4. Hand over

Reply briefly:
- The guide's path.
- That the code was verified (test count, tools run).
- The 3–5 most important things it teaches.
- Any deviations from the story or plan.
- The full absolute path to the reference implementation in the scratchpad, noting that it is temporary.

Don't paste the guide into the chat.

## Troubleshooting help afterwards

When the reader reports an error while following a guide, read *their* file before answering. Find the actual cause (typos in method names are common with implicit interfaces), explain why Go behaved that way, and give the idiom that would have caught it. Don't edit their code unless they ask: they're learning by doing it.
