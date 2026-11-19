// Envelopes for tests, built from the Go-generated sample events.

import { sampleEvents } from '@/types/events.sample'
import type { EngineEvent } from '@/types/events'

/** envelope returns a pitch (or the given type) with seq and gameId set. */
export function envelope(
  seq: number,
  gameId = 'G1',
  type: EngineEvent['type'] = 'pitch',
): EngineEvent {
  const base = sampleEvents.find((e) => e.type === type) ?? sampleEvents[0]!
  return { ...base, gameId, seq, state: { ...base.state, balls: seq % 4 } } as EngineEvent
}
