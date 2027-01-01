// Tests for Add an app (docs/superpowers/plans/2026-11-21-add-an-app.md,
// Task 5): the searchable repository list, what Stackstead found, the parts,
// where it fits, what it needs, and the deploy.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Repository } from '@/api/apps'
import { matchRepos } from '@/components/RepoPicker'
import { type Proposal, proposalQuery, type ServerFit } from '@/routes/apps/add-app-queries'
import { importWait } from '@/routes/apps/import-wait'
import { joinCommand, splitCommand } from '@/routes/apps/part/settings/Behaviour'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

// Toasts are checked by what they say (#1005: Cancel).
vi.mock('sonner', async (real) => {
	const m = await real<typeof import('sonner')>()
	return { ...m, toast: Object.assign(vi.fn(), m.toast) }
})

const pollEvery = importWait.every
afterEach(() => {
	localStorage.clear()
	importWait.every = pollEvery
})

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

describe('joinCommand', () => {
	it('reads back the same words through splitCommand, quotes and all (#1195)', () => {
		for (const words of [
			['npx', 'prisma', 'migrate', 'deploy'],
			['sh', '-c', 'php artisan migrate --force && php artisan config:cache'],
			['sh', '-c', `echo "it's done"`],
			['node', '-e', "console.log('x')"],
			['sh', '-c', `printf '%s\\n' "a b"`],
			['echo', ''],
		])
			expect(splitCommand(joinCommand(words))).toEqual(words)
	})
})

/** The apps below build on this server: On GitHub is the default, so they say so first. */
async function deployHere() {
	await userEvent.click(await screen.findByRole('radio', { name: 'On this server' }))
	await userEvent.click(await screen.findByRole('button', { name: 'Deploy Happy' }))
}

