// Server charts draw the highest reading of each time beside its average, so
// a short spike still shows on a long range.

import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const SERVER = {
	id: 's1',
	name: 'web-01',
	hostname: 'web-01.example',
	os: 'Ubuntu',
	osVersion: '24.04',
	arch: 'amd64',
	agentVersion: '0.4.1',
	cpuCount: 2,
	memTotalBytes: 4e9,
	diskTotalBytes: 80e9,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online.',
	latest: null,
}

const two = (a: number, b: number) => [a, b]

describe('server charts', () => {
	it('server charts draw the peak', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			'GET /api/v1/workspaces/w1/servers': { body: { servers: [SERVER] } },
			'GET /api/v1/workspaces/w1/servers/s1': { body: SERVER },
			'GET /api/v1/workspaces/w1/deployments?status=running': { body: { deployments: [] } },
			'GET /api/v1/workspaces/w1/alerts/count': { body: { open: 0, outage: 0 } },
			'GET /api/v1/workspaces/w1/servers/s1/metrics?range=24h': {
				body: {
					range: '24h',
					stepSeconds: 900,
					times: ['2026-11-18T09:00:00Z', '2026-11-18T09:15:00Z'],
					cpuPct: two(10, 12),
					memUsedBytes: two(1e9, 1e9),
					diskUsedBytes: two(1e10, 1e10),
					load1: two(0.2, 0.3),
					netRxBps: two(1, 1),
					netTxBps: two(1, 1),
					memTotalBytes: 4e9,
					diskTotalBytes: 80e9,
					peak: { cpuPct: two(90, 30), memUsedBytes: two(2e9, 1e9) },
				},
			},
		})
		renderAt('/w1/servers/s1')
		expect(await screen.findByLabelText('web-01 CPU: average and peak')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: /^Memory: / }))
		expect(await screen.findByLabelText('web-01 memory: average and peak')).toBeInTheDocument()
	})
})
