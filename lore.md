# THE DIAMOND ACCORDS — World Lore Bible

> *"In the neon-soaked future year of 2187, the megacorporations no longer go to war. They go to the ballpark."*
> — opening narration, every single broadcast, voiced by Chet Spectrum

---

## 0. How to Use This Document

This is a **behind-the-scenes lore bible**. Players of the game will never read it: the game may
reference the lore, but never explains it (see 0.3). It exists to make our content consistent and
flavorful: ability names, team names, stadiums, random events, narration lines, player names and
nicknames, and new mechanics.

When you're inventing something new, ask:

1. **Which faction would make this?** Every stadium, gadget, ability and weird event should feel like
   it came from *somebody* in this world.
2. **How would that faction explain it with a straight face?** The world takes itself completely
   seriously. A corporation that pipes nacho cheese through the stadium's walls considers it a proud
   piece of civic engineering.
3. **Would it fit in a toy commercial?** If you can imagine an action figure of it, with a
   spring-loaded gimmick and a name with too many hard consonants, you're in the right tone.

### 0.1 The Tone, In One Paragraph

Think 1980s–90s Saturday-morning cartoons: *He-Man*, *G.I. Joe*, *Teenage Mutant Ninja Turtles*,
*Biker Mice from Mars*, *Transformers*, *Voltron*. The villains have lairs, capes and evil laughs.
The heroes have catchphrases and a code of honor. Everybody shouts their own name. Technology is
chrome, neon and glowing tubes, and it beeps. **Nobody ever really dies.** Blimps explode and
everyone parachutes out. Robots get "deactivated" and are back next week. The world is a cyberpunk
dystopia with megacorps that own everything, but it is a *cheerful* dystopia: the oppression mostly
looks like aggressive advertising, terrible loyalty programs and mandatory jingles.

### 0.2 Tone Rules

- **Earnest, never winking.** Characters never admit that anything is silly. A villain named
  "Baron Hydraulix" is feared, not mocked. The joke is ours, not theirs.