describe('Add an app', () => {
	it('builds on GitHub by default: makes the app, switches it, deploys nothing and offers the set-up (#1800)', async () => {
		const calls = api({
			'POST /api/v1/workspaces/w1/apps': {
				body: { projectId: 'p1', groupId: 'g1', databaseIds: [], services: { app: 'v1' } },
			},
			'PUT /api/v1/workspaces/w1/projects/p1/build-where': { body: { where: 'github' } },
			'GET /api/v1/workspaces/w1/projects/p1/build/workflow': {
				body: { path: '.github/workflows/stackstead-happy.yml', content: 'name: Stackstead happy' },
			},
			'POST /api/v1/workspaces/w1/projects/p1/build/github': {
				body: { pullRequestUrl: 'https://github.com/iamkingsleyf/Happy/pull/3', pullRequestNumber: 3 },
			},
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		expect(await screen.findByRole('radio', { name: 'On GitHub' })).toBeChecked()
		expect(screen.getByRole('radio', { name: 'On this server' })).not.toBeChecked()
		// FAL_KEY is only optional here.
		await userEvent.click(screen.getByRole('button', { name: 'Add Happy' }))
		expect(await screen.findByText('Happy is made')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PUT' && c.path.endsWith('/projects/p1/build-where'))).toBe(true)
		expect(calls.some((c) => c.path.endsWith('/groups/g1/deploy'))).toBe(false)
		await userEvent.click(screen.getByRole('button', { name: 'Show the file' }))
		expect(await screen.findByText('name: Stackstead happy')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Open the pull request' }))
		expect(await screen.findByRole('link', { name: 'Pull request #3' })).toBeInTheDocument()
	})

	it('reads Happy and deploys it once FAL_KEY, which it requires, has a value', async () => {
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: { ...happy, variables: [{ name: 'FAL_KEY', state: 'need', note: '', required: true }] },
					servers: [test01],
				},
			},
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
		await deployHere()
		expect(await screen.findByText('Happy is live')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Open Happy' })).toHaveAttribute('href', '/w1/apps/p1')
		const made = calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')
		expect(made?.body).toMatchObject({ serverId: 's1', values: { FAL_KEY: 'fal-123' }, name: 'Happy' })
	})

	it('on GitHub it still looks for a database’s old data and deploys the database, and only the built parts wait (#1800, #1683)', async () => {
		importWait.every = 5
		const calls = api({
			'POST /api/v1/workspaces/w1/apps': {
				body: {
					projectId: 'p1',
					groupId: 'g1',
					serviceIds: ['v1', 'db1'],
					databaseIds: ['db1'],
					services: { app: 'v1', mariadb: 'db1' },
				},
			},
			'PUT /api/v1/workspaces/w1/projects/p1/build-where': { body: { where: 'github' } },
			'GET /api/v1/workspaces/w1/services/db1/import': {
				body: { run: { state: 'passed', reason: 'it had no data on the server.' } },
			},
			'POST /api/v1/workspaces/w1/services/db1/deploy': { body: { deploymentId: 'd0' } },
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('button', { name: 'Add Happy' }))
		expect(await screen.findByText('Happy is made')).toBeInTheDocument()
		const order = calls
			.map((c) => `${c.method} ${c.path.replace('/api/v1/workspaces/w1/', '')}`)
			.filter((c) => /build-where|services\/db1\/(import|deploy)|groups\/g1\/deploy/.test(c))
		expect(order).toEqual([
			'PUT projects/p1/build-where',
			'GET services/db1/import',
			'POST services/db1/deploy',
		])
	})

	it('on GitHub nothing is deployed but the databases: ready-made parts start with the first run of the workflow (#1800)', async () => {
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						parts: [
							happy.parts[0],
							{
								name: 'cache',
								kind: 'image',
								what: 'Runs redis:8',
								image: 'redis',
								tag: '8',
								memoryMb: 64,
								public: false,
							},
							happy.parts[1],
						],
					},
					servers: [test01],
				},
			},
			'POST /api/v1/workspaces/w1/apps': {
				body: { projectId: 'p1', groupId: 'g1', databaseIds: [], services: { app: 'v1', cache: 'v2' } },
			},
			'PUT /api/v1/workspaces/w1/projects/p1/build-where': { body: { where: 'github' } },
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('button', { name: 'Add Happy' }))
		expect(await screen.findByText('Happy is made')).toBeInTheDocument()
		expect(screen.getByText(/ready-made parts start with the first run of the workflow/)).toBeInTheDocument()
		expect(calls.filter((c) => c.method === 'POST' && /\/deploy$/.test(c.path))).toEqual([])
	})

	it('a switch that was made already counts as made, and the choice is fixed once the app is made (#1800)', async () => {
		let puts = 0
		api({
			'POST /api/v1/workspaces/w1/apps': {
				body: { projectId: 'p1', groupId: 'g1', databaseIds: [], services: { app: 'v1' } },
			},
			'PUT /api/v1/workspaces/w1/projects/p1/build-where': () =>
				++puts === 1
					? { status: 500, body: { error: { code: 'internal', message: 'The answer was lost.' } } }
					: { status: 422, body: { error: { code: 'invalid', message: 'Happy already builds on GitHub.' } } },
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('button', { name: 'Add Happy' }))
		expect(await screen.findByText(/The answer was lost\./)).toBeInTheDocument()
		expect(screen.getByRole('radio', { name: 'On this server' })).toBeDisabled()
		expect(screen.getByRole('radio', { name: 'On GitHub' })).toBeDisabled()
		await userEvent.click(screen.getByRole('button', { name: 'Add Happy' }))
		expect(await screen.findByText('Happy is made')).toBeInTheDocument()
	})

	it('a database is deployed once, even when the deploy after it is tried again (#1800)', async () => {
		importWait.every = 5
		let groups = 0
		const calls = api({
			'POST /api/v1/workspaces/w1/apps': {
				body: {
					projectId: 'p1',
					groupId: 'g1',
					databaseIds: ['db1'],
					services: { app: 'v1', mariadb: 'db1' },
				},
			},
			'GET /api/v1/workspaces/w1/services/db1/import': { body: { run: { state: 'passed', reason: '' } } },
			'POST /api/v1/workspaces/w1/services/db1/deploy': { body: { deploymentId: 'd0' } },
			'POST /api/v1/workspaces/w1/groups/g1/deploy': () =>
				++groups === 1
					? { status: 500, body: { error: { code: 'internal', message: 'No answer.' } } }
					: { body: { deploymentId: 'd1' } },
			'GET /api/v1/workspaces/w1/deployments/d1': { body: { id: 'd1', status: 'running', log: '' } },
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await deployHere()
		expect(await screen.findByText(/No answer\./)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Deploy Happy' }))
		await waitFor(() => expect(groups).toBe(2))
		expect(calls.filter((c) => c.path.endsWith('/services/db1/deploy'))).toHaveLength(1)
	})

	it('a refused switch says which button to press again, and the retry does not make the app twice or switch twice (#1800)', async () => {
		let puts = 0
		const calls = api({
			'POST /api/v1/workspaces/w1/apps': {
				body: { projectId: 'p1', groupId: 'g1', databaseIds: [], services: { app: 'v1' } },
			},
			'PUT /api/v1/workspaces/w1/projects/p1/build-where': () =>
				++puts === 1
					? { status: 422, body: { error: { code: 'invalid', message: 'GitHub is not reachable.' } } }
					: { body: { where: 'github' } },
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('button', { name: 'Add Happy' }))
		expect(await screen.findByText(/GitHub is not reachable\./)).toBeInTheDocument()
		expect(screen.getByText(/choose Add Happy again/)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Add Happy' }))
		expect(await screen.findByText('Happy is made')).toBeInTheDocument()
		expect(calls.filter((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')).toHaveLength(
			1,
		)
		expect(puts).toBe(2)
		// Once switched, a retry would not switch again: nothing more is sent.
	})

	it('an app with a Railpack part builds on this server, and On GitHub says it needs a Dockerfile (#1800)', async () => {
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						parts: [{ ...happy.parts[0], builder: 'railpack', dockerfile: undefined }, happy.parts[1]],
					},
					servers: [test01],
				},
			},
			'POST /api/v1/workspaces/w1/apps': {
				body: { projectId: 'p1', groupId: 'g1', databaseIds: [], services: { app: 'v1' } },
			},
			'POST /api/v1/workspaces/w1/groups/g1/deploy': { body: { deploymentId: 'd1' } },
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		const gh = await screen.findByRole('radio', { name: 'On GitHub' })
		expect(gh).toBeDisabled()
		expect(screen.getByRole('radio', { name: 'On this server' })).toBeChecked()
		expect(screen.getByText(/needs a Dockerfile to build on GitHub/)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Deploy Happy' }))
		await waitFor(() => expect(calls.some((c) => c.path.endsWith('/groups/g1/deploy'))).toBe(true))
		expect(calls.some((c) => c.path.endsWith('/build-where'))).toBe(false)
	})

	it('a refusal of the set-up shows its words and can be tried again (#1800)', async () => {
		let n = 0
		api({
			'POST /api/v1/workspaces/w1/apps': {
				body: { projectId: 'p1', groupId: 'g1', databaseIds: [], services: { app: 'v1' } },
			},
			'PUT /api/v1/workspaces/w1/projects/p1/build-where': { body: { where: 'github' } },
			'POST /api/v1/workspaces/w1/projects/p1/build/github': () =>
				++n === 1
					? {
							status: 422,
							body: { error: { code: 'invalid', message: 'Share the repository with the app first.' } },
						}
					: { body: { pullRequestUrl: 'https://github.com/iamkingsleyf/Happy/pull/3' } },
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('button', { name: 'Add Happy' }))
		await userEvent.click(await screen.findByRole('button', { name: 'Open the pull request' }))
		expect(await screen.findByText('Share the repository with the app first.')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Open the pull request' }))
		expect(await screen.findByRole('link', { name: 'Pull request #3' })).toBeInTheDocument()
	})

	it('waits for a database to be let go before it deploys anything (#1683)', async () => {
		importWait.every = 5
		let looks = 0
		const calls = api({
			'POST /api/v1/workspaces/w1/apps': {
				body: {
					projectId: 'p1',
					environmentId: 'e1',
					groupId: 'g1',
					serviceIds: ['v1', 'db1'],
					databaseIds: ['db1'],
					services: { app: 'v1', mariadb: 'db1' },
				},
			},
			// Held while Stackstead looks on the server for data an earlier run left.
			'GET /api/v1/workspaces/w1/services/db1/import': () =>
				++looks < 3
					? { body: { run: { state: 'running', reason: '' } } }
					: { body: { run: { state: 'passed', reason: 'it had no data on the server.' } } },
			'POST /api/v1/workspaces/w1/services/db1/deploy': { body: { deploymentId: 'd0' } },
			'POST /api/v1/workspaces/w1/groups/g1/deploy': { body: { deploymentId: 'd1' } },
			'GET /api/v1/workspaces/w1/deployments/d1': {
				body: {
					id: 'd1',
					status: 'succeeded',
					log: 'Started app-1',
					groupId: 'g1',
					serviceId: null,
					serviceIds: ['v1'],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await deployHere()
		expect(await screen.findByText('Happy is live')).toBeInTheDocument()
		const order = calls
			.map((c) => `${c.method} ${c.path.replace('/api/v1/workspaces/w1/', '')}`)
			.filter((c) => /services\/db1\/(import|deploy)|groups\/g1\/deploy/.test(c))
		// Three looks (two still running), and only then the deploys.
		expect(order).toEqual([
			'GET services/db1/import',
			'GET services/db1/import',
			'GET services/db1/import',
			'POST services/db1/deploy',
			'POST groups/g1/deploy',
		])
	})

	it('waits for a linked database too, which only the group deploy starts (#1704)', async () => {
		importWait.every = 5
		let looks = 0
		const calls = api({
			'POST /api/v1/workspaces/w1/apps': {
				body: {
					projectId: 'p1',
					environmentId: 'e1',
					groupId: 'g1',
					serviceIds: ['v1', 'db1'],
					// The app links to it, so it is not started alone; it is still looked at.
					databaseIds: [],
					looking: ['db1'],
					services: { app: 'v1', mariadb: 'db1' },
				},
			},
			'GET /api/v1/workspaces/w1/services/db1/import': () =>
				++looks < 2
					? { body: { run: { state: 'running', reason: '' } } }
					: { body: { run: { state: 'passed', reason: 'it had no data on the server.' } } },
			'POST /api/v1/workspaces/w1/groups/g1/deploy': { body: { deploymentId: 'd1' } },
			'GET /api/v1/workspaces/w1/deployments/d1': {
				body: {
					id: 'd1',
					status: 'succeeded',
					log: 'Started app-1',
					groupId: 'g1',
					serviceId: null,
					serviceIds: ['v1'],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await deployHere()
		expect(await screen.findByText('Happy is live')).toBeInTheDocument()
		const order = calls
			.map((c) => `${c.method} ${c.path.replace('/api/v1/workspaces/w1/', '')}`)
			.filter((c) => /services\/db1\/(import|deploy)|groups\/g1\/deploy/.test(c))
		// Looked at until the look is done, never started alone, then the group.
		expect(order).toEqual(['GET services/db1/import', 'GET services/db1/import', 'POST groups/g1/deploy'])
	})

	it('stops with the reason, deploying nothing, when the database stays held (#1683)', async () => {
		importWait.every = 5
		const calls = api({
			'POST /api/v1/workspaces/w1/apps': {
				body: {
					projectId: 'p1',
					environmentId: 'e1',
					groupId: 'g1',
					serviceIds: ['v1', 'db1'],
					databaseIds: ['db1'],
					services: { app: 'v1', mariadb: 'db1' },
				},
			},
			'GET /api/v1/workspaces/w1/services/db1/import': {
				body: {
					run: { state: 'failed', reason: 'Two volumes held its data; the old ones were not changed.' },
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await deployHere()
		expect(
			await screen.findByText(/mariadb is held: importing its data failed\. Two volumes held its data/),
		).toBeInTheDocument()
		expect(screen.getByText(/Nothing was deployed/)).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'POST' && /deploy$/.test(c.path))).toBe(false)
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

	it('an optional key never stops the deploy: it goes ahead with the key empty (#803, #810)', async () => {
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
		// FAL_KEY is optional: said so, left empty, and Deploy is already there.
		expect(await screen.findByText('Optional')).toBeInTheDocument()
		expect(screen.getByText('All set, 1 left empty')).toBeInTheDocument()
		await deployHere()
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')?.body,
			).toMatchObject({
				empty: ['FAL_KEY'],
			}),
		)
	})

	it('an optional key given a value is sent with it, not as empty', async () => {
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
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await userEvent.type(await screen.findByLabelText(/FAL_KEY/), 'fal-123')
		expect(screen.getByText('All set')).toBeInTheDocument()
		await deployHere()
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')?.body,
			).toMatchObject({ values: { FAL_KEY: 'fal-123' }, empty: [] }),
		)
	})

	it('proposes the release step it found, says why, and sends it; cleared, it sends none (#1195)', async () => {
		const made = {
			projectId: 'p1',
			environmentId: 'e1',
			groupId: 'g1',
			serviceIds: ['v1'],
			databaseIds: [],
			services: { app: 'v1' },
		}
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						variables: [],
						releaseStep: ['npx', 'prisma', 'migrate', 'deploy'],
						releaseWhy: "Found `prisma/migrations`: Prisma's migrations.",
					},
					servers: [test01],
				},
			},
			'POST /api/v1/workspaces/w1/apps': { body: made },
			'POST /api/v1/workspaces/w1/groups/g1/deploy': { body: { deploymentId: 'd1' } },
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		const input = await screen.findByLabelText('Release step command')
		expect(input).toHaveValue('npx prisma migrate deploy')
		expect(screen.getByText('prisma/migrations')).toBeInTheDocument()
		expect(screen.getAllByText('npx prisma migrate deploy').length).toBeGreaterThan(0)
		await deployHere()
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')?.body,
			).toMatchObject({ releaseStep: ['npx', 'prisma', 'migrate', 'deploy'] }),
		)
	})

	it('says which part the release step runs in when several are built (#1267)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						parts: [
							{ ...happy.parts[0], name: 'admin', dockerfile: 'admin/Dockerfile', context: 'admin' },
							{ ...happy.parts[0], name: 'api', dockerfile: 'api/Dockerfile', context: 'api' },
						],
						variables: [],
						releaseStep: ['npx', 'prisma', 'migrate', 'deploy'],
						releaseIn: 'api',
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await screen.findByLabelText('Release step command')
		expect(screen.getByText(/It runs in the image of/)).toHaveTextContent('It runs in the image of api.')
	})

	it('says the release step runs elsewhere when its part is left out (#1276 review)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						parts: [
							{ ...happy.parts[0], name: 'admin', dockerfile: 'admin/Dockerfile', context: 'admin' },
							{
								...happy.parts[0],
								name: 'api',
								kind: 'left-out',
								dockerfile: 'api/Dockerfile',
								context: 'api',
							},
						],
						variables: [],
						releaseStep: ['npx', 'prisma', 'migrate', 'deploy'],
						releaseIn: 'api',
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await screen.findByLabelText('Release step command')
		expect(screen.getByText(/is left out, so it runs in/)).toHaveTextContent(
			'api is left out, so it runs in the image of admin, the first part built from the repository: check that image can run it.',
		)
	})

	it('a release step cleared on the page is sent as none (#1195)', async () => {
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: { ...happy, variables: [], releaseStep: ['npm', 'run', 'migrate'] },
					servers: [test01],
				},
			},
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
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await userEvent.clear(await screen.findByLabelText('Release step command'))
		expect(screen.getByText('None')).toBeInTheDocument()
		await deployHere()
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')?.body,
			).toMatchObject({ releaseStep: [] }),
		)
	})

	it('the Summary never says everything is ready while a value is missing (#803)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						variables: [
							{
								name: 'CLICKHOUSE_PASSWORD_FOR_THE_ANALYTICS_DATABASE',
								state: 'need',
								note: '',
								required: true,
							},
							{ name: 'JWT_SECRET', state: 'need', note: '', required: true },
							{ name: 'UNSPLASH_KEY', state: 'need', note: '' },
						],
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		// Two are required; the optional one is not counted.
		expect(await screen.findByText('2 still need you')).toBeInTheDocument()
		const button = screen.getByRole('button', { name: '2 variables still need a value' })
		// A long name wraps inside the button, never past the column.
		expect(button).toHaveClass('whitespace-normal', 'break-words')
		expect(screen.queryByText('Everything else is ready.')).not.toBeInTheDocument()
		expect(screen.getByText('Give them a value and it is ready to deploy.')).toBeInTheDocument()
	})

	it('names the one variable that is missing, and the line under it agrees (#803)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						variables: [{ name: 'CLICKHOUSE_PASSWORD', state: 'need', note: '', required: true }],
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText('1 still needs you')).toBeInTheDocument()
		expect(
			screen.getByRole('button', { name: 'CLICKHOUSE_PASSWORD still needs a value' }),
		).toBeInTheDocument()
		expect(screen.queryByText('Everything else is ready.')).not.toBeInTheDocument()
	})

	it('"None, keep it private" makes every part private and asks for no domain (#803)', async () => {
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
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('radio', { name: 'None, keep it private' }))
		expect(screen.getByText('None, kept private')).toBeInTheDocument()
		await deployHere()
		await waitFor(() => {
			const body = calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')
				?.body as {
				parts: { name: string; public: boolean }[]
			}
			expect(body.parts.find((p) => p.name === 'app')?.public).toBe(false)
		})
		expect(calls.some((c) => c.path.endsWith('/domains'))).toBe(false)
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
		expect(screen.getByRole('button', { name: /(Deploy|Add) Happy/ })).toBeEnabled()
	})

	it('a part built beside a Compose file of images can be left out, and is built when kept again (#1686)', async () => {
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						variables: [],
						composeFile: 'compose.yml',
						parts: [
							{
								name: 'web',
								kind: 'image',
								what: 'Runs `ghcr.io/other-owner/app:1.0`',
								image: 'ghcr.io/other-owner/app',
								tag: '1.0',
								port: 8080,
								memoryMb: 256,
								public: true,
							},
							{
								name: 'happy',
								kind: 'build',
								what: 'Built by Railpack, which works out how from its files',
								builder: 'railpack',
								context: '.',
								port: 3000,
								memoryMb: 256,
								public: false,
							},
						],
					},
					servers: [test01],
				},
			},
			'POST /api/v1/workspaces/w1/apps': { status: 400, body: { error: 'stop here' } },
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('switch', { name: 'Leave happy out' }))
		const keep = await screen.findByRole('switch', { name: 'Keep happy anyway' })
		expect(keep).not.toBeChecked()
		await userEvent.click(keep)
		await deployHere()
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')).toBe(true),
		)
		const made = calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')
		if (!made) throw new Error('the app was not created')
		expect(
			(made.body as { parts: { name: string; kind: string }[] }).parts.find((p) => p.name === 'happy')?.kind,
		).toBe('build')
	})

	it('a repository with nothing to make cannot be deployed, and says why (#1686)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						variables: [],
						parts: [],
						warnings: [
							'No app code here. `compose/teme.yml` looks like a Compose file: choose it above to read it, or use Import a Compose file.',
						],
						composeFiles: ['compose/teme.yml'],
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText(/No app code here/)).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Deploy Happy' })).toBeDisabled()
	})

	it('the only part built is never offered to leave out (#1686)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: { ...happy, variables: [] }, servers: [test01] },
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await screen.findByRole('button', { name: /(Deploy|Add) Happy/ })
		expect(screen.queryByRole('switch', { name: 'Leave app out' })).toBeNull()
	})

	it('of several parts on the web, the address goes to web, or to the one picked (#2085)', async () => {
		const one = happy.parts[0]
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						variables: [],
						parts: [
							{ ...one, name: 'jobs', port: 8788 },
							{ ...one, name: 'web', port: 8790 },
						],
					},
					servers: [{ ...test01, addressDomain: '203-0-113-7.sslip.io' }],
				},
			},
			'POST /api/v1/workspaces/w1/apps': {
				body: {
					projectId: 'p1',
					environmentId: 'e1',
					groupId: 'g1',
					serviceIds: ['v1', 'v2'],
					databaseIds: [],
					services: { jobs: 'v1', web: 'v2' },
				},
			},
			'POST /api/v1/workspaces/w1/services/v2/domains': { status: 201, body: {} },
			'POST /api/v1/workspaces/w1/groups/g1/deploy': { body: { deploymentId: 'd1' } },
			'GET /api/v1/workspaces/w1/deployments/d1': { body: { id: 'd1', status: 'running', log: '' } },
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		// jobs is listed first, and web has the address.
		expect(await screen.findByText('https://web.203-0-113-7.sslip.io')).toBeInTheDocument()
		const pick = screen.getByRole('radiogroup', { name: 'The part its address opens' })
		await userEvent.click(within(pick).getByRole('radio', { name: 'jobs' }))
		expect(screen.getByText('https://jobs.203-0-113-7.sslip.io')).toBeInTheDocument()
		await userEvent.click(within(pick).getByRole('radio', { name: 'web' }))
		await userEvent.click(screen.getByRole('radio', { name: 'My own domain' }))
		await userEvent.type(screen.getByPlaceholderText('happy.example.com'), 'count.example.com')
		await deployHere()
		expect(await screen.findByText('Deploying Happy')).toBeInTheDocument()
		expect(calls.find((c) => c.path.endsWith('/services/v2/domains'))?.body).toEqual({
			host: 'count.example.com',
		})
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
		await deployHere()
		expect(await screen.findByText(/choose Deploy Happy again to carry on/)).toBeInTheDocument()
		await deployHere()
		expect(await screen.findByText('Deploying Happy')).toBeInTheDocument()
		expect(calls.filter((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')).toHaveLength(
			1,
		)
		expect(calls.some((c) => c.path.endsWith('/services/v2/deploy'))).toBe(true)
	})

	it("shows the running step's own log on the first deploy, not only the deploy's lines (#1042 item 6)", async () => {
		api({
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
			'POST /api/v1/workspaces/w1/services/v2/deploy': { body: { deploymentId: 'd0' } },
			'POST /api/v1/workspaces/w1/groups/g1/deploy': { body: { deploymentId: 'd1' } },
			'GET /api/v1/workspaces/w1/deployments/d1': {
				body: {
					id: 'd1',
					status: 'running',
					log: 'Building app from bd2b4b5 ... Its progress is in the Build step',
					services: [{ id: 'v1', name: 'app' }],
					images: {},
				},
			},
			'GET /api/v1/workspaces/w1/deployments/d1/steps': {
				body: {
					steps: [
						{
							key: 'clone',
							state: 'succeeded',
							startedAt: '2026-11-30T08:00:00Z',
							runAt: null,
							finishedAt: null,
						},
						{
							key: 'build:v1',
							state: 'running',
							startedAt: '2026-11-30T08:00:05Z',
							runAt: null,
							finishedAt: null,
						},
					],
				},
			},
			'GET /api/v1/workspaces/w1/deployments/d1/steps/build:v1/log': {
				text: 'exporting layers done\nsending tarball done\n',
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await userEvent.type(await screen.findByLabelText(/FAL_KEY/), 'k')
		await deployHere()
		expect(await screen.findByText(/sending tarball done/)).toBeInTheDocument()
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
								did: [
									"It compressed what it sent: Stackstead's proxy does this.",
									'It set cache headers for some files: To do: Set cache headers (Cache-Control) for static files in the app itself; its proxy did this.',
								],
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
		// One row for it, ending in its To do; never a second "Left for Happy" row (#803).
		expect(screen.getAllByText(/Set cache headers \(Cache-Control\)/)).toHaveLength(1)
		expect(screen.queryByText(/Left for Happy/)).not.toBeInTheDocument()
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
		expect(w.closest('li')?.querySelector('.text-ok-ink')).toBeNull()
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
		// The optional one is marked so, and is never in the way.
		expect(screen.getAllByText('Optional')).toHaveLength(1)
		await userEvent.type(document.getElementById('var-POSTGRES_PASSWORD') as HTMLElement, 'hunter2hunter2')
		// JWT_SECRET is still empty, so there is no Deploy yet.
		expect(screen.queryByRole('button', { name: /^(Deploy|Add) Happy/ })).not.toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'JWT_SECRET still needs a value' })).toBeInTheDocument()
		await userEvent.type(document.getElementById('var-JWT_SECRET') as HTMLElement, 'jwt-secret-value')
		expect(screen.getByRole('button', { name: /^(Deploy|Add) Happy/ })).toBeInTheDocument()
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
		await deployHere()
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

	it('starts a Git-built app on a server that builds, not one with builds off (#1032)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: happy,
					servers: [
						{ ...test01, id: 'sv-off', name: 'off-01', buildsOff: true },
						{ ...test01, id: 'sv-on', name: 'on-02' },
					],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await screen.findByRole('button', { name: /(Deploy|Add) Happy/ })
		expect(screen.queryByText(/does not build images/)).not.toBeInTheDocument()
	})

	// #2505: the app was made, its deploy refused, and it stayed in Apps.
	it('makes nothing for the control machine while apps are not allowed there, and asks for no deploy', async () => {
		const why = 'The control server runs here. An instance admin allows apps on it first.'
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: happy, servers: [{ ...test01, fits: false, appsOff: true, why }] },
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText(why)).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Apps are not allowed on test-01 yet' })).toBeDisabled()
		expect(calls.some((c) => c.path.includes('/deployments/'))).toBe(false)
	})

	it('warns before Deploy that the chosen server does not build (#1014)', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: happy, servers: [{ ...test01, buildsOff: true }] },
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('radio', { name: 'On this server' }))
		expect(await screen.findByText(/test-01 does not build images/)).toBeInTheDocument()
	})

	it('offers no address once the only public part is left out, and keeps the parts count and marks (#1014)', async () => {
		const proposal = {
			...happy,
			parts: [
				{
					name: 'minio',
					kind: 'image',
					image: 'minio/minio',
					tag: 'latest',
					what: '`minio/minio:latest` as it comes',
					memoryMb: 256,
					public: true,
				},
				{
					name: 'postgres',
					kind: 'database',
					engine: 'postgres',
					version: '18',
					what: 'A PostgreSQL Stackstead runs',
					memoryMb: 512,
					public: false,
				},
			],
		}
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal, servers: [test01] },
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText('2 parts')).toBeInTheDocument()
		expect(screen.getByText('Run by Stackstead')).toHaveClass('bg-ok-soft', 'text-ok-ink')
		expect(screen.getByRole('heading', { name: 'Its address' })).toBeInTheDocument()
		await userEvent.click(screen.getByRole('switch', { name: 'Leave minio out' }))
		expect(screen.queryByRole('heading', { name: 'Its address' })).not.toBeInTheDocument()
		expect(screen.getByText('None, kept private')).toBeInTheDocument()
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
		expect(await screen.findByText(/may use more memory than any server can give/)).toBeInTheDocument()
		expect(screen.getByRole('button', { name: /test-01/ })).toBeDisabled()
	})

	// #1617: a server that is not reporting is never chosen by itself; an online
	// one short of room is chosen, and says it is tight (#2050).
	it('never picks an offline server by itself', async () => {
		const offline = { ...test01, id: 's2', name: 'test001', freeMb: 16000, online: false }
		const online = { ...test01, id: 's3', name: 'serverla', freeMb: 1228, online: true }
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: { ...happy, parts: [{ ...happy.parts[0], memoryMb: 4915 }] },
					servers: [online, offline],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(
			await screen.findByText('Tight: its limits add up to 4.8 GB, and serverla has 1.2 GB of room.'),
		).toBeInTheDocument()
		expect(screen.getByRole('button', { name: /serverla/ })).toHaveAttribute('aria-pressed', 'true')
		expect(screen.getByText(/Offline\./)).toBeInTheDocument()
	})

	// #1611: the name field says what the name is, and starts with the name the server found free.
	it('says what its name is and fills the free name the server gave', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: { ...happy, name: 'happy-2' }, servers: [test01] },
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByLabelText(/Its name/)).toHaveValue('happy-2')
		expect(
			screen.getByText(
				"Your name for this site. Each app's name is its own; the part inside keeps the repository's name.",
			),
		).toBeInTheDocument()
	})

	// #1610: reading the repository brings its row up to date on the server,
	// so the list is read again and shows the repository as it now is.
	it('reads the repository list again after a repository is read', async () => {
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: happy, servers: [test01] },
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await screen.findByLabelText(/Its name/)
		await waitFor(() =>
			expect(calls.filter((c) => c.path.endsWith('/github/repositories')).length).toBeGreaterThan(1),
		)
	})

	it('says which server it came from, and which is chosen when that one cannot fit', async () => {
		const big = { ...test01, id: 's2', name: 'apps-01', spec: '4 vCPU, 8 GB', freeMb: 6000 }
		api(
			{
				'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
					body: {
						proposal: { ...happy, parts: [{ ...happy.parts[0], memoryMb: 2048 }] },
						servers: [big, { ...test01, fits: false }],
					},
				},
			},
			{
				servers: [
					{ id: 's1', name: 'test-01', status: 'online', cpuCount: 1, memTotalBytes: 2 ** 30 },
					{ id: 's2', name: 'apps-01', status: 'online', cpuCount: 4, memTotalBytes: 8 * 2 ** 30 },
				],
			},
		)
		renderAt('/w1/new/app?server=s1')
		expect(await screen.findByText(/1 vCPU, 1 GB\./)).toHaveTextContent('For test-01: 1 vCPU, 1 GB.')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		expect(
			await screen.findByText('test-01 was chosen, but Happy cannot go there. apps-01 is chosen instead.'),
		).toBeInTheDocument()
		expect(screen.getByRole('button', { name: /apps-01/ })).toHaveAttribute('aria-pressed', 'true')
	})

	it('says only that no server fits when the one it came from cannot fit either', async () => {
		api(
			{
				'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
					body: {
						proposal: { ...happy, parts: [{ ...happy.parts[0], memoryMb: 2048 }] },
						servers: [{ ...test01, fits: false }],
					},
				},
			},
			{ servers: [{ id: 's1', name: 'test-01', status: 'online', cpuCount: 1, memTotalBytes: 2 ** 30 }] },
		)
		renderAt('/w1/new/app?server=s1')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText(/may use more memory than any server can give/)).toBeInTheDocument()
		expect(screen.queryByText(/was chosen, but/)).toBeNull()
	})

	it('lists the repositories, and offers to share more on GitHub when none is called that', async () => {
		api()
		renderAt('/w1/new/app')
		const list = await screen.findByRole('list', { name: 'Repositories' })
		expect(within(list).getAllByRole('listitem').length).toBe(repos.length)
		await userEvent.type(screen.getByLabelText('Repository'), 'zzz')
		expect(screen.getByText(/No repository called “zzz”/)).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Share more on GitHub' })).toHaveAttribute(
			'href',
			'/w1/settings/github',
		)
	})

	it('step 1 offers working source choices, and Dokploy opens the move', async () => {
		api()
		const router = renderAt('/w1/new/app')
		expect(await screen.findByRole('button', { name: 'GitHub' })).toHaveAttribute('aria-pressed', 'true')
		expect(screen.getByRole('button', { name: 'Docker image' })).toBeEnabled()
		expect(screen.getByRole('button', { name: 'Compose' })).toBeEnabled()
		expect(screen.queryByText(/Coming soon/)).toBeNull()
		await userEvent.click(screen.getByRole('button', { name: 'Dokploy' }))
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

	it('keeps a service only in a profile with what it needs, and asks for its required values (#1278)', async () => {
		const worker = {
			name: 'worker',
			kind: 'left-out' as const,
			what: 'Left out: only in the `prod` profile.',
			memoryMb: 256,
			public: false,
			profiles: ['prod'],
			keepAs: 'build' as const,
			keepWhat: 'Built from `Dockerfile`, with no address',
			dockerfile: 'Dockerfile',
			needs: ['queue'],
		}
		const queue = {
			...worker,
			name: 'queue',
			keepAs: 'image' as const,
			keepWhat: '`rabbitmq:4` as it comes',
			needs: [],
		}
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						parts: [happy.parts[0], worker, queue],
						variables: [{ name: 'FOO', state: 'need', note: '', requiredFor: ['worker'] }],
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText('Only in a profile')).toBeInTheDocument()
		expect(screen.getByText('Optional')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('switch', { name: 'Keep worker' }))
		expect(screen.getByRole('switch', { name: 'Keep queue' })).toBeChecked()
		expect(screen.getByText('Needed')).toBeInTheDocument()
		expect(screen.queryByText('Exception')).not.toBeInTheDocument()
		// Letting queue go lets worker go, which needs it.
		await userEvent.click(screen.getByRole('switch', { name: 'Keep queue' }))
		expect(screen.getByRole('switch', { name: 'Keep worker' })).not.toBeChecked()
	})

	// #1991: a Needed variable's tag follows its field, and an optional one says what
	// leaving it empty does.
	it('marks a filled Needed variable Given, and says what an empty optional one means', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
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
						],
						variables: [
							{ name: 'FAL_KEY', state: 'need', note: '', required: true },
							{
								name: 'CUSTOM_DATABASE_URL',
								state: 'need',
								note: 'Its example value points at a developer’s computer or is a placeholder. Give the real one.',
							},
							{ name: 'CUSTOM_TEST_DATABASE_URL', state: 'need', note: '' },
							{ name: 'SENTRY_DSN', state: 'need', note: '' },
						],
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		const row = (n: string) => document.querySelector(`label[for="var-${n}"]`) as HTMLElement
		expect(within(await waitFor(() => row('FAL_KEY'))).getByText('Needed')).toBeInTheDocument()
		await userEvent.type(document.getElementById('var-FAL_KEY') as HTMLInputElement, 'fal-123')
		expect(within(row('FAL_KEY')).getByText('Given')).toBeInTheDocument()
		expect(within(row('FAL_KEY')).queryByText('Needed')).not.toBeInTheDocument()
		await userEvent.clear(document.getElementById('var-FAL_KEY') as HTMLInputElement)
		expect(within(row('FAL_KEY')).getByText('Needed')).toBeInTheDocument()
		expect(
			within(row('CUSTOM_DATABASE_URL')).getByText(/Empty is fine: Stackstead sets DATABASE_URL/),
		).toBeInTheDocument()
		expect(within(row('CUSTOM_DATABASE_URL')).queryByText(/developer’s computer/)).not.toBeInTheDocument()
		expect(
			within(row('CUSTOM_TEST_DATABASE_URL')).getByText(/Only used when running tests/),
		).toBeInTheDocument()
		expect(within(row('SENTRY_DSN')).getByText(/Empty leaves it unset/)).toBeInTheDocument()
	})

	it('offers the Railpack part left out when no app code was found, and keeps it when asked (#1707)', async () => {
		const happyPart = {
			name: 'happy',
			kind: 'left-out' as const,
			what: 'Built by Railpack, which works out how from its files',
			memoryMb: 256,
			public: true,
			keepAs: 'build' as const,
			keepWhat: 'Built by Railpack, which works out how from its files',
			builder: 'railpack',
		}
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: { ...happy, parts: [happyPart], variables: [] }, servers: [test01] },
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByText('Railpack may build it')).toBeInTheDocument()
		expect(screen.queryByText('Only in a profile')).not.toBeInTheDocument()
		expect(screen.queryByText(/profile/)).not.toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Deploy Happy' })).toBeDisabled()
		await userEvent.click(screen.getByRole('switch', { name: 'Keep happy' }))
		// Kept, it is a part to make: it asks for the port Railpack's build answers on.
		expect(screen.getByRole('button', { name: 'Say which port happy answers on' })).toBeEnabled()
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

