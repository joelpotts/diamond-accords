// @vitest-environment node
import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import type { EngineEvent } from '../events'
import { sampleEvents } from '../events.sample'

// The fixture lives outside web/ (docs/examples), where Vite won't import
// from, so read it from disk.
const ndjson = readFileSync(
  new URL('../../../../docs/examples/events-sample.ndjson', import.meta.url),
  'utf8',
)

describe('event contract fixtures', () => {
  it('the NDJSON sample matches the type-checked sample', () => {
    const parsed = ndjson
      .trim()
      .split('\n')
      .map((line) => JSON.parse(line) as EngineEvent)
    expect(parsed).toEqual(sampleEvents)
  })

  it('has contiguous seq from 1', () => {
    expect(sampleEvents.map((e) => e.seq)).toEqual(sampleEvents.map((_, i) => i + 1))
  })

  it('narrows the payload on type', () => {
    const events: EngineEvent[] = sampleEvents
    const hr = events.find((e) => e.type === 'home_run')
    if (hr?.type !== 'home_run') throw new Error('no home_run in the sample')
    // Compiles only because narrowing `type` narrowed `payload` to HomeRun.
    expect(hr.payload.distance).toBeGreaterThan(400)
    expect(hr.importance).toBe(3)
  })
})
