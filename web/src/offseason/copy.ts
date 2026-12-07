// The offseason copy (E23.4): every phrase the Offseason page (E23.1), the
// sealed blocks (E17.3) and the history on team and player pages (E23.3)
// share, built from API data. One neutral voice; it names the Audit, the
// ledger, crowns and the Hopper and never explains them (lore §0.3): no
// reasons, no backstory, no tooltip or glossary text. Pure functions.

import type { ChangeDTO, GearChangeDTO, PlayerRef, TeamRef } from '@/types/api'
import { pitchLabel } from '@/game/ratings'

/** the sealed notice's mono label (E17.3) */
export const LEDGER_SEALED = 'THE LEDGER IS SEALED.'
/** the short sealed form, where a notice won't fit (a tile, a card) */
export const SEALED_UNTIL_AUDIT = 'Sealed until the Audit.'
export const ACCORDS_OBSERVED = 'THE ACCORDS ARE OBSERVED.'
export const THIRD_CROWN = 'Third crown. The Hopper calls.'
export const HOPPER_SKIPS_ITEM = 'No item this week. The Hopper calls.'

/**
 * sealedLine("This season's numbers", "Saturday at 00:00 UTC") →
 * "This season's numbers are sealed until the Audit. It opens Saturday at
 * 00:00 UTC." The second sentence only with a time; `singular` for a
 * singular subject ("This season's game log is sealed…").
 */
export function sealedLine(what: string, opens = '', singular = false): string {
  const line = `${what} ${singular ? 'is' : 'are'} sealed until the Audit.`
  return opens ? `${line} It opens ${opens}.` : line
}

/** "OmniDyne Ironclads" (TeamRef city + name) */
export function teamName(t: TeamRef): string {
  return `${t.city} ${t.name}`
}

/** "the Gulp City Snackhawks'" / "the Helios Blackout's" */
export function teamPossessive(t: TeamRef): string {
  const name = teamName(t)
  return `the ${name}${name.endsWith('s') ? "'" : "'s"}`
}

/**
 * 1: "The OmniDyne Ironclads take the crown." 2: "A second crown for the
 * OmniDyne Ironclads." 3: "A third crown for the OmniDyne Ironclads. " +
 * THIRD_CROWN. "" for no crown.
 */
export function crownLine(t: TeamRef, crowns: number): string {
  if (crowns < 1) return ''
  if (crowns === 1) return `The ${teamName(t)} take the crown.`
  if (crowns === 2) return `A second crown for the ${teamName(t)}.`
  return `A third crown for the ${teamName(t)}. ${THIRD_CROWN}`
}

/** "FROM THE HOPPER: Rex 'The Piston' Calloway, last seen with the OmniDyne Ironclads in Season 3." */
export function fromHopperLine(player: PlayerRef, lastTeam: TeamRef, seasonNumber: number): string {
  return `FROM THE HOPPER: ${player.displayName}, last seen with the ${teamName(lastTeam)} in Season ${seasonNumber}.`
}

