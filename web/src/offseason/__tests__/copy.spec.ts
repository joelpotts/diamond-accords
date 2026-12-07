import { describe, expect, it } from 'vitest'
import type { ChangeDTO, GearChangeDTO, PlayerRef, TeamRef } from '@/types/api'
import {
  ACCORDS_OBSERVED,
  HOPPER_SKIPS_ITEM,
  LEDGER_SEALED,
  SEALED_UNTIL_AUDIT,
  THIRD_CROWN,
  attrLabel,
  changeLine,
  crownLine,
  forgetsLine,
  fromHopperLine,
  gearLine,
  newFacesLine,
  rarePieceLine,
  sealedLine,
  skyLine,
  teamName,
  teamPossessive,
  verdictWord,
} from '../copy'

const team = (city: string, name: string): TeamRef => ({
  id: name,
  abbrev: 'XXX',
  city,
  name,
  colors: ['#808080', '#000000'],
})
const player = (first: string, last: string, nick = ''): PlayerRef => ({
  id: `p_${last}`,
  firstName: first,
  lastName: last,
  displayName: nick ? `${first} "${nick}" ${last}` : `${first} ${last}`,
})

const ironclads = team('OmniDyne', 'Ironclads')
const snackhawks = team('Gulp City', 'Snackhawks')
const blackout = team('Helios', 'Blackout')
// A second, longer pair for the 120-character rule (rendered like
// TestContentStyle's fixtures: ordinary generated names, not the limits).
const longTeam = team('Dreamdeck', 'Snoozers')
const rex = player('Rex', 'Calloway', 'The Piston')
const longPlayer = player('Bartholomew', 'Lindqvist', 'Night Shift')

const gear = (g: Partial<GearChangeDTO>): GearChangeDTO => ({
  kind: 'granted',
  serial: 'piston-bat-0042',
  name: "Hot Sauce's Thunderclap Bat",
  rarity: 'standard',
  slot: 'bat',
  bonuses: [],
  ...g,
})

describe('offseason copy', () => {
  it('names teams', () => {
    expect(teamName(ironclads)).toBe('OmniDyne Ironclads')
    expect(teamPossessive(snackhawks)).toBe("the Gulp City Snackhawks'")
    expect(teamPossessive(blackout)).toBe("the Helios Blackout's")
  })

  it('words crowns', () => {
    expect(crownLine(ironclads, 0)).toBe('')
    expect(crownLine(ironclads, 1)).toBe('The OmniDyne Ironclads take the crown.')
    expect(crownLine(ironclads, 2)).toBe('A second crown for the OmniDyne Ironclads.')
    expect(crownLine(ironclads, 3)).toBe(
      'A third crown for the OmniDyne Ironclads. Third crown. The Hopper calls.',
    )
  })

  it('words the Hopper', () => {
    expect(fromHopperLine(rex, ironclads, 3)).toBe(
      'FROM THE HOPPER: Rex "The Piston" Calloway, last seen with the OmniDyne Ironclads in Season 3.',
    )
    const snoozers = team('Dreamdeck', 'Snoozers')
    expect(newFacesLine(snoozers, 0)).toBe('Nine new faces for the Dreamdeck Snoozers.')
    expect(newFacesLine(snoozers, 1)).toBe(
      'Nine new faces for the Dreamdeck Snoozers. One of them is back from the Hopper.',
    )
    expect(newFacesLine(snoozers, 2)).toBe(
      'Nine new faces for the Dreamdeck Snoozers. Two of them are back from the Hopper.',
    )
  })

  it('words gear', () => {
    const to = { team: snackhawks, player: rex }
    const from = { team: blackout, player: player('Ana', 'Lindqvist') }
    expect(rarePieceLine(gear({ rarity: 'custom', to }))).toBe(
      `A CUSTOM PIECE: the Gulp City Snackhawks' Rex Calloway receives Hot Sauce's Thunderclap Bat.`,
    )
    expect(rarePieceLine(gear({ rarity: 'prototype', kind: 'crafted', to }))).toMatch(
      /^A PROTOTYPE: the Gulp City/,
    )
    expect(rarePieceLine(gear({ to }))).toBe(gearLine(gear({ to })))
    const lines: Record<GearChangeDTO['kind'], string> = {
      granted: `The Gulp City Snackhawks' Rex Calloway receives Hot Sauce's Thunderclap Bat.`,
      crafted: `The Gulp City Snackhawks' Rex Calloway crafts Hot Sauce's Thunderclap Bat.`,
      upgraded: `The Gulp City Snackhawks' Rex Calloway has Hot Sauce's Thunderclap Bat upgraded.`,
      claimed: `The Gulp City Snackhawks' Rex Calloway claims Hot Sauce's Thunderclap Bat from the Lost & Found.`,
      stolen: `The Gulp City Snackhawks' Rex Calloway steals Hot Sauce's Thunderclap Bat from the Blackout.`,
      seized: `The Gulp City Snackhawks' Rex Calloway seizes Hot Sauce's Thunderclap Bat from the Blackout.`,
      repossessed: `The Gulp City Snackhawks' Rex Calloway repossesses Hot Sauce's Thunderclap Bat from the Blackout.`,
      handed_down: `The Helios Blackout's Ana Lindqvist hands Hot Sauce's Thunderclap Bat down to Rex Calloway.`,
      lost: `Hot Sauce's Thunderclap Bat goes to the Lost & Found.`,
    }
    const got = Object.fromEntries(
      Object.keys(lines).map((kind) => [
        kind,
        gearLine(
          gear({ kind: kind as GearChangeDTO['kind'], to: kind === 'lost' ? undefined : to, from }),
        ),
      ]),
    )
    expect(got).toEqual(lines)
  })

  it('words changes', () => {
    const c = (x: Partial<ChangeDTO>): ChangeDTO => ({
      kind: 'attribute',
      label: 'Contact',
      player: rex,
      ...x,
    })
    expect(changeLine(c({ delta: 5 }))).toBe('Rex Calloway: Contact +5')
    expect(changeLine(c({ label: 'ArmStrength', delta: -4 }))).toBe('Rex Calloway: Arm Strength −4')
    expect(changeLine(c({ kind: 'ability', label: 'Moonshot' }))).toBe(
      'Rex Calloway learns Moonshot',
    )
    expect(changeLine(c({ kind: 'forget', label: 'Night Owl' }))).toBe(
      'Rex Calloway forgets Night Owl.',
    )
    expect(forgetsLine(rex, 'Night Owl')).toBe('Rex Calloway forgets Night Owl.')
    expect(changeLine(c({ kind: 'pitch', label: 'Slider', detail: 'grade 52' }))).toBe(
      'Rex Calloway adds a Slider (grade 52)',
    )
    expect(changeLine(c({ kind: 'pitch', label: 'FourSeam', detail: 'grade 40' }))).toBe(
      'Rex Calloway adds a Four-seam fastball (grade 40)',
    )
    expect(changeLine(c({ kind: 'pitch', label: 'Slider', detail: 'grade 60', delta: 8 }))).toBe(
      'Rex Calloway: Slider +8 (grade 60)',
    )
    expect(changeLine(c({ kind: 'position', label: 'SS' }))).toBe('Rex Calloway moves to SS')
    expect(changeLine(c({ kind: 'lineup', label: 'Batting order', player: undefined }))).toBe(
      'A new batting order',
    )
    expect(changeLine(c({ kind: 'bats', label: 'Bats', detail: 'L' }))).toBe('Rex Calloway: Bats L')
    expect(changeLine(c({ kind: 'none', label: 'No change', player: undefined }))).toBe('No change')
    expect(attrLabel('AvoidK')).toBe('Avoid K')
  })

  it('has the fixed phrases', () => {
    expect(LEDGER_SEALED).toBe('THE LEDGER IS SEALED.')
    expect(SEALED_UNTIL_AUDIT).toBe('Sealed until the Audit.')
    expect(ACCORDS_OBSERVED).toBe('THE ACCORDS ARE OBSERVED.')
    expect(THIRD_CROWN).toBe('Third crown. The Hopper calls.')
    expect(HOPPER_SKIPS_ITEM).toBe('No item this week. The Hopper calls.')
    expect(skyLine('Warning-Light Red')).toBe("Next season's sky: Warning-Light Red")
    expect(verdictWord('upheld')).toBe('Upheld.')
    expect(verdictWord('dismissed')).toBe('Dismissed.')
  })
})

