---
name: figcraft-to-vue
description: Implement ONE page's design from the FigCraft file (docs/design/*.figcraft) in the Vue frontend in web/, for desktop and mobile and in all seven corpo themes. Sets up the shared theme foundation first if it doesn't exist yet. Use when the user asks to "implement the X redesign", "build the Standings page from the design", or "redesign page X from FigCraft". Not for copying designs into FigCraft (that is figcraft-design-import).
argument-hint: <one page, e.g. Standings | Schedule | Team | Player | Leaders | Live>
---

# FigCraft design → Vue frontend (one page)

Each run implements **one page**, the one the user names, as working Vue. If they don't name one, ask which.

The design lives in `docs/design/Baseball Sim — Diamond Accords Design System.figcraft`, on a FigCraft page named `<Page> redesign`. Pages are done one at a time, in whatever order the user picks. Some pages will already be redesigned and others won't. Leave the other pages alone, apart from the shared pieces this page needs (sections 2 and 3).

The finished page must work:
- on desktop and on mobile, as one responsive component tree, not two;
- in every one of the seven corpo themes;
- on real API data.

The names in the design are sample data, as are the numbers and the team colours. Use what the current implementation and the API provide.

Process, branches, commits, validation and reporting follow the **feature-development** skill. Read its sections 2, 3, 4 (Vue conventions), 5 and 7 and follow them. This skill adds what is specific to the redesign.

## 1. Sources of truth

| Source | Use it for |
|---|---|
| **FigCraft file**: `Colour` page and the `Theme` variable collection | The seven themes: 13 colour roles, one mode per corpo. "The Colour tab" means this. |
| **FigCraft file**: `<Page> redesign` pages | What to build. Each page has a desktop board and a mobile board, plus extra boards for states (empty, between game-days, expanded row, glossary open, …). Each board is shown in a different theme. That is a demo; the layout is the same in every theme. |
| **FigCraft file**: `Typography`, `Spacing & shape`, `Guidelines` | Type scale, spacing steps, cut sizes, do and don't rules. |
| **HTML export**: `docs/design/Baseball Sim — <Page> redesign.html` | Exact CSS values (sizes, gaps, clip-paths, font settings) and component structure. The FigCraft layers are converted from it, so read values here rather than measuring layers. |
| **Design-system zip**: `docs/design/Baseball Sim — Diamond Accords Design System.zip` | `tokens.css` (all themes as `[data-theme=…]` blocks), `components/bundle.css` (the `bs-` classes: frame, cut, tag, button, …), `README.md` (principles, a11y, voice), `api/components/*.md` (component specs), `Live-page.md` (page states and behaviour). |
| **The current page**: `web/src/views/<Page>View.vue`, `docs/ui-page-inventory.md` | Every feature the page has today, which must survive the redesign. |

### Reading FigCraft

The figcraft MCP tools may not be loaded in your session. Use `tools/design-import/fc.py`, which lives next to the importer (see the figcraft-design-import skill). Running it needs `FIGCRAFT_CLI`, the path of the FigCraft CLI. On the author's machine:

```
FIGCRAFT_CLI=/Users/joelpotts/Documents/figcraft-cli-0.18.1-macos-universal/figcraft-cli
```

Load the fonts first, or text renders in a fallback font.

```python
import os, sys; sys.path.insert(0, "tools/design-import"); from fc import FC
f = FC()
for fn in sorted(x for x in os.listdir("tools/design-import/fonts") if x.endswith(".ttf")): f.cmd("text.loadFont", path=os.path.abspath(f"tools/design-import/fonts/{fn}"))
f.tool("open_file", {"path": "docs/design/Baseball Sim — Diamond Accords Design System.figcraft"})
pages = f.cmd("page.list")                                   # find "<Page> redesign"
f.cmd("page.select", id=PAGE_ID)
boards = f.tool("get_node", {"id": PAGE_ID, "depth": 1})["children"]
f.tool("screenshot", {"ids": [BOARD_ID], "scale": 1, "maxSize": 6000}, png="<scratchpad>/board.png")
vars = f.cmd("variable.list")   # Theme collection: color/bg, color/surface … one value per mode (corpo)
```

