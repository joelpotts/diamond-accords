import { describe, expect, it } from 'vitest'
import {
  cycleMayChange,
  isRare,
  offseasonSeasons,
  pickOffseasonSeason,
  pickView,
  splitGear,
} from '../reveal'
import { AUDIT, OFF_SEASONS, REVEAL, offCycle } from '@/test/offseasonFixtures'
import type { GearChangeDTO, SeasonDTO } from '@/types/api'

describe('pickOffseasonSeason', () => {
  it("the cycle's season once its Audit has run", () => {
    expect(pickOffseasonSeason(offCycle('audited'), OFF_SEASONS)).toBe('S2')
    expect(pickOffseasonSeason(offCycle('revealed'), OFF_SEASONS)).toBe('S2')
  })

  it('before the Audit, the newest completed season but the one waiting', () => {
    expect(pickOffseasonSeason(offCycle('closed'), OFF_SEASONS)).toBe('S1')
    expect(pickOffseasonSeason(offCycle('running', 'S3'), OFF_SEASONS)).toBe('S2')
  })

  it('without a cycle, the newest completed season; none: ""', () => {
    expect(pickOffseasonSeason(undefined, OFF_SEASONS)).toBe('S2')
    expect(pickOffseasonSeason({ enabled: false }, OFF_SEASONS)).toBe('S2')
    const running: SeasonDTO[] = [{ ...OFF_SEASONS[2]!, status: 'running' }]
    expect(pickOffseasonSeason(offCycle('running', 'S3'), running)).toBe('')
    expect(pickOffseasonSeason(offCycle('closed', 'S1'), [OFF_SEASONS[0]!])).toBe('')
  })

  it('lists completed seasons newest first', () => {
    expect(offseasonSeasons(OFF_SEASONS).map((s) => s.id)).toEqual(['S2', 'S1'])
  })
})

describe('pickView', () => {
  const both = { season: { id: 'S2', number: 2 }, audit: AUDIT, reveal: REVEAL }
  const auditOnly = { ...both, reveal: null }
  it('the Reveal once it is out, else the Audit', () => {
    expect(pickView(both, '')).toBe('reveal')
    expect(pickView(auditOnly, '')).toBe('audit')
    expect(pickView(undefined, '')).toBe('audit')
  })
  it('the asked-for view when it exists', () => {
    expect(pickView(both, 'audit')).toBe('audit')
    expect(pickView(auditOnly, 'reveal')).toBe('audit')
    expect(pickView(both, 'nonsense')).toBe('reveal')
  })
})

describe('gear order', () => {
  const g = (rarity: GearChangeDTO['rarity'], serial: string): GearChangeDTO => ({
    kind: 'granted',
    serial,
    name: serial,
    rarity,
    slot: 'bat',
    bonuses: [],
  })
  it('Custom and Prototype first, each group in ledger order', () => {
    const gear = [g('standard', 'a'), g('prototype', 'b'), g('standard', 'c'), g('custom', 'd')]
    const { rare, standard } = splitGear(gear)
    expect(rare.map((x) => x.serial)).toEqual(['b', 'd'])
    expect(standard.map((x) => x.serial)).toEqual(['a', 'c'])
    expect(isRare(g('standard', 'x'))).toBe(false)
  })
})

describe('cycleMayChange', () => {
  it('only while a step is still to publish', () => {
    expect(cycleMayChange(offCycle('closed'))).toBe(true)
    expect(cycleMayChange(offCycle('audited'))).toBe(true)
    expect(cycleMayChange(offCycle('revealed'))).toBe(false)
    expect(cycleMayChange(offCycle('running'))).toBe(false)
    expect(cycleMayChange(undefined)).toBe(false)
  })
})
