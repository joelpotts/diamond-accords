---
name: figcraft-design-import
description: Copy a Claude design export (an HTML "redesign" bundle or the design-system zip in docs/design/) into the FigCraft file as editable, variable-bound layers. Use when the user asks to "add the X redesign to figcraft", "import/copy a Claude design into FigCraft", re-import a revised design, or rebuild the .figcraft file. Not for writing Vue/Go code from a design.
---

# Claude design → FigCraft

The FigCraft file is `docs/design/Baseball Sim — Diamond Accords Design System.figcraft`. It holds:

- **Design-system pages:** Cover, Colour, Typography, Spacing & shape, Guidelines.
- **Variables:**
  - Theme collection, with one mode per faction (7 modes);
  - Teams collection, with `team/<code>/fill` and `team/<code>/text`;
  - Tokens collection.
- **Styles:** text and effect styles, bound to the variables.
- **Redesign pages:** one per page, with a frame per board. Every board is real layers, with colours bound to variables.

The tooling lives in `tools/design-import/`, committed on its own branch (`chore/design-import-tools`). The user may revise it, so keep changes to it in their own commits, and don't commit anything unless the user asks.

## Pipeline

```
export .html ──import_page.py──▶ work/<page>/ext/<board>.json + .png ──build_page.py──▶ new page in .figcraft
   (bundle)    unpack, variants,   (layers + Chrome reference render)     layers, variables,
               headless Chrome                                              styles, screenshots
```

| File | Role |
|---|---|
| `fc.py` | Runs `figcraft-cli mcp` and speaks stdio JSON-RPC to it. `FC().tool(name, args, png=)` calls an MCP tool. `FC().cmd(command, **params)` runs a FigCraft command through `run_command`. |
| `import_page.py <page cfg> <work dir>` | Unpacks the bundle, writes one HTML variant per board, renders each in Chrome (`render.mjs`) and runs `extract.js`. Also writes `ext/teams.json` from the page's `TEAMS` table. |
| `render.mjs` | Headless Chrome over CDP, using Node's built-in WebSocket (no puppeteer). Saves a PNG and the extracted JSON. |
| `extract.js` | Runs in the page and flattens the DOM into a list of boxes, texts, SVG shapes and selects. Each item has page geometry, computed style, and the `var(--token)` its colour came from. |
| `build_page.py <figcraft> <ext> <tokens.json> <fonts> <shots> <page cfg>` | Adds the page to the file and saves the file in place. Prints per-board stats: `vars` is paints bound to variables, `literal` is the paints that aren't, and `which` lists the literals. |
| `build_design_system.py` | Builds the five design-system pages, the variables and the styles from the unzipped design-system export. It is hand-tailored: the theme blurbs, cut sizes and Guidelines copy are written in the script. |
| `build_all.sh <out> <work> [pages…]` | Full rebuild from scratch: the design system first, then `pages/*.json` in order. |
| `pages/<page>.json` | Per-page config (see below). |
| `fonts/` | OFL TTFs for Bungee, Barlow and JetBrains Mono. These fonts aren't installed system-wide, so every FigCraft session must `text.loadFont` each one before opening a file. The scripts do this. |

Environment variables:
- `FIGCRAFT_CLI`: the CLI path. On this machine it is `/Users/joelpotts/Documents/figcraft-cli-0.18.1-macos-universal/figcraft-cli`. The default is `figcraft-cli` on PATH.
- `CHROME`: the Chrome binary. It defaults to the macOS Google Chrome app.

## Adding a new page (the usual job)

1. **Inspect the export.** Run `import_page.py` once with a stub config, or unpack by hand. You need:
   - **The board list:** the `<h2>` titles and iframe sizes in `bundle/outer/index.html`.
   - **Each board's settings:** boards after the first are `<dc-import name="X" prop="value" … hint-size=…>` tags. Read them from `bundle/b<i>/index.html`.
   - **The base component's props:** the `data-props` JSON in `bundle/b0/index.html`. This has the prop names, options and defaults.
