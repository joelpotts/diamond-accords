// Wording for Grievances (E21.1): the standings column, the phone details
// and the team page's block. Pure, so it's unit-tested. It states the
// series and the verdict and never explains what a Grievance is.

import type {
  GrievanceDTO,
  GrievanceSeriesDTO,
  GrievanceVerdict,
  StandingsGrievanceDTO,
  TeamRef,
} from '@/types/api'

/** fullName is a team's full name: city (a sponsor or district) then name. */
export const fullName = (t: TeamRef) => `${t.city} ${t.name}`

/** seriesText: the wins of the side named first, then the other's ("3-2"). */
export const seriesText = (wins: number, losses: number) => `${wins}-${losses}`

/** verdictText: "Upheld" or "Dismissed". */
export const verdictText = (v: GrievanceVerdict) => (v === 'upheld' ? 'Upheld' : 'Dismissed')

/** toPlay: "7 to play", or "" when none is left. */
export const toPlay = (remaining: number) => (remaining > 0 ? `${remaining} to play` : '')

/**
 * seriesLine ends a team-page line, the team's wins first: "Series 3-2, 7
 * to play.", "Series 3-2. Upheld." once decided, "Series 3-2." when done.
 */
export function seriesLine(
  wins: number,
  losses: number,
  remaining: number,
  verdict: GrievanceVerdict | null,
): string {
  const s = `Series ${seriesText(wins, losses)}`
  if (verdict) return `${s}. ${verdictText(verdict)}.`
  const left = toPlay(remaining)
  return left ? `${s}, ${left}.` : `${s}.`
}

/** filedSeries: the filing team's view of its own Grievance. */
export const filedSeries = (g: GrievanceDTO) =>
  seriesLine(g.series.plaintiffWins, g.series.defendantWins, g.series.remaining, g.verdict)

/** namedSeries: the defendant's view, its own wins first. */
export const namedSeries = (g: GrievanceDTO) =>
  seriesLine(g.series.defendantWins, g.series.plaintiffWins, g.series.remaining, g.verdict)

/** standingsGrievance: "vs LGV 3-2" for the phone details, "–" for none. */
export const standingsGrievance = (g?: StandingsGrievanceDTO) =>
  g ? `vs ${g.defendant.abbrev} ${seriesOf(g)}` : '–'

/** seriesOf: the plaintiff's series score ("3-2"). */
export const seriesOf = (g: GrievanceSeriesDTO) => seriesText(g.plaintiffWins, g.defendantWins)
