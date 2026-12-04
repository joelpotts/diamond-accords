# Gear catalog (E20.1)

Every type of gear a player can carry. `docs/gear.md` explains how gear
works; this file is the format and the rules `gear.Load` enforces (the
server, `cmd/seed` and `make gear-check` refuse an invalid catalog).

## Files

- `bats.yaml`, `gloves.yaml`, `kit.yaml`: lists of types (any `*.yaml`
  file here is read).
- `custom-words.txt`: the words of Custom names, *Hot Sauce's
  **Thunderclap** Bat*.
- `model-suffixes.txt`: the suffixes of Prototype names, *Hover-Cleats
  **MK-II***.

Text lists have one entry per line and `#` comments. **Order matters**:
names are picked by index, so append new entries at the end.

## A type

```yaml
- id: piston_bat                 # never renamed: serials are built from it
  name: "Piston Bat"             # public
  noun: "Bat"                    # Custom names: "<Owner>'s <Word> Bat"
  description: "There's a piston in the handle."   # public
  slot: bat                      # bat, glove or kit
  rarity: custom                 # native rarity: standard, custom or prototype
  bonuses: {Power: 4, Gap: 2}    # attribute key -> points
  for: any                       # any (default), position or pitcher
  positions: []                  # optional, with for: position: e.g. [C]
  ability: ""                    # prototype only
  upgrade:
    attr: ""                     # standard only: the attribute gained as Custom (+2)
    ability: hydraulic_swing     # standard and custom: the ability gained as Prototype
  faction: OmniDyne              # internal: never stored or served
  origin: "OmniDyne pneumatics, sold as sporting goods."   # internal
```

## Rules

1. `id` matches `^[a-z][a-z0-9_]*$` and is unique; `name` is unique, 1-30
   characters, no double quotes; `noun` 1-14; `description` 1-140.
2. `slot` is bat, glove or kit; `rarity` standard, custom or prototype.
3. Bonuses are 1-100 attributes (not VsLHP/VsRHP), each at least 1.
4. Budgets: Standard one attribute worth 3-4; Custom two attributes, 5-7
   in total; Prototype one or two, 5-7, and an `ability`. Only a
   Prototype has an `ability`. No type adds more than 8.
5. The primary bonus (the largest; ties go to the first key
   alphabetically) is one the engine reads: never Leadership, Stamina or
   Durability, and Composure only `for: pitcher`. Leadership, Stamina or
   Durability may be a secondary bonus only on a Prototype whose ability
   scales with it. `upgrade.attr` is never one of the three.
6. `ability` and `upgrade.ability` exist, are boons, and someone the type
   is handed to may draw them.
7. `upgrade.attr`: required for Standard, forbidden otherwise, not the
   type's own attribute. `upgrade.ability`: required for Standard and
   Custom, forbidden for Prototype.
8. `for` is any, position or pitcher; `positions` are fielding positions
   and need `for: position`.
9. `faction` is a known faction; `origin` is not empty.
10. No lore character's name in `name`, `noun` or `description`.
11. Every slot has a Standard type for a position player and for a
    pitcher, and every rarity has a type for each.
12. `custom-words.txt`: 40-120 unique entries, 3-14 characters, letters,
    spaces and hyphens, each word capitalised. `model-suffixes.txt`: 10-40
    unique entries, 1-10 characters.

Descriptions reference the lore and never explain it (`lore.md` §0.3).
Origins say, with a straight face, who made the thing and how they'd
justify it.
