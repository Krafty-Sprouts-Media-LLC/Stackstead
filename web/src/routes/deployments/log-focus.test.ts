// The step whose log a deploy shows while it runs: it must not jump between
// parts that run side by side, or the log flickers (Telema's first deploy).
import { describe, expect, it } from 'vitest'
import { logFocus, type Step } from '@/routes/deployments/model'

const step = (key: string, state: Step['state'], runAt: string | null): Step => ({
	key,
	state,
	startedAt: '2026-11-30T11:24:00Z',
	runAt,
	finishedAt: null,
})

describe('logFocus', () => {
	it('keeps the part that started first while parts run side by side', () => {
		const first = [
			step('start', 'running', '2026-11-30T11:24:40Z'),
			step('start:web', 'running', '2026-11-30T11:24:41Z'),
			step('start:worker', 'running', '2026-11-30T11:24:42Z'),
		]
		expect(logFocus(first)?.key).toBe('start:web')
		// A third part starts: the log stays on web, not the newest part.
		const next = [...first, step('start:redis', 'running', '2026-11-30T11:24:45Z')]
		expect(logFocus(next)?.key).toBe('start:web')
		// web is done: the next part that started first.
		next[1] = { ...next[1], state: 'succeeded' }
		expect(logFocus(next)?.key).toBe('start:worker')
	})

	it('shows a failed step first, and a stage of its own when it has no parts', () => {
		expect(
			logFocus([
				step('build', 'succeeded', '2026-11-30T11:24:00Z'),
				step('checks', 'running', '2026-11-30T11:24:20Z'),
			])?.key,
		).toBe('checks')
		expect(
			logFocus([
				step('start:web', 'running', '2026-11-30T11:24:41Z'),
				step('start:worker', 'failed', '2026-11-30T11:24:42Z'),
			])?.key,
		).toBe('start:worker')
	})

	it('is the last waiting step, else the last step, once nothing runs', () => {
		expect(
			logFocus([step('build', 'succeeded', '2026-11-30T11:24:00Z'), step('switch', 'waiting', null)])?.key,
		).toBe('switch')
		expect(logFocus([step('build', 'succeeded', '2026-11-30T11:24:00Z')])?.key).toBe('build')
		expect(logFocus([])).toBeUndefined()
	})
})
