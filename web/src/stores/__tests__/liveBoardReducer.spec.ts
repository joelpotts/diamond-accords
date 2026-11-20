import { describe, expect, it } from 'vitest'
import {
  MAX_BIG_PLAYS,
  MAX_LINES,
  newBoardState,
  reduce,
  type LiveBoardState,
} from '../liveBoardReducer'
import type { LiveGameView, LiveSummary, LiveSummaryState, TeamInfo } from '@/types/liveSummary'

const team = (id: string): TeamInfo => ({
  id,
  abbrev: id.toUpperCase(),
  colors: ['#000000', '#ffffff'],
})

function st(over: Partial<LiveSummaryState> = {}): LiveSummaryState {
  return {
    inn: 1,
    half: 'T',
    b: 0,
    st: 0,
    o: 0,
    bases: [0, 0, 0],
    score: [0, 0],
    bat: 'A',
    pit: 'B',
    ...over,
  }
}

function ev(g: string, seq: number, over: Partial<LiveSummary> = {}): LiveSummary {
  return {
    g,
    seq,
    t: 'pitch',
    imp: 0,
    txt: `${g} ${seq}`,
    s: st({ b: seq % 4, score: [seq, 0] }),
    ...over,
  }
}

function view(g: string, lastSeq: number, over: Partial<LiveGameView> = {}): LiveGameView {
  return {
    g,
    status: 'live',
    away: team('a'),
    home: team('h'),
    s: st(),
    lastSeq,
    lines: ['x'],
    ...over,
  }
}

function board(...games: LiveGameView[]): LiveBoardState {
  const b = newBoardState()
  reduce(b, { kind: 'snapshot', data: { games, slot: null } }, 1)
  return b
}

