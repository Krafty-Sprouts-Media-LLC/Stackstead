// The app's Deployments tab (#973): the live deploy once under a filter, the
// roll back and cancel gates by role, Cancel asking first, Explain on the part
// that failed, and the top line from each part's real source.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const WEB = {
	id: 'web1',
	name: 'Web',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/a/web',
	tag: '1',
	groupId: null,
}
const WORKER = {
	id: 'wk1',
	name: 'Worker',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/a/worker',
	tag: '1',
	groupId: null,
}

const project = {
	id: 'p1',
	slug: 'telema',
	name: 'Telema',
	createdAt: '2026-11-01T10:00:00Z',
	environments: [
		{
			id: 'e1',
			name: 'production',
			serverId: 's1',
			serverName: 'apps-01',
			gitBranch: 'main',
			services: [WEB, WORKER],
		},
	],
}

const svc = (s: typeof WEB, source: 'registry' | 'git', extra: object = {}) => ({
	body: {
		...s,
		environmentId: 'e1',
		projectId: 'p1',
		settings: { replicas: 1, port: 3000 },
		liveSettings: null,
		createdAt: '2026-11-01T10:00:00Z',
		source: { active: source, git: { waitForChecks: null } },
		...extra,
	},
})

const part = (id: string, name: string, state: string, deploymentId: string, extra: object = {}) => ({
	serviceId: id,
	name,
	kind: 'app',
	deploymentId,
	state,
	version: { image: 'ghcr.io/a/x', tag: 'latest', digest: `sha256:${'a'.repeat(7)}bcdef0123456789` },
	before: null,
	...extra,
})

const entry = (id: string, state: string, parts: ReturnType<typeof part>[], extra: object = {}) => ({
	id,
	deploymentIds: parts.map((p) => p.deploymentId),
	state,
	trigger: 'registry',
	startedBy: '',
	startedByUserId: null,
	createdAt: '2026-11-20T10:00:00Z',
	startedAt: '2026-11-20T10:00:00Z',
	finishedAt: state === 'running' ? null : '2026-11-20T10:01:00Z',
	tag: 'latest',
	source: 'registry',
	commit: '',
	commitMessage: '',
	label: '',
	rollbackOf: null,
	live: false,
	versionLive: false,
	failedStep: '',
	reason: '',
	parts,
	...extra,
})

