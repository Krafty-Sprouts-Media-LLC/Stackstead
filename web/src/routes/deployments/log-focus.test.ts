// The step whose log a deploy shows while it runs: it must not jump between
// parts that run side by side, or the log flickers (Telema's first deploy).
import { describe, expect, it } from 'vitest'
import { chosen, logFocus, type Pipeline, rows, type Step } from '@/routes/deployments/model'

const step = (key: string, state: Step['state'], runAt: string | null): Step => ({
	key,
	state,
	startedAt: '2026-11-30T11:24:00Z',
	runAt,
	finishedAt: null,
})

const pipeline = { services: [], images: {}, source: 'manual' } as unknown as Pipeline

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

	it('is the last step that finished while the next waits, a waiting one only when nothing started, else the last', () => {
		expect(
			logFocus([step('build', 'succeeded', '2026-11-30T11:24:00Z'), step('switch', 'waiting', null)])?.key,
		).toBe('build')
		expect(logFocus([step('switch', 'waiting', null)])?.key).toBe('switch')
		expect(logFocus([step('build', 'succeeded', '2026-11-30T11:24:00Z')])?.key).toBe('build')
		expect(logFocus([])).toBeUndefined()
	})
})

describe('logFocus and chosen on a step that has not started (#1087)', () => {
	it('does not open on a waiting part while others have finished', () => {
		const steps = [
			step('start', 'waiting', null),
			{ ...step('start:postgres', 'succeeded', '2026-11-30T11:24:41Z'), finishedAt: '2026-11-30T11:24:50Z' },
			{ ...step('start:redis', 'succeeded', '2026-11-30T11:24:42Z'), finishedAt: '2026-11-30T11:24:51Z' },
			step('start:web', 'waiting', null),
			step('start:worker', 'waiting', null),
		]
		expect(logFocus(steps)?.key).toBe('start:redis')
		const list = rows(pipeline, steps).filter((r) => r.key.startsWith('start'))
		expect(chosen(list)?.key).toBe('start:redis')
	})

	it('opens on a waiting step only when nothing has started', () => {
		const steps = [step('build', 'waiting', null), step('start', 'waiting', null)]
		expect(logFocus(steps)?.key).toBe('start')
		expect(chosen(rows(pipeline, steps))?.key).toBe('start')
	})

	it('opens on the part that started first while several run', () => {
		const list = rows(pipeline, [
			step('start:web', 'running', '2026-11-30T11:24:41Z'),
			step('start:worker', 'running', '2026-11-30T11:24:42Z'),
		])
		expect(chosen(list)?.key).toBe('start:web')
	})
})