describe('live board reducer', () => {
  it('applies interleaved events from three games', () => {
    const b = board(view('G1', 0), view('G2', 0), view('G3', 0))
    const last: Record<string, LiveSummary> = {}
    for (let seq = 1; seq <= 30; seq++) {
      for (const g of ['G1', 'G2', 'G3']) {
        if ((seq + g.length * Number(g[1])) % 3 === 0 && seq > 25) continue // uneven ends
        const e = ev(g, seq)
        reduce(b, { kind: 'play', data: e })
        last[g] = e
      }
    }
    for (const g of ['G1', 'G2', 'G3']) {
      const tile = b.tiles.get(g)!
      expect(tile.lastSeq).toBe(last[g]!.seq)
      expect(tile.s).toEqual(last[g]!.s)
      expect(tile.lines[tile.lines.length - 1]?.txt).toBe(last[g]!.txt)
    }
  })

  it('applies only what is newer than the snapshot', () => {
    const b = board(view('G1', 50))
    for (const seq of [49, 50, 51]) reduce(b, { kind: 'play', data: ev('G1', seq) })
    expect(b.tiles.get('G1')!.lastSeq).toBe(51)
    expect(b.tiles.get('G1')!.lines.map((l) => l.seq)).toEqual([undefined, 51])
    expect(b.staleIgnored).toBe(2)
  })

  it('a new snapshot rebuilds the board, keeping the objects of games that remain', () => {
    const b = board(view('G1', 5), view('G2', 5))
    const g1 = b.tiles.get('G1')
    reduce(
      b,
      {
        kind: 'snapshot',
        data: { games: [view('G1', 9, { status: 'final' }), view('G3', 2)], slot: null },
      },
      2,
    )
    expect([...b.tiles.keys()].sort()).toEqual(['G1', 'G3'])
    expect(b.tiles.get('G1')).toBe(g1)
    expect(g1!.lastSeq).toBe(9)
    expect(g1!.status).toBe('final')
    expect(b.order).toEqual(['G1', 'G3'])
    expect(b.snapshotAt).toBe(2)
  })

  it('a play changes neither the order nor any entry object', () => {
    const b = board(view('G1', 0), view('G2', 0))
    const order = b.order
    const entries = new Map(b.tiles)
    reduce(b, { kind: 'play', data: ev('G1', 1, { imp: 3 }) })
    expect(b.order).toBe(order)
    for (const [id, tile] of b.tiles) expect(tile).toBe(entries.get(id))
  })

  it('keeps big plays newest first, capped, without duplicates', () => {
    const b = board(view('G1', 0), view('G2', 0))
    for (let seq = 1; seq <= 40; seq++) {
      reduce(b, { kind: 'play', data: ev('G1', seq, { imp: seq % 2 === 0 ? 2 : 1 }) }, 1000 + seq)
    }
    expect(b.bigPlays).toHaveLength(MAX_BIG_PLAYS)
    expect(b.bigPlays.every((p) => p.imp >= 2)).toBe(true)
    expect(b.bigPlays[0]).toMatchObject({ g: 'G1', seq: 40, at: 1040, inn: 1, half: 'T' })
    expect(b.bigPlays.map((p) => p.seq)).toEqual(b.bigPlays.map((p) => p.seq).sort((x, y) => y - x))
    expect(b.tiles.get('G1')!.lastBigPlaySeq).toBe(40)
    // A reconnect snapshot from further back, then the same plays again: no duplicates.
    reduce(b, { kind: 'snapshot', data: { games: [view('G1', 38)], slot: null } })
    reduce(b, { kind: 'play', data: ev('G1', 39, { imp: 1 }) })
    reduce(b, { kind: 'play', data: ev('G1', 40, { imp: 2 }) })
    expect(b.bigPlays.filter((p) => p.seq === 40)).toHaveLength(1)
    // The snapshot didn't clear the ticker.
    expect(b.bigPlays).toHaveLength(MAX_BIG_PLAYS)
  })

  it('caps narration lines and skips events without text', () => {
    const b = board(view('G1', 0, { lines: [] }))
    for (let seq = 1; seq <= 9; seq++)
      reduce(b, { kind: 'play', data: ev('G1', seq, seq === 9 ? { txt: undefined } : {}) })
    expect(b.tiles.get('G1')!.lines.map((l) => l.seq)).toEqual([4, 5, 6, 7, 8].slice(-MAX_LINES))
  })

  it('game_start adds a tile with its teams; game_end makes it final', () => {
    const b = board(view('A', 3, { scheduledAt: '2026-04-01T19:05:00Z' }))
    reduce(b, {
      kind: 'game_start',
      data: {
        ...ev('B', 1, { t: 'game_start' }),
        away: team('x'),
        home: team('y'),
        scheduledAt: '2026-04-01T19:00:00Z',
      },
    })
    const tile = b.tiles.get('B')!
    expect(tile).toMatchObject({ status: 'live', lastSeq: 1, away: team('x'), home: team('y') })
    expect(b.order).toEqual(['B', 'A']) // by scheduled time
    reduce(b, { kind: 'game_end', data: ev('B', 2, { t: 'game_end', imp: 3 }) })
    expect(tile.status).toBe('final')
    expect(tile.lastSeq).toBe(2)
    expect(b.tiles.has('B')).toBe(true) // final tiles stay
  })

  it('a game_start without team info still adds the tile', () => {
    const b = board()
    reduce(b, { kind: 'game_start', data: ev('B', 1, { t: 'game_start' }) })
    expect(b.tiles.get('B')).toMatchObject({ away: null, home: null, status: 'live' })
  })

  it('holds events for an unknown game until it appears', () => {
    const b = board()
    for (let seq = 2; seq <= 14; seq++) reduce(b, { kind: 'play', data: ev('Z', seq) })
    expect(b.tiles.has('Z')).toBe(false)
    expect(b.pending.get('Z')).toHaveLength(10)
    reduce(b, { kind: 'game_start', data: ev('Z', 1, { t: 'game_start' }) })
    // The buffer kept the latest 10 (5–14); they apply after the tile appears.
    expect(b.tiles.get('Z')!.lastSeq).toBe(14)
    expect(b.pending.size).toBe(0)
  })

  it('a snapshot clears what was held, applying only newer events', () => {
    const b = board()
    reduce(b, { kind: 'play', data: ev('Z', 5) })
    reduce(b, { kind: 'play', data: ev('Z', 7) })
    reduce(b, { kind: 'snapshot', data: { games: [view('Z', 6)], slot: null } })
    expect(b.tiles.get('Z')!.lastSeq).toBe(7)
    expect(b.pending.size).toBe(0)
  })

  it('slot sets the next slot; a snapshot carries it too', () => {
    const b = board()
    const slot = {
      startsAt: '2026-04-01T20:00:00Z',
      games: [{ g: 'N1', away: team('a'), home: team('h') }],
    }
    reduce(b, { kind: 'slot', data: slot })
    expect(b.nextSlot).toEqual(slot)
    reduce(b, { kind: 'snapshot', data: { games: [], slot: null } })
    expect(b.nextSlot).toBeNull()
  })

  describe('a home run is one ticker entry (E7.1e)', () => {
    const tied = st({ score: [2, 2] })
    const hr = (seq: number, rbi: number, over: Partial<LiveSummary> = {}) =>
      ev('G1', seq, { t: 'home_run', imp: 3, rbi, txt: 'Gone!', s: tied, ...over })
    const run = (seq: number, over: Partial<LiveSummary> = {}) =>
      ev('G1', seq, { t: 'run_scored', imp: 2, s: tied, ...over })
    const adv = (seq: number) => ev('G1', seq, { t: 'runner_advance', imp: 1, s: tied })
    const apply = (b: LiveBoardState, ...evs: LiveSummary[]) =>
      evs.forEach((e) => reduce(b, { kind: 'play', data: e }, 5))

    it('a solo homer gives one entry with the score after it, and no run_scored entry', () => {
      const b = board(view('G1', 10))
      apply(b, hr(11, 1), adv(12), run(13, { s: st({ score: [3, 2] }) }))
      expect(b.bigPlays).toHaveLength(1)
      expect(b.bigPlays[0]).toMatchObject({ t: 'home_run', score: [3, 2], seq: 11 })
    })

    it('adds the runs to the home side in the bottom half', () => {
      const b = board(view('G1', 10))
      apply(b, hr(11, 2, { s: st({ half: 'B', score: [2, 2] }) }))
      expect(b.bigPlays[0]!.score).toEqual([2, 4])
    })

    it('a grand slam is one entry, plus four; its four run_scored add none', () => {
      const b = board(view('G1', 10))
      apply(b, hr(11, 4))
      for (let i = 0; i < 4; i++) apply(b, adv(12 + 2 * i), run(13 + 2 * i))
      expect(b.bigPlays).toHaveLength(1)
      expect(b.bigPlays[0]!.score).toEqual([6, 2])
      expect(b.tiles.get('G1')!.hrRunsLeft).toBe(0)
    })

    it('a run_scored that is not from a home run still gets an entry', () => {
      const b = board(view('G1', 10))
      apply(b, run(11)) // a double's run
      expect(b.bigPlays.map((p) => p.t)).toEqual(['run_scored'])
      apply(b, hr(12, 1), adv(13), run(14), run(15)) // the second is not the homer's
      expect(b.bigPlays.map((p) => p.seq)).toEqual([15, 12, 11])
    })

    it('a custom event between the runs does not break the merge', () => {
      const b = board(view('G1', 10))
      apply(
        b,
        hr(11, 2),
        adv(12),
        run(13),
        ev('G1', 14, { t: 'custom', sub: 'ability_triggered', imp: 2, s: tied }),
      )
      apply(b, adv(15), run(16))
      expect(b.bigPlays.map((p) => p.t)).toEqual(['custom', 'home_run'])
    })

    it('any other event ends it', () => {
      const b = board(view('G1', 10))
      apply(b, hr(11, 3), run(12), ev('G1', 13, { t: 'plate_appearance_start' }), run(14))
      expect(b.bigPlays.map((p) => p.seq)).toEqual([14, 11])
    })

    it('a snapshot resets the count', () => {
      const b = board(view('G1', 10))
      apply(b, hr(11, 3), run(12))
      expect(b.tiles.get('G1')!.hrRunsLeft).toBe(2)
      reduce(b, { kind: 'snapshot', data: { games: [view('G1', 12)], slot: null } }, 6)
      expect(b.tiles.get('G1')!.hrRunsLeft).toBe(0)
      apply(b, run(13))
      expect(b.bigPlays.map((p) => p.seq)).toEqual([13, 11])
    })

    it('leaves the tile as it was for every event of the play', () => {
      const b = board(view('G1', 10))
      apply(b, hr(11, 1), adv(12))
      const after = st({ score: [3, 2], bases: [0, 0, 0] })
      apply(b, run(13, { s: after, txt: 'Scores.' }))
      const tile = b.tiles.get('G1')!
      expect(tile.s).toEqual(after)
      expect(tile.lastSeq).toBe(13)
      expect(tile.lines.at(-1)!.txt).toBe('Scores.')
      expect(tile.lastBigPlaySeq).toBe(13) // the highlight still follows the run
      expect(tile.lastImpAt).toBe(5)
    })

    it('other events keep their own score', () => {
      const b = board(view('G1', 10))
      apply(b, ev('G1', 11, { t: 'hit', imp: 2, rbi: undefined, s: tied }))
      expect(b.bigPlays[0]!.score).toEqual([2, 2])
    })
  })
})
