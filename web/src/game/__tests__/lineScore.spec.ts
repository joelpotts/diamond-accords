// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { applyEvent, cloneLineScore, fromApi, seedFromEvents } from '../lineScore'
import { fixtureBox, fixtureEvents } from './fixture'
import type { GameDTO } from '@/types/api'

describe('line score', () => {
  it("built from all the events equals the server's", () => {
    const m = seedFromEvents(fixtureEvents)
    expect(m.innings.away).toEqual(fixtureBox.lineScore[0])
    expect(m.innings.home).toEqual(fixtureBox.lineScore[1])
    const [a, h] = fixtureBox.totals
    expect(m.totals.away).toEqual({ r: a!.r, h: a!.h, e: a!.e })
    expect(m.totals.home).toEqual({ r: h!.r, h: h!.h, e: h!.e })
  })

  it('a REST seed plus the later events equals the whole', () => {
    const cut = 300
    const before = seedFromEvents(fixtureEvents.slice(0, cut))
    const dto = {
      lineScore: { away: before.innings.away, home: before.innings.home },
      rhe: before.totals,
      state: fixtureEvents[cut - 1]!.state,
      asOfSeq: cut,
    } as unknown as GameDTO
    const m = cloneLineScore(fromApi(dto))
    let prev = dto.state
    for (const ev of fixtureEvents.slice(cut)) {
      applyEvent(m, ev, prev)
      prev = ev.state
    }
    expect(m).toEqual(seedFromEvents(fixtureEvents))
  })
})