Then `Read` the PNGs. A faster alternative is `python3 -I tools/design-import/import_page.py tools/design-import/pages/<page>.json <scratchpad>/<page>`. It renders every board straight from the HTML export into `ext/<board>.png`. It also leaves the unpacked component source in `bundle/b0/index.html`, which holds the real CSS and the markup logic, including every state and prop. Read that file: it answers most "how does this behave" questions.

Never edit the `.figcraft` file or the exports from this skill.

## 2. The theme foundation (only if it doesn't exist yet)

Every page shares this. Check for it first: `grep -rn "data-theme" web/src`, plus `src/composables/useTheme.ts` and `web/src/assets/theme/`. If it's there, reuse it as it is: don't rebuild or restyle it for this page. Change it only when this page truly needs something it lacks (a new token mapping, say), and say so in the report.

If it doesn't exist, this run builds it first, as its own commit on the page's branch, before the page itself:

1. **Tokens.** Copy `tokens.css` from the zip to `web/src/assets/theme/tokens.css`. Copy the cut sizes, frame rules and helpers from `bundle.css` to `web/src/assets/theme/components.css`. Drop the Google Fonts `@import` and any `.bs-` rules you won't use. Import both files from `main.css`.
   - **Team colours.** Strip the `--team-*` variables. Team colours come from the API, never from tokens. `TeamRef.colors` is `[primary, secondary]`. Badges fill with `colors[0]` and pick their text colour with `readableTextColor` from `src/utils/color.ts`, as `TeamChip` does.
   - **Corpo names.** Strip the lines that tie a team to a corpo. The `/* … (OmniDyne) */` comments are lore and must not ship.
   - **Compare with FigCraft.** Check the values against the FigCraft `Theme` variables; FigCraft wins if they differ.
2. **Tailwind v4 mapping.** In `main.css`, expose the tokens to Tailwind so templates use classes and not inline styles:
   ```css
   @theme inline {
     --color-bg: var(--bg); --color-surface: var(--surface); --color-raised: var(--raised); --color-line: var(--line);
     --color-text: var(--text); --color-muted: var(--muted); --color-accent: var(--accent); --color-on-accent: var(--on-accent);
     --color-accent-2: var(--accent-2); --color-on-accent-2: var(--on-accent-2); --color-link: var(--link); --color-shadow-ink: var(--shadow-ink);
     --font-display: 'Bungee', sans-serif; --font-body: 'Barlow', sans-serif; --font-mono: 'JetBrains Mono', monospace;
   }
   ```
   That gives `bg-surface`, `text-muted`, `border-line` and `font-display`. Keep the token names the design uses.
3. **Fonts.** Self-host them: `@fontsource/bungee`, `@fontsource/barlow` (400, 500, 600, 700) and `@fontsource/jetbrains-mono` (500, 700). The app is embedded in the Go binary and deployed to Vercel, so it shouldn't depend on a third-party font request. Adding the packages is a dependency change: commit it as `build(web): …`.
4. **Theme state.**
   - Write `useTheme()` in `src/composables/`. It holds the theme id, one of `accord | omnidyne | synthexa | novacast | aurelian | gulp | helios`, with `accord` as the default.
   - It also exposes the list of themes, as `{ id, name, org, slogan }`. Take the names from the FigCraft `Colour` page (`Accord Arcade`, `OmniDyne`, …). Take the org and slogan from the export's `THEMES` array; the org for Accord Arcade is *Accord League*. The picker and the footer both read this one list.
   - It sets `document.documentElement.dataset.theme`.
   - It remembers the choice in `localStorage`. Wrap every read and write in try/catch, and fall back to `accord` for unknown values.
   - Set the attribute before mount (in `main.ts`) so the page doesn't flash in the default theme.
   - Add a **Theme** `<select>` with a `<label>` to `AppLayout`. Each option shows the corpo's theme name. On mobile the label is visually hidden, not removed.
   - Picking a theme changes `data-theme` and the footer line, nothing else.
