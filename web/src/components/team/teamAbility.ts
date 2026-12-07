// A team ability as the design system's AbilityTag wants it (E23.3): team
// abilities are boons, so always positive. The badge text is its name; its
// description shows on hover, focus and tap.

import type { AbilitySummary } from '@/types/abilities'
import type { TeamAbilityDTO } from '@/types/api'

export function teamAbilitySummary(a: TeamAbilityDTO): AbilitySummary {
  return { id: a.id, name: a.name, description: a.description, polarity: 'positive' }
}

/** "2 crowns" / "1 crown" / "" for screen-reader labels */
export function crownsText(n: number): string {
  return n > 0 ? (n === 1 ? '1 crown' : `${n} crowns`) : ''
}
