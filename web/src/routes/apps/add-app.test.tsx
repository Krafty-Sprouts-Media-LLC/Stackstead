// Tests for Add an app (docs/superpowers/plans/2026-11-21-add-an-app.md,
// Task 5): the searchable repository list, what Stackstead found, the parts,
// where it fits, what it needs, and the deploy.
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Repository } from '@/api/apps'
import { matchRepos } from '@/components/RepoPicker'
import { type Proposal, proposalQuery, type ServerFit } from '@/routes/apps/add-app-queries'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const repos: Repository[] = [
	{ installationId: 1, repoId: 2, fullName: 'iamkingsleyf/Happy', defaultBranch: 'main', private: false },
	{ installationId: 1, repoId: 3, fullName: 'iamkingsleyf/biobele', defaultBranch: 'main', private: true },
	{
		installationId: 1,
		repoId: 4,
		fullName: 'Krafty-Sprouts-Media-LLC/Telema',
		defaultBranch: 'main',
		private: true,
	},
]

const happy: Proposal = {
	repo: { installationId: 1, repoId: 2, fullName: 'iamkingsleyf/Happy', defaultBranch: 'main' },
	name: 'Happy',
	found: [
		'Read the repository',
		'Found the Dockerfile in `app/`, not at the top',
		'Its Dockerfile has it answering on port 3000',
	],
	parts: [
		{
			name: 'app',
			kind: 'build',
			what: 'Built from `app/Dockerfile`, answers on port 3000',
			dockerfile: 'app/Dockerfile',
			context: 'app',
			port: 3000,
			memoryMb: 512,
			public: true,
		},
		{
			name: 'nginx',
			kind: 'left-out',
			what: "Left out: Stackstead's own proxy does this job, with HTTPS.",
			memoryMb: 64,
			public: false,
		},
	],
	variables: [
		{ name: 'FAL_KEY', state: 'need', note: '' },
		{ name: 'PORT', state: 'set', note: '3000, from the Dockerfile' },
		{ name: 'STACK_SLUG', state: 'out', note: 'Only the Compose file used it' },
	],
}

const test01: ServerFit = {
	id: 's1',
	name: 'test-01',
	spec: '1 vCPU, 1 GB',
	freeMb: 824,
	needMb: 512,
	fits: true,
	why: 'Fits.',
}

function api(
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
	opts: { servers?: unknown[]; repos?: Repository[] } = {},
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		'GET /api/v1/workspaces/w1/projects': { body: { projects: [] } },
		'GET /api/v1/workspaces/w1/servers': {
			body: { servers: opts.servers ?? [{ id: 's1', name: 'test-01', status: 'online' }] },
		},
		'GET /api/v1/workspaces/w1/github/repositories': { body: { repositories: opts.repos ?? repos } },
		'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
			body: { proposal: happy, servers: [test01] },
		},
		...extra,
	})
}

describe('matchRepos', () => {
	it('matches the name without the owner, starting matches first', () => {
		expect(matchRepos(repos, 'hap').map((r) => r.fullName)).toEqual(['iamkingsleyf/Happy'])
		expect(matchRepos(repos, 'ele').map((r) => r.fullName)).toEqual([
			'iamkingsleyf/biobele',
			'Krafty-Sprouts-Media-LLC/Telema',
		])
		expect(matchRepos(repos, 'krafty').map((r) => r.fullName)).toEqual(['Krafty-Sprouts-Media-LLC/Telema'])
	})
})

