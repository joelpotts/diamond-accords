// @vitest-environment node
import { readdirSync, readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import type { LiveSummary } from '../liveSummary'
import { sampleSummaries } from '../liveSummary.sample'

// The golden fixtures live in the Go package (internal/realtime), outside
// web/, so read them from disk.
const dir = new URL('../../../../internal/realtime/testdata/summary/', import.meta.url)

describe('live summary fixtures', () => {
  const goldens = readdirSync(dir)
    .filter((f) => f.endsWith('.json'))
    .map((f) => JSON.parse(readFileSync(new URL(f, dir), 'utf8')) as { summary: LiveSummary })

  it('the typed sample matches every golden summary', () => {
    const fromDisk = goldens.map((g) => g.summary).sort((a, b) => a.seq - b.seq)
    const sample = [...sampleSummaries].sort((a, b) => a.seq - b.seq)
    expect(fromDisk).toEqual(sample)
    expect(sample.length).toBeGreaterThan(10)
  })

  it('keeps zero counts and uses T/B halves', () => {
    for (const s of sampleSummaries) {
      expect(typeof s.s.b).toBe('number')
      expect(typeof s.s.o).toBe('number')
      expect(['T', 'B']).toContain(s.s.half)
      expect(s.s.bases).toHaveLength(3)
    }
  })
})