function api(
	role: string,
	deploys: unknown[],
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
	source: 'registry' | 'git' = 'registry',
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/projects`]: { body: { projects: [project] } },
		[`GET ${W}/servers`]: { body: { servers: [] } },
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/integrations`]: { body: { integrations: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/projects/p1/map`]: { body: { environment: null, environments: [], parts: [] } },
		[`GET ${W}/services/web1`]: svc(WEB, source),
		[`GET ${W}/services/wk1`]: svc(WORKER, 'registry'),
		[`GET ${W}/environments/e1/deploys`]: { body: deploys },
		[`GET ${W}/environments/e1/deploys?state=failed`]: { body: deploys },
		[`GET ${W}/environments/e1/triggers`]: { body: { triggers: [], registry: [] } },
		...extra,
	})
}

const live = entry(
	'd2',
	'succeeded',
	[part('web1', 'Web', 'live', 'dep-web-2'), part('wk1', 'Worker', 'live', 'dep-wk-2')],
	{ live: true, label: 'Live one' },
)
const older = entry(
	'd1',
	'succeeded',
	[part('web1', 'Web', 'kept', 'dep-web-1'), part('wk1', 'Worker', 'kept', 'dep-wk-1')],
	{ label: 'Older one' },
)
const partly = entry(
	'd3',
	'partial',
	[
		part('web1', 'Web', 'live', 'dep-web-3'),
		part('wk1', 'Worker', 'failed', 'dep-wk-3', { lastLines: ['connect ECONNREFUSED'] }),
	],
	{ label: 'Partly one' },
)
const going = entry(
	'd4',
	'running',
	[part('web1', 'Web', 'starting', 'dep-web-4'), part('wk1', 'Worker', 'waiting', 'dep-wk-4')],
	{
		label: 'Going one',
		steps: [
			{ deploymentId: 'dep-web-4', key: 'pull', state: 'succeeded' },
			{ deploymentId: 'dep-web-4', key: 'start:web1', state: 'running' },
		],
	},
)

describe('Deployments tab', () => {
	it('shows the live deploy once when a filter is on', async () => {
		api('developer', [live, older], {
			[`GET ${W}/environments/e1/deploys?state=failed`]: { body: [live, older] },
		})
		renderAt('/w1/apps/telema/deployments')
		await screen.findByText('Older one')
		fireEvent.change(screen.getByLabelText('State'), { target: { value: 'failed' } })
		await waitFor(() => expect(screen.getAllByText('Live one')).toHaveLength(1))
		await screen.findByText('Older one')
		expect(screen.getAllByText('Live one')).toHaveLength(1)
	})

	// The server's own shape (#963): read as a plain list it crashed the page,
	// "E.find is not a function" (owner's Telema test, 2026-11-30).
	it('reads the list as the server sends it, with its live parts and next page', async () => {
		const real = { deploys: [partly, live, older], live: {}, liveDeployId: 'd2', next: null }
		api('developer', [], {
			[`GET ${W}/environments/e1/deploys`]: { body: real },
			[`GET ${W}/environments/e1/deploys?state=failed`]: { body: real },
		})
		renderAt('/w1/apps/telema/deployments')
		await screen.findByText('Older one')
		expect(screen.getAllByText(/^(Partly|Live|Older) one$/).map((x) => x.textContent)).toEqual([
			'Live one',
			'Partly one',
			'Older one',
		])
	})

	it('lists newest first with the live deploy pinned under its own heading', async () => {
		api('developer', [partly, live, older])
		renderAt('/w1/apps/telema/deployments')
		await screen.findByText('Older one')
		const titles = screen.getAllByText(/^(Partly|Live|Older) one$/).map((x) => x.textContent)
		expect(titles).toEqual(['Live one', 'Partly one', 'Older one'])
		expect(screen.getByText('Live now', { selector: 'p' })).toBeTruthy()
	})

	it('offers Roll back and Cancel to a developer', async () => {
		api('developer', [going, live, older])
		renderAt('/w1/apps/telema/deployments')
		expect(await screen.findByRole('button', { name: 'Roll back to this' })).toBeTruthy()
		expect(screen.getByRole('button', { name: 'Cancel' })).toBeTruthy()
	})

	it('offers neither Roll back, Cancel nor Deploy to a viewer', async () => {
		api('viewer', [going, live, older])
		renderAt('/w1/apps/telema/deployments')
		await screen.findByText('Older one')
		expect(screen.queryByRole('button', { name: 'Roll back to this' })).toBeNull()
		expect(screen.queryByRole('button', { name: 'Cancel' })).toBeNull()
		expect(screen.queryByRole('button', { name: /Deploy/ })).toBeNull()
	})

	it('asks before it cancels a running deploy, and posts the cancel', async () => {
		const calls = api('developer', [going, live])
		renderAt('/w1/apps/telema/deployments')
		fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }))
		expect(await screen.findByText(/Cancel this deploy of Telema\?/)).toBeTruthy()
		expect(calls.some((c) => c.path.endsWith('/cancel'))).toBe(false)
		fireEvent.click(screen.getByRole('button', { name: 'Keep deploying' }))
		expect(screen.queryByText(/Cancel this deploy of Telema\?/)).toBeNull()
		fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
		fireEvent.click(await screen.findByRole('button', { name: 'Cancel the deploy' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/deploys/d4/cancel`)).toBe(true),
		)
	})

	it('says in text why Deploy is off while a deploy runs', async () => {
		api('developer', [going, live])
		renderAt('/w1/apps/telema/deployments')
		expect(await screen.findByText('A deploy is running. Another waits until it ends.')).toBeTruthy()
		expect(screen.getByRole('button', { name: 'Deploying' })).toBeDisabled()
	})

	it('shows each step done with a tick, the one running in bold', async () => {
		api('developer', [going, live])
		renderAt('/w1/apps/telema/deployments')
		const trail = (await screen.findByText('Pull')).closest('p') as HTMLElement
		expect(within(trail).getByLabelText('done')).toBeTruthy()
		expect(within(trail).getByText('Start').className).toContain('font-semibold')
	})

	it('explains the part that failed, not the one that worked', async () => {
		const calls = api('developer', [partly, live], {
			[`GET ${W}/assistant/settings`]: { body: { configured: false } },
			[`POST ${W}/assistant/ask`]: { text: '' },
		})
		renderAt('/w1/apps/telema/deployments')
		fireEvent.click(await screen.findByRole('button', { name: 'Explain' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${W}/assistant/ask`)).toBe(true))
		const ask = calls.find((c) => c.path === `${W}/assistant/ask`)
		expect(JSON.stringify(ask?.body)).toContain('dep-wk-3')
		expect(JSON.stringify(ask?.body)).not.toContain('dep-web-3')
	})

	it('a part that failed with no lines says so, not an empty box', async () => {
		const quiet = entry('d5', 'failed', [part('web1', 'Web', 'failed', 'dep-web-5')], { label: 'Quiet one' })
		api('developer', [quiet])
		renderAt('/w1/apps/telema/deployments')
		expect(await screen.findByText('It wrote nothing before it stopped.')).toBeTruthy()
	})

	it('hides an empty Scheduled runs and the registry line when nothing is watched', async () => {
		api('developer', [live])
		renderAt('/w1/apps/telema/deployments')
		await screen.findByText('Live one')
		expect(screen.queryByRole('heading', { name: 'Scheduled runs' })).toBeNull()
		expect(screen.queryByText(/Registry: last checked/)).toBeNull()
	})
})

describe('Deployments tab: how new versions arrive (#890)', () => {
	it('says pushes deploy when a part builds from Git, and labels the button with the branch', async () => {
		api('developer', [live], {}, 'git')
		renderAt('/w1/apps/telema/deployments')
		expect(await screen.findByText(/Every push to main deploys Web by itself/)).toBeTruthy()
		expect(screen.getByRole('button', { name: 'Deploy main' })).toBeTruthy()
	})

	it('does not say pushes deploy when the part builds from a registry, even if past deploys came from Git', async () => {
		const fromGit = entry('d9', 'succeeded', [part('web1', 'Web', 'live', 'x')], {
			live: true,
			source: 'git',
			trigger: 'git',
			label: 'Old git deploy',
		})
		api('developer', [fromGit])
		renderAt('/w1/apps/telema/deployments')
		await screen.findByText('Old git deploy')
		expect(screen.queryByText(/Every push to/)).toBeNull()
		expect(screen.getByText(/You can always press Deploy\./)).toBeTruthy()
		expect(screen.getAllByRole('button', { name: 'Deploy' }).length).toBeGreaterThan(0)
		expect(screen.queryByRole('button', { name: 'Deploy main' })).toBeNull()
	})

	it('says the registry is checked when a part watches one', async () => {
		api('developer', [live], {
			[`GET ${W}/environments/e1/triggers`]: {
				body: {
					triggers: [],
					registry: [
						{
							groupId: 'g',
							image: 'ghcr.io/a/web',
							pattern: 'latest',
							everySeconds: 60,
							checkedAt: null,
							parts: [],
						},
					],
				},
			},
		})
		renderAt('/w1/apps/telema/deployments')
		expect(
			await screen.findByText(/Stackstead checks ghcr\.io\/a\/web every minute for a new image/),
		).toBeTruthy()
	})

	// The time and "built here from Git" ran together (#1160).
	it('separates the pieces of a deploy line with one dot each', async () => {
		const failedGit = entry('d5', 'failed', [part('web1', 'Web', 'failed', 'dep-web-5')], {
			label: 'Git one',
			source: 'git',
			trigger: 'git',
			startedBy: 'hello@kraftysprouts.com',
			startedAt: '2026-11-20T10:00:00Z',
			finishedAt: '2026-11-20T10:00:50Z',
		})
		api('developer', [failedGit], {}, 'git')
		renderAt('/w1/apps/telema/deployments')
		await screen.findByText('Git one')
		const line = screen.getByTestId('deploy-details').textContent ?? ''
		expect(line).toMatch(/^Failed · hello@kraftysprouts\.com · .+ · built here from Git · took 50 s$/)
	})
})