5. **App shell.** Restyle `AppLayout` to match the redesign's header:
   - mark, wordmark, nav, and the Theme select;
   - the hazard band under the header;
   - the 40px grid backdrop on `bg`;
   - the footer line: the chosen theme's corpo name in `display` and its slogan in `muted`, e.g. **OMNIDYNE HEAVY INDUSTRIES** · "Tomorrow, Bolted Down." It follows the picker on every page.

   Keep the skip link, the `status` slot (connection indicator) and the Admin link. The mobile nav becomes a horizontal scroller (see the redesign boards), replacing the Menu button.
6. **Pages not yet redesigned** keep their earlier look. `AppLayout` renders a route on the themed ground only when its meta has `redesigned: true`. Every other route renders in a plain "legacy" panel with its old slate/white classes and OS-based dark mode (`data-test="legacy-page"`), so no theme can make it unreadable. Don't restyle those pages; their own redesign flips the flag.

**Built on `feat/redesign-live` (2026-11-20):**
- `web/src/assets/theme/tokens.css` and `utilities.css`. The utilities are `cut`, `cut-in`, `cut-xs/sm/md`, `cut-tab`/`cut-tab-in`, `drop-card`, `drop-panel`, `grid-backdrop`, `hazard` and `focus-ring`.
- The `@theme inline` mapping in `main.css`.
- `useTheme` (`THEMES`, `applyStoredTheme`).
- The redesigned `AppLayout`, with the legacy panel and `meta.redesigned`.
- The `@fontsource` fonts, imported in `main.ts`.

If that branch has merged, all of this is on `main`: reuse it.

## 2b. Shared design components (grow page by page)

Shared pieces live in `web/src/components/ds/`. List what's already there before building anything (`ls web/src/components/ds`). Earlier pages will have built some. Reuse those as they are.

Build only what **this** page needs and is missing, written so the next page can reuse it:
- props for the variants the design shows;
- no page-specific data fetching inside.

Typical pieces:
- `Frame`: shadow wrapper, ink frame and cut fill (see "Shape" below).
- `Tag`, `Button`, `SectionTitle` (with the diamond marker), `PageTitle` (the H1 with its offset shadow), `StatBlock`, `EmptyState`.
- `TeamBadge`: a solid block of the team's API colour with no border or inner edge (the user corrected this once: the design has none).

**Already built** (on `feat/redesign-live`, Live and Standings done): `Frame` (props: `as`, `shadow`, `highlight`, `fillClass`), `Tag` (live, final, next, quiet), `PageTitle` (with `subtitle` and an `actions` slot), `SectionTitle` (`alt` marker, `aside` slot), `TeamBadge` (md, sm; a solid block with no border, as in the design), `OutsPips`, `BasesDiamond` and `EmptyState` (`actions` slot). `useTeamNames` maps team ids to full names from GET /teams.

Added with Standings: `ToggleGroup` (tabs as aria-pressed buttons; the choice goes in the URL, e.g. `?league=`), `TeamBadge` size `row` (60×36), `SeasonPicker themed`, and in `components/league/` `LastTenPips` and `standingsSummary.ts` (wording helpers over server values). Pattern for wide tables: a real `<table>` from `lg`, scrolling inside its panel if it must, plus a list of rows that open on smaller screens.

Utilities added along the way (see 3b):
- `cut-sm-in` and `cut-xs-in`: the fills inside 2px and 3px frames.
- `focus-ring-wrap`: the focus ring for a cut element, drawn by its unclipped parent.