2. **Write `pages/<page>.json`:**
   ```json
   {"source": "docs/design/Baseball Sim — X redesign.html", "page": "X redesign",
    "boards": [{"key": "desktop-a", "label": "Desktop — a", "width": 1440, "at": [0, 0], "props": {}},
               {"key": "mobile-b", "label": "Mobile — b", "width": 390, "at": [3080, 0], "props": {"device": "mobile", "theme": "gulp"}}]}
   ```
   - **`props`:** the dc-import attributes for that board, with `hint-size` dropped. Use `{}` for the first board.
   - **`bundle: <i>`:** use this instead of `props` for a board that is its own component rather than a dc-import of the base. Live's "Faction themes" sheet is one.
   - **`height`:** optional; only needed when the natural height is wrong (see the lessons).
   - **`allThemes: true`:** labels the board "all seven" and lets each card take its own theme.
   - **Layout:** put desktop boards 1540 apart and mobile boards 490 apart. Either use one row, or put mobile boards in a row below the desktop ones.
3. **Never build straight into the real file.** Copy it, build into the copy, review, then copy it back:
   ```sh
   T=tools/design-import; W=<scratch dir>; REAL="docs/design/Baseball Sim — Diamond Accords Design System.figcraft"
   ls -l "$REAL"        # note size + mtime: the user may edit this file in the FigCraft app
   cp "$REAL" $W/test.figcraft
   python3 -I $T/import_page.py $T/pages/<page>.json $W/<page>
   python3 $T/build_page.py $W/test.figcraft $W/<page>/ext $W/ds/<dir>/tokens.json $T/fonts $W/shots $T/pages/<page>.json
   ```
   `tokens.json` comes from the design-system zip. Extract the zip with `ditto -x -k` (see the lessons).
4. **Verify every board visually.** Read `$W/<page>/ext/<key>.png`, the Chrome reference, next to `$W/shots/<key>.png`, the FigCraft render. Look for:
   - missing or overlapping text;
   - wrong colours or theme;
   - lost cut corners, dashes or ellipses;
   - wrong rotation.

   Also check the printed `literal` counts. Every literal should be explainable (see below). A new unexplained literal usually means a matching rule is missing.
5. **Install.** Re-check that `ls -l "$REAL"` still matches what you noted, then `cp $W/test.figcraft "$REAL"`. If the file changed, the user edited it: stop and ask. Confirm the install with `figcraft-cli info "$REAL"`, which lists pages, node counts and the variable count. The variable count must not grow unexpectedly.

To re-import a revised page, rebuild the whole file with `build_all.sh` into a scratch path, compare it, then install. FigCraft has no "replace page" step in this tooling, and a full rebuild takes a few minutes. Do this too after a design-system change or any change to `build_page.py` or `extract.js`. A from-scratch rebuild also discards anything the user changed by hand in FigCraft, so ask before replacing a file they have edited.

## How the conversion works (and why)

- **Rendering, not parsing.** The design is React-like JS in a bundle. The only reliable way to get layout is to render it in Chrome and read `getBoundingClientRect` and computed styles. Inline `style` attributes reveal which `var(--token)` a colour came from.
- **Colours** are bound in this order:
  1. the CSS var on the element;
  2. a team colour, but only when the box contains that team's code, or text in that team's text colour;
  3. a theme token, matched by value with a role priority: the fill, text, stroke and shadow lists in `ROLE`;
  4. a team colour as a fallback;
  5. otherwise a literal.

  Text sitting on a team-colour fill takes that team's text variable. Inverted chips are handled: a fill in the team's text colour binds to `team/x/text`, and text in the team colour binds to `team/x/fill`.
