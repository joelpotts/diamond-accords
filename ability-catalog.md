# Ability Catalog — Ideas for the Shuffle

> *"Every capsule in the Great Hopper holds a ballplayer. Some of them hold a little something extra."*
> — Chet Spectrum, Shuffle Day pre-show

A pool of flavorful abilities that **any player** might roll at generation, in the same spirit as
the nine starter abilities (E9.3). Every entry follows [lore.md](lore.md): it has a faction that
"made" it, a straight-faced in-world explanation, and a toy-commercial name.

**Boons only for now** (decided 2026-11-11). Every ability here helps its owner. Some still
penalize an *opponent* (like the starter Grudge Holder), but none makes its owner play worse.
Drawback ideas are kept in [Parked: drawbacks](#parked-drawbacks) for later.

Nothing here is committed unless marked **shipped**. The first batch of 12 is planned in
[E9.6](stories/E9-06-catalog-abilities-batch-1.md) (marked **shipped (E9.6)** below). Numbers are starting points on the same
scale as the starters (+5 to +15 on the 1–100 attributes) and would be tuned in E13.2/E13.4.

## How to read an entry

```
**Name** (Faction · owner · kind)
*In-world origin.*
When it triggers → what it does.  [Needs: story]
```

- **Owner** is the E9.1 `owner` field: `batter`, `pitcher`, `fielder`, `runner` or `any`. It is
  the role the player must be in for the ability to be checked, not a roster archetype. Generation
  stays fully random.
- **Kind:** `data` fits the YAML format (trigger + condition + modifiers/emits). `code` needs a Go
  ability (E9.2), usually because it targets an opponent, keeps state across plate appearances, or
  reads/removes other modifiers.
- **Needs** lists an engine story the ability depends on before it can trigger. Like the starters,
  these may ship early and simply never fire until the dependency lands.

### Design constraints these respect

- **Boons only:** no ability lowers its owner's attributes.
- **No fatigue** (working assumption 12): no Stamina, Durability or recovery abilities.
- **No rain, no heat** (assumption 11): the only weather input is wind speed and whether the park
  is a dome.
- **Article IX:** no subs, no bullpen, no managers. The pitcher pitches every inning and bats, so
  "times through the order" and pitcher-at-bat abilities matter.
- **No injuries, morale or leadership** in v1 (assumption 7).

---

## Batters

Pitchers bat too, so pitchers can roll these.

**Hydraulic Swing** (OmniDyne · batter · data) · **shipped (E9.6)**
*Leased Kragg Prosthetics hip pistons that fire on the first pitch. Legally not a weapon.*
On a 0-0 count → Power +12 for that pitch.

**Third Eye** (Synthexa · batter · data) · **shipped (E9.6)**
*A free clinic visit and a spare optic nerve. Sees the seams spin.*
When the count has more balls than strikes → Eye +12 for that pitch.

**Sewer Rat** (Runoffs · batter · data) · **shipped (E9.6)**
*Learned to hit in the storm drains, where every pitch is a two-strike pitch.*
With two strikes → AvoidK +12 and Contact +5 for that pitch.

**Showboat** (NovaCast · batter · data) · **shipped (E9.6)**
*A game-show champion. Plays to the camera, and the camera points at the bases.*
With any runners on → Power +8 for the PA.

**Pack Mentality** (Chrome Mongrels · batter · data) · **shipped (E9.6)**
*The gang rides together. Two bikes on the bases means it's time to roll.*
With two or more runners on → Contact +8 and Power +8 for the PA.

**Code of Honor** (Byte Knights · batter · data) · **shipped (E9.6)**
*Sir Kernel's oath: a knight fights hardest when the cause looks lost.*
When the owner's team trails by 3 or more → Contact +8 and Eye +5 for the PA.

**Plot Armor** (NovaCast · batter · data)
*The writers' room isn't done with this character yet.*
Two strikes, two outs, late and close → AvoidK +20 for that pitch. Announce once per game.

**Miracle Worker** (Church of the Infinite Inning · batter · data)
*Lit a candle in the bleachers in the 7th. The candle is still lit.*
Bottom of the 9th or later, owner's team tied or down 1 → Power +12 for the PA. Importance 2.

**Small Ball** (Order of the Horsehide · batter · data)
*Abbot Fungo: "A sacrifice is a gift to the next man."*
Runner on 1st or 2nd with fewer than two outs → Bunting +20 and Gap +5 for the PA.
[Needs: E2b.6 random bunts]

**Vow of Patience** (Order of the Horsehide · batter · data)
*Took a vow never to swing at anything impure.*
Every PA → Eye +10.

**Two-Way Threat** (Accord League tradition · batter · data) · **shipped (E9.6)**
*The Iron Arm Clause makes every pitcher bat. A few actually practiced.*
When the owner is the pitcher and is batting → Contact +10 and Power +10 for the PA.
Only drawn for pitchers.

**Home Cooking** (Bleacher Battalions · batter · data) · **shipped (E9.6)**
*Section 12 brings them a hot plate every home game.*
Owner's team is the home team → Contact +5 for every PA.

**High Altitude** (Aurelian · batter · data)
*Grew up in the Heights. Wind feels like home.*
Wind 15 mph or more, not in a dome → Power +10 for the PA. [Needs: E10.3]

**Sugar Rush** (Gulp · batter · data) · **shipped (E9.6)**
*Three Gulp Volcanic Colas before first pitch.*
Innings 1–3 → Contact +10 and Speed +5 for the PA.

**Second Helping** (Gulp · batter · data)
*Always goes back for more.*
After the owner hits a double or triple → Gap +10 for the rest of the game.

**Highlight Reel** (NovaCast · batter · code)
*Saw themselves on the Jumbotron and liked it.*
After the owner is in an importance-2 play (homer, big catch, assist) → Contact +8 and Power +8
for their **next** PA only. Code because it carries over to a later PA.

**Patch Notes** (Byte Knights · batter · code)
*Ships a fix after every at-bat.*
Contact +4 per previous PA against the same pitcher this game (max +12). Since one pitcher
throws the whole game, this is a real third-time-through bonus.

**Lag Spike** (Null Pointers · batter · code)
*Their reflexes buffer.*
Each PA, 20% proc → nothing now, but Contact +15 on their **next** PA.

**Rally Cry** (Bleacher Battalions · batter · data) · **shipped (E24.5)**
*Started the chants in the cheap seats before going pro. Still starts them, from the batter's box.*
Once a game, batting in the 7th or later while trailing → the whole lineup gets Contact +3..+8 for the inning (Leadership).

**Victory Lap** (NovaCast · batter · data) · **shipped (E24.5)** (reworks Fan Favorite's team boost)
*Media-trained to share the spotlight. Every home run is a group shot.*
After the owner homers → the whole lineup gets Power +2..+6 for the inning (Leadership).

**Bottomless Refill** (Gulp · batter · data) · **shipped (E24.5)**
*Carries a Gulp Bottomless Refill card in the back pocket. Keeps going back for more.*
Two strikes → AvoidK +10 for the pitch, 2-10 pitches a game (Stamina).

**Dust Off** (Aurelian · batter · data) · **shipped (E24.5)**
*Fell off a Heights balcony once. Got up, dusted off, finished the drink.*
After grounding into a double play → Power +8 and Contact +4 in the next plate appearance, 1-4 times a game (Durability).

**Back Up Again** (Synthexa · batter · data) · **shipped (E24.5)**
*Synthexa shock-absorbing padding, worn under the jersey. Warrantied against bruises, not pride.*
After being hit by a pitch → Contact +10 in the next plate appearance, 1-4 times a game (Durability).

---

## Runners

**Feral Instincts** (Runoffs / Synthexa · runner · data)
*Splicer ears hear the ball off the bat before anyone else.*
While on base → BaseRunning +12 for each pitch. [Needs: E2b.4]

**Jet Stream** (Aurelian · runner · data)
*Sky Guard jetpack training. Mostly for leaving parties early.*
On 3rd with fewer than two outs → BaseRunning +15 (tag-ups). [Needs: E2b.4]

**Turbo Boost** (OmniDyne · runner · data)
*Leg pistons with a red button on the side.*
On base with two outs (running on contact) → Speed +15 for each pitch. [Needs: E2b.4]

**Burnout** (Chrome Mongrels · runner · data)
*Leaves skid marks on the basepaths in the early innings.*
Innings 1–3, on 1st or 2nd → Stealing +20 and BaseRunning +10. [Needs: E2b.5]

**Live Wire** (Helios · runner · data)
*Hit by a stray Gridwatch line as a kid. Still buzzing.*
After the owner reaches base → Speed +10 until the end of the inning.

**Full Tank** (Chrome Mongrels · runner · data) · **shipped (E24.5)**
*The tank's always full on the night runs. Somebody else pays for the gas.*
On base → Speed +10 and BaseRunning +5 for the plate appearance, 1-5 times a game (Stamina).

---

## Pitchers

**High Voltage** (Helios · pitcher · data) · **shipped (E9.6)**
*Gridwatch rule: finish the job before the power cuts.*
With two outs → Velocity +10 for each pitch.

**Overclocked** (OmniDyne · pitcher · data) · **shipped (E9.6)**
*Running 140% of factory spec in the early innings. The warranty is void.*
Innings 1–3 → Velocity +10 and Movement +5 for each pitch.

**Knuckleballer** (Order of the Horsehide · pitcher · data)
*Studied under Sister Knuckle. The ball has its own prayer.*
Every pitch → Movement +10.

**Spicy** (Gulp · pitcher · data) · *reworked into Thick Skin's arming event (E24.5)*
*Volcanic Cola runs in the veins. Give up a homer and the lid blows.*
After allowing a home run → Velocity +10 and Movement +5 for the rest of the inning.
(Grudge Holder punishes the hitter; Spicy fires up the pitcher.)

**Evil Eye** (Order of the Horsehide · pitcher · data)
*A monk's stare that has frozen three Ironclad patrols.*
Runner on 1st → Holding +15 for each pitch. [Needs: E2b.5]

**Bases-Loaded Calm** (Order of the Horsehide · pitcher · data) · *starter, E9.3* (replaces Rattled)
*Meditates between pitches. Three runners is just three more people to pray for.*
Bases loaded → Composure +12 and Control +5 for each pitch.

**Diesel** (OmniDyne · pitcher · data) · **shipped (E24.5)**
*OmniDyne Reinforced Chassis, rated for late innings. Warms up around the seventh.*
From the 7th inning → Velocity +8 for the batter, 1-4 batters a game (Stamina).

**Thick Skin** (Runoffs · pitcher · data) · **shipped (E24.5)** (reworks Spicy)
*Grew up in the storm drains, where getting knocked down is the warm-up.*
After allowing a home run → Movement +8 and Control +4 against the next batter, 1-4 times a game (Durability).

---

## Fielders

**Gecko Grip** (Synthexa · fielder · data)
*Spliced toe pads. The ball sticks. So do doorknobs.*
On any ball in play to the owner → Hands +12. [Needs: E2b.3]

**Tail Glove** (Runoffs · fielder · data)
*An alligator tail is a better glove than a glove.*
Infielder, line drive → Reaction +15. [Needs: E2b.3]

**Magnetic Mitt** (OmniDyne · fielder · data)
*Catcher's mitt with an industrial electromagnet. Only magnetizes baseballs. Mostly.*
When catching → Blocking +15 and Framing +5 for each pitch. [Needs: E2b.5]

**Floodlight** (Helios · fielder · data)
*Trained under Helios Stadium Lighting. Never loses one in the lights.*
Outfielder, fly ball → Range +10 and Reaction +5. [Needs: E2b.3]

**Rivet Gun** (OmniDyne · fielder · data)
*Turns two the way the Rustline turns bolts.*
Infielder, runner on 1st → ArmStrength +10 and ArmAccuracy +5. [Needs: E2b.4]

**Fundamentals** (Order of the Horsehide · fielder · data)
*Fielded ten thousand grounders in the Cathedral nave.*
On any ball in play to the owner → ArmAccuracy +10 and Hands +5.

**Sky Catch** (Aurelian · fielder · data)
*Sky Guard drills: catching things that fall from the Heights.*
Outfielder, fly ball, wind 15 mph or more → Hands +12. [Needs: E10.3, E2b.3]

**Field General** (Byte Knights · fielder · data) · **shipped (E24.5)**
*Runs the defense like a tournament bracket. Honor in the code, signals in the glove.*
Runners in scoring position, in the field → the pitcher gets Control +1..+5 for each pitch (Leadership).

**Short Memory** (Order of the Horsehide · fielder · data) · **shipped (E24.5)**
*The monks teach that the last grounder is already in the past. So is the error.*
After the owner's error → Hands +10 and Reaction +5 for the rest of the inning, 1-3 times a game (Durability).

---

## Anyone (owner `any`)

These change effect by role: each effect has its own condition (batting, pitching or fielding).

**Seventh Heaven** (Church of the Infinite Inning · any · data) · **shipped (E9.6)**
*Stands for the stretch and feels the Eternal Game move through them.*
In the 7th inning → batting: Contact +8; pitching: Control +8.

**Team First** (Accord League · any · data) · **shipped (E24.5)**
*Signed every page of the Accords handbook, including the one about team spirit. Read it twice.*
While trailing → batting: Contact +4 and Clutch +10; pitching: Composure +8; for the plate appearance, 2-4 times a game (Leadership).

**Overtime** (Church of the Infinite Inning · any · data) · **shipped (E24.5)** (reworks Extra-Innings Blessing)
*Believes the tenth inning is where the game finally starts listening.*
Inning 10+ → batting: Contact +8; pitching: Control +8; for the plate appearance, 1-5 times a game (Stamina).

**Extra-Innings Blessing** (Church of the Infinite Inning · any · data) · *reworked into Overtime (E24.5)*
*The game never ends. Neither does their focus.*
Inning 10+ → batting: Contact +10 and Clutch +10; pitching: Composure +10.

**Surge** (Helios · any · data)
*Plugged into the stadium grid. Occasionally the grid answers.*
Each PA, 5% proc → batting: Power +20; pitching: Velocity +15. Importance 2.

**Fan Favorite** (Bleacher Battalions · any · data) · *its team boost reworked into Victory Lap (E24.5)*
*"SECTION! SECTION! SECTION!"*
At home, after the owner gets a hit → the whole team gets Clutch +3 for the rest of the inning.

**Sponsor Read** (NovaCast · any · data)
*Professionally trained to stay hot through commercial breaks.*
After any flavor event that pauses play (`OnEvent(custom:flavor_event)` with `event.Kind == 'action'`:
hot-dog cannon, power outage, escaped specimen) → the owner's team gets Contact +5 for the rest of the
inning. [Needs: E10.4]

**Proverb** (Order of the Horsehide · any · data)
*Once sat with Abbot Fungo. Still quotes him.*
Each PA, 5% proc → emits a proverb narration line. Flavor only, no effect on play.

**Mutation Flare** (Synthexa · any · code)
*A side effect that flares up under stadium lights. Today it's a good one.*
At an inning start, 10% proc → one random attribute that fits the owner's role +12 for the inning.

**Windreader** (Aurelian · any · code)
*Studied under Lord Cirrus Vane, who is still losing to the wind.*
Cancels wind modifiers that would hurt the owner's batted balls or the balls they field.
[Needs: E10.3]

**Old Man Gust's Favorite** (unaffiliated folk legend · any · code)
*The trickster wind likes them.*
Wind modifiers that help the owner's batted balls are doubled. [Needs: E10.3]

**Firewall** (Byte Knights · any · code)
*Lady Firewall's personal blessing.*
Opponent abilities' penalties on the owner are ignored (Grudge Holder's curse, Cannon Arm's
runner penalty, and so on).

**Debugger** (Byte Knights · any · code)
*Finds the bug. Squashes it.*
Once per game, cancels the first opposing ability trigger that targets the owner's team.

---

## Parked: drawbacks

Not drawn while we're boons-only. Kept for when negative abilities come back.

| Idea | Faction | What it would do |
|---|---|---|
| Rattled | Bleacher Battalions (Section 404 hecklers) | Control −10 for the inning after an error behind the pitcher (60% proc). Was a starter (E9.3) until 2026-11-11. |
| Indoor Ball | Order of the Horsehide | Contact −6 in domes |
| Food Coma | Gulp | Contact −8 from the 8th inning on (50% proc) |
| Stage Fright | NovaCast | Contact −10 when late and close (50% proc) |
| Aristocrat | Aurelian | Contact −8 when trailing (50% proc) |
| Hexed Bat | Phreak Show | Contact −15 on 15% of PAs |
| Short Circuit | Helios | Control −30 on 3% of pitches (wild pitches) |
| Jinxed | Phreak Show | Control −12 with the bases loaded |
| Doom Cam | NovaCast | Control −10 on three-ball counts |
| Vertigo | Aurelian | Hands −15 on windy fly balls (30% proc) |
| Nacho Fingers | Gulp | Hands −15 on 10% of balls in play |
| Allergic Reaction | Synthexa | −10 for the inning after a Gulp-flavored random event |
| Repo Notice | OmniDyne | One random attribute −15 mid-game, once |
| Rigged | Phreak Show | One random attribute secretly −10 for the game |
| Road Rash | Chrome Mongrels | Speed −8 for the game after a stolen base |
| Unpredictable | Null Pointers | Coin flip each PA: Contact +10 or −10 |
| Trust Fund | Aurelian | Slow start (Contact −5 early), strong finish |
| Costs removed from boons | various | Sugar Rush's late crash, Overclocked's late fade, Knuckleballer's Control −8, Vow of Patience's Power −5, Mutation Flare's attribute swap, Old Man Gust doubling bad wind |

## Other lore ideas left out, and why

| Lore idea | Why it's parked |
|---|---|
| Reinforced Chassis, Comfort Food, Regeneration, Power Saver | Fatigue resistance; there is no fatigue. Good names to reuse if fatigue returns. |
| Camera-Ready | Needs "marquee games"; there's no such flag yet. |
| Old School | Would modify `Consistency`, whose in-game effect isn't defined yet. |
| Grounded | Overlaps Firewall. |
| Crowd Favorite, Ballpark Frank | Merged into Fan Favorite and Home Cooking. |
| Hibernation | A slow start, which is a drawback. |
| Devout (immune to Rattled) | Pointless while Rattled is parked; Firewall covers the idea. |
| Rewards Member (a stacking bonus each inning) | Needs additive stacking, which E8.2 may not support. Easy to add later as a code ability. |
| Anything with leadership or morale | Out of v1 (assumption 7). |

## Open questions

None right now.

## Decided

- **Boons only for now** (2026-11-11). No ability lowers its owner's attributes. Abilities that
  penalize opponents are fine.
- **Pitchers can roll batter abilities** (2026-11-11). Pitchers bat (Article IX), so a pitcher's
  ability is drawn from pitcher **and** batter abilities, plus `any`. E9.3's generator does this
  (`draw_for`). Two-Way Threat is only drawn for pitchers.
- **`actor.Side` tells home from away** (2026-11-11), so Home Cooking and Fan Favorite work as
  written.
- **Rattled is parked** (2026-11-11) with the other drawbacks. Bases-Loaded Calm replaces it in the
  E9.3 starters.
- **Flavor events have one subtype** (2026-11-11): every flavor event is `custom` subtype
  `flavor_event` with `payload.eventId` and `kind` (E10.4), so abilities like Sponsor Read trigger on
  `OnEvent(custom:flavor_event)` and filter by condition.
- **First batch** (2026-11-11): the 12 abilities marked *E9.6* ship in
  [E9.6](stories/E9-06-catalog-abilities-batch-1.md).
