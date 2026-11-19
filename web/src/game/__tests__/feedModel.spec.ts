// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { FeedModel, abilityOf, badgeFor, toFeedItems } from '../feedModel'
import { fixtureEvents } from './fixture'
import type { EngineEvent } from '@/types/events'

describe('feed model', () => {
  const items = toFeedItems(fixtureEvents)

  it('has one separator per half-inning, in order', () => {
    const seps = items.filter((i) => i.kind === 'separator').map((i) => i.label)
    const halves = new Set(
      fixtureEvents
        .filter((e) => e.type === 'inning_start')
        .map((e) => `${e.simTime.inning}-${e.simTime.half}`),
    )
    expect(seps).toHaveLength(halves.size)
    expect(seps.slice(0, 3)).toEqual(['Top 1st', 'Bottom 1st', 'Top 2nd'])
    expect(new Set(seps).size).toBe(seps.length)
  })

  it('puts each play after its half-inning separator', () => {
    let half = ''
    const misplaced: number[] = []
    for (const it of items) {
      if (it.kind === 'separator') {
        half = `${it.inning}-${it.half}`
        continue
      }
      const ev = fixtureEvents.find((e) => e.seq === it.seq)!
      const own = `${ev.simTime.inning}-${ev.simTime.half}`
      if (ev.type !== 'game_start' && ev.type !== 'lineups_announced' && own !== half)
        misplaced.push(ev.seq)
    }
    expect(misplaced).toEqual([])
  })

  it('skips events without narration and splits the colour line', () => {
    const withText = fixtureEvents.filter((e) => e.narration?.trim()).length
    expect(items.filter((i) => i.kind === 'event')).toHaveLength(withText)
    const ev = {
      ...fixtureEvents[5]!,
      seq: 1,
      narration: 'Gone!\nThe crowd goes wild.',
    } as EngineEvent
    const [first] = toFeedItems([ev]).filter((i) => i.kind === 'event')
    expect(first).toMatchObject({ action: 'Gone!', color: 'The crowd goes wild.' })
  })

  it('marks score changes with the new score', () => {
    const scored = items.filter((i) => i.kind === 'event' && i.score)
    const finalScore = fixtureEvents[fixtureEvents.length - 1]!.state.score
    expect(scored.length).toBeGreaterThan(0)
    const last = scored[scored.length - 1]!
    expect(last.kind === 'event' && last.score).toEqual(finalScore)
  })

  it('appends incrementally with the same result as a full build', () => {
    const m = new FeedModel()
    for (let i = 0; i < fixtureEvents.length; i += 37) m.append(fixtureEvents.slice(0, i + 37))
    expect(m.items).toEqual(items)
    expect(m.append(fixtureEvents)).toEqual([]) // nothing new
  })

  it('badges custom events', () => {
    expect(badgeFor('engine', {})).toBeUndefined()
    expect(badgeFor('ability:clutch_gene', {})).toBe('Ability: Clutch Gene')
    expect(badgeFor('hook:weather', {})).toBe('Weather')
    expect(badgeFor('hook:chaos', { subtype: 'animal_on_field' })).toBe('Animal On Field')
  })
})

describe('abilityOf', () => {
  const custom = (payload: object) =>
    ({ type: 'custom', source: 'ability:x', payload }) as unknown as Parameters<typeof abilityOf>[0]
  it('reads an ability_triggered event, and only that', () => {
    expect(
      abilityOf(
        custom({
          subtype: 'ability_triggered',
          abilityId: 'night_owl',
          abilityName: 'Night Owl',
          polarity: 'positive',
        }),
      ),
    ).toEqual({ id: 'night_owl', name: 'Night Owl', polarity: 'positive' })
    expect(
      abilityOf(custom({ subtype: 'ability_triggered', abilityId: 'x', polarity: 'negative' })),
    ).toEqual({
      id: 'x',
      name: 'x',
      polarity: 'negative',
    })
    expect(abilityOf(custom({ subtype: 'flavor_event' }))).toBeUndefined()
    expect(abilityOf({ type: 'pitch', payload: {} } as never)).toBeUndefined()
  })
})