**`web/src/components/ds/README.md` maps every FigCraft component to its Vue component** (as of `refactor/web-ds-components`): read it first. `Button` covers every button and button-like link (primary, secondary, raised, outline, ghost, link; it replaced `ActionLink`), `SelectField` every themed select, and `GameCard`, `Glossary`, `MonoTag`, `Pill`, `NumberChip`, `StatBar`, `TeamButton` and `CategoryTab` the rest. Add a variant to one of these rather than writing a page-local copy. The `label-mono` utility is the Mono/label text style.

Legacy pages keep `TeamChip`, `MiniDiamond` and `CountIndicator` untouched, so restyling them would change pages that aren't redesigned. Use or extend the `ds/` versions on redesigned pages. Retire an old component when the last page using it is redesigned. Check `components/` first.

**Per-item components that read shared queries** (like a card reading team names): expose the derived values as small string `computed`s. Otherwise a refetch re-renders every card; the Live board's tests count renders per card.

**Changing a shared component affects pages you aren't redesigning.** Before changing one, `grep -rn` its users. Keep its existing props working, or update every user in the same change, and screenshot those pages too. Restyling `TeamChip` or `RatingBar` also restyles every page that uses them. That's acceptable, but report it.

## 3. Implementing the page

**Scope:**
- **In:** the page's view (`web/src/views/<Page>View.vue`), its own components (`components/<area>/`), tests, and any shared piece it needs (2b).
- **Out:** don't restyle other pages, even when it would be quick.
- **Turn the page on:** set `meta: { redesigned: true }` on its route in `src/router/index.ts`. Update the `AppLayout` spec if it names that route as legacy.
- **Branch:** by default `feat/redesign-<page>` from `main` (feature-development section 2). If the foundation or shared components only exist on an earlier redesign branch that hasn't merged, ask the user whether to branch from it or wait.
  - **So far:** the user asked to stack Standings on `feat/redesign-live`, the Live page's branch. Ask before assuming the next page goes there too.
  - **Commits:** never squash. Commit shared pieces (new `ds/` components, utilities, themed variants) separately from the page that first uses them, then the page, then each later correction as its own `fix(web): …`.
- **Story:** there is no backlog story for a redesign unless the user points to one, so skip the story bookkeeping. Do update `docs/ui-page-inventory.md` if the page's features change.

1. **Inventory both sides.** List every element on the desktop and mobile boards, in every state the boards show. List every feature of today's page (`docs/ui-page-inventory.md` plus the code).
   - **Make a mapping table:** design element → existing component or data source (`src/api/league.ts`, `src/types/api.ts`, `docs/api.md`).
   - **Features the design dropped:** keep them, and tell the user, unless the design clearly removes them (e.g. the Live page has no side panel now: standings and leaders live on their own pages).
   - **Things the design shows that the API doesn't have** (e.g. Last 10, run differential, a game log, park name, streaks): don't invent values or hard-code samples. Either compute them from data already fetched, if that is cheap and correct, or leave them out and tell the user what backend change would supply them. Ask before adding API fields: that is feature-development work with its own tests and docs.
2. **Sample data is sample data.**
   - Team names, codes, player names and nicknames, stats, team colours: all placeholders. Bind them to real data, as the current view does.
   - Copy in the design that only exists to explain the sample, such as "Cloudtop Zephyrs lead by 4 games", becomes a template over real data.
   - Glossary and label text ("Games back: how far a team trails…") is real copy and can be used as is.
3. **Build mobile-first, one tree.**
   - **Widths:** mobile reference 390px, 16px gutters, 32px between sections. Desktop reference 1440px, content max 1280px, 24px gutters, 44px between sections.
   - **Breakpoints:** switch at `md` or `lg` to match the boards. Changing layout is fine, e.g. a desktop table becomes stacked rows with an expandable detail on mobile.
   - **Mobile content:** never hide data on mobile that desktop shows unless the mobile board does too. A mobile board's expanded row (`open` prop in the export) is a state to implement, not a different page.
   - **Overflow:** tables that don't fit scroll inside their own container; the page never scrolls sideways at 375px.
   - **Tap targets:** at least 44px (`--touch`).
