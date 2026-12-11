// An app's logs taken out of the page give the viewer's own time, and say so (#1792).
import { afterEach, describe, expect, it } from 'vitest'
import { logsAsText } from './logs7'

describe('logsAsText', () => {
	const was = process.env.TZ
	afterEach(() => {
		if (was === undefined) delete process.env.TZ
		else process.env.TZ = was
	})
	it('writes local times with their offset under the note', () => {
		process.env.TZ = 'Africa/Lagos'
		const rows: { at: string; part: string; partId: string; level?: string; text: string }[] = [
			{ at: '2026-12-11T05:03:02.123Z', part: 'Web', partId: 'w', level: 'info', text: 'started' },
			{ at: '2026-12-11T05:03:03.000Z', part: 'Web', partId: 'w', text: 'ready' },
		]
		const out = logsAsText(rows, (r) => r.part).split('\n')
		expect(out[0]).toMatch(/^# Times are in your local time \(UTC\+1\)\.$/)
		expect(out[1]).toBe('2026-12-11 06:03:02.123+01:00 Web info started')
		expect(out[2]).toBe('2026-12-11 06:03:03.000+01:00 Web  ready')
	})
})
