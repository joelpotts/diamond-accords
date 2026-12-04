// Pure formatting for gear (E20.3): a piece's effect, its slot's label and
// the rarity badge's text. No attribute values: bonuses are amounts.
import type { GearDTO, GearRarity, GearSlot } from '../../types/api'

/** "Power +4 · Gap +2", plus the ability for a Prototype ("· Cannon Arm"). */
export function effectText(g: Pick<GearDTO, 'bonuses' | 'ability'>): string {
  const parts = g.bonuses.map((b) => `${b.attr} ${b.amount >= 0 ? '+' : ''}${b.amount}`)
  if (g.ability) parts.push(g.ability.name)
  return parts.join(' · ')
}

export const SLOT_LABEL: Record<GearSlot, string> = { bat: 'Bat', glove: 'Glove', kit: 'Kit' }

export const RARITY_LABEL: Record<GearRarity, string> = {
  standard: 'Standard',
  custom: 'Custom',
  prototype: 'Prototype',
}

/** The three slots in order, each with the player's piece or undefined. */
export function slotRows(gear: GearDTO[]): { slot: GearSlot; label: string; piece?: GearDTO }[] {
  return (['bat', 'glove', 'kit'] as const).map((slot) => ({
    slot,
    label: SLOT_LABEL[slot],
    piece: gear.find((g) => g.slot === slot),
  }))
}

/** A Custom or Prototype piece shows its serial name under its own name. */
export function showsSerial(g: Pick<GearDTO, 'rarity'>): boolean {
  return g.rarity !== 'standard'
}