describe('Add an app, the Compose file it reads (#1127)', () => {
	it('says the file it read and reads another when one is picked', async () => {
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						composeFile: 'compose.prod.yaml',
						composeFiles: ['compose.prod.yaml', 'compose.yaml'],
					},
					servers: [test01],
				},
			},
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2&composeFile=compose.yaml': {
				body: {
					proposal: {
						...happy,
						found: ['Read the repository', 'Read compose.yaml, as asked'],
						composeFile: 'compose.yaml',
						composeFiles: ['compose.yaml', 'compose.prod.yaml'],
					},
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		const pick = await screen.findByRole('combobox', { name: 'Compose file it reads' })
		expect(pick).toHaveTextContent('compose.prod.yaml')
		await userEvent.click(pick)
		await userEvent.click(await screen.findByRole('option', { name: 'compose.yaml' }))
		expect(await screen.findByText('Read compose.yaml, as asked')).toBeInTheDocument()
		expect(calls.some((c) => c.path.endsWith('&composeFile=compose.yaml'))).toBe(true)
	})

	it('keeps the file it read when another cannot be read', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						composeFile: 'compose.prod.yaml',
						composeFiles: ['compose.prod.yaml', 'compose.yaml'],
					},
					servers: [test01],
				},
			},
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2&composeFile=compose.yaml': {
				status: 502,
				body: { error: { code: 'github', message: 'GitHub did not answer.' } },
			},
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('combobox', { name: 'Compose file it reads' }))
		await userEvent.click(await screen.findByRole('option', { name: 'compose.yaml' }))
		expect(await screen.findByText(/GitHub did not answer/)).toBeInTheDocument()
		expect(screen.getByRole('combobox', { name: 'Compose file it reads' })).toHaveTextContent(
			'compose.prod.yaml',
		)
	})

	it('offers the files even when none could be read', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: { ...happy, composeFile: '', composeFiles: ['compose.yaml'] },
					servers: [test01],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		expect(await screen.findByRole('combobox', { name: 'Compose file it reads' })).toBeInTheDocument()
	})

	// #1622: a Dockerfile was used and a Compose file a folder down was found:
	// the page says which, and the picker offers it.
	it('offers a Compose file found in a folder when the Dockerfile was used', async () => {
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						composeFile: '',
						composeFiles: ['stackstead/compose.yml'],
						warnings: [
							'`stackstead/compose.yml` was found but not read: choose it above to read it instead of the Dockerfile.',
						],
					},
					servers: [test01],
				},
			},
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2&composeFile=stackstead%2Fcompose.yml':
				{
					body: {
						proposal: {
							...happy,
							found: ['Read stackstead/compose.yml, as asked'],
							composeFile: 'stackstead/compose.yml',
							composeFiles: ['stackstead/compose.yml'],
						},
						servers: [test01],
					},
				},
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		expect(await screen.findByText(/was found but not read: choose it above/)).toBeInTheDocument()
		const pick = await screen.findByRole('combobox', { name: 'Compose file it reads' })
		expect(pick).toHaveTextContent('None: the Dockerfile')
		await userEvent.click(pick)
		await userEvent.click(await screen.findByRole('option', { name: 'stackstead/compose.yml' }))
		expect(await screen.findByText('Read stackstead/compose.yml, as asked')).toBeInTheDocument()
		expect(calls.some((c) => c.path.includes('composeFile=stackstead'))).toBe(true)
	})

	it('keeps the name, the server and the values typed when another file is read', async () => {
		const prod = {
			...happy,
			composeFile: 'compose.prod.yaml',
			composeFiles: ['compose.prod.yaml', 'compose.yaml'],
		}
		const test02 = { ...test01, id: 's2', name: 'test-02' }
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: prod, servers: [test01, test02] },
			},
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2&composeFile=compose.yaml': {
				body: {
					proposal: { ...prod, found: ['Read compose.yaml, as asked'], composeFile: 'compose.yaml' },
					servers: [test01, test02],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		const name = await screen.findByLabelText('Its name')
		await userEvent.clear(name)
		await userEvent.type(name, 'Shop')
		await userEvent.type(screen.getByLabelText(/FAL_KEY/), 'fal-123')
		await userEvent.click(screen.getByRole('button', { name: /test-02/ }))
		await userEvent.click(screen.getByRole('combobox', { name: 'Compose file it reads' }))
		await userEvent.click(await screen.findByRole('option', { name: 'compose.yaml' }))
		expect(await screen.findByText('Read compose.yaml, as asked')).toBeInTheDocument()
		expect(screen.getByLabelText('Its name')).toHaveValue('Shop')
		expect(screen.getByLabelText(/FAL_KEY/)).toHaveValue('fal-123')
		expect(screen.getByRole('button', { name: /test-02/ })).toHaveAttribute('aria-pressed', 'true')
	})

	it('picking again the file that could not be read reads it again', async () => {
		let tries = 0
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						composeFile: 'compose.prod.yaml',
						composeFiles: ['compose.prod.yaml', 'compose.yaml'],
					},
					servers: [test01],
				},
			},
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2&composeFile=compose.yaml': () =>
				++tries === 1
					? { status: 502, body: { error: { code: 'github', message: 'GitHub did not answer.' } } }
					: {
							body: {
								proposal: {
									...happy,
									found: ['Read compose.yaml, as asked'],
									composeFile: 'compose.yaml',
									composeFiles: ['compose.yaml', 'compose.prod.yaml'],
								},
								servers: [test01],
							},
						},
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await userEvent.click(await screen.findByRole('combobox', { name: 'Compose file it reads' }))
		await userEvent.click(await screen.findByRole('option', { name: 'compose.yaml' }))
		expect(await screen.findByText(/GitHub did not answer/)).toBeInTheDocument()
		await userEvent.click(screen.getByRole('combobox', { name: 'Compose file it reads' }))
		await userEvent.click(await screen.findByRole('option', { name: 'compose.yaml' }))
		expect(await screen.findByText('Read compose.yaml, as asked')).toBeInTheDocument()
		expect(tries).toBe(2)
	})
})