4. **Theme-proof everything.**
   - Every colour is a token class. Never write hex in a component, except team colours from the API.
   - Text sits on `surface`/`raised` only as `text` or `muted`. Text on `accent` fills uses `on-accent`. Accent-coloured text on surfaces uses `link`.
   - Light themes (Synthexa, Aurelian, Gulp) use dark ink. Check one of them every time.
   - Corner cuts read `--cut`/`--cut-in`, which change per theme. Never hard-code the cut size.
5. **Shape and decoration, from the design-system README:**
   - **Corners:** no `rounded-*`; corners are cut at 45° with `clip-path`.
   - **Anything with a cut corner and an outline** needs the layered build in **3b**. This is the most commonly missed detail on the site.
   - **Shadows:** hard, with no blur. No gradients, glows or noise.
   - **Section titles** start with a rotated square in `accent` or `accent-2`.
   - **Type:** Bungee for display only (H1, scores, codes, section titles), never sentences. Barlow for everything people read; nav and buttons are uppercase with +0.06em tracking. JetBrains Mono for tiny uppercase labels and tags.
   - **Icons:** inline SVG with token colours, no icon fonts or emoji.
6. **Accessibility,** as in the design README and the feature-development Vue rules:
   - cards that act as one link are a single `<a>` with an `aria-label` that reads them in a sentence;
   - pips and bases are `role="img"` with a text label;
   - real `<button>`, `<a href>` and `<select>` + `<label>`;
   - a 3px `link` focus outline with 3px offset on everything interactive;
   - `scope`/`aria-sort` on tables.

## 3b. Cut corners: the most commonly missed detail

Almost every shape on this site has corners cut at 45°: cards, panels, buttons, tags, badges, the streak tag, the outs pips, nav items, rank chips and highlight cards. The cut is drawn with `clip-path`, and **`clip-path` also cuts away a `border`, an `outline` or a `box-shadow`, including inset ones**. Give a clipped shape a CSS border and its diagonal edges come out with no line: the outline stops at each cut and the corner looks broken. In FigCraft the line follows the cut all the way round. The user had to point this out on the Standings streak tag.

**The rule:** never put `border-*`, `ring-*`, `shadow-[inset…]` or `outline` on an element with a `cut*` class and expect it to show on the diagonals. Build an outlined, cut shape from two layers:

```html
<!-- outer: the line colour, padded by the outline width, cut at the full size -->
<span class="inline-block cut-sm bg-line p-0.5">
  <!-- inner: the fill, cut smaller so the line stays even along the diagonal -->
  <span class="block cut-sm-in bg-raised px-1.5 py-0.5">L1</span>
</span>
```

- **Inner cut** = outer cut − outline width × (2 − √2), that is width × 0.586:
  - 3px outline: 1.76px less (`cut-in`, `cut-tab-in`);
  - 2px outline: 1.17px less (`cut-sm-in`);
  - another size: add a utility to `assets/theme/utilities.css` with the same formula.
- **The hard shadow** goes on an unclipped wrapper as `filter: drop-shadow(...)` (`drop-card`, `drop-panel`), never on the clipped element. `Frame` does all three layers for cards and panels.
- **Solid shapes with no outline** (filled tags, team badges, buttons, the current nav item) need just one clipped element.
- **Squares and rectangles that are not cut** (the last-10 squares, upcoming-game boxes, glossary cards, inputs) can use a plain `border`.
- **Focus rings are clipped too.** `focus-ring` draws a 3px outline 3px outside the element, so on a `cut*` element it is cut away entirely and keyboard focus becomes invisible. Never put `focus-ring` on a cut element. Put `focus-ring-wrap` on its unclipped parent instead; the ring shows when the parent's *direct child* has `:focus-visible`.
  - **Already handled:** `Frame` does this for its wrapper, `ToggleGroup` wraps each button, `ActionLink` wraps its link, the nav `li` draws it for each item, and each ticker `li` for its highlight card.
  - **Tests:** e2e tests in `live-board.spec.ts` and `league.spec.ts` check that the parent's computed outline is `solid 3px` when the child is focused. Add the same check for any new cut, focusable element, and press Tab in a browser to look.