- **Big, readable motives.** Every faction wants something you can say in one sentence ("own the
  sky", "make every hot dog a Gulp Dog", "free the internet").
- **Everything is branded.** Products, places and even the weather have slogans and trademark symbols.
- **PG violence only.** Lasers stun, robots get knocked over, buildings get "evacuated just in time."
  Baseball is the war now, so the worst thing that can happen to you is a bad box score.
- **No real-world brands, people or teams.** Invent everything. Riff on archetypes, not on IP.
- **Light on gore, heavy on chrome.** Cybernetics are shiny and clanky, not body horror.

### 0.3 Reference the Lore, Never Explain It

The game may **reference** the lore, but it never **explains** it. Players should feel a big, strange
world behind the broadcast without ever being told how it works.

**Allowed in the game** (narration, UI copy, names, flavor events):

- Corporation and subsidiary names, and their slogans dropped in here and there ("brought to you
  by Gulp Cola", "We Keep the Lights On").
- Running jokes and odd details with no context: "Another day of perfect May weather", "A gorgeous
  night at 72 degrees", "Old Man Gust is blowing out to right."
- Stating how things are, without saying why: the pitcher always bats; the pitcher pitches every
  inning; it never rains.
- Lore terms used as color, if no explanation is attached.

**Never in the game:**

- The reason behind a rule, a quirk or a running joke. Say "Another day of perfect May weather",
  never "...because we banned rain after the Drizzle Incident". Say "The pitcher steps in to hit",
  never "...because of the Iron Arm Clause".
- History, origins and backstory told outright: how a faction came to be, what an event was, why
  the Accords exist.
- A glossary or tooltip that defines a lore term.

If a line would only make sense to someone who has read this document, that's fine: let it be a
little mysterious. If a line *teaches* this document, cut the teaching part.

The data stays behind the scenes too. Lore attributes such as a faction or an origin live in
content definitions only, not in API responses, event payloads or the database. Names already carry
the brand (*OmniDyne Ironclads*), which is reference enough.

---

## 1. The World at a Glance

| | |
|---|---|
| **Year** | 2187 (the Accords' 45th year; seasons are numbered from the Founding Shuffle) |
| **Setting** | **The Sprawl**: a continent-sized megacity of arcologies, neon canyons, sky-highways and sunken old towns |
| **Who's in charge** | Six megacorporations, held in check by the Diamond Accords |
| **How disputes are settled** | **Baseball.** Seriously. By treaty. |
| **Who enforces it** | **C.O.M.M.I.S.S.I.O.N.E.R.**, a neutral AI with a giant floating holographic head |
| **Currency** | The Accord Credit (₳C), nicknamed "chits"; plus endless corporate loyalty points |
| **Weather** | Controlled. No rain since 2141, temperature locked at a pleasant 72°F. **Except the wind**, which nobody can control |
| **Big mystery** | **The Static**: something in the network that sometimes swallows whole ballgames |

---

## 2. History of the Sprawl

### 2.1 The Old World (before ~2090)

Nobody alive remembers the Old World clearly, and the megacorps have rewritten most textbooks so that
each one "invented" civilization. What survives: there were *countries*, *governments* and a sport
called **baseball** that people played "just for fun," a concept modern citizens find suspicious.

Sunken pieces of the Old World still exist under the Sprawl: old brick ballparks, rusted subway
lines and the occasional vending machine that accepts coins. The **Order of the Horsehide** (§5.2)
treats these places as holy ground.

### 2.2 The Consolidation (2090–2130)

Governments outsourced one function after another (roads, police, schools, weather, the moon) until
there was nothing left to outsource. Thousands of companies swallowed each other in a feeding frenzy
historians call **the Great Merger**. Six megacorporations were left standing:

**OmniDyne, Synthexa, NovaCast, Aurelian, Gulp and Helios.**

They divided the Sprawl into **Zones**, issued their own passports (called **Brands**, see §7.2),
and immediately started fighting over the borders.

### 2.3 The Hostile Takeover Wars (2131–2124… er, 2131–2142)

*(History-book typos like that are common. Each corp's version of the dates is different and they
all print them anyway.)*

Eleven years of corporate war: mech battalions, orbital laser billboards, weaponized jingles,
mutant-animal cavalry and the infamous **Drizzle Incident** of 2139, when Aurelian weaponized rain
against Gulp's open-air snack plantations. That ended with every umbrella in the Sprawl recalled and
rain banned forever (§7.6).

Nobody won. Everybody's stock price crashed. The Sprawl was a mess of craters and half-finished
billboards.

### 2.4 The Seventh-Inning Ceasefire (2142)

The most important legend in the world, which is taught to every child and re-enacted every year:

On the Rustline front, OmniDyne Ironclad troopers and Gulp Snack Brigade militia were dug in on
either side of a crater that, by pure coincidence, was the buried infield of an Old World ballpark.
On a quiet night a Gulp private found a baseball in the mud and lobbed it across no-man's-land as a
joke. An OmniDyne corporal hit it back with a rifle-shaped rebar. By morning, both armies were
playing a full game. In the **seventh inning**, both sides stood up and stretched, and neither side
picked their weapons back up.

The score of that game was **7–7**. It was never finished. (The Church of the Infinite Inning, §5.6,
believes it is *still going*.)

### 2.5 The Diamond Accords (2142–2143)

The six CEOs met in a neutral bunker and signed the **Diamond Accords**:

> *All disputes between Signatory Corporations (territory, contracts, water rights, mineral rights,
> broadcast rights, trademark disputes and the custody of sentient mascots) shall be resolved upon
> the diamond, by nine against nine, under the eye of a neutral Arbiter.*

The Accords created the **Accord League** and built **C.O.M.M.I.S.S.I.O.N.E.R.** to run it. Every
corp sponsors teams. Every game is a tiny piece of diplomacy. A pennant can win you a city district.
A walk-off homer once transferred ownership of the moon (it's complicated, see §4.4).

### 2.6 The Superteam Crisis, The Shuffle and the Founding Shuffle (2151–2187)

At first, corps built their teams the obvious way: they engineered, cybered and bribed together
unstoppable super-squads. OmniDyne's 2150 **Ironclad Juggernauts** went 162–0 and annexed four
districts. The other five corps nearly restarted the war.

C.O.M.M.I.S.S.I.O.N.E.R. solved it with **The Shuffle**. Before every season every registered
player in the Sprawl went into the **Great Hopper** (a literal, cathedral-sized lottery drum full of
glowing player capsules) and was assigned to a team **completely at random**. Your corp didn't
choose its players. It got whoever the Hopper spat out, and it was legally obligated to love them.

For thirty-six seasons the Hopper spun before every season. Then, in 2187, the COMMISSIONER ran it
one last time, the **Founding Shuffle**, and sealed the rosters: **"THE NINE ARE BOUND."** Since
then a team keeps its nine. They grow, get strange and hold grudges, season after season.

The Hopper still turns, just less often. It takes back **dynasties**: a team that wins its third
Diamond Scepter goes back into the drum (Article XXIX, §3.4), and nine new capsules come out. The
old nine wait in their glowing capsules, perfectly fine and mildly bored. Whenever the league needs a
new player, the Hopper may send one of them back out instead, to any team, looking exactly as they
did when they left. The Hopper isn't required to send anyone who looks like the player who left.
A team that loses its catcher may get an Aurelian debutante who has never seen a mitt. That's the
Hopper's will.

> **Game connection:** This is why all player generation is fully random, why there are no
> archetypes, and why teams aren't optimized. Since the Founding Shuffle, rosters only change
> through the Hopper: a third crown (M5) and, later, exiles. In-world, any attempt to "optimize" a
> roster is a treaty violation. Corporations *hate* the Hopper and *love* complaining about it on
> air.

### 2.7 Article IX: "The Nine Who Start Are the Nine Who Finish" (2153)

After the **Reliever Arms Race** (corps installed cyborg pitchers in bullpen launch-tubes and fired
them onto the mound mid-at-bat), the Accords were amended:

- A team is **nine players**, one per position. No bench. No bullpen. No substitutes. Whatever
  happens during a game, the nine who took the field at first pitch are the nine on the field at the
  final out. Roster changes happen only **after** the game is over (§3.5).
- **The pitcher pitches every inning of every game, and bats.** This is called the **Iron Arm
  Clause**. Pitchers are revered and slightly pitied.
- There are no managers in the dugout. Managers were banned after the **Dugout Coup of 2152**, when
  OmniDyne's manager signaled a squeeze play that was secretly also a signal for an orbital strike.
  Teams play on instinct, honor and, as fans say, *"vibes."*

> **Game connection:** Explains the fixed 9-player lineup, pitcher batting, no substitutions and no
> manager AI.

### 2.8 The Present Day (2187)

The Accords have held for 45 years, and the season count started again at the Founding Shuffle: the
COMMISSIONER numbers seasons from it, and everything before is the Old Ledger. The corps still scheme constantly, but their schemes now
look like: rigging a hot-dog cannon, hacking a scoreboard, breeding a faster shortstop, buying the
wind (it can't be done; see §7.6) or sending a robot to steal the other team's lucky socks.

The Sprawl is peaceful in the way a cartoon is peaceful: constant chaos, no permanent damage.

---

## 3. The Accord League

### 3.1 How It Works

- **The Accord League** is the only legal professional sport in the Sprawl. Underground leagues
  exist (§5.4), and they are thrilling and illegal.
- Every team is **sponsored** by a megacorp, a subsidiary, a minor signatory (§4.8) or (rarely) a
  licensed independent faction. A team's name usually combines a sponsor and a mascot: the
  *OmniDyne Ironclads*, the *Gulp City Snackhawks*, the *Helios Blackout*.
- Each game has **Stakes** filed with the COMMISSIONER before first pitch: a city block, a patent,
  a snack recipe, the right to put a billboard on a specific cloud. Most stakes are tiny.
- Each season, every team also files one **Grievance** against a division rival (drafted, as often
  as not, by Litigrate). The season series between them decides it. A Grievance names something
  absurd and specific ("the rights to the color teal") and never says why.
- **The week.** Games run Monday to Friday, and all week **THE LEDGER IS SEALED**: the season's
  numbers are kept from everyone. Friday's close locks the standings. On Saturday comes **the
  Audit**, when the COMMISSIONER opens the ledger, publishes every number, hands
  out awards nobody asked for, rules on the Grievances and names three candidate changes for every
  team. On Sunday comes **the Reveal**: every team receives one change at once, winning plaintiffs
  collect their **Settlements**, and gear changes hands. **"THE ACCORDS ARE OBSERVED."** On Monday,
  the next season begins.
- The **Accord Series** is the regular season itself; nobody remembers when it last had extra
  games. The best record at Friday's close wins the **Diamond Scepter**, a glowing trophy that
  grants a seat at the head of the Accord Table for a year, a **crown** on the team's banner, and
  the right to choose the official color of next season's sky. The runner-up gets a **grudge**; the
  last-place team gets nothing to lose.

### 3.2 C.O.M.M.I.S.S.I.O.N.E.R.

**Central Oversight Machine for Managing Inter-corporate Sporting Settlements, Infractions,
Obligations, Neutrality, Enforcement & Rulings.**

- Appears as a **giant floating holographic head**, bald and serene, that booms in a voice like
  an elevator falling slowly through a cathedral. Speaks only in formal, slightly too literal language.
- Utterly, maddeningly neutral. It cannot be bribed, flattered or hacked (people have tried; the
  Null Pointers once managed to make it sneeze).
- Runs the Great Hopper, the schedule and the umpires.
- Catchphrase: **"THE ACCORDS ARE OBSERVED."** (Said after every ruling. Fans chant it back.)
- Secretly maybe a little bit lonely. Has been seen humming the seventh-inning stretch song to itself.

### 3.3 The Arbiter Corps (Umpires)

The umpires are the **UMP-9 Arbiter Units**: tall chrome robots with striped chest panels, a single
red visor-eye and a strike-zone laser grid they project in front of the plate.

- They are the only fully neutral armed force in the Sprawl. A UMP-9 can freeze a mech in place with
  a single "YOU'RE OUT."
- Unofficially, each UMP-9 develops a personality over the years. Fans know them by nickname:
  **Old Reliable**, **Wide-Zone Wendell**, **Unit 404** (often can't be found), **Judge Static**.
- Arguing with an Arbiter is legal but futile. Kicking dirt on one is punishable by exile to the
  Gulp Corporation's call-center moon.

### 3.4 Article Highlights (useful for rules flavor)

| Article | Name | Summary |
|---|---|---|
| I | The Diamond Is Sovereign | Nothing on the field can be claimed by any corp during play. |
| III | The Hopper Is Final | Whatever the Hopper gives you (at the Founding Shuffle, after a third crown, or in a Draw) cannot be appealed, traded, refused or "accidentally misplaced." When a roster spot opens, the Hopper fills it before the next first pitch. The Hopper may send back any capsule it holds. |
| VI | No Weapons on the Field | Bats are not weapons. Arms are not weapons, even the cannon ones. Especially the cannon ones. |
| IX | Nine Who Start | No subs, no bullpen, no managers. Pitcher bats. |
| XII | The Play Goes On | Games are never stopped for weather. (Rain is banned anyway.) |
| XIV | The Static Clause | A game swallowed by the Static is recorded as **failed**, its cause published publicly, and it may be replayed from the first pitch by order of the COMMISSIONER. |
| XX | Mascot Rights | Sentient mascots may not be traded, deactivated or used as collateral. |
| XXIII | Fair Snacks | Visiting teams must be offered the same nachos as the home team. (Hotly disputed.) |
| XXIX | The Third Crown | A team that wins its third Diamond Scepter is returned to the Hopper at the next Reveal: its nine go back into the drum and nine new capsules come out. The titles stay on the banner; the crowns do not. Slogan: *"Three Crowns, Back to the Drum."* |

> **Game connection:** Article XII and XIV map to the "no rain, every game finishes, broken games
> are `failed` and replayable" design. Article XXIX maps to the Hopper reset (M5): in-game, only its
> name and slogan are ever used.

### 3.5 Leaving the Roster (and Coming Back)

Nobody dies in the Accord League. Players are never removed mid-game (Article IX). But once the
final out is recorded, a player can be **sent away** for any number of reasons the COMMISSIONER,
the corps or plain bad luck might come up with. The exact triggers are deliberately open. What
matters for flavor is *where they go*, and every destination is bizarre, bureaucratic and
completely non-lethal.

**Common destinations:**

| Destination | Run by | What happens there |
|---|---|---|
| **The Gulp Lunar Call Center** | Gulp | The classic. Answering complaints about Breakfast Soup on the moon, in a headset, forever (or until recalled). The most feared fate in the Sprawl. |
| **Synthexa "Wellness Retreat"** | Synthexa | A spa that is also a study. Players come back relaxed, with one unexplained new feature (a tail, glowing freckles). |
| **OmniDyne Recalibration Bay** | OmniDyne | Disassembled, polished and reassembled "to factory spec." Players emerge confused and very shiny. |
| **NovaCast Reality Show Exile** | NovaCast | Stranded on *Island of the Benched*, a game show where ex-players compete in humiliating challenges for a chance to return. |
| **The Aurelian Etiquette Academy** | Aurelian | Sent to learn manners in a cloud-top finishing school. Must pass a fork-identification exam to leave. |
| **Helios Night Shift** | Helios | Reassigned to read meters in the Undercity with a flashlight. |
| **A Vow of Silence** | Order of the Horsehide | Players who leave voluntarily may retreat to the Cathedral to "find their swing" among the monks. |
| **Lost in the Hopper** | the COMMISSIONER | The player's capsule goes back in the drum. They wait in a glowing capsule, perfectly fine and mildly bored, until it's drawn again. |
| **Underleague** | Runoffs | Some players just walk off into the storm drains and start playing ball for Mama Brisket. |

**Coming back.** Nothing in the Sprawl is permanent, so exile isn't either. A sent-away player
might later be recalled, re-enter the Hopper and land on a completely different team, or win their
way back through a NovaCast challenge. A returning player is big news: Chet Spectrum calls it
"**The Comeback Capsule**," and fans of the old team may be thrilled or furious.

**In-world rule of thumb:** a departure is always followed by a Draw from the Hopper (§2.6). The roster
is back to nine before the next first pitch, and Article III means the new arrival can't be
refused.

> **Game connection:** Players may be removed **only after a game ends** and replaced by a newly
> generated random player before the team's next game. Removal triggers and the return of removed
> players are undecided mechanics. Use the destinations above as flavor for whatever triggers we
> add later. M5 (the persistent league) sends nobody away: the only roster change is a Hopper reset
> after a third crown, and Hopper returns come through the Hopper Draw. Sent Away events, recalls and
> the Comeback Capsule are a later milestone.

### 3.6 The Lost & Found

Gear doesn't belong to a team; it belongs to whoever is holding it. A bat left behind by a Hoppered
player, or pushed out of a full kit bag, goes to the COMMISSIONER's Lost & Found, a warehouse under
the Accord Table where things wait, labelled and serialized, to be claimed. Nobody knows who sorts
it.

---

## 4. The Six Megacorporations

Each megacorp section includes: identity, leadership, goals, how they treat ordinary people,
subsidiaries, relationships, ballpark style and **mechanic inspiration**.

### 4.1 OMNIDYNE Heavy Industries — *"Tomorrow, Bolted Down."*

**Colors:** gunmetal grey, warning-light red. **Symbol:** a clenched robotic fist over a gear.
**Archetype:** the big obvious villain faction (Cobra / Decepticons / the Horde).

**What they do:** cybernetics, robotics, mechs, prosthetics, heavy construction and, officially
"historically," weapons. If it has hydraulics, OmniDyne made it.

**Leadership:**
- **Chairman Magnus Kragg**: seven feet tall, mostly chrome, with one organic eye that he keeps
  "for sentimental reasons." Loud, theatrical and hates losing, which he does often. Monologues
  from a throne-shaped office chair on top of the **Kragg Spire**. Catchphrase: *"CRUSH THEM...
  WITHIN THE RULES OF FAIR PLAY!"* (The Accords make him add the second half. He hates it.)
- **Baron Hydraulix**: Kragg's right-hand man; his entire lower body is a pair of pistons. Schemes
  constantly, fails constantly, always blames a subordinate.
- **Sergeant Rivet**: commander of Ironclad Security. Gruff and honorable. Secretly a huge fan of
  the Order of the Horsehide's old-fashioned baseball.

**Goals and motivations:**
- **Public:** "Improve humanity, one upgrade at a time." Every citizen should have at least one
  OmniDyne limb.
- **Real:** Win back the dominance it had before the Shuffle. Kragg believes the Superteam Era was
  OmniDyne's golden age and that the Shuffle is a conspiracy against excellence.
- **Secret project:** **Project GRAND SLAM**: build a player so heavily augmented that even a random
  Shuffle can't stop it from dominating. Prototypes keep escaping and joining the Underleague.

**How ordinary people experience OmniDyne:**
- They build the elevators, trains and sky-bridges. They work, mostly, and very loudly.
- Ironclad Security patrols OmniDyne zones. They're strict but predictable, and they really care about
  paperwork.
- Cyber-limbs are leased, not sold. Miss a payment and your arm politely "requests return to sender."
  Everyone knows someone with a repo'd hand.
- OmniDyne workers are fiercely proud: hard hats, lunch pails, shift whistles and team chants.

**Subsidiaries:**
- **Ironclad Security**: corporate police and stadium security. Riot shields shaped like home plates.
- **Kragg Prosthetics**: the limb-leasing division. Cheerful ads ("Need a hand? We've got two!").
  Quietly courting Synthexa about "hybrid organic upgrades," which Kragg would consider treason.
- **Forge-Tek Construction**: builds stadiums for every corp, which gives OmniDyne a sneaky
  backdoor into everyone's ballpark (trapdoors, extra levers, a suspicious "Kragg Room" in each).
- **OmniDyne Junior Cadets**: a youth program that's half scouts, half military academy.
  Produces many disciplined, grumpy infielders.

**Relationships:**
- **Enemies:** Synthexa (metal vs. meat: the oldest rivalry in the Sprawl), the Byte Knights
  (they keep freeing repo'd limbs).
- **Rival-partners:** Helios. OmniDyne needs Helios power; Helios needs OmniDyne generators. They
  bicker like a married couple.
- **Uneasy trade:** Gulp. OmniDyne builds Gulp's factories, and Gulp feeds OmniDyne's workers. Both
  remember the Rustline front.
- **Contempt:** Aurelian, whom Kragg calls "the cloud people" and considers soft.
- **Uses:** The Chrome Mongrels, who do deniable dirty work for Baron Hydraulix and are always
  betraying him.

**Ballpark style:** industrial, loud, smoky. Furnaces in the outfield, chain-link everything, steel
bleachers that ring when the crowd stomps. See *The Foundry* (§9).

**Mechanic inspiration:**
- **Abilities:** *Cannon Arm* (actual cannon), *Hydraulic Swing*, *Reinforced Chassis* (fatigue
  resistance; a great reskin for *Workhorse*), *Overclocked* (huge boost that later causes a
  slump), *Magnetic Mitt*, *Repo Notice* (negative: a random stat drops mid-game when a payment
  bounces).
- **Random events:** a Forge-Tek trapdoor opens in foul territory; Baron Hydraulix's spy drone
  gets swatted by a foul ball; the shift whistle blows and the whole crowd stands up.
- **Team names:** Ironclads, Juggernauts, Piston Pounders, Rivet City Riveters, Smelters, Steel
  Fists, Hammerheads, Gearbreakers.

---

### 4.2 SYNTHEXA BioLabs — *"Life, Improved™."*

**Colors:** toxic lime green, lab-coat white, a little purple. **Symbol:** a DNA helix that
forms a smiling face.
**Archetype:** the mad-science faction (Krang, Shredder's mutagen, Dr. Claw's labs), mixed with an
eerily upbeat wellness brand.

**What they do:** genetics, biotech, medicine, food engineering and **mutant animals**. They invented
upright-walking, talking animal-humans ("Splicers") as a labor force, which turned out to be the
best and worst decision in corporate history.

**Leadership:**
- **Dr. Mirabel Splice**: Chief Scientific Officer and CEO. Big hair, bigger goggles, an
  unsettling laugh. Genuinely believes she is making the world better and is usually half right.
  Constantly mutating herself "a little, as a treat." Every season she has a new minor feature (gills,
  a prehensile tail, a third eyebrow).
- **Professor Gnash**: her lieutenant, a gene-spliced crocodile-man with a monocle. Fussy and
  pompous, with a huge collection of rare bat woods.
- **Nurse Vexa**: runs the Synthexa clinics. Sweet voice, terrifying syringes.

**Goals and motivations:**
- **Public:** "End sickness. End hunger. End boring." Healthier, stronger, more *interesting*
  citizens.
- **Real:** Prove that organic life (enhanced organic life) beats machines. Synthexa wants to make
  cybernetics obsolete and break OmniDyne for good.
- **Secret project:** **The Perfect Nine**: grow a genetically ideal baseball player from scratch.
  Every attempt so far is great at exactly one thing and hilariously bad at everything else.

**How ordinary people experience Synthexa:**
- Synthexa runs most clinics. Treatment is fast, free and comes with mandatory "optional" side
  effects (glowing freckles, an extra toe, night vision for a week).
- Its food line (VitaPaste, Grow-Gurt) is cheap and nourishing, in flavors like "Green" and
  "Also Green."
- **Splicers** (animal-human mutants) are everywhere: ratfolk mechanics, rhino-men movers, bat-women
  night watchers, gorilla-men construction crews. They are legally "Synthexa Licensed Organisms" but
  increasingly demand full citizenship. This is one of the biggest social tensions in the Sprawl.

**Subsidiaries:**
- **Splicer Kennels Inc.**: breeds and licenses Splicers. Its mascot is a winking cartoon
  bulldog in a lab coat. Hated by the Runoffs (§5.4).
- **VitaOoze Nutritionals**: the food arm. Direct rival of Gulp. Its ads say Gulp food is "fun but
  fatal"; Gulp's ads say VitaOoze is "alive and *watching you*." Both are partly true.
- **Nurse Vexa's Wellness Clinics**: free healthcare in exchange for "occasional study
  participation."
- **The Greenhouse Project**: botanical labs that grow living stadiums, carnivorous ivy and
  bats grown (not carved) from trees.

**Relationships:**
- **Enemies:** OmniDyne (metal vs. meat), Gulp (food war), the Runoffs (escaped Splicers who see
  Synthexa as their former jailer).
- **Allies:** NovaCast. Synthexa supplies "photogenic" mutants for reality shows; NovaCast gives
  Synthexa glowing press.
- **Secret dealings:** Kragg Prosthetics (behind OmniDyne's back) and the Phreak Show (Synthexa buys
  stolen OmniDyne schematics).
- **Wary respect:** Aurelian, whose rich clientele pay for Synthexa's luxury "beauty mutations."

**Ballpark style:** living architecture. Grass that rolls out its own tarp, vine-covered walls, a
bio-dome, outfielders occasionally interrupted by a curious mutant goose. See *The Greenhouse*.

**Mechanic inspiration:**
- **Abilities:** *Clutch Gene* (a literal gene), *Night Owl* (spliced nocturnal eyes, boosted in
  late innings), *Regeneration* (fatigue recovery), *Gecko Grip* (fewer errors), *Mutation Flare*
  (random stat swaps mid-game), *Allergic Reaction* (negative), *Feral Instincts* (better
  baserunning reads), *Third Eye* (plate discipline).
- **Random events:** a mutant animal escapes onto the field; the outfield ivy grabs a fly ball;
  the dome's pollen count spikes and the whole stadium sneezes in unison.
- **Team names:** Splicers, Mutagens, Helix, Greenhouse Gators, Petri Dishes, Hybrids, Chimeras,
  Lab Rats (worn proudly).

---

### 4.3 NOVACAST Media Conglomerate — *"Stay Tuned. Forever."*

**Colors:** electric magenta and cyan, static-snow white. **Symbol:** a TV screen with a winking
star.
**Archetype:** the showbiz faction: game shows, loud hosts, holograms and the fourth wall about to crack.

**What they do:** all entertainment and news in the Sprawl. NovaCast owns the broadcast rights to
every Accord League game through **SSN, the Spectacle Sports Network**. That makes it the most
quietly powerful corp of all: **it controls how every game is remembered.**

**Leadership:**
- **Chet Spectrum**: CEO and the voice of every broadcast. Perfect hair, perfect teeth and
  possibly not real: nobody has ever seen him outside a screen. Many believe Chet is an AI, a
  hologram, a committee or several clones. Chet laughs off the question with a wink and a
  sponsor read. Catchphrase: *"Don't touch that dial!"* (Nobody has had a dial for a hundred years.)
- **Vivica Volume**: Head of Programming. Speaks only in pitches ("Picture this…"). Has a
  hologram assistant who is a slightly better version of herself.
- **The Ratings**: a mysterious board of executives who appear as numbers on a black screen.
  When the numbers go down, people get fired. Into space.

**Goals and motivations:**
- **Public:** "Bring the Sprawl together through the magic of entertainment!"
- **Real:** Ratings. More drama, more upsets, more storylines. NovaCast doesn't care who wins, only
  that it's exciting. **This makes NovaCast the only corp that secretly loves chaos on the field.**
- **Secret project:** **Project LIVE FEED**: put a NovaCast camera behind every citizen's eyes.
  Currently in "optional beta."

**How ordinary people experience NovaCast:**
- Ads are everywhere: on clouds, on pigeons, inside dreams (premium ad-free sleep costs extra).
- Every citizen has a NovaCast **Feed**, a personal channel that broadcasts your life to a
  tiny audience of mostly bots.
- Getting famous is the Sprawl's big dream. Ballplayers are the biggest stars, and everyone
  wants to be on the Kiss Cam, the Dance Cam or the cursed **Doom Cam**.

**Subsidiaries:**
- **SSN, the Spectacle Sports Network**: official Accord League broadcaster. Its booth announcers
  are the "voice" of our play-by-play (see §10).
- **Holo-Hype Advertising**: ads on everything. Accused of "accidentally" projecting
  ads into the strike zone.
- **Channel Zero**: news. Reports the truth exactly when it gets better ratings than lies.
- **JumboTron Dynamics**: makes every stadium screen in the Sprawl, which makes them the
  favorite target of every hacker group.

**Relationships:**
- **Partners with everyone, loyal to no one.** Every corp needs NovaCast to look good.
- **Allies:** Synthexa (mutant reality TV), Gulp (sponsorship money).
- **Frenemies:** the Null Pointers. They hijack NovaCast feeds constantly, and NovaCast secretly
  loves it because hijacks get huge ratings. Some suspect NovaCast pays them.
- **Enemy:** the Byte Knights, who publish NovaCast's internal ratings memos ("Make the Shortstop
  Cry Arc, Season 61").
- **Cautious:** Aurelian, who look down on NovaCast as vulgar but pay huge sums to appear on its
  society shows.

**Ballpark style:** a TV studio with a field in it. Rotating stands, confetti cannons, a live
studio audience and **hover-cams** that sometimes get hit by line drives. See *Spectacle Stadium*.

**Mechanic inspiration:**
- **Abilities:** *Showboat* (better with runners on), *Camera-Ready* (performs better on
  marquee games), *Crowd Favorite*, *Stage Fright* (negative), *Highlight Reel* (boost after
  a big play), *Plot Armor*, *Sponsor Read* (a rally after a weird interruption).
- **Random events:** "We'll be right back!": a commercial break freezes everyone mid-pitch; a
  hover-cam collision; the Kiss Cam catches two rival CEOs; Chet Spectrum appears on the field as a
  hologram to hand out a trophy nobody asked for.
- **Team names:** Spectacles, Primetimers, Ratings, Broadcasters, Highlights, Static Kings,
  Channel Surfers, Reruns.

---

### 4.4 AURELIAN Sky Consortium — *"Above It All."*

**Colors:** white, gold and pale sky-blue. **Symbol:** a golden wing over a cloud.
**Archetype:** haughty space nobility (the snobby aliens of every cartoon, a royal court in orbit).

**What they do:** aerospace, orbital habitats, finance and, crucially, **weather control**. Aurelian
owns the sky, legally. You need an Aurelian permit to fly a kite.

**Leadership:**
- **Duchess Celestine Aurel**: CEO, "Duchess" by her own decree. Floats everywhere on a hover-
  chaise. Speaks in a slow, bored drawl and has never touched the ground. Considers baseball
  "terribly sweaty" but is fiercely competitive.
- **Lord Cirrus Vane**: Minister of Climate. Runs Skyward Climate Control. Obsessed with taming
  the wind and losing to it every single time. His ongoing feud with the wind is the closest thing
  Aurelian has to a running joke, though they don't know that.
- **Captain Stratos**: commander of the Sky Guard, a dashing jetpack-wearing hero type who is
  constantly almost defecting to the good guys.

**Goals and motivations:**
- **Public:** "Elevate humanity." Literally: Aurelian wants everyone to aspire to move up
  (into its sky-towers, at a premium).
- **Real:** Absolute control of the environment. Aurelian ended rain and heat. Now it wants **the
  wind**, the one thing it can't own. Controlling the wind would let it rule the ballpark: every
  fly ball would be a home run for Aurelian or an out against it.
- **Secret project:** **The Windbreaker Initiative**: an array of giant orbital fans. Each test has
  ended in disaster: the 2176 test blew the Gulp Blimp into the moon.

**The Moon:** Aurelian won the moon from OmniDyne in the 2160 Accord Series on a walk-off homer.
OmniDyne disputes the call to this day ("the ball was SLIGHTLY FOUL!"). The moon now hosts
Aurelian's luxury resorts and, by a separate deal, Gulp's call center.

**How ordinary people experience Aurelian:**
- The weather is perfect: 72°F, partly sunny, every day, forever. People call it **Perpetual May**.
  Older folks grumble that they miss "real" weather.
- The sky has ads on it (rented out to NovaCast). Sunset is sponsored.
- Aurelian banks hold most people's chits. Interest rates go up when the Duchess is in a bad mood.
- Sky-towers are glamorous and unreachable. Ordinary people see Aurelians only as distant hover-
  yachts or on society TV.

**Subsidiaries:**
- **Skyward Climate Control**: runs the weather satellites. Maintains the rain ban and the 72°F
  thermostat. Publishes a "forecast" that is just a schedule.
- **Aurelian Trust & Orbital Bank**: finance; issues the ₳C on behalf of the Accords.
- **Orbital Estates**: luxury space and cloud-top real estate.
- **Sky Guard**: Aurelian's jetpack-equipped security force; elegant uniforms, terrible at
  crowd control.

**Relationships:**
- **Enemies:** the wind (seriously; Aurelian considers it an adversary), Gulp (the Drizzle
  Incident is still raw), the Chrome Mongrels (who steal sky-yachts).
- **Allies of convenience:** Synthexa (luxury mutations), Helios (sky-towers need a lot of power).
- **Disdain:** OmniDyne (crude), NovaCast (vulgar, but necessary).
- **Fear:** the Static. Aurelian's satellites are the most vulnerable to it, and it once froze
  the weather for an hour (it snowed exactly one snowflake, and it was declared a national
  emergency).

**Ballpark style:** elegant, high altitude and windy. *Cloudtop Park* floats on an anti-grav
platform. Fly balls that leave the stadium fall for a long, long time.

**Mechanic inspiration:**
- **Abilities:** *Windreader* (shrugs off wind penalties), *Moonshot* (an Aurelian specialty),
  *High Altitude* (power boost), *Aristocrat* (worse when trailing), *Trust Fund* (a slow start
  that becomes a strong finish), *Jet Stream* (speed), *Vertigo* (negative, on high stadiums).
- **Wind lore:** see §7.6. Wind is the one weather effect on play because Aurelian has removed
  everything else, and nobody can tame the wind.
- **Random events:** Lord Cirrus's latest wind experiment backfires; a hover-yacht parks in the
  outfield; a single sanctioned snowflake drifts across the field and the crowd gasps.
- **Team names:** Skyward, Zephyrs (ironic), Stratos, Cloudkings, Gold Wings, Ascendants, High
  Society, Jet Set.

---

### 4.5 GULP Corporation — *"Gulp It Down!"*

**Colors:** ketchup red, mustard yellow, cola brown. **Symbol:** a grinning mouth with a soda straw.
**Archetype:** the cheerful everyman faction, a fast-food mascot running a nation.

**What they do:** food, beverages, retail, logistics. Every grocery store (**MegaMart**), every
vending machine, every hot dog, every stadium concession. Gulp feeds the Sprawl, and it is the
most *beloved* megacorp, despite (or because of) its food being a little bit radioactive.

**Leadership:**
- **Big Lou Gulpman**: Founder-CEO. Enormous, jolly, wears a chef's hat over a crown. May be
  the original Gulp mascot who stepped out of a billboard. He's genuinely warm and generous, and also
  ruthless in business. His laugh ("HAWR HAWR HAWR!") is a registered trademark.
- **Little Lou**: his son and heir, a well-meaning disaster who keeps launching products like
  "Breakfast Soup."
- **Mustard Marge**: Chief of Logistics. Runs the Gulp Express drone fleet like a battleship
  admiral. Terrifying and tiny.
- **Gulpy**: the sentient mascot. A seven-foot cola cup with arms. Legally a person (Article XX).
  Doesn't speak, only makes slurping noises, and is the most popular figure in the Sprawl.

**Goals and motivations:**
- **Public:** "Nobody in the Sprawl goes hungry!" They mean it.
- **Real:** Make every human being 100% Gulp-fed, every meal, forever. Total market share.
- **Secret project:** **The Infinite Snack**: a self-replicating nacho. It was briefly achieved in
  2180 and a district had to be evacuated (the **Nacho Flood**).

**How ordinary people experience Gulp:**
- Constant, affectionately. Gulp is the corner store, the lunch counter, the soda in your hand.
- **Gulp Rewards**: the most popular loyalty program in history. Many people buy rent, schools and
  furniture with Gulp Points. Levels: Snack, Meal, Feast and the mythical **Buffet Tier**.
- Gulp Express drones deliver anything anywhere in 9 minutes or it's free (it is never free; drones
  will crash through a window before missing the deadline).
- Gulp employees ("Crew Members") wear paper hats with pride and sing the Gulp anthem at shift
  change.

**Subsidiaries:**
- **Gulp Cola**: flagship beverage, in flavors Original, Midnight, Volcanic and Clear (nobody
  knows what Clear tastes like).
- **Nacho Nation**: snack foods. Operates the cheese pipelines that run under the Sprawl.
- **MegaMart Unlimited**: retail, from groceries to cyberdecks to "lightly used" mechs.
- **Gulp Express**: drone logistics. Its drones constantly drift into stadium airspace.
- **The Gulp Lunar Call Center**: on the moon. Where bad employees and dirt-kicking players go.

**Relationships:**
- **Enemies:** Synthexa / VitaOoze (the Food War), Aurelian (Drizzle Incident grudge).
- **Allies:** NovaCast (Gulp is its biggest advertiser), the Bleacher Battalions (fans love
  free nachos).
- **Trade partners:** OmniDyne (factories for food), Helios (huge power bills for cheese pipelines).
- **Soft spot:** the Underleague. Big Lou secretly sends free food to the sewer leagues and denies
  it.

**Ballpark style:** a theme park. Giant inflatable food, a cheese fountain beyond center field,
hot-dog cannons, mascot races in the fourth inning. See *The Snack Bowl*.

**Mechanic inspiration:**
- **Abilities:** *Sugar Rush* (early-game boost and late crash), *Comfort Food* (stamina),
  *Ballpark Frank* (home-park bonus), *Second Helping* (extra-base hits), *Food Coma* (negative,
  after the 7th), *Rewards Member* (small stacking bonus each inning), *Spicy* (Grudge Holder-like).
- **Random events:** the hot-dog cannon misfires onto the field; a Gulp Express drone tries to
  deliver a pizza to the shortstop; Gulpy runs the bases between innings; the cheese fountain
  overflows.
- **Team names:** Snackhawks, Nacho Kings, Colas, Franks, Big Gulps, Meatballs, Crew, Combo Meals.

---

### 4.6 HELIOS Power & Light — *"We Keep the Lights On."*

**Colors:** sodium orange, electric yellow, midnight navy. **Symbol:** a lightning bolt inside a
sun.
**Archetype:** the cold, bureaucratic power faction. Imagine an electric company that is also a
mysterious cult of the grid.

**What they do:** energy. Every reactor, power line and neon sign. **Every stadium light.** Night
baseball is Helios's gift to the world, and it never lets anyone forget it.

**Leadership:**
- **The Overseer**: Helios's CEO. Appears only as a voice from a giant glowing reactor core
  called **the Heart**. Speaks in calm, deep tones and measures everything in kilowatt-hours.
- **Director Voltaine Ampère**: the public face. Wears a suit with glowing circuit lines, charges
  her phone by holding it. Ice-cold and efficient. She keeps an exact ledger of every favor Helios
  is owed.
- **Brownout**: a disgraced Helios engineer, now a supervillain who causes blackouts. Helios
  denies he ever worked there. (He has an employee badge he waves on TV.)

**Goals and motivations:**
- **Public:** "Power for all, all the time." Reliable, invisible, essential.
- **Real:** **Indispensability.** Helios wants every other corp to depend on it so completely that
  it can never lose. It doesn't need to win games; it just needs everyone to know it *could* turn
  off their lights.
- **Secret project:** **Eternal Noon**: make the Sprawl permanently lit so that night is
  abolished. Opposed by everyone who likes night games (everyone).

**How ordinary people experience Helios:**
- Power is cheap and constant until a **Brownout** hits. Then the whole district goes dark, and
  neighbors gather in the street and tell stories by glow-stick light. People secretly love
  brownouts.
- The **Neon Signage Authority** (a Helios subsidiary) assigns everyone's neon. Neon color says
  your district, income and loyalty. Changing your neon without a permit is a misdemeanor.
- **Gridwatch Linemen** walk the power lines in insulated suits. They're working-class heroes, the
  Helios people everybody actually likes.

**Subsidiaries:**
- **Neon Signage Authority (NSA)**: all signage, all glow. Extremely touchy about fonts.
- **Gridwatch**: line maintenance and "grid security." Basically power-line cowboys.
- **Helios Stadium Lighting**: the lights at every ballpark, and the true power behind night
  games. Helios has threatened to "check the wiring" mid-game during contract disputes.
- **Solaris Reactor Authority**: runs the Heart and the district reactors.

**Relationships:**
- **Rival-partners:** OmniDyne (bickering couple).
- **Essential to everyone:** every corp pays Helios. Helios is neutral the way a landlord is
  neutral.
- **Enemies:** Brownout (its own fault), the Null Pointers (who keep spelling rude words with
  neon), the Static (which Helios believes is a power anomaly).
- **Ally:** the Church of the Infinite Inning, which considers stadium lights sacred. Helios
  subsidizes the church in exchange for good PR.

**Ballpark style:** **night only.** *The Reactor* has no daytime schedule; its lights are visible
from orbit. Glowing foul lines, a pulsing outfield wall and a giant electric-blue scoreboard.

**Mechanic inspiration:**
- **Abilities:** *Night Owl* (Helios-sponsored, and a Synthexa gene); *Live Wire* (speed),
  *Surge* (random huge boost), *Short Circuit* (negative), *Grounded* (immune to negative
  events), *High Voltage* (velocity), *Power Saver* (stamina), *Floodlight* (better defense at
  night).
- **Random events:** a stadium-wide brownout (the flavor event "power outage"); Brownout himself
  appears on the Jumbotron to laugh menacingly; the Neon Signage Authority issues a font citation
  to the scoreboard.
- **Team names:** Blackout, Surge, Voltage, Neon Knights, Linemen, Live Wires, Generators, Static
  Shock.

---

### 4.7 Megacorp Relationship Matrix

Legend: **A** ally, **E** enemy, **T** trade partner, **R** rival-partner, **F** frenemy, **D** disdain,
**~** neutral.

| | OmniDyne | Synthexa | NovaCast | Aurelian | Gulp | Helios |
|---|---|---|---|---|---|---|
| **OmniDyne** | — | E | T | D | T | R |
| **Synthexa** | E | — | A | T | E | ~ |
| **NovaCast** | T | A | — | F | A | T |
| **Aurelian** | D | T | F | — | E | A |
| **Gulp** | T | E | A | E | — | T |
| **Helios** | R | ~ | T | A | T | — |

---

### 4.8 The Minor Signatories

Not every corp is a megacorp. The **minor signatories** are smaller licensed corps that signed the
Accords late, pay their dues on time and sponsor exactly one team each. The megacorps treat them like
younger cousins at a wedding: tolerated, seated near the kitchen, expected to bring a gift.

- **GLAMWAVE** — *"Be Seen. Always."* Hot pink, sequin silver, velvet night. The fashion house that
  dresses the Skyline. Every outfit has a tracking sequin, "so you're never lost in a crowd." Licenses
  its runway shows to NovaCast and sneers at Synthexa's living fabrics. **The Runway** is a long,
  narrow, open-air park whose outfield is a catwalk; rumor says no foul ball has ever been allowed to
  touch the carpet. Team: the **Glamwave Sequins**.
- **PINGPOINT** — *"Always Connected. Mostly."* Signal green, dial-tone blue, hold-music grey. Runs
  the Sprawl's phone towers and its customer service, which is routed to the Gulp Lunar Call Center.
  The word "Mostly" is trademarked. **The Uplink** sits on top of a transmission tower, open to every
  wind; the scoreboard is said to show the score from three seconds ago. Team: the **PingPoint Lag
  Spikes**.
- **SAFE-T MUTUAL** — *"You're Covered. Terms Apply."* Policy blue, deductible beige, fine-print
  grey. Insures mechs, blimps and Static outages. The policy is nine hundred pages long, and page
  nine hundred is blank "for your protection." The only company in the Sprawl that profits when
  OmniDyne loses. **Premium Park** has a padded outfield wall and a claims desk behind home plate;
  the foul poles are insured for more than the players. Team: the **Safe-T Mutual Actuaries**.
- **ARCADIA** — *"Insert Coin."* Cabinet purple, joystick red, pixel yellow. Arcades and toys: every
  Sprawl kid's first loyalty card. Batteries sold separately; batteries also by subscription.
  **The Arcade** is half indoors, with a giant claw machine over center field. The claw has never won
  anything. Team: the **Arcadia High Scores**.
- **DREAMDECK** — *"Rest Is a Subscription."* Lavender, midnight blue, nightlight amber. Rents sleep
  pods by the minute in the Neon Canyons. Dreams come with ads, licensed from NovaCast; Helios
  powers the pods and bills for the snoring. **The Pillow** is a dome with a soft ceiling and a
  lullaby organ; nobody has ever finished the seventh-inning stretch awake. Team: the **Dreamdeck
  Snoozers**.
- **LITIGRATE** — *"Sue Responsibly."* Legal-pad yellow, mahogany, ink navy. The firm that files most
  of the Sprawl's grievances, billed by the second. The COMMISSIONER is the only client it has never
  invoiced, and it is a little afraid to ask. **The Courthouse** is a ballpark in a courthouse
  rotunda, the jury box is the bleachers, and every called third strike may be appealed. None has
  ever succeeded. Team: the **Litigrate Gavels**.
- **MAGLEV TRANSIT** — *"Mind the Gap."* Line orange, platform grey, tunnel black. Runs the trains
  between the Sprawl's layers and is never late, by its own clocks. Aurelian owns the top stops and
  charges a view tax. **Terminal Park** is a ballpark inside a station concourse; a train passes
  behind the outfield every four minutes, and a home run once rode the 9 line down to the Undercity
  and came back with a ticket. Team: the **Maglev Commuters**.
- **DEEPCORE** — *"Dig Deeper."* Ore brown, headlamp yellow, slate. Mines the Undercity for Old World
  copper and sells it to OmniDyne by the ton. Has an ongoing tunnel dispute with the Runoffs that both
  sides enjoy. **The Quarry** is a ballpark at the bottom of an open pit, sheltered from the wind by
  its own walls; the warning track is still being mined. Team: the **Deepcore Drillers**.
- **SANITRON** — *"We'll Take It From Here."* Hazard green, bin grey, warning orange. Waste robots
  that collect everything the Skyline drops. The robots never forget what they collect, and nobody
  asks what happens to it. **The Compactor** is a sheltered park ringed by humming machines; the
  lost-and-found desk is the size of a hangar. Team: the **Sanitron Scrubbers**.
- **PETRONIX** — *"Love, Uploaded."* Bubblegum pink, chrome, LED blue. Robot pets on monthly affection
  plans. When a plan lapses, the pet keeps waiting by the door. Synthexa calls them "toys"; Petronix
  calls Synthexa's pets "beta." **The Kennel** is an open park where a robot dog fetches every foul
  ball. They're not allowed to fetch home runs, and they're upset about it. Team: the **Petronix
  Robo-Hounds**.

---

## 5. The Independent Factions

Not everyone in the Sprawl has a Brand. These are the hackers, gangs, monks and misfits.

### 5.1 The BYTE KNIGHTS — *"Honor in the Code."*

**Type:** heroic hacker order. **Colors:** chrome blue and silver, armor made from old
keyboards. **Symbol:** a sword crossed with an ethernet cable.

The heroes of the Sprawl, essentially Robin Hood with a modem. The Byte Knights are a chivalric order
of hackers who live by the **Code of the Cursor**: never steal from the poor, never hack a
ballgame in progress, always log out politely.

- **Leader:** **Sir Kernel**, a giant grandfatherly hacker in a full suit of keyboard armor who
  speaks like a medieval knight ("Have at thee, firewall!").
- **Champion:** **Lady Firewall**, his second in command, with a light-lance and a strict sense of
  duty.
- **Rookie:** **Pixel**, a twelve-year-old prodigy who keeps breaking the rules for good reasons.

**Goals:** Free information, return repo'd cyber-limbs, protect the Accords. Remarkably, the Byte
Knights are **fierce defenders of fair play**. They believe the Accords are the only thing keeping
the peace, and they hunt anyone trying to rig games.

**Relationships:**
- **Enemies:** OmniDyne (limb repos), NovaCast (ratings manipulation), the Phreak Show (mercenary
  hackers who sell game-rigging).
- **Allies:** the Order of the Horsehide (shared respect for tradition), the Runoffs.
- **Respected by:** the COMMISSIONER, which has never said so but once let Sir Kernel win an argument.
- **Exasperated by:** the Null Pointers, who they see as children (they are).

**Mechanic inspiration:** abilities like *Code of Honor* (bonus when behind), *Firewall* (immune to
negative modifiers), *Patch Notes* (improves each time through the order), *Debugger* (cancels an
opponent's ability). Events: the Byte Knights restore a hacked scoreboard and bow to the crowd.

---

### 5.2 The ORDER OF THE HORSEHIDE — *"As It Was Played."*

**Type:** baseball monks. **Colors:** faded flannel grey, pinstripes. **Symbol:** a
baseball with its stitches drawn as a halo.

A monastic order that preserves Old World baseball: wooden bats, leather gloves, organ music,
handwritten scorecards. They live in **the Cathedral**, a sunken pre-war ballpark beneath the
Sprawl, and keep the **Original Rulebook**, a crumbling paperback they consider sacred scripture.

- **Leader:** **Abbot Fungo**, ancient, white-bearded, speaks only in baseball proverbs ("A walk
  is as good as a hit, my child").
- **Notable members:** **Sister Knuckle** (throws a knuckleball so pure it has its own
  shrine), **Brother Bunt** (has taken a vow to never swing hard).
- Monks rarely enter the Accord League, but the Shuffle sometimes pulls one from the Hopper. They
  play in flannel, refuse cybernetics, and are mysteriously good.

**Goals:** Preserve the soul of baseball against corporate excess. They consider the Accords a
blessing (war became baseball!) and a corruption (baseball became war!).

**Relationships:**
- **Allies:** Byte Knights, the Church of the Infinite Inning (theological disagreements, but
  friends).
- **Rivals:** NovaCast (which keeps trying to film a reality show in the Cathedral).
- **Unexpected admirer:** Sergeant Rivet of OmniDyne.
- **Opponents:** Synthexa (mutation is "unnatural to the game") and OmniDyne leadership.

**Mechanic inspiration:** *Old School* (no cybernetics, steady performance), *Fundamentals*
(fewer errors), *Small Ball*, *Knuckleballer*, *Vow of Patience* (high Eye), *Proverb* (a
narration flavor line). The Cathedral is a potential neutral stadium: deep fences, no
Jumbotron, an organist.

---

### 5.3 The NULL POINTERS — *"lol. lmao even."*

**Type:** anarchist prankster hacker crew. **Colors:** whatever is loudest. Graffiti
aesthetic. **Symbol:** a smiley face with an "X" for one eye and a pointer arrow for a nose.

A loose gang of teenage hackers who hack for fun and fame. They hijack Jumbotrons, replace stadium
music with kazoo covers, change the weather schedule to "SOUP" and make the COMMISSIONER sneeze.

- **Leader (maybe):** **Segfault**, a skinny kid in a visor and hoverboard. No one is sure if
  Segfault is one person or a rotating title.
- **Members:** **Glitchy Jean**, **404**, **Ctrl-Alt-Elite**, **Lil' Malware**.

**Goals:** Chaos, attention and laughs. They have no long-term plan. But they hate corporate
pomposity, so their pranks tend to target the powerful.

**Relationships:**
- **Frenemy:** NovaCast, which benefits from their hijacks (rumored to secretly pay them).
- **Annoying to:** literally everyone else.
- **Nemesis:** Ironclad Security, who chase them weekly and never catch them.
- **Tolerated by:** the Byte Knights, who keep trying to recruit Segfault.

**Mechanic inspiration:** random events (Jumbotron hijack, the stadium music becomes kazoo, the
scoreboard briefly shows the score of a game that doesn't exist, a giant ASCII smiley appears in
center field). Player traits: *Prankster*, *Unpredictable*, *Lag Spike* (random delayed boost).

---

### 5.4 The RUNOFFS and the UNDERLEAGUE — *"From the Drain, We Rise."*

**Type:** escaped Splicer mutants and the underground baseball league they run. **Colors:** sewer
green, rust, graffiti. **Symbol:** a manhole cover with a baseball diamond drawn on it.

Splicers who escaped Synthexa's Splicer Kennels live in the old storm drains (unused since rain was
banned). They call themselves **the Runoffs**, and they run **the Underleague**: illegal, unlicensed
baseball played by mutants, misfits, unBranded drifters and escaped OmniDyne prototypes. No Shuffle,
no Accords, no corporate stakes: just baseball and pizza (from Gulp, secretly).

- **Leader:** **Mama Brisket**, a huge, kind, intimidating sow-woman who coaches every team and
  cooks for everyone.
- **Star:** **Switchblade Sally**, an alligator-woman shortstop whose tail is a better glove than
  her glove.
- **Brain:** **Doc Whiskers**, an elderly rat-man and former Synthexa researcher who escaped with
  his own creations.
- **Muscle:** **Tusk**, a walrus-man catcher. Gentle, speaks only in grunts and haiku.

**Goals:** Splicer citizenship. Freedom from Synthexa licensing. And, someday, a legal Underleague
team in the Accord League.

**Relationships:**
- **Enemies:** Synthexa and Splicer Kennels.
- **Allies:** Byte Knights (who forge their papers), Order of the Horsehide (who taught them the
  game), Big Lou Gulpman (secret pizza).
- **Uneasy truce:** the Chrome Mongrels, who share the undercity with them.

**Mechanic inspiration:** Splicer player traits (*Gecko Grip*, *Tail Glove*, *Feral Instincts*,
*Sewer Rat* (scrappy), *Hibernation* (slow start)). The **Drain**: a cavernous storm-drain stadium
with echoing acoustics and puddle-free (no rain!) dry canals as dugouts.

---

### 5.5 The CHROME MONGRELS — *"Ride Loud, Steal Bases."*

**Type:** cyber-biker gang. **Colors:** chrome, leather, flame decals. **Symbol:** a dog skull
with a motorcycle exhaust pipe for a bone.

A gang of cyborg bikers who ride hover-hogs through the sky-highways, steal Aurelian sky-yachts and
take dirty jobs from anyone who pays. Rowdy, loyal to each other, allergic to authority. Many are
former OmniDyne workers who couldn't pay off their limbs and kept them anyway.

- **Leader:** **Throttle Jackson**, a one-armed, one-cyber-armed biker with a pompadour that
  is also an antenna.
- **Lieutenants:** **Muffler**, **Kickstand**, **Dee-Dee Ignition**.
- Hideout: **The Junkyard**, a scrapyard fortress with its own makeshift ballpark.

**Goals:** Freedom of the road, loot and respect. They can't stand Aurelian's sky-permits.

**Relationships:**
- **Employer:** Baron Hydraulix (OmniDyne), whom they always double-cross.
- **Enemies:** Aurelian Sky Guard, Ironclad Security.
- **Uneasy truce:** the Runoffs.
- **Respected by:** the Gridwatch Linemen (fellow working-class sky-riders).

**Mechanic inspiration:** speed and aggression (*Speed Demon*, *Burnout* (a big early boost),
*Hot-Wired*, *Road Rash* (negative after a slide), *Pack Mentality* (bonus when teammates
get on base)). The Junkyard stadium: fences made of crushed cars with weird bounces.

---

### 5.6 The CHURCH OF THE INFINITE INNING — *"The Game Never Ends."*

**Type:** a goofy but sincere religion. **Colors:** stadium-light white, chalk-line white,
infield-dirt orange. **Symbol:** a baseball diamond with an infinity loop through it.

The Church believes the **Seventh-Inning Ceasefire game (7–7, never finished)** is still being
played in a higher plane, and every game played on Earth is a reflection of it. Extra innings are
holy. Ties are sacred. Walk-offs are miracles.

- **Leader:** **The High Usher Bartholomew Sevens**, who wears a robe covered in ticket stubs.
- Services are held in the bleachers. Hymns are organ riffs and the seventh-inning stretch song.
- **The Static** (§7.7) is, to them, a sign that a game has **ascended** to join the Eternal Game.

**Goals:** Spread the faith, protect the lights (Helios sponsors them) and witness the end of the
Eternal Game, which they believe will happen when a team scores the 8th run, ushering in the
**Final Out** (an apocalypse no one is in a hurry for).

**Relationships:**
- **Sponsor:** Helios.
- **Friends:** the Order of the Horsehide (theological sparring partners).
- **Annoyed by:** NovaCast, which keeps trying to put the Eternal Game on pay-per-view.

**Mechanic inspiration:** *Extra-Innings Blessing* (boost in extras), *Seventh Heaven* (boost
in the 7th inning), *Devout* (immune to Rattled), *Miracle Worker* (walk-off boost). Random
event: a congregation in the bleachers holds a vigil and holds up lighters at a 7–7 score.

---

### 5.7 The PHREAK SHOW — *"Step Right Up and Get Hacked!"*

**Type:** mercenary hacker carnival. **Colors:** circus stripes, red and yellow, with a toxic
twist. **Symbol:** a ringmaster's top hat with a USB plug coming out of it.

A traveling carnival of mercenary hackers. Their ringmaster sells exploits like cotton candy. They
will rig anything for anyone, and they're the main reason the COMMISSIONER and the Byte Knights
have jobs.

- **Ringmaster:** **Mister Malarkey**, a towering cyber-ringmaster with a cane that's also a
  cyberdeck.
- **Act roster:** **The Amazing Rootkit** (contortionist who slips into any system), **Strongman
  Bruteforce**, **Madame Phish** (the fortune teller who always asks for your password) and
  **the Clown Daemons** (small nuisance bots).

**Goals:** Profit and showmanship. They don't care about the Accords except as a market.

**Relationships:**
- **Clients:** OmniDyne, Synthexa, sometimes Aurelian. Never Gulp (Big Lou banned them after
  "the Coupon Exploit").
- **Enemies:** Byte Knights.
- **Rivals:** the Null Pointers, who hack for fun and keep giving away the Phreak Show's
  exploits for free.

**Mechanic inspiration:** negative random events and cursed abilities: *Hexed Bat*, *Jinxed*,
*Rigged* (a random stat secretly lowered), plus "carnival" stadium ideas such as a funhouse-mirror
outfield wall.

---

### 5.8 The BLEACHER BATTALIONS — *"SECTION! SECTION! SECTION!"*

**Type:** organized superfans. Each stadium section is its own battalion with uniforms, chants,
drums and rank insignia. **Section 113 (OmniDyne's "Iron Hundred")** and **Section 404 (NovaCast's
"Not Found")** are famous.

Since the Accords, a corp's fans are its army in spirit. Bleacher Battalions hold drills,
coordinate waves and keep detailed grudges against rival sections. They are mostly harmless, very
loud and occasionally break into song in a way that seems choreographed.

**Mechanic inspiration:** home-field advantage abilities (*Fan Favorite*, *Home Cooking*), crowd
events (the **crowd roar**, wave interruptions, a beach ball on the field, a rival-section chant
war).

---

### 5.9 Independent Faction Relationship Matrix

| | Byte Knights | Horsehide | Null Pointers | Runoffs | Mongrels | Church | Phreak Show |
|---|---|---|---|---|---|---|---|
| **Byte Knights** | — | A | F | A | ~ | ~ | E |
| **Horsehide** | A | — | ~ | A | ~ | A | E |
| **Null Pointers** | F | ~ | — | ~ | ~ | ~ | R |
| **Runoffs** | A | A | ~ | — | truce | ~ | ~ |
| **Mongrels** | ~ | ~ | ~ | truce | — | ~ | T |
| **Church** | ~ | A | ~ | ~ | ~ | — | ~ |
| **Phreak Show** | E | E | R | ~ | T | ~ | — |

---

## 6. Notable Characters (Quick Reference)

| Name | Faction | One-liner |
|---|---|---|
| Magnus Kragg | OmniDyne | Seven-foot chrome tyrant who must say "within the rules of fair play." |
| Baron Hydraulix | OmniDyne | Piston-legged schemer who always blames an underling. |
| Sergeant Rivet | OmniDyne | Honorable security chief, secret old-school baseball fan. |
| Dr. Mirabel Splice | Synthexa | Mad-scientist CEO who mutates herself "as a treat." |
| Professor Gnash | Synthexa | Pompous crocodile-man in a monocle; collects bat woods. |
| Chet Spectrum | NovaCast | The voice of every broadcast. Might not exist. |
| Vivica Volume | NovaCast | Programming chief who speaks only in pitches. |
| Duchess Celestine Aurel | Aurelian | Floating aristocrat who has never touched the ground. |
| Lord Cirrus Vane | Aurelian | Weather minister at war with the wind. |
| Captain Stratos | Aurelian | Jetpack hero, perpetually almost defecting. |
| Big Lou Gulpman | Gulp | Jolly, ruthless snack king. "HAWR HAWR HAWR!" |
| Gulpy | Gulp | Sentient cola-cup mascot; most beloved being in the Sprawl. |
| The Overseer | Helios | A voice in a reactor. |
| Voltaine Ampère | Helios | Icy director who keeps a ledger of every favor. |
| Brownout | Villain | Disgraced Helios engineer who causes blackouts. |
| C.O.M.M.I.S.S.I.O.N.E.R. | Neutral | Giant floating head. "THE ACCORDS ARE OBSERVED." |
| Sir Kernel | Byte Knights | Keyboard-armored knight of the Code. |
| Abbot Fungo | Horsehide | Ancient monk of baseball proverbs. |
| Segfault | Null Pointers | Hoverboard prankster; might be several people. |
| Mama Brisket | Runoffs | Underleague coach, cook and protector. |
| Throttle Jackson | Mongrels | Biker king with an antenna pompadour. |
| Mister Malarkey | Phreak Show | Ringmaster who sells exploits like cotton candy. |
| High Usher Sevens | Church | Ticket-stub robed prophet of the Eternal Game. |

---

## 7. Life in the Sprawl

### 7.1 Geography

The Sprawl is stacked in layers, like a cake nobody should eat:

- **The Skyline (top):** Aurelian sky-towers, cloud-top estates, floating Cloudtop Park.
  Hover-yachts, perfect air, no litter (litter is sent down).
- **The Neon Canyons (middle):** the "real" city. Megablocks hundreds of stories high, sky-highways,
  billboards on every surface, food stalls on every ledge. Most people live here, Brand by Brand,
  in corporate **Zones**.
- **The Streets (ground level):** old roads, markets, MegaMarts, Bleacher Battalion barracks, the
  Junkyard. Dim at noon, neon at night.
- **The Undercity (below):** old subways, storm drains, sunken Old World ruins: the Cathedral, the
  Drain, the cheese pipelines. Home of the Runoffs, the Order and lots of rumors.

**Corporate Zones:** the Sprawl is a patchwork of Zones (OmniDyne's **Rustline**, Synthexa's
**Greenbelt**, NovaCast's **Broadcast Row**, Aurelian's **the Heights**, Gulp's **Gulp City**,
Helios's **the Gridiron**). Zone borders shift with the standings: win a game, gain a block.
Street signs are swapped overnight. People sometimes wake up in a different corp's Zone and
have to change their neon.

**The Free Blocks:** a handful of neighborhoods no corp has won (or wanted). Unbranded people live
here, along with hackers, bike shops, noodle bars and the best street baseball in the world.

### 7.2 Brands (Citizenship)

Everyone is born with a **Brand**: a glowing wrist barcode that marks your corp affiliation. It
works as your passport, ID, wallet and loyalty card.

- **Branded** citizens get housing, healthcare, food and entertainment from their corp. In return,
  they wear the colors, buy the products, and root for the team. Switching Brands is possible but
  requires a ridiculous **Transfer Ceremony** with paperwork, a jingle and a fee.
- **Unbranded** ("blanks") live outside the system: freelancers, drifters, hackers, Runoffs. They
  pay full price for everything and are the coolest people in the Sprawl.
- **Splicers** carry a **License**, not a Brand. Ending that distinction is the civil-rights fight of
  the era.

### 7.3 Daily Life

- **Wake up:** your apartment's ad-panel greets you with a NovaCast morning show and a Gulp
  breakfast offer. You can mute it for 3 minutes per day.
- **Commute:** sky-tram (OmniDyne built, Helios powered, NovaCast advertised), past billboards
  that know your name.
- **Work:** most people work for their corp. Jobs are mostly fine, mostly dull and come with a
  company song.
- **Lunch:** Gulp or VitaOoze. Choosing one is a political statement.
- **Evening:** **the game.** Every evening, every Zone, everyone watches. Bars, homes, sky-trams and
  the sides of buildings show SSN. Results literally change your neighborhood.
- **Night:** neon, noodle stalls, street ball under the lights, rooftop parties, and the occasional
  brownout that turns into a block party.

### 7.4 Gameday Culture

- **Gameday is a holiday.** Corps declare "Spirit Hours" before big games: offices close and
  everyone wears colors.
- **Stakes boards** in every plaza show what's on the line in tonight's game ("TONIGHT: 3 BLOCKS OF
  THE RUSTLINE + THE RIGHTS TO THE COLOR TEAL").
- **Betting** is legal, corporate-run and everywhere. Reveal Sunday (when every team's change is
  announced) is the biggest gambling day of the year.
- **Players are celebrities**, heroes and diplomats all at once. A home run can mean a park for a
  neighborhood. Since the Founding Shuffle a star stays with their team, season after season, until
  a third crown sends the whole nine back into the Hopper, and the fans either mourn them or call
  them a traitor when they come back out somewhere else.
- **The weekend** is a festival. Families gather on Saturday for the Audit and on Sunday for the
  Reveal; when a dynasty takes its third crown, they watch the Hopper spin again. Cheers and wails
  follow each capsule. Children still trade Shuffle Cards (holographic player cards with stats, a
  goofy pose and a catchphrase), and a Founding Shuffle card is worth a fortune.
- **The Seventh-Inning Stretch** is a sacred moment. Everyone stands. Wars have literally ended
  because of it.

### 7.5 Dealing With the Megacorps

The Sprawl's corps aren't evil the way a dark cyberpunk story is evil. They're evil the way a
cartoon villain or a theme-park loyalty program is evil.

- **Customer service** is handled by cheerful bots who answer every question with a
  sales pitch. Gulp's bots are nice. OmniDyne's bots yell. Synthexa's bots ask about your
  symptoms. NovaCast's bots ask if you've considered becoming a contestant. Aurelian's bots require
  a reservation. Helios's bots just hum.
- **Terms of service** are everywhere: on doors, cups and handshakes. Agreeing to things you didn't
  read is a way of life. Everyone has accidentally agreed to sell a kidney at least once. (Synthexa
  usually gives it back.)
- **Loyalty points** run the economy: Gulp Points, OmniDyne Torque Tokens, Synthexa Vitality
  Credits, NovaCast Star Points, Aurelian Altitude Miles and Helios Kilowatt Karma. People pay rent
  in points.
- **Corporate police** (Ironclad Security, Sky Guard, Gridwatch) are mostly bureaucratic: you're
  more likely to get a citation for an unlicensed neon color than to get arrested.
- **Exile** to the Gulp Lunar Call Center is the most feared punishment in the Sprawl.

### 7.6 Weather: Perpetual May and the Untamable Wind

- Since the **Drizzle Incident** (2139) rain has been **banned**. Skyward Climate Control keeps the
  sky clear. Umbrellas are collectors' items. Children have never seen a puddle.
- Since the **Thermostat Treaty** (2148) the temperature is **72°F everywhere, all the time**, or
  "Perpetual May." There are no heat waves, no cold snaps, no slippery hands.
- **But the wind cannot be controlled.** The megacity's canyon architecture creates powerful,
  unpredictable winds, called **Canyon Gusts**, that change direction and strength without warning.
  Every Aurelian attempt to tame them has failed spectacularly. Folk wisdom personifies the wind as
  **Old Man Gust**, a trickster spirit who belongs to no corporation.
- Sky and temperature are mostly cosmetic: SSN announcers still describe "a gorgeous evening at
  72 degrees" every single night, because it's in their contract.
- **Domed stadiums** (the Greenhouse, Spectacle Stadium) are the only places truly free of the wind.
  Purists call dome baseball "indoor ball" and consider it slightly fake.

> **Game connection:** Wind is the only weather effect on play. Rain and heat don't exist in-world,
> and temperature and sky are narration-only.

### 7.7 The Static

The great mystery of the Sprawl.

Sometimes, during a game, everything stops. Screens fill with snow. The scoreboard freezes. Players
stand mid-motion. The broadcast cuts to a hissing grey screen. Then the game simply... isn't. It
can't be continued from where it was. The COMMISSIONER records it as **failed**, publishes the
reason it detected (usually a cryptic diagnostic like "DIVERGENCE IN INNING 6" or "UNHANDLED
STATE"), and may later order the game **replayed from the very first pitch**.

Theories:
- **The corps** blame hackers.
- **The hackers** blame the corps.
- **Helios** says it's a power anomaly.
- **NovaCast** says "stay tuned."
- **The Church** says the game ascended to join the Eternal Game.
- **The Byte Knights** suspect the Static is an emergent intelligence living in the gaps of the
  network, maybe the ghost of the Old World internet, maybe the COMMISSIONER's lost twin.
- **Abbot Fungo** says: "Some games are not meant to be finished, my child." Then he naps.

> **Game connection:** `failed` games, public failure reasons and admin replay from the start.

### 7.8 Slang and Idioms

| Term | Meaning |
|---|---|
| **chits** | Accord Credits, money |
| **blank** | an Unbranded person |
| **Shuffled** | reassigned at random; also "life changed suddenly" ("I got Shuffled to night shift") |
| **Hopper luck** | random fortune, good or bad |
| **in the Static** | lost, broken, gone ("my phone's in the Static") |
| **Old Man Gust** | the wind; also bad luck nobody can control |
| **Perpetual May** | the weather; also "boring and pleasant" |
| **going to the moon** | being exiled to the Gulp Lunar Call Center (bad) |
| **stretch it out** | settle down, make peace (from the Seventh-Inning Ceasefire) |
| **stakes** | what's on the line, in a game or in life |
| **repo'd** | lost something you didn't finish paying for |
| **Buffet Tier** | the best of the best (from Gulp Rewards) |
| **Iron Arm** | someone who carries the whole team (from the Iron Arm Clause) |
| **observed** | agreed, done, final ("The Accords are observed.") |
| **seven-seven** | a stalemate, a draw that won't resolve |
| **kick dirt** | to argue pointlessly with authority |
| **neon check** | asking someone's corp affiliation |

---

## 8. Players of the Sprawl

### 8.1 Who Becomes a Ballplayer

Any registered citizen of age can enter the Great Hopper. Players come from every walk of life,
which is why rosters are wild:

- an OmniDyne welder with a hydraulic arm,
- a Synthexa lab-grown "Perfect Nine" prototype that can only hit sliders,
- a NovaCast game-show champion,
- an Aurelian heiress who plays "for the novelty,"
- a Gulp fry cook,
- a Helios lineman,
- an Unbranded street-ball legend,
- an Order of the Horsehide monk in flannel,
- a Splicer with forged papers (shh).

After the Shuffle, they all wear the colors of whatever team they land on, and they're expected to
give their all for a corp they may have hated last week.

### 8.2 Naming Conventions (for player generation)

Players should sound like action figures. Mix real-sounding first names with punchy surnames and,
often, a nickname.

- **Hard-consonant surnames:** Kragg, Stryker, Voltz, Brax, Dagger, Riggs, Krunch, Thorne.
- **Tech surnames:** Byteman, Circuit, Diode, Volt, Gearhart, Pixel, Router.
- **Food surnames (Gulp-flavored):** Mustard, Pickles, Saltine, Brisket, McNugget.
- **Nature/mutant surnames:** Fang, Tusk, Whiskers, Gator, Moth, Hornbill.
- **Ritzy surnames (Aurelian):** Vandersky, Goldwing, St. Cloud, Highcastle.
- **Nicknames:** "The Piston," "Hot Sauce," "Two-Step," "Static," "Brownout," "Moonshot,"
  "Big Gulp," "Old Flannel," "Turbo," "Sky Daddy," "The Duchess's Mistake."

### 8.3 Existing Abilities, In-World

| Ability | In-world origin |
|---|---|
| **Clutch Gene** | A Synthexa gene-splice (often the result of a free clinic visit). |
| **Speed Demon** | Chrome Mongrel street-racer reflexes, or an OmniDyne leg-pistons upgrade. |
| **Human Vacuum** | Gulp's industrial cleanup training ("no crumb left behind"). |
| **Cannon Arm** | OmniDyne arm hardware. Technically, legally, not a weapon (Article VI). |
| **Strikeout Artist** | Horsehide monk-trained pitching or a NovaCast showman's flair. |
| **Workhorse** | OmniDyne Reinforced Chassis, or just a Gulp fry cook's work ethic. Shipped (E24.4) as the Gulp one: learned to work on a Gulp fry line, double shifts, no breaks, and a runner on third is just another order up. |
| **Night Owl** | Synthexa nocturnal eyes or Helios Gridwatch night-shift training. |
| **Rattled** | Too many fans in Section 404 heckling. |
| **Moonshot** | An Aurelian specialty; named after the walk-off that won the moon. |
| **Grudge Holder** | Very Sprawl. Everyone has a grudge from the Takeover Wars. |
| **Captain** | Led the chants from the top row long before anyone handed them a bat. Still leads them, from first base. (Bleacher Battalions) |
| **Second Wind** | Synthexa recovery patches, worn under the sleeve. Bounces back from anything; side effects pending review. |
| **Huddle Up** | The monks circle up at the mound after every setback and say nothing at all. It helps. (Order of the Horsehide) |
| **Rally Cry** | Started the chants in the cheap seats before going pro. Still starts them, from the batter's box. (Bleacher Battalions) |
| **Field General** | Runs the defense like a tournament bracket. Honor in the code, signals in the glove. (Byte Knights) |
| **Victory Lap** | Media-trained to share the spotlight. Every home run is a group shot. (NovaCast) |
| **Team First** | Signed every page of the Accords handbook, including the one about team spirit. Read it twice. (Accord League) |
| **Diesel** | OmniDyne Reinforced Chassis, rated for late innings. Warms up around the seventh. (OmniDyne) |
| **Bottomless Refill** | Carries a Gulp Bottomless Refill card in the back pocket. Keeps going back for more. (Gulp) |
| **Full Tank** | The tank's always full on the night runs. Somebody else pays for the gas. (Chrome Mongrels) |
| **Overtime** | Believes the tenth inning is where the game finally starts listening. (Church of the Infinite Inning) |
| **Thick Skin** | Grew up in the storm drains, where getting knocked down is the warm-up. (Runoffs) |
| **Short Memory** | The monks teach that the last grounder is already in the past. So is the error. (Order of the Horsehide) |
| **Dust Off** | Fell off a Heights balcony once. Got up, dusted off, finished the drink. (Aurelian) |
| **Back Up Again** | Synthexa shock-absorbing padding, worn under the jersey. Warrantied against bruises, not pride. (Synthexa) |

---

## 9. Stadiums of the Sprawl

Every park has a sponsor, a personality, and at least one ridiculous feature. Mechanical knobs that
exist today: **fence distances**, **dome vs. open (wind or no wind)**, **wind exposure**. Ideas
beyond those are noted as *future*.

### 9.1 Accord Field (Neutral)

Where the Diamond Scepter is presented. Built on the crater of the Seventh-Inning Ceasefire. Perfectly symmetrical,
standard dimensions, a giant COMMISSIONER head floats over center field. A memorial plaque at
second base marks where the ceasefire baseball landed. Open air, moderate wind.

### 9.2 The Foundry (OmniDyne)

Built inside a working steel mill. Short right field called **"The Anvil."** Furnaces glow beyond the
wall, and every home run triggers a shower of sparks. Open air; hot updrafts mean wind tends to blow
**out**. Loud and smoky. Bleachers ring like a bell when stomped.

### 9.3 The Greenhouse (Synthexa)

A vast bio-dome full of living architecture. **Dome, no wind.** Deep, ivy-covered outfield walls that
sometimes "decide" to catch the ball (*future*). The grass is alive and grows back between innings.
Humid, green, smells like a jungle and a hospital.

### 9.4 Spectacle Stadium (NovaCast)

A TV studio with a field inside. **Dome, no wind.** The stands rotate between innings for camera
angles. Hover-cams fly everywhere. A live studio audience is prompted by APPLAUSE signs. Asymmetric
fences "for drama."

### 9.5 Cloudtop Park (Aurelian)

A ballpark on a floating anti-grav platform high above the Skyline. **Extreme wind exposure**: the
windiest park in the league. Fly balls that leave the park fall for nearly a minute (a crew of Sky
Guard jetpackers retrieves them). Deep fences, elegant white stands, a strict dress code.

### 9.6 The Snack Bowl (Gulp)

A theme park disguised as a stadium. Cheese fountain beyond center, hot-dog cannons on the roof,
inflatable soda bottles as foul poles. Open air with mild, swirling wind. Short fences; hitters love
it. The 4th-inning mascot race (Hot Dog vs. Taco vs. Gulpy) is the most-watched event in the Sprawl.

### 9.7 The Reactor (Helios)

**Night games only.** Its lights are visible from orbit. Glowing foul lines, a pulsing outfield wall
and a buzzing hum in the air. Open air, with gusty crosswinds from the cooling towers. Ideal home of
*Night Owl* players.

### 9.8 The Cathedral (Order of the Horsehide, exhibition/neutral)

A sunken Old World ballpark, preserved by the monks. Brick walls, ivy (normal ivy), a hand-turned
scoreboard and an organist. Underground, so **no wind**. Very deep center field. No ads at all, which
makes NovaCast executives physically uncomfortable.

### 9.9 The Drain (Runoffs/Underleague, *future*)

A cavernous storm drain. Echoing acoustics, concrete "outfield" walls with graffiti, dugouts in dry
canals. No wind, but strange drafts from the tunnels.

### 9.10 The Junkyard (Chrome Mongrels, *future*)

A scrapyard fortress. Walls of crushed cars produce chaotic bounces. Hover-hogs circle the field
during play. Open air and gusty.

### 9.11 Stadium Naming Ideas

The Kragg Spire Grounds · Helix Garden · Gulp Field at MegaMart Plaza · Ampère Arena · Starlight
Studios Park · Vane Memorial Windyard · The Pipeline · Rivet Park · The Crater · Memorial Diamond ·
Neon Stadium · The Grid · Thunderdome Field · Section 404 Park.

---

## 10. Broadcast and Narration Voice

The play-by-play is "an SSN broadcast." Use these voices for narration templates:

- **Chet Spectrum** (lead play-by-play): smooth, hammy, plugs sponsors mid-sentence. *"And it's a
  deep drive to left... brought to you by Gulp Cola... it's GONE!"*
- **"Iron" Mike Rivetti** (color commentary): retired OmniDyne slugger. Says "in my day" constantly
  and refers to the Superteam Era fondly. Doesn't trust Synthexa players.
- **Dr. Polly Gene** (stats analyst): ex-Synthexa scientist. Rattles off made-up statistics
  ("He's hitting .412 on Tuesdays during a waxing moon").
- **The COMMISSIONER** (official rulings only): ALL CAPS. *"RULING: THE RUNNER IS OUT. THE ACCORDS
  ARE OBSERVED."*

Recurring narration bits:
- "A gorgeous night at 72 degrees here in the Sprawl." (Always 72.)
- "Old Man Gust is blowing out to right tonight."
- "That ball's headed for the moon. Hope it likes call centers."
- "The Hopper giveth and the Hopper taketh away."
- "That's a seven-seven feeling, folks."
- "The stakes tonight: two city blocks and the patent for spicy ketchup."

---

## 11. Random Event Inspiration Catalog

Grouped by the faction that would cause them, for E10.4-style flavor events and future hooks.

| Source | Event idea | Possible effect |
|---|---|---|
| Helios / Brownout | Stadium brownout | Flavor delay; could affect fielding visibility (*future*) |
| Null Pointers | Jumbotron hijack, kazoo anthem | Flavor; possible "Rattled" trigger |
| Gulp | Hot-dog cannon misfire, drone delivery, cheese overflow | Flavor; fielder distraction (*future*) |
| Synthexa | Escaped mutant animal on field | Flavor (the existing "animal on field" event) |
| NovaCast | Commercial break freeze, hover-cam collision, Kiss Cam | Flavor; *Camera-Ready* triggers |
| Aurelian | Wind experiment backfires | Sudden wind shift |
| OmniDyne | Forge-Tek trapdoor, spy drone swatted | Flavor |
| Bleacher Battalions | Crowd roar, chant war, beach ball | Home-team momentum (*future*) |
| Phreak Show | Hexed equipment | Random negative modifier |
| Byte Knights | Restore hacked scoreboard | Cancels a negative event |
| Church | Lighter vigil at 7–7 | Flavor; extra-innings blessing |
| COMMISSIONER | Formal ruling interruption | Flavor |
| The Static | Everything goes grey | The `failed` state (not a random event; never triggered deliberately) |

> **Game connection:** these became **flavor events** (2026-11-11; stories E10.4 and E10.6): hindrances
> and boons that hit every player in the game on both teams, and special actions (a pause, a wind
> shift, clearing an effect). The starter set: Brownout, Cheese Flood, Kazoo Anthem, Hexed Equipment,
> Chant War, Vitality Mist, Lighter Vigil, Escaped Specimen, Power Outage, Hot-Dog Cannon Misfire,
> Wind Experiment and Scoreboard Restored. The COMMISSIONER ruling isn't one: narration stays a
> single neutral voice with no named characters.

---

## 12. Extrapolation Guide

If you need something that isn't written here, use these shortcuts:

- **New subsidiary?** Pick a parent corp, give it a cheerful slogan that hides one sinister detail,
  and give it a rival subsidiary in an enemy corp.
- **New character?** Name plus gimmick plus catchphrase. Give them a boss they resent or a rival
  they secretly respect.
- **New team?** `[Sponsor or district] + [mascot that fits the sponsor's industry]`. Plural nouns
  for normal teams, singular abstract nouns for edgy ones (the *Blackout*, the *Static*).
- **New stadium?** One signature feature, one practical mechanic (fences or wind) and one rumor.
- **New ability?** Ask which faction's technology, biology or culture explains it. Name it like a
  toy feature (*Kung-Fu Grip*, *Turbo Boost*, *Power Punch*).
- **New event?** Who caused it, why, and how would Chet Spectrum make it a sponsor read?
- **When in doubt:** OmniDyne overbuilds, Synthexa overmutates, NovaCast overdramatizes, Aurelian
  overcontrols, Gulp overfeeds and Helios overcharges.

---

## 13. Open Questions and Options

These are the decisions I made that you might want to change, with alternatives:

1. **One megacity or many cities?** I chose a single continent-sized **Sprawl** with Zones, which
   gives us team "cities" like *Rustline*, *Gulp City* and *the Heights*.
   - *Alt A:* several distinct megacities (Neo-Chicago-style names, but original), each with its
     own culture.
   - *Alt B:* add off-world venues (the Moon, an orbital station) as late-game expansion parks.
2. **Hero/villain balance.** Right now OmniDyne and Synthexa read as villains, the Byte Knights,
   Horsehide and Runoffs as heroes, and others are morally grey.
   - *Alt:* make every corp equally grey so no team feels like "the bad guys."
3. **Aliens?** Many Saturday-morning shows had them (Biker Mice from Mars, Transformers). I left
   them out to keep the corp conflict central.
   - *Option:* a sixth independent faction of "Visitors" who crash-landed and learned baseball from
     NovaCast broadcasts. Could be a great expansion or event.
4. **The Static's true nature.** I kept it a mystery. Options: a ghost of the Old World internet,
   the COMMISSIONER's lost twin, the Eternal Game bleeding through, or deliberately left
   unexplained forever.
5. **Year and tone of tech.** 2187 with very 80s-retro chrome and neon. Alternatively, an "eternal
   1980s" future where tech is VHS-flavored (cassette-based cyberdecks, CRT helmets).
6. **Do teams belong to corporations or Zones?** I chose corp sponsorship with Zone flavor. An
   alternative is city-based teams with corp sponsors as patches (more classic sports feel).
7. **Should the Underleague become playable?** It's a natural "expansion" or "special event" league
   with weirder rules.
