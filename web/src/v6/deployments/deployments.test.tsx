// Tests for Deployments, v6 (redesign/v6/views/more.js VIEWS.deployments and
// apps.js depRow): what runs now first, then every deployment newest first;
// a filter by state and Older; a deployment opens in place with its steps and
// the end of its log.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { when } from '@/lib/format'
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
		[`GET ${W}/deployments?status=running`]: {
			body: { deployments: [row('d9', 'running', 'Building now', at(5))] },
		},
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
	it('lists what runs now first, then every deployment with its message, app and state', async () => {
		api()
		renderAt('/w/w1/deployments')
		expect(await screen.findByRole('heading', { level: 1, name: 'Deployments' })).toBeInTheDocument()
		const running = await screen.findByRole('region', { name: 'Running now' })
		expect(within(running).getByText('Building now')).toBeInTheDocument()
		const all = screen.getByRole('region', { name: 'Every deployment' })
		expect(within(all).getByText('Newest finished')).toBeInTheDocument()
		expect(within(all).getAllByText(/Customer Portal · production/).length).toBeGreaterThan(0)
		const row = await within(all).findByRole('button', { name: /Newest finished/ })
		expect(within(row).getByText('Failed')).toBeInTheDocument()
		expect(within(row).getByText(when(at(9)))).toBeInTheDocument()
	})

	it('a deployment opens in place with its steps and the end of the failed step’s log', async () => {
		api()
		renderAt('/w/w1/deployments')
		const all = await screen.findByRole('region', { name: 'Every deployment' })
		await userEvent.click(await within(all).findByRole('button', { name: /Newest finished/ }))
		const open = await screen.findByRole('region', { name: 'Newest finished' })
		expect(await within(open).findByText(/column already exists/)).toBeInTheDocument()
		expect(within(open).getByText('the command exited with code 1')).toBeInTheDocument()
		expect(within(open).getByRole('link', { name: 'Open the deployment' })).toHaveAttribute(
			'href',
			'/w/w1/deployments/d8',
		)
	})

	it('filters by state and pages back with Older', async () => {
		const many = Array.from({ length: 50 }, (_, i) => row(`f${i}`, 'failed', `Failed ${i}`, at(50 - i)))
		const calls = api({
			[`GET ${W}/deployments?limit=50&status=failed`]: { body: { deployments: many } },
			[`GET ${W}/deployments?limit=50&status=failed&before=${encodeURIComponent(at(1))}`]: {
				body: { deployments: [row('old', 'failed', 'An older one', at(0))] },
			},
		})
		renderAt('/w/w1/deployments')
		await userEvent.click(await screen.findByRole('radio', { name: 'Failed' }))
		expect(await screen.findByText('Failed 0')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Older' }))
		expect(await screen.findByText('An older one')).toBeInTheDocument()
		await waitFor(() => expect(calls.some((c) => c.path.includes('before='))).toBe(true))
	})

	it('says so when nothing has been deployed yet', async () => {
		api({
			[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w/w1/deployments')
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
		renderAt('/w/w1/deployments')
		const all = await screen.findByRole('region', { name: 'Every deployment' })
		await userEvent.click(await within(all).findByRole('button', { name: /Newest finished/ }))
		const open = await screen.findByRole('region', { name: 'Newest finished' })
		expect(await within(open).findByText(/EADDRINUSE/)).toBeInTheDocument()
		expect(within(open).getByText('Build · booking-api')).toBeInTheDocument()
		expect(within(open).getByText('Start and check · booking-api')).toBeInTheDocument()
	})
})