describe('Add an app, the rest of the drawing (#1005)', () => {
	const made = {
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
	}
	const at = { ...test01, addressDomain: '203-0-113-7.sslip.io' }
	const deployment = (status: string) => ({
		'GET /api/v1/workspaces/w1/deployments/d1': {
			body: { id: 'd1', status, log: 'Building app', groupId: 'g1', serviceId: null, serviceIds: ['v1'] },
		},
	})
	async function open() {
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		await screen.findByText(/not at the top/)
	}

	it('says the real Stackstead address, in the summary and under Its address', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: happy, servers: [at], takenNames: [] },
			},
		})
		await open()
		expect(screen.getByText('app.203-0-113-7.sslip.io')).toBeInTheDocument()
		expect(screen.getByText('https://app.203-0-113-7.sslip.io')).toBeInTheDocument()
	})

	it('a name another app has gets another address, so it is not said', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: happy, servers: [at], takenNames: ['app'] },
			},
		})
		await open()
		expect(screen.queryByText(/sslip\.io/)).not.toBeInTheDocument()
		expect(screen.getByText('Its Stackstead address')).toBeInTheDocument()
	})

	it('while it deploys there is Cancel and no Open; it cancels the deploy', async () => {
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: { ...happy, variables: [] }, servers: [at], takenNames: [] },
			},
			...made,
			...deployment('running'),
			'POST /api/v1/workspaces/w1/deploys/d1/cancel': { body: {} },
		})
		await open()
		await deployHere()
		expect(await screen.findByText('Deploying Happy')).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: 'Open Happy' })).not.toBeInTheDocument()
		expect(screen.queryByRole('link', { name: 'The whole deploy, step by step' })).not.toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
		await waitFor(() =>
			expect(
				calls.some((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/deploys/d1/cancel'),
			).toBe(true),
		)
	})

	// Cancel before anything of it ran takes the app back, as the drawing
	// says (owner, 2026-12-04); one that ran stays and does not go live.
	for (const [removed, words] of [
		[true, 'takes back an app that never ran: Stopped, and the form again'],
		[false, 'leaves an app that ran: it does not go live'],
	] as const) {
		it(`Cancel ${words}`, async () => {
			vi.mocked(toast).mockClear()
			let cancelled = false
			const calls = api({
				'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
					body: { proposal: { ...happy, variables: [] }, servers: [at], takenNames: [] },
				},
				...made,
				'GET /api/v1/workspaces/w1/deployments/d1': () => ({
					body: {
						id: 'd1',
						status: cancelled ? 'cancelled' : 'running',
						log: 'Building app',
						groupId: 'g1',
						serviceId: null,
						serviceIds: ['v1'],
					},
				}),
				'POST /api/v1/workspaces/w1/deploys/d1/cancel': () => {
					cancelled = true
					return { body: {} }
				},
				'POST /api/v1/workspaces/w1/apps/p1/cancel': { body: { removed } },
			})
			await open()
			await deployHere()
			await userEvent.click(await screen.findByRole('button', { name: 'Cancel' }))
			await waitFor(() =>
				expect(
					calls.some((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps/p1/cancel'),
				).toBe(true),
			)
			if (removed) {
				await waitFor(() =>
					expect(toast).toHaveBeenCalledWith('Stopped', { description: 'Nothing was created.' }),
				)
				expect(await screen.findByRole('button', { name: 'Deploy Happy' })).toBeInTheDocument()
			} else {
				await waitFor(() => expect(toast).toHaveBeenCalledWith('Cancelling. Happy does not go live.'))
				expect(screen.queryByRole('button', { name: 'Deploy Happy' })).not.toBeInTheDocument()
			}
		})
	}

	it('a deploy that went live as Cancel was pressed is left alone', async () => {
		vi.mocked(toast).mockClear()
		let live = false
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: { ...happy, variables: [] }, servers: [at], takenNames: [] },
			},
			...made,
			'GET /api/v1/workspaces/w1/deployments/d1': () => ({
				body: {
					id: 'd1',
					status: live ? 'succeeded' : 'running',
					log: '',
					groupId: 'g1',
					serviceId: null,
					serviceIds: ['v1'],
				},
			}),
			'POST /api/v1/workspaces/w1/deploys/d1/cancel': () => {
				live = true
				return {
					status: 422,
					body: { error: { code: 'invalid', message: 'This deploy has already finished.' } },
				}
			},
		})
		await open()
		await deployHere()
		await userEvent.click(await screen.findByRole('button', { name: 'Cancel' }))
		expect(await screen.findByText('Happy is live')).toBeInTheDocument()
		expect(calls.some((c) => c.path === '/api/v1/workspaces/w1/apps/p1/cancel')).toBe(false)
		expect(toast).not.toHaveBeenCalled()
	})

	it('live, it offers Open, its address and Add another app, and no Cancel', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: { ...happy, variables: [] }, servers: [at], takenNames: [] },
			},
			...made,
			...deployment('succeeded'),
		})
		await open()
		await deployHere()
		expect(await screen.findByText('Happy is live')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Open Happy' })).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'app.203-0-113-7.sslip.io' })).toHaveAttribute(
			'href',
			'https://app.203-0-113-7.sslip.io',
		)
		expect(screen.getByRole('button', { name: 'Add another app' })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument()
	})
})