- **Themes.** Each board frame gets its faction's Theme mode with `variable.setMode`. The faction is identified from the root `--accent`/`--bg` values. A child whose theme differs from its parent's gets its own mode. For this, the parent context (`pctx`) is passed down through wrappers that get merged away.
- **Styles.** A text style is applied only when family, weight, size, line height, letter spacing and case all match. Shadow styles (card, panel, h1, h1-mobile) are applied for zero-blur `shadow-ink` shadows. Anything else becomes a direct effect bound to a variable.
- **Shapes FigCraft lacks** are converted:

  | In the design | In FigCraft |
  |---|---|
  | Three-layer cut-corner frame (outer fill + padding + inner `clip-path` polygon) | One vector with an inside stroke, plus a "Cut mask" vector (`isMask`) so the content is clipped like `clip-path` |
  | `filter: drop-shadow` wrapper with a single child | Wrapper skipped; the shadow is pushed onto the child |
  | Square rotated 45° | Diamond vector |
  | Glyph rotated 90° (open chevrons) | Text rotated (FigCraft rotation pivots on the centre; −90 is clockwise, like CSS `rotate(90deg)`), then re-centred on the rendered box |
  | 40px `linear-gradient` backdrop grid | One vector of lines, bound to `color/grid` |
  | `repeating-linear-gradient` hazard stripes | A vector |
  | Dashed border on one side only | A separate dashed line vector named "Dashed rule" (FigCraft ignores `dashes` on per-side strokes) |
  | `text-overflow: ellipsis` (set on an ancestor block, not the text's own span) | Fixed-width text with `textAutoResize: "truncate"` |
  | `<select>` | Text plus a chevron vector |

## Lessons and gotchas

**Exports and bundles**

- An export `.html` is a `__bundler` bundle: a JSON template, plus a manifest of base64 assets that are gzip-compressed when flagged. Each board is itself a nested bundle.
- Boards built from `<dc-import>` render **empty** from `file://`. Render the base component (b0) instead, with its `data-props` defaults rewritten to the board's attributes. `import_page.py` does this.
- `unzip` fails on the em dash in the design-system zip name. Use `ditto -x -k`.

**Rendering in Chrome**

- Pages use `min-height: 100vh`, so the document height equals the viewport when content is shorter. `import_page.py` renders at 600px first to learn the natural height, then renders again. For boards meant to fill a tall frame, such as Live's "no games" states, set `height` explicitly to the board's `hint-size`.
- Wait about 4s and then `document.fonts.ready` before extracting, or text metrics are wrong.

**Text extraction**

- Trim each text range to its first and last non-whitespace character, or spaces get lost ("94pitches").
- Inline text that starts mid-line and wraps must become one text layer per rendered line. As one block it overlaps itself.

**FigCraft MCP and schema quirks**

- The figcraft MCP tools may not be loaded in your session; `fc.py` doesn't need them.
- `figcraft-cli commands` prints the full command reference. `tools/list` over MCP gives the tool schemas.
- Schema details:
  - effects need `type: "dropShadow"` and `offset: [x, y]`;
  - text styles need `value` or `from`;
  - paints bound to variables are `{"$var": <variable id>}`;
  - to bind an effect colour, use `variable.bind` with `field: "effects/0/color"`.
- `get_node` returns `absoluteBounds` and `x`/`y`, but no per-side stroke weights.
- A file created from scratch is named after its path (e.g. `regress`). Set the real name with `file.rename`, then save; `build_all.sh` does this at the end.
- Load fonts with `text.loadFont` for each TTF in each new `FC()` process, before `open_file`.
- Screenshots: `tool("screenshot", {"ids": [...], "scale": 1, "maxSize": 6000}, png=path)`. Tall mobile boards need the larger `maxSize`.

**Colour matching**

- Match team colours only with the team-code (or team text-colour) check. Otherwise, for example, Helios accent-2 `#FFE500` gets bound to team LWR.
- Literals that are expected and fine:
  - the badge inner edge, `rgba(0,0,0,0.18)`, which is the same in every theme;
  - the themes-sheet backdrop, `#0A0716`;
  - team colours that differ between exports (Player's GWG is `#BFD8F2` against `#EAF4FF` elsewhere). Whichever export first adds a missing team sets the variable's value. Team colours will be generated per team, so they are placeholders and not worth reconciling.

**Working with the user**

- The user may have the `.figcraft` file open and edited in the FigCraft app. Always compare size and mtime before overwriting, and build into a copy.
- **Lore rule.** Faction and origin must never appear in the UI. The exports show faction company names and slogans in footers, the faction name on the team header badge, and "Iron Arm Clause" copy. Copy designs faithfully, but tell the user about these each time.

## Finishing

Report the following:
- the boards added, with each one's theme;
- which colours aren't bound and why;
- any converter changes you made;
- that the install check passed.

Remind the user that nothing is committed. Suggest a next step, such as the next unimported redesign or turning repeated pieces (badge, tag, game card) into FigCraft components.
