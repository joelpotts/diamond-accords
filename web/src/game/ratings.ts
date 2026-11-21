// The visible ratings a player page shows (E12.4). A zero or absent rating
// does not apply to the player (a shortstop has no Pitching, a non-catcher
// no Catching), so it is left out. Stamina is never shown: there is no
// fatigue, so it has no effect and would mislead.

export interface RatingRow {
  key: RatingKey
  label: string
  value: number
}

export type RatingKey =
  'overall' | 'batting' | 'power' | 'running' | 'fielding' | 'catching' | 'pitching'

/** The display order. */
const ORDER: readonly { key: RatingKey; label: string }[] = [
  { key: 'overall', label: 'Overall' },
  { key: 'batting', label: 'Batting' },
  { key: 'power', label: 'Power' },
  { key: 'running', label: 'Running' },
  { key: 'fielding', label: 'Fielding' },
  { key: 'catching', label: 'Catching' },
  { key: 'pitching', label: 'Pitching' },
]

/** applicableRatings keeps the ratings above 0, in display order, never stamina. */
export function applicableRatings(v: object | null | undefined): RatingRow[] {
  if (!v) return []
  const values = v as Record<string, unknown>
  const out: RatingRow[] = []
  for (const { key, label } of ORDER) {
    const value = values[key]
    if (typeof value === 'number' && Number.isFinite(value) && value > 0) {
      out.push({ key, label, value })
    }
  }
  return out
}

const PITCH_LABELS: Record<string, string> = {
  FourSeam: 'Four-seam fastball',
  Sinker: 'Sinker',
  Cutter: 'Cutter',
  Slider: 'Slider',
  Curve: 'Curveball',
  Changeup: 'Changeup',
  Splitter: 'Splitter',
  Knuckle: 'Knuckleball',
}

/** pitchLabel names a pitch kind as the API sends it ("FourSeam" → "Four-seam fastball"). */
export function pitchLabel(kind: string): string {
  return PITCH_LABELS[kind] ?? kind
}

/**
 * ratingVerdict words a 1-100 rating against the league average of 50:
 * Great from 70, Above average from 55, Average from 45, Below average
 * from 30, else Poor.
 */
export function ratingVerdict(v: number): string {
  if (v >= 70) return 'Great'
  if (v >= 55) return 'Above average'
  if (v >= 45) return 'Average'
  if (v >= 30) return 'Below average'
  return 'Poor'
}
