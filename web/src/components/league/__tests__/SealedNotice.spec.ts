import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import SealedNotice from '../SealedNotice.vue'
import { sealedLine } from '@/offseason/copy'
import noticeSrc from '../SealedNotice.vue?raw'
import careerSrc from '@/components/player/CareerTable.vue?raw'

const NOW = Date.parse('2026-12-17T12:00:00Z') // a Thursday

describe('SealedNotice (E17.3)', () => {
  it('the label, the line and, with a future Audit, when it opens', () => {
    const w = mount(SealedNotice, { props: { unsealsAt: '2026-12-19T00:00:00Z', now: NOW } })
    expect(w.get('[data-test="sealed"]').attributes('role')).toBe('note')
    expect(w.text()).toBe(
      "THE LEDGER IS SEALED.This season's numbers are sealed until the Audit. It opens Saturday at 00:00 UTC.",
    )
  })

  it('a past or missing Audit drops the second sentence', () => {
    for (const unsealsAt of ['2026-12-12T00:00:00Z', undefined]) {
      const w = mount(SealedNotice, { props: { what: 'Runs', unsealsAt, now: NOW } })
      expect(w.text()).toBe('THE LEDGER IS SEALED.Runs are sealed until the Audit.')
    }
  })

  it('another day and time (a dev cycle)', () => {
    const w = mount(SealedNotice, {
      props: { what: 'The log', singular: true, unsealsAt: '2026-12-17T14:30:00Z', now: NOW },
    })
    expect(w.text()).toContain('The log is sealed until the Audit. It opens Thursday at 14:30 UTC.')
  })

  it('sealedLine', () => {
    expect(sealedLine('X')).toBe('X are sealed until the Audit.')
    expect(sealedLine('X', 'Friday at 09:00 UTC', true)).toBe(
      'X is sealed until the Audit. It opens Friday at 09:00 UTC.',
    )
  })

  it('the new components have no transitions or animations', () => {
    for (const src of [noticeSrc, careerSrc]) {
      expect(src).not.toMatch(/\b(transition|animate|duration)-?/)
      expect(src).not.toContain('<Transition')
    }
  })
})