const COUNT_WORDS = ['Zero', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine']

/**
 * "Nine new faces for the Dreamdeck Snoozers." plus " One of them is back
 * from the Hopper." / " Two of them are back from the Hopper." with returns.
 */
export function newFacesLine(t: TeamRef, returns: number): string {
  const line = `Nine new faces for the ${teamName(t)}.`
  if (returns <= 0) return line
  const n = COUNT_WORDS[returns] ?? String(returns)
  return `${line} ${n} of them ${returns === 1 ? 'is' : 'are'} back from the Hopper.`
}

/** a full name without the nickname: "Rex Calloway" */
function shortName(p: PlayerRef): string {
  return p.firstName || p.lastName ? `${p.firstName} ${p.lastName}`.trim() : p.displayName
}

function capitalise(s: string): string {
  return s.charAt(0).toUpperCase() + s.slice(1)
}

/**
 * "the Gulp City Snackhawks' Rex Calloway": gear lines name the player
 * without a nickname, so a line naming a team, a player, a piece and
 * another team stays within 120 characters.
 */
function holder(src: GearChangeDTO['to']): string {
  if (!src) return 'the league'
  return src.player
    ? `${teamPossessive(src.team)} ${shortName(src.player)}`
    : `the ${teamName(src.team)}`
}

/** gearSentence is gearLine before the first letter is capitalised. */
function gearSentence(g: GearChangeDTO): string {
  const to = holder(g.to)
  // The other team by its name alone, so a line naming two teams stays short.
  const fromTeam = g.from ? ` from the ${g.from.team.name}` : ''
  switch (g.kind) {
    case 'granted':
      return `${to} receives ${g.name}.`
    case 'crafted':
      return `${to} crafts ${g.name}.`
    case 'upgraded':
      return `${to} has ${g.name} upgraded.`
    case 'claimed':
      return `${to} claims ${g.name} from the Lost & Found.`
    case 'stolen':
      return `${to} steals ${g.name}${fromTeam}.`
    case 'seized':
      return `${to} seizes ${g.name}${fromTeam}.`
    case 'repossessed':
      return `${to} repossesses ${g.name}${fromTeam}.`
    case 'handed_down':
      return g.from?.player && g.to?.player
        ? `${holder(g.from)} hands ${g.name} down to ${shortName(g.to.player)}.`
        : `${to} is handed down ${g.name}.`
    case 'lost':
      return `${g.name} goes to the Lost & Found.`
  }
}

/**
 * One line per gear change: "The Gulp City Snackhawks' Rex Calloway
 * receives Hot Sauce's Thunderclap Bat." (crafts, has … upgraded, claims …
 * from the Lost & Found, steals … from the Blackout, seizes … from the …
 * (a Settlement), repossesses … from the …, hands … down to …,
 * "… goes to the Lost & Found.").
 */
export function gearLine(g: GearChangeDTO): string {
  return capitalise(gearSentence(g))
}

/**
 * "A CUSTOM PIECE: the Gulp City Snackhawks' Rex Calloway receives Hot
 * Sauce's Thunderclap Bat." / "A PROTOTYPE: …"; a Standard
 * piece gets gearLine only.
 */
export function rarePieceLine(g: GearChangeDTO): string {
  if (g.rarity === 'custom') return `A CUSTOM PIECE: ${gearSentence(g)}`
  if (g.rarity === 'prototype') return `A PROTOTYPE: ${gearSentence(g)}`
  return gearLine(g)
}

/** an attribute key as words: "ArmStrength" → "Arm Strength", "AvoidK" → "Avoid K" */
export function attrLabel(key: string): string {
  return key.replace(/([a-z])([A-Z])/g, '$1 $2')
}

function signed(n: number): string {
  return n >= 0 ? `+${n}` : `−${Math.abs(n)}`
}

/** "Rex Calloway forgets Night Owl." */
export function forgetsLine(player: PlayerRef, ability: string): string {
  return `${shortName(player)} forgets ${ability}.`
}

/**
 * "Rex Calloway: Contact +5"; ability: "Rex Calloway learns Moonshot";
 * forget: forgetsLine; pitch: "Rex Calloway adds a Slider (grade 52)", or
 * "Rex Calloway: Slider +8 (grade 60)" for a pitch already thrown;
 * position: "Rex Calloway moves to SS"; lineup: "A new batting order"
 * (": Calloway, Okafor, …" when the order changed); anything else:
 * "<player>: <label> <detail>".
 */
export function changeLine(c: ChangeDTO): string {
  const who = c.player ? shortName(c.player) : ''
  const prefix = who ? `${who}: ` : ''
  switch (c.kind) {
    case 'attribute':
      return `${prefix}${attrLabel(c.label)} ${signed(c.delta ?? 0)}`
    case 'ability':
      return who ? `${who} learns ${c.label}` : c.label
    case 'forget':
      return c.player ? forgetsLine(c.player, c.label) : `Forgets ${c.label}.`
    case 'pitch': {
      const pitch = pitchLabel(c.label)
      const grade = c.detail ? ` (${c.detail})` : ''
      if (c.delta) return `${prefix}${pitch} ${signed(c.delta)}${grade}`
      return `${who || 'The team'} adds ${/^[AEIOU]/i.test(pitch) ? 'an' : 'a'} ${pitch}${grade}`
    }
    case 'position':
      return `${who || 'A player'} moves to ${c.label}${c.detail ? ` (${c.detail})` : ''}`
    case 'lineup':
      return c.detail ? `A new batting order: ${c.detail}` : 'A new batting order'
    default:
      return `${prefix}${[c.label, c.detail].filter(Boolean).join(' ')}`
  }
}

/** "Next season's sky: Warning-Light Red" */
export function skyLine(name: string): string {
  return `Next season's sky: ${name}`
}

/** "Upheld." / "Dismissed." */
export function verdictWord(outcome: 'upheld' | 'dismissed'): string {
  return outcome === 'upheld' ? 'Upheld.' : 'Dismissed.'
}
