// A service's deploy history says where each image came from: built from
// Git (with the commit) or from a registry (with the tag), and links to the
// deployment's pipeline.
import { screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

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

describe('a service without tabs', () => {
	const svcApi = (extra: Record<string, Reply> = {}, more: Record<string, unknown> = {}) =>
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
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
					settings: {
						port: 8080,
						health: { kind: 'http', path: '/', port: 8080, timeout: '5m0s' },
						replicas: 1,
						stopGrace: '30s',
						...more,
					},
					liveSettings: null,
					createdAt: '2026-11-01T10:00:00Z',
				},
			},
			...extra,
		})

	it('has no tabs: its sections are in the sidebar', async () => {
		svcApi()
		renderAt('/w/w1/services/s1')
		expect(await screen.findByRole('heading', { level: 1, name: 'booking-api' })).toBeInTheDocument()
		expect(screen.queryByRole('tablist')).not.toBeInTheDocument()
	})

	it('deployments list shows the commit message', async () => {
		svcApi({
			[`GET ${W}/services/s1/deployments`]: {
				body: {
					deployments: [
						{
							id: 'd2',
							status: 'succeeded',
							createdAt: '2026-11-05T10:00:00Z',
							startedAt: null,
							finishedAt: null,
							startedBy: 'ada',
							trigger: 'git',
							tag: 'v2',
							source: 'git',
							commit: '8c41f0e2',
							commitMessage: 'Add SMS booking reminders',
							label: '',
						},
					],
				},
			},
			[`GET ${W}/services/s1/triggers`]: { body: { triggers: [] } },
		})
		renderAt('/w/w1/services/s1/deployments')
		expect(await screen.findByText('Add SMS booking reminders')).toBeInTheDocument()
	})

	it('Scheduled runs shows only for a scheduled service', async () => {
		svcApi({}, { schedule: '0 3 * * *' })
		renderAt('/w/w1/services/s1')
		const nav = await screen.findByRole('navigation', { name: 'booking-api' })
		expect(within(nav).getByRole('link', { name: 'Scheduled runs' })).toHaveAttribute(
			'href',
			'/w/w1/services/s1/runs',
		)
	})
})