describe('Add an app', () => {
	it('reads Happy and deploys it once FAL_KEY has a value', async () => {
		const calls = api({
			'POST /api/v1/workspaces/w1/apps': {
				body: {
					projectId: 'p1',
					environmentId: 'e1',
					groupId: 'g1',
					serviceIds: ['v1'],
					databaseIds: [],
					services: { app: 'v1' },
				},
			},
			'POST /api/v1/workspaces/w1/groups/g1/deploy': { body: { deploymentId: 'd1' } },
			'GET /api/v1/workspaces/w1/deployments/d1': {
				body: {
					id: 'd1',
					status: 'succeeded',
					log: 'Started app-1\nGET :3000/ answered 200',
					groupId: 'g1',
					serviceId: null,
					serviceIds: ['v1'],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		expect(await screen.findByText(/not at the top/)).toBeInTheDocument()
		expect(screen.getByText('Left out, the Stackstead way')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: /test-01/ })).toHaveAttribute('aria-pressed', 'true')
		// While a value is missing the button takes the person to it.
		await userEvent.click(screen.getByRole('button', { name: 'FAL_KEY still needs a value' }))
		expect(screen.getByLabelText(/FAL_KEY/)).toHaveFocus()
		await userEvent.type(screen.getByLabelText(/FAL_KEY/), 'fal-123')
		await userEvent.click(screen.getByRole('button', { name: 'Deploy Happy' }))
		expect(await screen.findByText('Happy is live')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Open Happy' })).toHaveAttribute('href', '/w1/apps/p1')
		const made = calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')
		expect(made?.body).toMatchObject({ serverId: 's1', values: { FAL_KEY: 'fal-123' }, name: 'Happy' })
	})

	it('coming back to the tab keeps the page and does not read the repository again (#804)', async () => {
		const calls = api({})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		expect(await screen.findByText(/not at the top/)).toBeInTheDocument()
		window.dispatchEvent(new Event('focus'))
		document.dispatchEvent(new Event('visibilitychange'))
		await new Promise((r) => setTimeout(r, 50))
		expect(calls.filter((c) => c.path.includes('/apps/proposal'))).toHaveLength(1)
		expect(screen.getByText('Left out, the Stackstead way')).toBeInTheDocument()
		// However long the page stays open: never stale, never read again on focus.
		const o = proposalQuery('w1', 1, 1)
		expect(o.staleTime).toBe(Number.POSITIVE_INFINITY)
		expect(o.refetchOnWindowFocus).toBe(false)
	})

	it('an optional key can be left empty, and the deploy goes ahead without it (#810)', async () => {
		const calls = api({
			'POST /api/v1/workspaces/w1/apps': {
				body: {
					projectId: 'p1',
					environmentId: 'e1',
					groupId: 'g1',
					serviceIds: ['v1'],
					databaseIds: [],
					services: { app: 'v1' },
				},
			},
			'POST /api/v1/workspaces/w1/groups/g1/deploy': { body: { deploymentId: 'd1' } },
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('button', { name: 'Leave it empty' }))
		expect(screen.getByText(/Left empty: Happy starts without it/)).toBeInTheDocument()
		expect(screen.getByText('All set, 1 left empty')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Deploy Happy' }))
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')?.body,
			).toMatchObject({
				empty: ['FAL_KEY'],
			}),
		)
	})

	it('waits for the port of a part on the web (review 14)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: { ...happy, variables: [], parts: [{ ...happy.parts[0], port: 0, builder: 'railpack' }] },
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByRole('button', { name: 'Say which port app answers on' })).toBeEnabled()
		await userEvent.type(screen.getByLabelText('Port'), '3000')
		expect(screen.getByRole('button', { name: 'Deploy Happy' })).toBeEnabled()
	})

	it('a failed domain is tried again without making the app twice (review 6)', async () => {
		let domainTries = 0
		const calls = api({
			'POST /api/v1/workspaces/w1/apps': {
				body: {
					projectId: 'p1',
					environmentId: 'e1',
					groupId: 'g1',
					serviceIds: ['v1', 'v2'],
					databaseIds: ['v2'],
					services: { app: 'v1', db: 'v2' },
				},
			},
			'POST /api/v1/workspaces/w1/services/v1/domains': () =>
				++domainTries === 1
					? {
							status: 422,
							body: { error: { code: 'invalid', message: 'happy.example is not a domain name.' } },
						}
					: { status: 201, body: {} },
			'POST /api/v1/workspaces/w1/services/v2/deploy': { body: { deploymentId: 'd0' } },
			'POST /api/v1/workspaces/w1/groups/g1/deploy': { body: { deploymentId: 'd1' } },
			'GET /api/v1/workspaces/w1/deployments/d1': { body: { id: 'd1', status: 'running', log: '' } },
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await userEvent.type(await screen.findByLabelText(/FAL_KEY/), 'k')
		await userEvent.click(screen.getByRole('radio', { name: 'My own domain' }))
		await userEvent.type(screen.getByPlaceholderText('happy.example.com'), 'happy.example.com')
		await userEvent.click(screen.getByRole('button', { name: 'Deploy Happy' }))
		expect(await screen.findByText(/choose Deploy again to carry on/)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Deploy Happy' }))
		expect(await screen.findByText('Deploying Happy')).toBeInTheDocument()
		expect(calls.filter((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')).toHaveLength(
			1,
		)
		expect(calls.some((c) => c.path.endsWith('/services/v2/deploy'))).toBe(true)
	})

	it('says what a left-out proxy did, and the To do it leaves (the app standard)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						parts: [
							happy.parts[0],
							{
								...happy.parts[1],
								dockerfile: 'nginx/Dockerfile',
								did: ["It compressed what it sent: Stackstead's proxy does this."],
							},
						],
						todo: [
							'Set cache headers (Cache-Control) for static files in the app itself; its proxy did this.',
						],
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText(/It compressed what it sent/)).toBeInTheDocument()
		expect(screen.getByText(/Set cache headers \(Cache-Control\)/)).toBeInTheDocument()
		expect(screen.getByRole('switch', { name: 'Keep nginx anyway' })).not.toBeChecked()
	})

	it('shows a Compose file it could not read as an amber warning with every line, not a tick (#894)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						warnings: [
							"The Compose file could not be read, so the Dockerfile was used instead.\ndecoding failed due to the following error(s):\n'services[postgres].ports[0]' expected a map\nLeft out because of this: postgres, redis.",
						],
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		const w = await screen.findByText(/Left out because of this: postgres, redis\./)
		expect(w.textContent).toContain('services[postgres].ports[0]')
		expect(w.closest('li')?.querySelector('.text-ok')).toBeNull()
	})

	it('opens a repository whose lists come as null, without taking the page away (#897)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: { ...happy, variables: null, notes: null, todo: null },
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText('Read the repository')).toBeInTheDocument()
		expect(screen.queryByText(/Something went wrong on this page/)).not.toBeInTheDocument()
	})

	it('says a page went wrong, not that the control server is silent, when the page itself breaks (#897)', async () => {
		vi.spyOn(console, 'error').mockImplementation(() => {})
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: { ...happy, variables: 5 }, servers: [test01] },
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText('Something went wrong on this page')).toBeInTheDocument()
		expect(screen.queryByText(/not answering/)).not.toBeInTheDocument()
	})

	it('marks required variables Needed, never offers to skip them, and fills one without touching the rest (#895)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						variables: [
							{
								name: 'POSTGRES_PASSWORD',
								state: 'need',
								note: '',
								required: true,
								reason: 'choose a database password',
							},
							{ name: 'JWT_SECRET', state: 'need', note: '', required: true },
							{ name: 'FAL_KEY', state: 'need', note: '' },
						],
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText('choose a database password')).toBeInTheDocument()
		expect(screen.getAllByText('Needed')).toHaveLength(2)
		// Only the optional one can be left empty.
		expect(screen.getAllByRole('button', { name: 'Leave it empty' })).toHaveLength(1)
		await userEvent.type(document.getElementById('var-POSTGRES_PASSWORD') as HTMLElement, 'hunter2hunter2')
		expect(screen.queryByText(/Left empty:/)).not.toBeInTheDocument()
		// JWT_SECRET is still empty, so there is no Deploy yet.
		expect(screen.queryByRole('button', { name: /^Deploy Happy/ })).not.toBeInTheDocument()
		expect(screen.getByRole('button', { name: /2 variables still need a value/ })).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Leave it empty' }))
		expect(screen.getAllByText(/Left empty:/)).toHaveLength(1)
		expect(screen.queryByRole('button', { name: /^Deploy Happy/ })).not.toBeInTheDocument()
	})

	it('with its data from Dokploy, starts nothing and opens the move', async () => {
		const telemaLike = {
			...happy,
			parts: [
				happy.parts[0],
				{
					name: 'postgres',
					kind: 'database',
					engine: 'postgres',
					version: '18',
					what: 'A PostgreSQL Stackstead runs',
					memoryMb: 512,
					public: false,
				},
				{
					name: 'minio',
					kind: 'image',
					image: 'minio/minio',
					tag: 'latest',
					what: '`minio/minio:latest` as it comes',
					memoryMb: 256,
					public: false,
				},
			],
		}
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: telemaLike, servers: [{ ...test01, freeMb: 4000 }] },
			},
			'POST /api/v1/workspaces/w1/apps': {
				body: {
					projectId: 'p1',
					environmentId: 'e1',
					groupId: 'g1',
					serviceIds: ['v1', 'v2'],
					databaseIds: ['v2'],
					services: { app: 'v1', postgres: 'v2' },
				},
			},
			'POST /api/v1/workspaces/w1/services/v2/deploy': { body: { deploymentId: 'd0' } },
			'GET /api/v1/workspaces/w1/imports': { body: { moves: [] } },
		})
		const router = renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('switch', { name: 'Leave minio out' }))
		await userEvent.click(screen.getByRole('radio', { name: 'Bring it from Dokploy' }))
		await userEvent.type(screen.getByLabelText(/FAL_KEY/), 'k')
		await userEvent.click(screen.getByRole('button', { name: 'Deploy Happy' }))
		await waitFor(() => expect(router.state.location.href).toBe('/w1/imports?into=p1'))
		const made = calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')
		if (!made) throw new Error('the app was not created')
		expect(
			(made.body as { parts: { name: string; kind: string }[] }).parts.find((p) => p.name === 'minio')?.kind,
		).toBe('left-out')
		expect(calls.some((c) => c.path.includes('/groups/'))).toBe(false)
		// Review C1: nothing starts before pairing shapes the databases after Dokploy's.
		expect(calls.some((c) => c.path.endsWith('/deploy'))).toBe(false)
	})

	it('says when no server has room', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: { ...happy, parts: [{ ...happy.parts[0], memoryMb: 2048 }] },
					servers: [{ ...test01, fits: false }],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText(/No server has that much free/)).toBeInTheDocument()
		expect(screen.getByRole('button', { name: /test-01/ })).toBeDisabled()
	})

	it('step 1 offers four ways in: two greyed as Coming soon, Dokploy opens the move', async () => {
		api()
		const router = renderAt('/w1/new/app')
		const image = await screen.findByRole('radio', { name: /An image/ })
		expect(image).toHaveAttribute('aria-disabled', 'true')
		await userEvent.click(image)
		expect(image).toHaveAttribute('aria-checked', 'false')
		expect(screen.getByRole('radio', { name: 'GitHub' })).toBeChecked()
		await userEvent.click(screen.getByRole('radio', { name: 'From Dokploy' }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/imports'))
	})

	it('keeping a left-out part makes it an exception, and the To do goes with the card', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						parts: [happy.parts[0], { ...happy.parts[1], dockerfile: 'nginx/Dockerfile' }],
						todo: ['Set cache headers in the app.'],
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText('1 item for Happy')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('switch', { name: 'Keep nginx anyway' }))
		expect(await screen.findByText('Exception')).toBeInTheDocument()
		expect(screen.queryByText('1 item for Happy')).not.toBeInTheDocument()
	})

	it('asks for a server, then for GitHub, first', async () => {
		api({}, { servers: [] })
		renderAt('/w1/new/app')
		expect(await screen.findByText('Add a server first')).toBeInTheDocument()
	})

	it('without GitHub, says to connect it in a new tab', async () => {
		api({}, { repos: [] })
		renderAt('/w1/new/app')
		const link = await screen.findByRole('link', { name: 'Connect GitHub' })
		expect(link).toHaveAttribute('target', '_blank')
		// Settings' GitHub section.
		expect(link).toHaveAttribute('href', '/w1/settings/github')
	})

	it('the New menu leads here', async () => {
		api()
		const router = renderAt('/w1/apps')
		await userEvent.click(await screen.findByRole('link', { name: 'Add an app' }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/new/app'))
	})
})
