// A service's deploy history says where each image came from: built from
// Git (with the commit) or from a registry (with the tag), and links to the
// deployment's pipeline.
import { screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
/** The app booking-api is a part of: the part's old address opens it. */
const PROJECTS = [
	{
		id: 'p1',
		name: 'portal',
		createdAt: '2026-11-01T10:00:00Z',
		environments: [
			{
				id: 'e1',
				name: 'production',
				serverId: 'sv1',
				serverName: 'edge-01',
				services: [
					{
						id: 's1',
						name: 'booking-api',
						kind: 'app',
						status: 'running',
						image: 'ghcr.io/hp/booking-api',
						tag: 'v2.3.1',
						groupId: null,
					},
				],
			},
		],
	},
]

describe('deploy history', () => {
	const svcPage = (extra: Record<string, Reply> = {}) =>
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/projects`]: { body: { projects: PROJECTS } },
			[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
			...extra,
		})
	it('history rows say built here from Git, and where a registry deploy came from', async () => {
		const part = (id: string, state: string) => ({
			serviceId: 's1',
			name: 'booking-api',
			kind: 'app',
			deploymentId: id,
			state,
			version: { image: 'ghcr.io/hp/booking-api', tag: 'v2.3.1' },
			before: null,
		})
		const entry = (id: string, over: Record<string, unknown>) => ({
			id,
			deploymentIds: [id],
			state: 'succeeded',
			trigger: 'dashboard',
			startedBy: 'you',
			startedByUserId: null,
			createdAt: '2026-11-05T10:00:00Z',
			startedAt: null,
			finishedAt: null,
			tag: 'v2.3.1',
			source: 'registry',
			commit: '',
			commitMessage: '',
			label: '',
			rollbackOf: null,
			live: false,
			versionLive: false,
			failedStep: '',
			reason: '',
			parts: [part(id, 'kept')],
			...over,
		})
		svcPage({
			[`GET ${W}/environments/e1/deploys`]: {
				body: [
					entry('d2', {
						trigger: 'git',
						source: 'git',
						commit: `4f1c2a9${'0'.repeat(33)}`,
						live: true,
						parts: [part('d2', 'live')],
					}),
					entry('d1', {}),
				],
			},
			[`GET ${W}/environments/e1/triggers`]: { body: { triggers: [], registry: [] } },
		})
		renderAt('/w1/apps/p1/deployments')
		// "built here from Git" is on the deploy's detail line beside the list (app-deployments.test.tsx, #1160).
		expect((await screen.findAllByText('4f1c2a9')).length).toBeGreaterThan(0)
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
			[`GET ${W}/projects`]: { body: { projects: PROJECTS } },
			[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
			...extra,
		})

	it("opens its app's page: the part page folded into the app's tabs", async () => {
		svcApi()
		renderAt('/w1/apps/p1')
		expect(await screen.findByRole('heading', { level: 1, name: /portal/ })).toBeInTheDocument()
		expect(screen.getByRole('navigation', { name: 'App sections' })).toBeInTheDocument()
	})

	it('deployments list shows the commit message', async () => {
		svcApi({
			[`GET ${W}/environments/e1/deploys`]: {
				body: [
					{
						id: 'd2',
						deploymentIds: ['d2'],
						state: 'succeeded',
						trigger: 'git',
						startedBy: 'ada',
						startedByUserId: null,
						createdAt: '2026-11-05T10:00:00Z',
						startedAt: null,
						finishedAt: null,
						tag: 'v2',
						source: 'git',
						commit: '8c41f0e2',
						commitMessage: 'Add SMS booking reminders',
						label: '',
						rollbackOf: null,
						live: true,
						versionLive: false,
						failedStep: '',
						reason: '',
						parts: [
							{
								serviceId: 's1',
								name: 'booking-api',
								kind: 'app',
								deploymentId: 'd2',
								state: 'live',
								version: { image: 'ghcr.io/hp/booking-api', tag: 'v2', commit: '8c41f0e2' },
								before: {
									deployId: 'd1',
									deploymentId: 'd1',
									at: '2026-11-01T10:00:00Z',
									version: { image: 'ghcr.io/hp/booking-api', tag: 'v1' },
								},
							},
						],
					},
				],
			},
			[`GET ${W}/environments/e1/triggers`]: { body: { triggers: [], registry: [] } },
		})
		renderAt('/w1/apps/p1/deployments')
		expect((await screen.findAllByText(/Add SMS booking reminders/)).length).toBeGreaterThan(0)
	})

	it('runs show in Deployments, only for a scheduled part', async () => {
		svcApi(
			{
				[`GET ${W}/services/s1/runs`]: { body: { runs: [] } },
				[`GET ${W}/services/s1/deployments`]: { body: { deployments: [] } },
				[`GET ${W}/services/s1/triggers`]: { body: { triggers: [] } },
			},
			{ schedule: '0 3 * * *' },
		)
		renderAt('/w1/apps/p1/deployments?part=s1')
		expect(await screen.findByRole('heading', { name: 'Runs' })).toBeInTheDocument()
	})
})
