// The play-by-play feed's model (E7.4): events become feed items, with a
// separator at each half-inning. Built incrementally: append only the
// events newer than the last one seen.

import type { EngineEvent, Half } from '@/types/events'
import { inningLabel } from '@/utils/format'

export interface SeparatorItem {
  kind: 'separator'
  key: string
  inning: number
  half: Half
  label: string
}

export interface EventItem {
  kind: 'event'
  key: string
  seq: number
  type: EngineEvent['type']
  imp: number
  /** the play, and the colour line when the narration has one */
  action: string
  color?: string
  /** a small label for custom events: "Weather", "Ability: Clutch Gene" */
  badge?: string
  /** an ability_triggered event's ability (E9.5): shown as its badge */
  ability?: { id: string; name: string; polarity: 'positive' | 'negative' }
  /** the score after the event, when it changed */
  score?: { away: number; home: number }
}

/** abilityOf reads the ability off an ability_triggered event (E9.4). */
export function abilityOf(ev: EngineEvent): EventItem['ability'] {
  if (ev.type !== 'custom') return undefined
  const p = ev.payload as {
    subtype?: string
    abilityId?: string
    abilityName?: string
    polarity?: string
  }
  if (p.subtype !== 'ability_triggered' || !p.abilityId) return undefined
  return {
    id: p.abilityId,
    name: p.abilityName || p.abilityId,
    polarity: p.polarity === 'negative' ? 'negative' : 'positive',
  }
}

export type FeedItem = SeparatorItem | EventItem

/** badgeFor labels a custom (non-engine) event by its source. */
export function badgeFor(source: string, payload: unknown): string | undefined {
  if (!source || source === 'engine') return undefined
  const [kind, id = ''] = source.split(':', 2)
  const words = (s: string) =>
    s
      .split(/[_-]+/)
      .filter(Boolean)
      .map((w) => w[0]!.toUpperCase() + w.slice(1))
      .join(' ')
  if (kind === 'ability') return `Ability: ${words(id)}`
  const subtype = (payload as { subtype?: unknown } | null)?.subtype
  return words(typeof subtype === 'string' ? subtype : id) || 'Event'
}

/** FeedModel holds items oldest first; append adds the events after the last. */
export class FeedModel {
  items: FeedItem[] = []
  lastSeq = 0
  private half: string | null = null
  private score: { away: number; home: number } | null = null

  /** append adds the events newer than lastSeq (in order); returns the new event items. */
  append(events: readonly EngineEvent[]): EventItem[] {
    const added: EventItem[] = []
    for (const ev of events) {
      if (ev.seq <= this.lastSeq) continue
      this.lastSeq = ev.seq
      const half = `${ev.simTime.inning}-${ev.simTime.half}`
      if (
        ev.type === 'inning_start' ||
        (half !== this.half && ev.type !== 'game_start' && ev.type !== 'lineups_announced')
      ) {
        if (half !== this.half) {
          this.items.push({
            kind: 'separator',
            key: `sep-${half}`,
            inning: ev.simTime.inning,
            half: ev.simTime.half,
            label: inningLabel(ev.simTime.inning, ev.simTime.half),
          })
          this.half = half
        }
      }
      const before = this.score
      const after = { away: ev.state.score.away, home: ev.state.score.home }
      this.score = after
      const narration = ev.narration?.trim()
      if (!narration) continue
      const [action = '', ...rest] = narration.split('\n')
      const item: EventItem = {
        kind: 'event',
        key: String(ev.seq),
        seq: ev.seq,
        type: ev.type,
        imp: ev.importance,
        action,
        color: rest.join(' ').trim() || undefined,
        badge: badgeFor(ev.source, ev.payload),
        ability: abilityOf(ev),
        score:
          before && (before.away !== after.away || before.home !== after.home) ? after : undefined,
      }
      this.items.push(item)
      added.push(item)
    }
    return added
  }
}

/** toFeedItems builds the whole feed at once (oldest first). */
export function toFeedItems(events: readonly EngineEvent[]): FeedItem[] {
  const m = new FeedModel()
  m.append(events)
  return m.items
}