describe('Add an app, a variable every part sets the same (#1088)', () => {
	const twoParts: Proposal = {
		...happy,
		parts: [
			{ ...happy.parts[0], name: 'web' },
			{ name: 'worker', kind: 'build', what: 'Built from `Dockerfile`', memoryMb: 256, public: false },
		],
		variables: [],
		shared: [
			{ name: 'BETTER_AUTH_URL', parts: ['web', 'worker'] },
			{ name: 'LOG_LEVEL', parts: ['web', 'worker'] },
		],
	}
	it('offers to share it, on by default, and sends the names left on', async () => {
		const calls = api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: twoParts, servers: [test01] },
			},
			'POST /api/v1/workspaces/w1/apps': { status: 422, body: { error: { message: 'stop here' } } },
		})
		renderAt('/w1/new/app')
		await userEvent.type(await screen.findByLabelText('Repository'), 'hap')
		await userEvent.click(screen.getByRole('button', { name: /Happy/ }))
		const share = await screen.findByRole('switch', { name: 'Share LOG_LEVEL' })
		expect(share).toBeChecked()
		expect(
			screen.getAllByText('web and worker set it the same. Shared, it is one value they all read.'),
		).toHaveLength(2)
		await userEvent.click(share)
		await deployHere()
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'POST' && c.path === '/api/v1/workspaces/w1/apps')?.body,
			).toMatchObject({
				share: ['BETTER_AUTH_URL'],
			}),
		)
	})
})