- **Check:** before you report, zoom a screenshot on every outlined small shape (tags, pips, chips, buttons with an outline) and confirm the line runs along the cut corners. Compare it with the FigCraft board, which draws these as strokes that follow the cut.

## 3c. Lessons from the Live and Standings pages

These came from the user's corrections. Apply them without being asked.

- **Live data must not move the layout.**
  - **Fixed heights:** anything whose text changes while the page is open (play-by-play, ticker cards, names that change per at-bat) gets a fixed height. Use `line-clamp-N` with a matching height (e.g. `h-[4.125em]` for three lines at `leading-snug`), and set a `title` attribute so the full text is still reachable.
  - **Single-line names** where they change (`truncate`).
  - **Reserve the space** for optional lines, such as the pitch count, rather than adding and removing them.
  - **Show only the latest line** of a feed when two lines of varying length would make the box jump.
  - **The user's reaction:** cards growing and shrinking as plays arrived was "very distracting and makes it very difficult to read".
- **No sideways scrolling sections.**
  - The design's horizontal ticker scroller was rejected. Show only as many items as fit in one row (read the auto-fill grid's column count, re-measured with a `ResizeObserver`), and let "More …" add rows below.
  - Tables are the one exception: they may scroll inside their own panel at in-between widths. The page itself never does.
- **Don't copy a design's own flaws.** If text wraps where it obviously shouldn't (the Standings "Last 10" record broke onto two lines inside the design's 164px column), fix it: widen the column, or use `whitespace-nowrap`. Then say what you changed and why.
- **Controls with no visible effect confuse people.** Before keeping one, check in a browser what it actually does. "Mute announcements" only silences screen-reader announcements, so sighted users thought it was broken. The user chose to make it a screen-reader control: `sr-only focus:not-sr-only`, with its sizes (`min-h`, padding, border) only under `focus:`, because padding and borders otherwise override `sr-only` and leave a few visible pixels. If a similar control turns up, ask the user rather than deciding alone.
- **Big moments are static.** A big play changes the card's frame to `accent-2` for a few seconds (`Frame highlight`) instead of the old glow animation.
- **Unknown records** (a season or team that 404s) on a redesigned page get a themed `EmptyState`, not `NotFoundView`. That legacy view's slate colours are unreadable on dark themes.
- **Tabs and choices go in the URL** (`?league=`, as Leaders already does `?tab=`), via `useQueryParams`, so a reload or shared link keeps them.
- **The rank or standing comes from the server's order**, even when the user re-sorts a table by another column.

## 4. Product rules that bite here

- **Reference the lore, never explain it** (`lore.md` §0.3).
  - **Allowed in copy:** corpo names, a slogan here and there, and lore jokes with no context. Statements of how things are, with no reason given.
    - The Theme picker shows each corpo's theme name.
    - The footer shows the chosen theme's corpo name and slogan.
  - **Not allowed:** the reason or backstory, or a glossary or tooltip that defines a lore term.
  - **Leave out these places in the exports:**
    - the one-pitcher note and glossary sentences: "Under the Iron Arm Clause one pitcher throws every inning, so…" explains a rule by its lore. The user also decided players don't need the rule spelled out, so drop the whole sentence. It's in the Team page's On the Mound note, the Leaders pitching glossary (Wins) and the Player pitcher glossary (Win-loss record). Keep the rest of those glossary entries.
    - the corpo name above the team code in the Team and Player header badge (e.g. "OMNIDYNE" over HAM). On its own a corpo name would be a fine reference, but the API has no faction for a team, and must not get one: the data stays behind the scenes. The brand is already in the team's name.
    - the per-team corpo notes in the token comments.
  - **Anything else:** if a design ties a team, player, ability or park to a corpo through data the API doesn't have, or explains lore, leave it out and list it in the report. A loose reference in copy (a slogan, a joke) is fine.
