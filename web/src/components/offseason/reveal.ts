// The Offseason page's pure helpers (E23.1): which offseason to show, which
// view by default, and the order of a team's gear in its Reveal card.

import type {
  CycleState,
  GearChangeDTO,
  OffseasonDTO,
  PublicCycleDTO,
  SeasonDTO,
} from '@/types/api'

export type OffseasonView = 'audit' | 'reveal'

/** the cycle states in which the cycle's own season has an Audit */
const AUDITED: readonly CycleState[] = ['audited', 'revealed']

/** the cycle still has a step to publish, so the page refetches it */
export function cycleMayChange(cycle: PublicCycleDTO | undefined): boolean {
  return cycle?.state === 'closed' || cycle?.state === 'audited'
}

/**
 * pickOffseasonSeason is the offseason to show when ?season= asks for none:
 * the cycle's season once its Audit has run, else the newest completed
 * season other than one still waiting for its Audit. '' when there is none.
 */
export function pickOffseasonSeason(
  cycle: PublicCycleDTO | undefined,
  seasons: readonly SeasonDTO[],
): string {
  if (cycle?.seasonId && AUDITED.includes(cycle.state as CycleState)) return cycle.seasonId
  const waiting = cycle?.state === 'closed' ? cycle.seasonId : undefined
  const done = seasons
    .filter((s) => s.status === 'completed' && s.id !== waiting)
    .sort(
      (a, b) =>
        (b.number ?? 0) - (a.number ?? 0) ||
        (b.startsAt ?? '').localeCompare(a.startsAt ?? '') ||
        b.id.localeCompare(a.id),
    )
  return done[0]?.id ?? ''
}

/** the completed seasons for the picker, newest first */
export function offseasonSeasons(seasons: readonly SeasonDTO[]): SeasonDTO[] {
  return seasons
    .filter((s) => s.status === 'completed')
    .sort(
      (a, b) =>
        (b.number ?? 0) - (a.number ?? 0) ||
        (b.startsAt ?? '').localeCompare(a.startsAt ?? '') ||
        b.id.localeCompare(a.id),
    )
}

/**
 * pickView: the asked-for view when it exists, else the Reveal once it
 * is out, else the Audit.
 */
export function pickView(off: OffseasonDTO | undefined, asked: string): OffseasonView {
  if (asked === 'audit' && off?.audit) return 'audit'
  if (asked === 'reveal' && off?.reveal) return 'reveal'
  return off?.reveal ? 'reveal' : 'audit'
}

/** a Custom or Prototype piece: it leads the team's card with its own line */
export function isRare(g: GearChangeDTO): boolean {
  return g.rarity === 'custom' || g.rarity === 'prototype'
}

/** splitGear: the rare pieces first (in ledger order), then the Standard ones. */
export function splitGear(gear: readonly GearChangeDTO[]): {
  rare: GearChangeDTO[]
  standard: GearChangeDTO[]
} {
  return { rare: gear.filter(isRare), standard: gear.filter((g) => !isRare(g)) }
}