// #2050: a server's room is measured from what it really uses; the new app's
// limits past it are said ("Tight"), not refused, and the Summary gives the limits.
describe('Add an app, memory against the measured room (#2050)', () => {
	const two: Proposal = {
		...happy,
		parts: [
			{ ...happy.parts[0], memoryMb: 1024 },
			{
				name: 'postgres',
				kind: 'database',
				engine: 'postgres',
				version: '18',
				what: 'A PostgreSQL Stackstead runs',
				memoryMb: 512,
				copies: 1,
				public: false,
			},
			happy.parts[1],
		],
	}
	const biokpo: ServerFit = {
		...test01,
		name: 'biokpo',
		spec: '6 vCPU, 11.4 GB',
		freeMb: 3100,
		needMb: 1536,
		totalMb: 11673,
		marginMb: 1167,
		usedMb: 7400,
		ceilingMb: 1536,
	}

	it('says no per-part figure, and the Summary gives the limits and what is left', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: { proposal: two, servers: [biokpo] },
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		const sum = await screen.findByRole('complementary', { name: 'Summary' })
		expect(within(sum).getByText('1.5 GB limits')).toBeInTheDocument()
		expect(within(sum).getByText('biokpo · 1.5 GB left after')).toBeInTheDocument()
		expect(screen.queryByText(/Set aside on the server/)).toBeNull()
	})

	it('lets a tight server be chosen, and says it is tight', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: { ...happy, parts: [{ ...happy.parts[0], memoryMb: 2048 }] },
					servers: [{ ...test01, freeMb: 1126, totalMb: 4096, marginMb: 1024 }],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		const card = await screen.findByRole('button', { name: /test-01/ })
		expect(card).toHaveAttribute('aria-pressed', 'true')
		expect(card).toBeEnabled()
		expect(
			within(card).getByText('Tight: its limits add up to 2 GB, and test-01 has 1.1 GB of room.'),
		).toBeInTheDocument()
	})

	// #1720: a server with room offers more than 2 GB, and the file's own 3 GB
	// stays chosen; one without room offers no size it can't give.
	it("offers sizes above 2 GB that the chosen server can give, and keeps the file's", async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: { ...happy, parts: [{ ...happy.parts[0], memoryMb: 3072 }] },
					servers: [{ ...test01, freeMb: 9000, totalMb: 8192, marginMb: 1024 }],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		const picker = await screen.findByRole('combobox', { name: /^Memory for / })
		expect(picker).toHaveTextContent('3 GB')
		await userEvent.click(picker)
		expect(await screen.findByRole('option', { name: '4 GB' })).toBeInTheDocument()
		expect(screen.getByRole('option', { name: '6 GB' })).toBeInTheDocument()
		expect(screen.queryByRole('option', { name: '8 GB' })).toBeNull()
	})

	// #1719: shared memory counts inside the memory limit, so no size at or under it is offered,
	// and the part says so, naming the variable that sets it.
	it('offers only sizes above its shared memory, and says why', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: {
						...happy,
						parts: [{ ...happy.parts[0], memoryMb: 384, shmMb: 256, shmVar: 'CHROME_WORKER_SHM' }],
					},
					servers: [{ ...test01, freeMb: 9000, totalMb: 8192, marginMb: 1024 }],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		const picker = await screen.findByRole('combobox', { name: /^Memory for / })
		await userEvent.click(picker)
		expect(await screen.findByRole('option', { name: '384 MB' })).toHaveAttribute('aria-selected', 'true')
		expect(screen.queryByRole('option', { name: '256 MB' })).toBeNull()
		expect(screen.queryByRole('option', { name: '128 MB' })).toBeNull()
		expect(
			screen.getByText(
				'Its 256 MB of shared memory counts inside this: pick more than 256 MB, or lower CHROME_WORKER_SHM.',
			),
		).toBeInTheDocument()
	})

	it('never fits a part whose ceiling is more than the server can give', async () => {
		api({
			'GET /api/v1/workspaces/w1/apps/proposal?installationId=1&repoId=2': {
				body: {
					proposal: { ...happy, parts: [{ ...happy.parts[0], memoryMb: 2048 }] },
					servers: [{ ...test01, freeMb: 9000, totalMb: 2048, marginMb: 1024 }],
				},
			},
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		expect(await screen.findByRole('button', { name: /test-01/ })).toBeDisabled()
		expect(screen.getByText(/app may use up to 2 GB, more than test-01 can give/)).toBeInTheDocument()
	})
})

