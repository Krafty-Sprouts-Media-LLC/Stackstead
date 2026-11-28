import { afterEach, describe, expect, it, vi } from 'vitest'
import { searchLogs, searchProjectLogs } from '@/api/observe'

const answer = (body: unknown) =>
	vi.stubGlobal(
		'fetch',
		vi.fn(
			async () =>
				new Response(JSON.stringify(body), { status: 200, headers: { 'content-type': 'application/json' } }),
		),
	)

afterEach(() => vi.unstubAllGlobals())

const range = { from: '2026-11-28T10:00:00Z', to: '2026-11-28T11:00:00Z' }

describe('log search with nothing found (#868)', () => {
	it("an app's search turns null lists into empty ones", async () => {
		answer({ lines: null, buckets: null, counts: null, missing: null })
		const p = await searchProjectLogs('w1', 'p1', range)
		expect(p).toEqual({ lines: [], buckets: [], counts: [], missing: [] })
	})
	it("a part's search turns null lines into an empty list", async () => {
		answer({ lines: null })
		const p = await searchLogs('w1', 's1', range)
		expect(p.lines).toEqual([])
	})
})