- **Static UI:** no animations or transitions. The design agrees ("Still"), and so does the existing rule against `animate-pulse` skeletons.
- **Team colours are generated data.** Never use `team-*` tokens or the design's hex values. Always use `TeamRef.colors`. Team names already carry a sponsor brand in `city` (*OmniDyne Ironclads*), which is allowed. Nothing says which faction a team belongs to, and nothing should.
- **Neutral voice and pronouns** in copy.

## 5. Verify

On top of the feature-development web checks (type-check, unit, lint, format, build-only, e2e; update `e2e/smoke.spec.ts` if an h1 changes):

1. **Look at the page.** Run the app as feature-development describes: temporary DB, high ports, never touch :8080. A mocked API is often quicker and gives every state on demand: use `page.route` for `**/api/v1/stream/live` (an SSE body: `retry: 600000\n\n` plus `event:`/`data:` frames), `/seasons`, `/teams`, `/seasons/*/standings` and so on.
   - **Realistic mocks:** use realistic volumes (two leagues of two divisions of five, eight or more highlights, long and short texts, long names). The test fixtures are too small to show layout problems.
   - **Throwaway configs** (`web/zz-shots.config.ts` and `zz-shots.spec.ts`, deleted afterwards) need `testIdAttribute: 'data-test'` and a Vite started with `VITE_API_TARGET=http://localhost:1`, so nothing reaches the user's server.
   - **Expected in dev screenshots:** the floating white pill at the bottom is the Vue devtools button, not the page. "Reconnecting…" in the header just means the mocked stream ended. Big plays that arrive on load highlight their cards for 3 s. Use a throwaway Playwright script to take screenshots at **390 and 1440 px**, in at least **one dark and one light theme** (e.g. `accord` and `synthexa`). Also shoot each state the boards show: empty, expanded, between game-days, and so on. Set the theme through `localStorage` before load, or by picking it in the select.
2. **Compare with the boards.** Put each screenshot side by side with the FigCraft board or the `ext/<board>.png` render, and list the differences. Data differences are expected; layout, type, colour roles, cuts and spacing should match. Fix what's wrong and explain the deliberate deviations.
3. **Check every theme at least once.** Cycle all seven on one page at desktop width. Look for invisible text, an unreadable accent, or a hard-coded colour that didn't change.
4. **Check sideways overflow.** `document.documentElement.scrollWidth <= innerWidth` at 375px.
5. **Run e2e away from the user's server.** The user often has a server on :8080, and the Playwright dev server proxies `/api` there. The smoke test assumes no API and fails when one answers. Run `VITE_API_TARGET=http://localhost:1 npx playwright test`.
   - **Hidden alternatives:** jsdom applies no CSS, so unit tests see both the desktop table and the mobile list. In e2e, a layout that hides one variant per width needs `.filter({ visible: true })`.
   - **Prettier rewrites files.** Re-read a file before editing it after `npm run format` or `prettier --write`.
6. **Unit tests** for any new computed data (e.g. a "lead by" sentence). If you built the foundation, also test theme switching: the attribute is set, the choice persists, unknown values fall back, and the footer follows the picker.
7. **Check the pages that share code.** If you changed the shell or a shared component, take quick screenshots of the other pages that use it, at both widths and in one theme.

## 6. Report

Follow feature-development section 7, and include:
- whether you built the foundation, or reused it;
- which shared components you added or changed, and which other pages that touched;
- the screenshots you compared, by theme and width;
- that you zoomed in on the outlined cut shapes (3b) and the outlines follow the corners;
- the differences between the design and the implementation: data the API lacks, features kept or dropped, lore left out;
- any open question for the user.

Suggest a next page, but implement only the one asked for.
