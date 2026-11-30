// Tests for Deployments, v6 (redesign/v6/views/more.js VIEWS.deployments and
// apps.js depRow): one list, newest first, no filter, Show older; a
// deployment opens in place with its steps and the end of its log; a
// succeeded one a newer one replaced says Replaced and offers Roll back.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const at = (s: number) => new Date(Date.UTC(2026, 10, 10, 14, 2, s)).toISOString()

const row = (id: string, status: string, msg: string, createdAt: string) => ({
	id,
	serviceIds: ['s1'],
	serviceNames: ['booking-api'],
	projectId: 'p1',
	projectName: 'Customer Portal',
	environmentId: 'e1',
	environmentName: 'production',
	trigger: 'git',
	tag: 'v1',
	status,
	startedBy: 'ada',
	createdAt,
	source: 'git',
	commit: `${id}0000000`,
	commitMessage: msg,
	label: '',
})

function api(extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/deployments?limit=50`]: {
			body: {
				deployments: [
					row('d8', 'failed', 'Newest finished', at(9)),
					row('d9', 'running', 'Building now', at(5)),
				],
			},
		},
		[`GET ${W}/deployments/d8/steps`]: {
			body: {
				steps: [
					{
						key: 'build:s1',
						state: 'succeeded',
						startedAt: at(1),
						runAt: at(1),
						finishedAt: at(40),
						message: '',
					},
					{
						key: 'release',
						state: 'failed',
						startedAt: at(41),
						runAt: at(41),
						finishedAt: at(50),
						message: 'the command exited with code 1',
					},
				],
			},
		},
		[`GET ${W}/deployments/d8/steps/release/log`]: {
			text: 'php artisan migrate\nERROR: column already exists\n',
		},
		...extra,
	})
}

describe('Deployments', () => {
	it('shows an image version as its tag and short digest, never the full digest', async () => {
		const digest = 'e831a13f71cc350cde748aa7a0e952744cf842bf0e08eba0a3c49fe61d2445e9'
		api({
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							...row('d6', 'succeeded', '', at(2)),
							source: 'registry',
							commit: '',
							commitMessage: '',
							tag: `latest@sha256:${digest}`,
						},
					],
				},
			},
		})
		renderAt('/w1/deployments')
		const all = await screen.findByRole('list', { name: 'Deployments' })
		const line = await within(all).findByRole('button', { name: /latest · e831a13/ })
		expect(within(line).getByText('latest · e831a13')).toBeInTheDocument()
		expect(within(all).queryByText(new RegExp(digest))).not.toBeInTheDocument()
	})

	it('names a database deploy by its part, not as an engine version beside the app', async () => {
		api({
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							...row('d5', 'succeeded', '', at(2)),
							projectName: 'Telema',
							serviceNames: ['postgres'],
							serviceEngines: ['PostgreSQL'],
							source: 'registry',
							commit: '',
							commitMessage: '',
							tag: '18',
						},
					],
				},
			},
		})
		renderAt('/w1/deployments')
		const all = await screen.findByRole('list', { name: 'Deployments' })
		const line = await within(all).findByRole('button', { name: /PostgreSQL 18/ })
		expect(line).toHaveTextContent('Telema · PostgreSQL 18')
	})

	it('lists every deployment in one list with its app, message and state', async () => {
		api()
		renderAt('/w1/deployments')
		expect(await screen.findByRole('heading', { level: 1, name: 'Deployments' })).toBeInTheDocument()
		const all = await screen.findByRole('list', { name: 'Deployments' })
		const row = await within(all).findByRole('button', { name: /Newest finished/ })
		expect(within(row).getByText('Customer Portal')).toBeInTheDocument()
		expect(within(row).getByText(/Failed/)).toBeInTheDocument()
		expect(within(row).getByText(/a push/)).toBeInTheDocument()
		expect(screen.queryByRole('radio', { name: 'Failed' })).not.toBeInTheDocument()
	})

	it('marks a rollback in the list as one, with the deployment it went back to', async () => {
		api({
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							...row('d7', 'succeeded', 'Went back', at(1)),
							trigger: 'rollback',
							tag: 'latest@sha256:e831a13f71cc',
							source: 'image',
						},
					],
				},
			},
		})
		renderAt('/w1/deployments')
		const all = await screen.findByRole('list', { name: 'Deployments' })
		const line = await within(all).findByRole('button', { name: /Went back/ })
		expect(within(line).getByText('Rollback to latest · e831a13')).toBeInTheDocument()
		expect(within(line).queryByText(/a push/)).not.toBeInTheDocument()
	})

	it('names the commit, not the digest, for a rollback of a Git-built deploy (#957)', async () => {
		api({
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							...row('d7', 'succeeded', 'Went back', at(1)),
							trigger: 'rollback',
							tag: 'latest@sha256:e831a13f71cc',
							commit: '4f2a9c81d0aa',
						},
					],
				},
			},
		})
		renderAt('/w1/deployments')
		const all = await screen.findByRole('list', { name: 'Deployments' })
		const line = await within(all).findByRole('button', { name: /Went back/ })
		expect(within(line).getByText('Rollback to 4f2a9c8')).toBeInTheDocument()
	})

	it('shows the deploy log’s times in the viewer’s zone, not a UTC note', async () => {
		api()
		renderAt('/w1/deployments')
		const all = await screen.findByRole('list', { name: 'Deployments' })
		await userEvent.click(await within(all).findByRole('button', { name: /Newest finished/ }))
		const open = await screen.findByRole('region', { name: 'Newest finished' })
		await within(open).findByRole('list')
		expect(within(open).queryByText('Log times are UTC.')).not.toBeInTheDocument()
	})

	it('opens a running deployment by itself and says Replaced on an old live one', async () => {
		api({
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						row('d9', 'running', 'Building now', at(9)),
						row('d8', 'succeeded', 'Current', at(8)),
						row('d7', 'succeeded', 'Before that', at(7)),
					],
				},
			},
			[`GET ${W}/deployments/d9/steps`]: { body: { steps: [] } },
		})
		renderAt('/w1/deployments')
		expect(await screen.findByRole('region', { name: 'Building now' })).toBeInTheDocument()
		const old = await screen.findByRole('button', { name: /Before that/ })
		expect(within(old).getByText('Replaced')).toBeInTheDocument()
		const cur = screen.getByRole('button', { name: /Current/ })
		expect(within(cur).getByText('Live')).toBeInTheDocument()
		expect(screen.getAllByRole('button', { name: 'Roll back to this' })).toHaveLength(1)
	})

	it('a deployment opens in place with its steps and the end of the failed step’s log', async () => {
		api()
		renderAt('/w1/deployments')
		const all = await screen.findByRole('list', { name: 'Deployments' })
		await userEvent.click(await within(all).findByRole('button', { name: /Newest finished/ }))
		const open = await screen.findByRole('region', { name: 'Newest finished' })
		expect(await within(open).findByText(/column already exists/)).toBeInTheDocument()
		expect(within(open).getByText('the command exited with code 1')).toBeInTheDocument()
		const line = open.closest('li') as HTMLElement
		expect(within(line).getByRole('link', { name: 'The whole deploy' })).toHaveAttribute(
			'href',
			'/w1/deployments/d8',
		)
	})

	it('pages back with Show older', async () => {
		const many = Array.from({ length: 50 }, (_, i) => row(`f${i}`, 'failed', `Failed ${i}`, at(50 - i)))
		const calls = api({
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: many } },
			[`GET ${W}/deployments?limit=50&before=${encodeURIComponent(at(1))}`]: {
				body: { deployments: [row('old', 'failed', 'An older one', at(0))] },
			},
		})
		renderAt('/w1/deployments')
		expect(await screen.findByText('Failed 0')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Show older' }))
		expect(await screen.findByText('An older one')).toBeInTheDocument()
		await waitFor(() => expect(calls.some((c) => c.path.includes('before='))).toBe(true))
	})

	it('says so when nothing has been deployed yet', async () => {
		api({
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1/deployments')
		expect(await screen.findByText(/Nothing has been deployed yet/)).toBeInTheDocument()
	})

	it('shows the failed child step’s log, not its parent’s, with each part named', async () => {
		api({
			[`GET ${W}/deployments/d8/steps`]: {
				body: {
					steps: [
						{
							key: 'build:s1',
							state: 'succeeded',
							startedAt: at(1),
							runAt: at(1),
							finishedAt: at(40),
							message: '',
						},
						{
							key: 'start',
							state: 'failed',
							startedAt: at(41),
							runAt: at(41),
							finishedAt: at(60),
							message: '',
						},
						{
							key: 'start:s1',
							state: 'failed',
							startedAt: at(42),
							runAt: at(42),
							finishedAt: at(60),
							message: 'the health check never passed',
						},
					],
				},
			},
			[`GET ${W}/deployments/d8/steps/start/log`]: { text: 'Starting the new version' },
			[`GET ${W}/deployments/d8/steps/start:s1/log`]: { text: 'Error: listen EADDRINUSE :3000' },
		})
		renderAt('/w1/deployments')
		const all = await screen.findByRole('list', { name: 'Deployments' })
		await userEvent.click(await within(all).findByRole('button', { name: /Newest finished/ }))
		const open = await screen.findByRole('region', { name: 'Newest finished' })
		expect(await within(open).findByText(/EADDRINUSE/)).toBeInTheDocument()
		expect(within(open).getByText('Build · booking-api')).toBeInTheDocument()
		expect(within(open).getByText('Start and check · booking-api')).toBeInTheDocument()
	})

	it('the open panel says it is looking, and says when the steps cannot be read (#448)', async () => {
		api({
			[`GET ${W}/deployments/d8/steps`]: {
				status: 500,
				body: { error: { code: 'x', message: 'The database is busy.' } },
			},
		})
		renderAt('/w1/deployments')
		const all = await screen.findByRole('list', { name: 'Deployments' })
		await userEvent.click(await within(all).findByRole('button', { name: /Newest finished/ }))
		const open = await screen.findByRole('region', { name: 'Newest finished' })
		expect(await within(open).findByText(/The steps could not be read/)).toBeInTheDocument()
	})

	it('a deployment waiting for a choice keeps asking for its steps (#448)', async () => {
		const calls = api({
			[`GET ${W}/deployments?limit=50`]: {
				body: { deployments: [row('d7', 'waiting', 'Needs a choice', at(5))] },
			},
			[`GET ${W}/deployments/d7/steps`]: {
				body: {
					steps: [{ key: 'release', state: 'waiting', startedAt: at(1), runAt: null, finishedAt: null }],
				},
			},
		})
		renderAt('/w1/deployments')
		const all = await screen.findByRole('list', { name: 'Deployments' })
		await userEvent.click(await within(all).findByRole('button', { name: /Needs a choice/ }))
		const steps = () => calls.filter((c) => c.path.endsWith('/deployments/d7/steps')).length
		await waitFor(() => expect(steps()).toBeGreaterThan(1), { timeout: 4500 })
	}, 8000)

	it('a running step shows how long it has run (#448)', async () => {
		api({
			[`GET ${W}/deployments/d9/steps`]: {
				body: {
					steps: [
						{
							key: 'build:s1',
							state: 'running',
							startedAt: new Date(Date.now() - 65_000).toISOString(),
							runAt: new Date(Date.now() - 65_000).toISOString(),
							finishedAt: null,
						},
					],
				},
			},
		})
		renderAt('/w1/deployments')
		const open = await screen.findByRole('region', { name: 'Building now' })
		expect(await within(open).findByText(/^1 min 0\d s$/)).toBeInTheDocument()
	})
})
