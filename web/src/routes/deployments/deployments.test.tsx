// Tests for Deployments, v10 (redesign/v10 interiors.js VIEWS.deployments): one
// list, newest first, narrowed by state, Show older; a succeeded one a
// newer one replaced says Replaced. A row opens the deployment's own page.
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
	environmentProduction: true,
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
	/** The row of the list that names `text`. */
	const rowOf = async (text: RegExp) => {
		const list = await screen.findByRole('list', { name: 'Deployments' })
		return within(list).getByText(text).closest('li') as HTMLElement
	}

	it('narrows to what is deploying, live or failed, with how many of each', async () => {
		api()
		renderAt('/w1/deployments')
		expect(await screen.findByRole('heading', { level: 1, name: 'Deployments' })).toBeInTheDocument()
		await rowOf(/Newest finished/)
		expect(screen.getAllByRole('radio').map((r) => r.textContent)).toEqual([
			'All · 2',
			'Deploying · 1',
			'Live · 0',
			'Failed · 1',
		])
		await userEvent.click(screen.getByRole('radio', { name: 'Deploying · 1' }))
		expect(await rowOf(/Building now/)).toBeInTheDocument()
		expect(screen.queryByText(/Newest finished/)).not.toBeInTheDocument()
		await userEvent.click(screen.getByRole('radio', { name: 'Live · 0' }))
		expect(screen.getByText('No deployments match this filter.')).toBeInTheDocument()
	})

	it('lists every deployment with its app, message, state and who started it', async () => {
		api()
		renderAt('/w1/deployments')
		const row = await rowOf(/Newest finished/)
		expect(within(row).getByText('Customer Portal')).toBeInTheDocument()
		expect(within(row).getByText('Failed')).toBeInTheDocument()
		expect(within(row).getByText('Newest finished · A push')).toBeInTheDocument()
		expect(within(row).getByRole('link', { name: 'Customer Portal' })).toHaveAttribute(
			'href',
			'/w1/deployments/d8',
		)
	})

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
		const r = await rowOf(/latest · e831a13/)
		expect(r).toBeInTheDocument()
		expect(screen.queryByText(new RegExp(digest))).not.toBeInTheDocument()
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
		const r = await rowOf(/PostgreSQL 18/)
		expect(within(r).getByText('Telema')).toBeInTheDocument()
	})

	it('marks a rollback as one, with the deployment it went back to', async () => {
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
		const r = await rowOf(/Went back/)
		expect(within(r).getByText('Rollback to latest · e831a13')).toBeInTheDocument()
		expect(within(r).getByText('Went back · A rollback')).toBeInTheDocument()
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
		const r = await rowOf(/Went back/)
		expect(within(r).getByText('Rollback to 4f2a9c8')).toBeInTheDocument()
	})

	it('says Deploying on a running one and Replaced on an old live one', async () => {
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
		})
		renderAt('/w1/deployments')
		expect(within(await rowOf(/Building now/)).getByText(/^Deploying/)).toBeInTheDocument()
		expect(within(await rowOf(/Before that/)).getByText('Replaced')).toBeInTheDocument()
		expect(within(await rowOf(/Current/)).getByText('Live')).toBeInTheDocument()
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
		expect(await screen.findByText('Failed 0 · A push')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Show older' }))
		expect(await screen.findByText('An older one · A push')).toBeInTheDocument()
		await waitFor(() => expect(calls.some((c) => c.path.includes('before='))).toBe(true))
	})

	it('says so when nothing has been deployed yet', async () => {
		api({
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w1/deployments')
		expect(await screen.findByText(/Nothing has been deployed yet/)).toBeInTheDocument()
	})
})

it('says in words what started a deploy, whatever it was (#2417)', async () => {
	const by = (id: string, trigger: string) => ({ ...row(id, 'succeeded', id, at(1)), trigger, startedBy: '' })
	api({
		[`GET ${W}/deployments?limit=50`]: {
			body: { deployments: [by('d1', 'refresh'), by('d2', 'preview'), by('d3', 'restore')] },
		},
	})
	renderAt('/w1/deployments')
	expect(await screen.findByText(/A password refresh/)).toBeInTheDocument()
	expect(screen.getByText(/A pull request/)).toBeInTheDocument()
	expect(screen.getByText(/A restore/)).toBeInTheDocument()
})
