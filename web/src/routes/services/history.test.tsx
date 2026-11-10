// A service's deploy history says where each image came from: built from
// Git (with the commit) or from a registry (with the tag), and links to the
// deployment's pipeline.
import { screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const settings = { port: 8080, health: { kind: 'http', path: '/', port: 8080, timeout: '5m0s' }, replicas: 1 }
const base = {
	trigger: 'git',
	status: 'succeeded',
	failedStep: null,
	reason: null,
	startedBy: 'kofi',
	createdAt: '2026-11-10T14:00:00Z',
	startedAt: '2026-11-10T14:00:01Z',
	finishedAt: '2026-11-10T14:02:00Z',
}

describe('deploy history', () => {
	it('history rows say built from Git or from registry', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/projects`]: { body: { projects: [] } },
			[`GET ${W}/services/s1`]: {
				body: {
					id: 's1',
					name: 'booking-api',
					kind: 'app',
					status: 'running',
					image: 'ghcr.io/hp/booking-api',
					tag: 'v2.3.1',
					groupId: null,
					environmentId: 'e1',
					projectId: 'p1',
					settings,
					liveSettings: settings,
					createdAt: '2026-11-01T10:00:00Z',
				},
			},
			[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
			[`GET ${W}/services/s1/deployments`]: {
				body: {
					deployments: [
						{
							...base,
							id: 'd2',
							tag: '4f1c2a9',
							source: 'git',
							commit: `4f1c2a9${'0'.repeat(33)}`,
							label: '',
						},
						{
							...base,
							id: 'd1',
							trigger: 'dashboard',
							tag: 'v2.3.1',
							source: 'registry',
							commit: '',
							label: '',
						},
					],
				},
			},
			[`GET ${W}/services/s1/triggers`]: { body: { triggers: [] } },
		})
		renderAt('/w/w1/services/s1?tab=deployments')
		expect(await screen.findByText('Built from Git')).toBeInTheDocument()
		expect(screen.getByText('From registry')).toBeInTheDocument()
		const link = screen.getByRole('link', { name: '4f1c2a9' })
		expect(link).toHaveAttribute('href', '/w/w1/deployments/d2')
	})
})
