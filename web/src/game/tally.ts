// Today's lines for the batter and pitcher cards (E7.5), tallied from a
// game's events. The rules mirror the server's box score
// (internal/stats/rules.go) for the stats shown, and a test checks every
// player against the server's box score for a recorded game.
//
// They need the whole game: when the events don't reach back to seq 1 (a
// viewer who joined late gets the last 50 in the snapshot), callers use
// the REST box score instead (see useTodayLines).

import type { EngineEvent } from '@/types/events'

export interface BatterToday {
  pa: number
  ab: number
  /** runs scored */
  r: number
  h: number
  d2b: number
  d3b: number
  hr: number
  rbi: number
  bb: number
  so: number
  hbp: number
  sb: number
}

export interface PitcherToday {
  outs: number
  h: number
  r: number
  er: number
  bb: number
  so: number
  hr: number
  pitches: number
}

export interface Tally {
  batters: Map<string, BatterToday>
  pitchers: Map<string, PitcherToday>
  /** errors by fielder */
  errors: Map<string, number>
}

const newBatter = (): BatterToday => ({
  pa: 0,
  ab: 0,
  r: 0,
  h: 0,
  d2b: 0,
  d3b: 0,
  hr: 0,
  rbi: 0,
  bb: 0,
  so: 0,
  hbp: 0,
  sb: 0,
})
const newPitcher = (): PitcherToday => ({
  outs: 0,
  h: 0,
  r: 0,
  er: 0,
  bb: 0,
  so: 0,
  hr: 0,
  pitches: 0,
})

/** tallyGame tallies every batter and pitcher over the events (in order). */
export function tallyGame(events: readonly EngineEvent[]): Tally {
  const t: Tally = { batters: new Map(), pitchers: new Map(), errors: new Map() }
  const charge = (id: string) => t.errors.set(id, (t.errors.get(id) ?? 0) + 1)
  const bat = (id: string) => {
    let l = t.batters.get(id)
    if (!l) t.batters.set(id, (l = newBatter()))
    return l
  }
  const pit = (id: string) => {
    let l = t.pitchers.get(id)
    if (!l) t.pitchers.set(id, (l = newPitcher()))
    return l
  }
  let batter = ''
  let pitcher = ''
  let ballInPlay = false
  let prevOuts = 0
  // paDone: the plate appearance has an outcome. One cut short by the
  // third out (caught stealing, a pickoff) or a walk-off between pitches
  // isn't a plate appearance, as on the server.
  let paDone = true
  const endPA = () => {
    if (batter && !paDone) bat(batter).pa--
    paDone = true
  }
  // The last out or sacrifice of the plate appearance: a walk-off stops
  // the play when the winning run scores, so the state can miss its out.
  let playOuts = 0
  let playFrom = 0

  for (const ev of events) {
    // Outs: every rise in the outs count goes to the pitcher on the mound.
    const outs = ev.state.outs
    if (pitcher && outs > prevOuts) pit(pitcher).outs += outs - prevOuts
    prevOuts = outs // it drops back to 0 when the half changes

    switch (ev.type) {
      case 'plate_appearance_start':
        endPA()
        batter = ev.payload.batterId
        pitcher = ev.payload.pitcherId
        ballInPlay = false
        paDone = false
        playOuts = 0
        bat(batter).pa++
        break
      case 'inning_end':
        endPA()
        playOuts = 0
        break
      case 'game_end':
        endPA()
        // A walk-off on an out (a groundout scoring the run from third):
        // the out counts though the state never shows it.
        if (ev.payload.walkOff && pitcher && playOuts > 0) {
          pit(pitcher).outs += Math.max(0, playFrom + playOuts - outs)
        }
        break
      case 'sacrifice':
        paDone = true
        playOuts = 1
        playFrom = outs
        break
      case 'pitch':
        pit(ev.payload.pitcherId).pitches++
        break
      case 'ball_in_play':
        ballInPlay = true
        break
      case 'strikeout':
        paDone = true
        bat(ev.payload.batterId).ab++
        bat(ev.payload.batterId).so++
        pit(ev.payload.pitcherId).so++
        break
      case 'walk':
        paDone = true
        bat(ev.payload.batterId).bb++
        pit(ev.payload.pitcherId).bb++
        break
      case 'hit_by_pitch':
        paDone = true
        bat(ev.payload.batterId).hbp++
        break
      case 'hit': {
        paDone = true
        const l = bat(ev.payload.batterId)
        l.ab++
        l.h++
        if (ev.payload.kind === 'double') l.d2b++
        if (ev.payload.kind === 'triple') l.d3b++
        if (pitcher) pit(pitcher).h++
        break
      }
      case 'home_run': {
        paDone = true
        const l = bat(ev.payload.batterId)
        l.ab++
        l.h++
        l.hr++
        if (pitcher) {
          pit(pitcher).h++
          pit(pitcher).hr++
        }
        break
      }
      case 'out':
        paDone = true
        playOuts = Math.max(1, ev.payload.outsOnPlay)
        playFrom = outs // the out's state is before the play
        bat(ev.payload.batterId).ab++ // a fielder's choice is an at-bat too
        break
      case 'error':
        // The batter reached on the error: an at-bat without a hit.
        if (batter && ballInPlay) {
          bat(batter).ab++
          paDone = true
        }
        ballInPlay = false
        charge(ev.payload.fielderId)
        break
      case 'stolen_base':
        bat(ev.payload.runnerId).sb++
        // the throw got away: an error on the catcher
        if (ev.payload.error) charge(ev.payload.catcherId)
        break
      case 'run_scored':
        if (ev.payload.batterId) bat(ev.payload.batterId).rbi++
        bat(ev.payload.runnerId).r++
        pit(ev.payload.responsiblePitcherId).r++
        if (ev.payload.earned) pit(ev.payload.responsiblePitcherId).er++
        break
    }
  }
  return t
}

/** "1-for-2, 2B, BB, K": hits for at-bats, then the notable things. */
export function batterLine(l: BatterToday | undefined): string {
  if (!l || l.pa === 0) return 'No plate appearances yet'
  const parts = [`${l.h}-for-${l.ab}`]
  const add = (n: number, label: string) => {
    if (n === 1) parts.push(label)
    else if (n > 1) parts.push(`${n} ${label}`)
  }
  add(l.d2b, '2B')
  add(l.d3b, '3B')
  add(l.hr, 'HR')
  if (l.rbi) parts.push(`${l.rbi} RBI`)
  add(l.bb, 'BB')
  add(l.hbp, 'HBP')
  add(l.so, 'K')
  return parts.join(', ')
}

/** "5.1 IP, 4 H, 2 R, 1 BB, 6 K" */
export function pitcherLine(l: PitcherToday | undefined): string {
  const p = l ?? newPitcher()
  return `${Math.floor(p.outs / 3)}.${p.outs % 3} IP, ${p.h} H, ${p.r} R, ${p.bb} BB, ${p.so} K`
}
