# Design-system components

The Vue side of the FigCraft file's **Components** page
(`docs/design/Baseball Sim — Diamond Accords Design System.figcraft`).
Build redesigned pages from these, and add a variant here rather than
restyling a one-off copy in a page. Colours are theme tokens; team colours
come from the API (`TeamRef.colors`).

| FigCraft component                             | Vue                                                                          | Notes                                                                                                                      |
| ---------------------------------------------- | ---------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| Header, Logo, Nav link, Hazard stripes, Footer | `layouts/AppLayout.vue`                                                      | The app shell renders each once.                                                                                           |
| Select, Select field                           | `SelectField`                                                                | `compact="mobile"` and `hide-label="mobile"` for the header's Theme picker.                                                |
| Page title                                     | `PageTitle`                                                                  | `subtitle`, `actions` slot.                                                                                                |
| Section title                                  | `SectionTitle`                                                               | `alt` diamond, `aside` slot, `eyebrow` + `size="lg"` for a panel heading.                                                  |
| Toggle button                                  | `ToggleGroup`                                                                | One choice from a few, kept in the URL by the page.                                                                        |
| Primary button (Large, Medium, Small)          | `Button` variant `primary` / `secondary` / `raised`, size `lg` / `md` / `sm` | `to` for a link, `as="span"` inside a card that is a link.                                                                 |
| Ghost button                                   | `Button` variant `ghost`                                                     |                                                                                                                            |
| Text link (Outlined, Plain)                    | `Button` variant `outline` / `link`                                          | `pressed` fills an outline toggle.                                                                                         |
| Game-day button                                | `schedule/GameDayButton`                                                     |                                                                                                                            |
| Team button                                    | `TeamButton`                                                                 |                                                                                                                            |
| Category tab                                   | `CategoryTab`                                                                |                                                                                                                            |
| Team badge                                     | `TeamBadge`                                                                  | Sizes `xl`, `md`, `row`, `sm`.                                                                                             |
| Number chip                                    | `NumberChip`                                                                 | `highlight` for the leader.                                                                                                |
| Status tag, Highlight tag                      | `Tag`                                                                        | `size="sm"` is the Highlight tag.                                                                                          |
| Pill                                           | `Pill`                                                                       | Tones `accent`, `accent-2`, `muted` (outlined).                                                                            |
| Mono tag                                       | `MonoTag`                                                                    | `fill` or `outline`.                                                                                                       |
| Rating bar                                     | `StatBar`                                                                    | Plain (0 to 1) or `diverging` (-1 to 1).                                                                                   |
| Game card                                      | `GameCard`                                                                   | Status slot, team rows, then the page's own content and `footer`. Used by `live/GameTile` and `schedule/ScheduleGameCard`. |
| Game-log card                                  | `schedule/TeamSeasonCell`                                                    | Team result and upcoming kinds.                                                                                            |
| Highlight card                                 | `live/HighlightCard`                                                         |                                                                                                                            |
| Matchup chip                                   | `live/MatchupChip`                                                           |                                                                                                                            |
| Leader card, Leader row, Leader mini row       | `league/LeaderCard`, `league/LeaderFeature`                                  | The rows are part of these two components.                                                                                 |
| Glossary card                                  | `GlossaryCard`, `Glossary`                                                   | `Glossary` lays the cards out; `current` and `collapsed`.                                                                  |
| — (panels, cards)                              | `Frame`                                                                      | The cut, 3px frame and hard shadow every card and panel uses.                                                              |
| —                                              | `OutsPips`, `BasesDiamond`, `EmptyState`                                     |                                                                                                                            |

Not built yet: the Team and Player pages' pieces (Stat tile, Rating row,
Ability item, Ability tag, the Player Game-log card). Their pages still use
the legacy components until they are redesigned; build these here when they
are.

The text styles are utilities in `assets/theme/utilities.css`: `label-mono`
is the Mono/label style. The cut and frame helpers (`cut`, `cut-in`,
`cut-sm`, `focus-ring-wrap`, …) are there too; see the figcraft-to-vue
skill's section on cut corners before outlining a cut shape.