// #2186: an app that prints how to set it up says so in its release step, which is not the last step.
describe('Add an app, once the first deploy is live', () => {
	it('shows what the release step printed on its own, and the whole deploy in the log', async () => {
		const step = (key: string, n: number) => ({
			key,
			state: 'succeeded',
			startedAt: `2026-12-23T20:04:0${n}Z`,
			runAt: `2026-12-23T20:04:0${n}Z`,
			finishedAt: `2026-12-23T20:04:0${n + 1}Z`,
		})
		const log = (key: string, text: string) => ({
			[`GET /api/v1/workspaces/w1/deployments/d1/steps/${key}/log`]: { text },
		})
		api({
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
					log: '',
					services: [
						{ id: 'v1', name: 'web' },
						{ id: 'v2', name: 'worker' },
					],
					images: {},
				},
			},
			'GET /api/v1/workspaces/w1/deployments/d1/steps': {
				body: { steps: [step('release', 1), step('start:v1', 2), step('start:v2', 3), step('stop', 4)] },
			},
			...log(
				'release',
				'20:04:01  Open https://shop.example.com/admin/setup and enter this setup code:\n20:04:01  ABCD-1234\n',
			),
			...log('start:v1', '20:04:02  web is healthy\n'),
			...log('start:v2', '20:04:03  worker is up\n'),
			...log('stop', '20:04:04  Stopping the old copies of web\n'),
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await userEvent.type(await screen.findByLabelText(/FAL_KEY/), 'k')
		await deployHere()
		const said = await screen.findByRole('region', { name: /^What .* said$/ })
		expect(said).toHaveTextContent('ABCD-1234')
		expect(within(said).getByRole('button', { name: 'Copy' })).toBeInTheDocument()
		const box = screen.getByRole('log', { name: 'Deploy log' })
		for (const line of [
			'── Release step',
			'20:04:01 ABCD-1234',
			'── Start and check · web',
			'── Start and check · worker',
			'20:04:03 worker is up',
			'── Stop the old version',
		])
			await waitFor(() => expect(box).toHaveTextContent(line))
	})
})

