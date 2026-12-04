import { describe, expect, it } from 'vitest'
import { effectText, showsSerial, slotRows } from '../gearFormat'
import { heldGear } from '@/test/gearFixtures'

describe('gearFormat', () => {
  it('writes the effect: bonuses largest first, then a Prototype ability', () => {
    const [bat, glove] = heldGear()
    expect(effectText(bat!)).toBe('Power +4 · Gap +2')
    expect(effectText(glove!)).toBe('ArmStrength +4 · ArmAccuracy +2 · Cannon Arm')
  })

  it('lists the three slots in order, empty ones without a piece', () => {
    const rows = slotRows(heldGear())
    expect(rows.map((r) => r.label)).toEqual(['Bat', 'Glove', 'Kit'])
    expect(rows.map((r) => r.piece?.serial)).toEqual([
      'piston-bat-0042',
      'recoil-glove-0001',
      undefined,
    ])
    expect(slotRows([]).every((r) => r.piece === undefined)).toBe(true)
  })

  it('shows the serial name only under a Custom or Prototype name', () => {
    expect(showsSerial({ rarity: 'standard' })).toBe(false)
    expect(showsSerial({ rarity: 'custom' })).toBe(true)
    expect(showsSerial({ rarity: 'prototype' })).toBe(true)
  })
})