// Every string the module can produce, with ordinary and the longest names.
function everyString(): string[] {
  const out = [LEDGER_SEALED, SEALED_UNTIL_AUDIT, ACCORDS_OBSERVED, THIRD_CROWN, HOPPER_SKIPS_ITEM]
  out.push(
    sealedLine("This season's numbers", 'Saturday at 00:00 UTC'),
    sealedLine('The log', '', true),
  )
  out.push(skyLine('Warning-Light Red'), verdictWord('upheld'), verdictWord('dismissed'))
  const kinds: GearChangeDTO['kind'][] = [
    'granted',
    'crafted',
    'upgraded',
    'claimed',
    'stolen',
    'seized',
    'repossessed',
    'handed_down',
    'lost',
  ]
  const changeKinds: ChangeDTO['kind'][] = [
    'attribute',
    'ability',
    'forget',
    'pitch',
    'bats',
    'position',
    'lineup',
    'none',
  ]
  for (const [t, p] of [
    [ironclads, rex],
    [longTeam, longPlayer],
  ] as const) {
    for (const n of [1, 2, 3]) out.push(crownLine(t, n))
    for (const n of [0, 1, 2, 9]) out.push(newFacesLine(t, n))
    out.push(fromHopperLine(p, t, 12), forgetsLine(p, 'Night Owl'))
    for (const rarity of ['standard', 'custom', 'prototype'] as const) {
      for (const kind of kinds) {
        out.push(
          rarePieceLine(
            gear({
              kind,
              rarity,
              to: { team: t, player: p },
              from: { team: blackout, player: rex },
            }),
          ),
        )
      }
    }
    for (const kind of changeKinds) {
      out.push(changeLine({ kind, player: p, label: 'ArmStrength', delta: 4, detail: 'grade 60' }))
    }
  }
  return out
}

describe('the style guide (as TestContentStyle)', () => {
  const lore = [
    'Kragg',
    'Hydraulix',
    'Splice',
    'Gnash',
    'Vexa',
    'Spectrum',
    'Aurel',
    'Cirrus',
    'Vane',
    'Stratos',
    'Gulpman',
    'Gulpy',
    'Overseer',
    'Ampère',
    'Kernel',
    'Fungo',
    'Segfault',
    'Whiskers',
    'Tusk',
    'Throttle',
    'Malarkey',
    'Rivetti',
  ]
  const strings = everyString()

  it.each(strings)('%s', (s) => {
    expect(s.length).toBeLessThanOrEqual(120)
    expect(s).not.toMatch(/\b(he|she|him|his|her|hers|himself|herself)\b/i)
    expect(s).not.toMatch(/bullpen|reliever|pinch.hit|\brain(s|ed|ing|y)?\b|injur/i)
    expect(s).not.toMatch(/\bbecause\b|faction|origin/i)
    for (const name of lore) expect(s).not.toMatch(new RegExp(`\\b${name}\\b`, 'i'))
  })
})