describe('Add an app, the build log of the first deploy (#1796)', () => {
	const at = (key: string, state: string, n: number) => ({
		key,
		state,
		startedAt: `2026-12-11T08:00:0${n}Z`,
		runAt: `2026-12-11T08:00:0${n}Z`,
		finishedAt: null,
	})
	const names = ['web', 'api', 'worker-graphics', 'worker-mail', 'cron']
	async function deploy(round: () => number, parts = 5) {
		const lines = (n: number) => Array.from({ length: n }, (_, i) => `step line ${i + 1}`).join('\n')
		api({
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
					status: 'running',
					log: '',
					services: names.map((n, i) => ({ id: `v${i}`, name: n })),
					images: {},
				},
			},
			'GET /api/v1/workspaces/w1/deployments/d1/steps': {
				body: {
					steps:
						parts === 1
							? [at('clone', 'succeeded', 0), at('build:v2', 'running', 3)]
							: [
									at('clone', 'succeeded', 0),
									at('build:v0', 'succeeded', 1),
									at('build:v1', 'succeeded', 2),
									at('build:v2', 'running', 3),
									at('build:v3', 'waiting', 4),
									at('build:v4', 'waiting', 5),
								],
				},
			},
			'GET /api/v1/workspaces/w1/deployments/d1/steps/build:v2/log': () => ({ text: lines(round()) }),
		})
		renderAt('/w1/new/app')
		await userEvent.click(await screen.findByRole('button', { name: /Happy/ }))
		await userEvent.type(await screen.findByLabelText(/FAL_KEY/), 'k')
		await deployHere()
	}

	it('names the part that builds and how many there are', async () => {
		await deploy(() => 3)
		expect(await screen.findByText('Build · worker-graphics (3 of 5)')).toBeInTheDocument()
	})

	it('a one-part app has no part line, and the box keeps its usual top margin', async () => {
		await deploy(() => 3, 1)
		const box = (await screen.findByText('step line 3')).closest('[data-match="term"]')
		expect(screen.queryByText(/Build ·/)).not.toBeInTheDocument()
		expect(box?.className).toContain('mt-3.5')
		expect(box).toHaveAttribute('aria-label', 'Deploy log')
		expect(box).toHaveAttribute('role', 'log')
		expect(box).toHaveAttribute('tabindex', '0')
	})

	it('the box is a log named by the part line', async () => {
		await deploy(() => 3)
		const part = await screen.findByText('Build · worker-graphics (3 of 5)')
		expect(screen.getByRole('log')).toHaveAccessibleName('Build · worker-graphics (3 of 5)')
		expect(part.id).toBeTruthy()
	})

	it('keeps its height and the earlier lines when the log is read again', async () => {
		let n = 12
		await deploy(() => n)
		const box = async () => (await screen.findByText('step line 12')).closest('[data-match="term"]')
		const first = await box()
		const height = first?.className.match(/(?:^|\s)h-\S+/)?.[0]
		expect(height).toBeTruthy()
		expect(first?.className).not.toMatch(/max-h-/)
		n = 20
		expect(await screen.findByText('step line 20', {}, { timeout: 5000 })).toBeInTheDocument()
		const after = await box()
		expect(after).toBe(first)
		expect(after?.className).toContain(height)
		expect(screen.getByText('step line 1')).toBeInTheDocument()
		expect(screen.getByText('step line 12')).toBeInTheDocument()
	}, 10000)

	it('follows the newest line, and stops following when the viewer scrolls up', async () => {
		let n = 12
		await deploy(() => n)
		const el = (await screen.findByText('step line 12')).closest('[data-match="term"]') as HTMLElement
		Object.defineProperty(el, 'scrollHeight', { configurable: true, value: 1000 })
		Object.defineProperty(el, 'clientHeight', { configurable: true, value: 220 })
		// Up from the bottom: the next refresh leaves the place alone.
		el.scrollTop = 100
		el.dispatchEvent(new Event('scroll'))
		n = 13
		await screen.findByText('step line 13', {}, { timeout: 5000 })
		expect(el.scrollTop).toBe(100)
		// Back at the bottom: it follows again.
		el.scrollTop = 780
		el.dispatchEvent(new Event('scroll'))
		n = 14
		await screen.findByText('step line 14', {}, { timeout: 5000 })
		expect(el.scrollTop).toBe(1000)
	}, 15000)
})
