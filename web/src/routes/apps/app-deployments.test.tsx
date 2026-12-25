// The app's Deployments tab, plainer (#1794): Live now says in words what each part
// runs and when a push deploys; a deploy that is going is a strip; earlier deploys
// are grouped by day with All / Code / Settings; each row opens its deployment.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => {
	localStorage.clear()
})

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
	// Something ran before, so this is not the part's first deploy.
	before: {
		deployId: 'old',
		deploymentId: 'dep-old',
		at: '2026-11-01T10:00:00Z',
		version: { image: 'ghcr.io/a/x', tag: 'old' },
	},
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
		[`GET ${W}/environments/e1/triggers`]: { body: { triggers: [], registry: [] } },
		...extra,
	})
}

const sized = (id: string, name: string, dep: string, mem: number, was: number) =>
	part(id, name, 'live', dep, {
		version: { image: 'postgres', tag: '18-trixie', memoryBytes: mem << 20 },
		before: {
			deployId: 'x',
			deploymentId: 'x',
			at: '2026-11-19T10:00:00Z',
			version: { image: 'postgres', tag: '18-trixie', memoryBytes: was << 20 },
		},
	})

const code = entry(
	'd2',
	'succeeded',
	[
		part('web1', 'Web', 'live', 'dep-web-2', { version: { image: 'i', tag: 't', commit: '6045517aaa' } }),
		part('wk1', 'Worker', 'live', 'dep-wk-2', { version: { image: 'i', tag: 't', commit: '6045517aaa' } }),
	],
	{
		live: true,
		trigger: 'dashboard',
		startedBy: 'Ada',
		startedByUserId: ME.user.id,
		source: 'git',
		commit: '6045517aaa',
		commitMessage: 'fix(move): name the export',
	},
)
const settings = entry('d1', 'succeeded', [sized('web1', 'Web', 'dep-web-1', 512, 384)], {
	trigger: 'dashboard',
	startedBy: 'Ada',
	startedByUserId: ME.user.id,
	createdAt: '2026-11-19T11:00:00Z',
	finishedAt: '2026-11-19T11:00:09Z',
	startedAt: '2026-11-19T11:00:00Z',
})
const pushed = entry('d0', 'failed', [part('web1', 'Web', 'failed', 'dep-web-0')], {
	trigger: 'git',
	source: 'git',
	commit: 'abc1234def',
	commitMessage: 'feat: a thing',
	branch: 'main',
	createdAt: '2026-11-18T10:00:00Z',
})
const going = entry(
	'd4',
	'running',
	[part('web1', 'Web', 'starting', 'dep-web-4'), part('wk1', 'Worker', 'waiting', 'dep-wk-4')],
	{
		label: 'Changed its memory and CPU',
		trigger: 'dashboard',
		startedBy: 'Ada',
		startedByUserId: ME.user.id,
		steps: [
			{ deploymentId: 'dep-web-4', key: 'pull', state: 'succeeded' },
			{ deploymentId: 'dep-web-4', key: 'start:web1', state: 'running', serviceId: 'web1' },
		],
	},
)

describe('Deployments tab, Live now', () => {
	it('an earlier deploy built on GitHub says so on its row, and links to the run (#1800)', async () => {
		const gh = {
			...settings,
			builtOn: 'github',
			ciRun: 'https://github.com/acme/telema/actions/runs/1234',
		}
		api('developer', [code, gh, pushed], {}, 'git')
		renderAt('/w1/apps/telema/deployments')
		const link = await screen.findByRole('link', { name: 'Built on GitHub, run 1234' })
		expect(link).toHaveAttribute('href', 'https://github.com/acme/telema/actions/runs/1234')
		expect(screen.getAllByRole('link', { name: /Built on GitHub/ })).toHaveLength(1)
	})

	it('says what the live deploy is and what each part runs, in words', async () => {
		api('developer', [code], {}, 'git')
		renderAt('/w1/apps/telema/deployments')
		const now = await screen.findByRole('region', { name: 'Live now' })
		expect(await within(now).findByText('fix(move): name the export')).toBeTruthy()
		expect(within(now).getByText(/deployed .* by you · took/)).toBeTruthy()
		expect(within(now).getByText('Web runs')).toBeTruthy()
		expect(within(now).getAllByText('6045517').length).toBe(3)
		expect(within(now).getByText('Worker runs')).toBeTruthy()
		expect(within(now).getByText('When you push to main')).toBeTruthy()
		expect(within(now).getByText('Web deploys by itself, once GitHub’s checks pass')).toBeTruthy()
	})

	it('names the software and its version, with the image in brackets, and shows an unknown image as it is', async () => {
		api('developer', [], {
			[`GET ${W}/projects`]: {
				body: {
					projects: [
						{
							...project,
							environments: [
								{
									...project.environments[0],
									services: [
										WEB,
										{
											...WORKER,
											id: 'pg1',
											name: 'postgres',
											kind: 'database',
											image: 'postgres',
											tag: '18-trixie',
										},
									],
								},
							],
						},
					],
				},
			},
		})
		renderAt('/w1/apps/telema/deployments')
		const now = await screen.findByRole('region', { name: 'Live now' })
		expect(await within(now).findByText('postgres runs')).toBeTruthy()
		expect(within(now).getByText('PostgreSQL 18')).toBeTruthy()
		expect(within(now).getByText('(image postgres:18-trixie)')).toBeTruthy()
		expect(within(now).getByText('ghcr.io/a/web:1')).toBeTruthy()
	})

	it('has Roll back beside it and Deploy in the heading, for a developer', async () => {
		api('developer', [code, settings])
		renderAt('/w1/apps/telema/deployments')
		const now = await screen.findByRole('region', { name: 'Live now' })
		expect(within(now).getByRole('button', { name: 'Roll back…' })).toBeTruthy()
		expect(within(now).getByRole('link', { name: 'Deployment settings' }).getAttribute('href')).toBe(
			'/w1/apps/telema/settings?sec=deploys',
		)
		expect(screen.getByRole('button', { name: 'Deploy' })).toBeTruthy()
		expect(screen.getByRole('heading', { level: 1, name: 'Deployments' })).toBeTruthy()
	})

	it('promotes one part to the app’s other copy, with the exact version (#2198)', async () => {
		const env = project.environments[0]
		const production = {
			...env,
			id: 'e2',
			name: 'live-copy',
			production: true,
			services: env.services.filter((x) => x.name === 'Web').map((x) => ({ ...x, id: 'web2' })),
		}
		const calls = api('developer', [code], {
			[`GET ${W}/projects`]: { body: { projects: [{ ...project, environments: [env, production] }] } },
			[`GET ${W}/environments/e2/staged`]: { body: { changes: [] } },
			[`POST ${W}/services/web1/promote`]: { body: {} },
		})
		renderAt(`/w1/apps/telema/deployments?env=${env.name}`)
		await userEvent.click(await screen.findByRole('button', { name: 'Promote…' }))
		const ask = await screen.findByRole('alertdialog', { name: 'Promote Web to live-copy?' })
		await userEvent.click(within(ask).getByRole('button', { name: 'Promote to live-copy' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path === `${W}/services/web1/promote`)?.body).toEqual({
				toEnvironmentId: 'e2',
			}),
		)
	})

	it('offers no Promote when the app has one copy', async () => {
		api('developer', [code])
		renderAt('/w1/apps/telema/deployments')
		await screen.findByRole('button', { name: 'Roll back…' })
		expect(screen.queryByRole('button', { name: 'Promote…' })).toBeNull()
	})

	it('offers a viewer neither', async () => {
		api('viewer', [code, settings, going])
		renderAt('/w1/apps/telema/deployments')
		await screen.findByRole('region', { name: 'Live now' })
		expect(screen.queryByRole('button', { name: 'Roll back…' })).toBeNull()
		expect(screen.queryByRole('button', { name: 'Deploy' })).toBeNull()
		expect(screen.queryByRole('link', { name: 'Deployment settings' })).toBeNull()
		expect(screen.queryByRole('button', { name: 'Cancel' })).toBeNull()
	})

	it('turns Deploy off, and says Deploying, while a deploy runs', async () => {
		api('developer', [going, code], {
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							id: 'dep-web-4',
							projectId: 'p1',
							environmentId: 'e1',
							status: 'running',
							serviceIds: ['web1'],
							services: ['Web'],
							tag: 'latest',
							createdAt: '2026-11-20T10:00:00Z',
						},
					],
				},
			},
		})
		renderAt('/w1/apps/telema/deployments')
		await waitFor(() => expect(screen.getByRole('button', { name: 'Deploying' })).toBeDisabled())
	})

	it('says it is looking until the deploys are read, never that there are none', async () => {
		api('developer', [], { [`GET ${W}/environments/e1/deploys`]: () => new Promise(() => {}) as never })
		renderAt('/w1/apps/telema/deployments')
		const now = await screen.findByRole('region', { name: 'Live now' })
		expect(within(now).getByText('Looking…')).toBeTruthy()
		expect(within(now).queryByText('No live version')).toBeNull()
		expect(screen.getByRole('radio', { name: 'All' })).toBeTruthy()
		expect(screen.queryByText('Nothing has been deployed yet.')).toBeNull()
	})

	it('rolls back to a deploy chosen from the ones that can be, after asking', async () => {
		const calls = api('developer', [code, settings])
		renderAt('/w1/apps/telema/deployments')
		await screen.findAllByText('fix(move): name the export')
		fireEvent.click(await screen.findByRole('button', { name: 'Roll back…' }))
		const panel = await screen.findByRole('region', { name: 'Roll back' })
		fireEvent.click(within(panel).getByRole('button', { name: /New memory for Web/ }))
		expect(within(panel).getByText(/Keep their current values/)).toBeTruthy()
		fireEvent.click(within(panel).getByRole('button', { name: 'Roll back' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/deploys/d1/rollback`)).toBe(true),
		)
	})
})

describe('Deployments tab, the roll back question from a link', () => {
	it('?roll= opens the roll back question on the deploy, and moves focus into it', async () => {
		api('developer', [code, settings])
		renderAt('/w1/apps/telema/deployments?roll=d1')
		const panel = await screen.findByRole('region', { name: 'Roll back' })
		expect(within(panel).getByText(/Roll Telema back to the .* deploy\?/)).toBeTruthy()
		expect(within(panel).getByRole('button', { name: /New memory for Web/ })).toHaveAttribute(
			'aria-pressed',
			'true',
		)
		await waitFor(() => expect(document.activeElement).toBe(panel))
	})

	it('?roll= for a deploy no longer listed says so (#1469)', async () => {
		api('developer', [code, settings])
		const said = vi.spyOn(toast, 'message').mockReturnValue(1)
		renderAt('/w1/apps/telema/deployments?roll=gone')
		await waitFor(() => expect(said).toHaveBeenCalledWith(expect.stringMatching(/not in this list any more/)))
		expect(screen.queryByRole('region', { name: 'Roll back' })).toBeNull()
	})
})

describe('Deployments tab, Deploying now', () => {
	it('is a strip with the step in words, Watch it and Cancel', async () => {
		const calls = api('developer', [going, code])
		renderAt('/w1/apps/telema/deployments')
		const strip = await screen.findByRole('region', { name: 'Deploying now' })
		await within(strip).findByText(/step/)
		expect(within(strip).getByText(/Deploying now: new memory and CPU for Web and Worker/)).toBeTruthy()
		expect(within(strip).getByText(/by you · step 2 of 5: starting Web/)).toBeTruthy()
		expect(within(strip).getByRole('progressbar').getAttribute('aria-valuenow')).toBe('40')
		expect(within(strip).getByRole('link', { name: 'Watch it' }).getAttribute('href')).toBe(
			'/w1/deployments/dep-web-4',
		)
		fireEvent.click(within(strip).getByRole('button', { name: 'Cancel' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/deploys/d4/cancel`)).toBe(true),
		)
	})

	it('says an image update as updating, and keeps a commit message as it was written', async () => {
		const update = entry('d7', 'running', [part('wk1', 'Worker', 'starting', 'dep-wk-7')], {
			label: 'Update Redis 8.12.1 → 8.12.2',
		})
		api('developer', [update, code])
		renderAt('/w1/apps/telema/deployments')
		const strip = await screen.findByRole('region', { name: 'Deploying now' })
		expect(within(strip).getByText(/Deploying now: updating Redis 8\.12\.1 → 8\.12\.2/)).toBeTruthy()
	})

	it('says first deploy of every part in the strip and the row the same way', async () => {
		const first = (id: string, state: string, extra: object = {}) =>
			entry(
				id,
				state,
				[
					part('web1', 'Web', 'live', `dep-${id}-w`, { before: null }),
					part('wk1', 'Worker', 'live', `dep-${id}-k`, { before: null }),
				],
				extra,
			)
		api('developer', [first('f2', 'running'), first('f1', 'succeeded', { live: true })])
		renderAt('/w1/apps/telema/deployments')
		const strip = await screen.findByRole('region', { name: 'Deploying now' })
		expect(within(strip).getByText('Deploying now: first deploy of every part')).toBeTruthy()
		expect((await screen.findAllByText('First deploy of every part')).length).toBeGreaterThan(0)
	})

	it('does not lower a commit message', async () => {
		const pushing = entry(
			'd8',
			'running',
			[part('web1', 'Web', 'starting', 'dep-web-8', { before: code.parts[0].version })],
			{
				commit: 'abc1234def',
				commitMessage: 'Fix the Thing',
			},
		)
		api('developer', [pushing, code])
		renderAt('/w1/apps/telema/deployments')
		const strip = await screen.findByRole('region', { name: 'Deploying now' })
		expect(within(strip).getByText('Deploying now: Fix the Thing')).toBeTruthy()
	})

	it('lists a running deploy in the history too, under Deploying', async () => {
		api('developer', [going, code])
		renderAt('/w1/apps/telema/deployments')
		const list = await screen.findByRole('region', { name: 'Release history' })
		fireEvent.click(await within(list).findByRole('radio', { name: 'Deploying · 1' }))
		expect(within(list).getByRole('link', { name: /New memory and CPU for/ })).toBeTruthy()
		expect(within(list).queryByRole('link', { name: 'fix(move): name the export' })).toBeNull()
	})
})

describe('Deployments tab, Release history', () => {
	it('has a row for each deploy: a title, what started it, its parts, how long, and its state', async () => {
		api('developer', [code, settings, pushed], {}, 'git')
		renderAt('/w1/apps/telema/deployments')
		const list = await screen.findByRole('region', { name: 'Release history' })
		await within(list).findByRole('link', { name: 'fix(move): name the export' })
		const title = within(list).getByRole('link', { name: 'fix(move): name the export' })
		expect(title.getAttribute('href')).toBe('/w1/deployments/dep-web-2')
		expect(within(list).getByText('You pressed Deploy · Web, Worker')).toBeTruthy()
		expect(within(list).getByRole('link', { name: 'New memory for Web' })).toBeTruthy()
		expect(within(list).getByText('You changed its memory · Web')).toBeTruthy()
		expect(within(list).getByText('A push to main, after GitHub’s checks passed · Web')).toBeTruthy()
		expect(within(list).getByText('Live now')).toBeTruthy()
		expect(within(list).getByText('Replaced')).toBeTruthy()
		expect(within(list).getByText('Failed')).toBeTruthy()
	})

	it('links a part-failed deploy to the part that failed, and lists rows', async () => {
		const partly = entry(
			'd3',
			'partial',
			[part('web1', 'Web', 'live', 'dep-web-3'), part('wk1', 'Worker', 'failed', 'dep-wk-3')],
			{ label: 'Partly done one' },
		)
		api('developer', [partly, code])
		renderAt('/w1/apps/telema/deployments')
		const list = await screen.findByRole('list', { name: 'Deploys' })
		const link = await within(list).findByRole('link', { name: 'Partly done one' })
		expect(link.getAttribute('href')).toBe('/w1/deployments/dep-wk-3')
		expect(list.tagName).toBe('UL')
		expect(within(list).getAllByRole('listitem').length).toBeGreaterThan(1)
	})

	it('narrows by how a deploy stands or what it changed, with counts', async () => {
		api('developer', [code, settings, pushed])
		renderAt('/w1/apps/telema/deployments')
		const list = await screen.findByRole('region', { name: 'Release history' })
		const group = within(list).getByRole('radiogroup', { name: 'Which deploys' })
		await within(group).findByRole('radio', { name: 'All · 3' })
		expect(
			within(group)
				.getAllByRole('radio')
				.map((r) => r.textContent),
		).toEqual(['All · 3', 'Deploying · 0', 'Live · 1', 'Failed · 1', 'Code · 2', 'Settings · 1'])
		fireEvent.click(within(group).getByRole('radio', { name: 'Failed · 1' }))
		expect(within(list).getByText('feat: a thing')).toBeTruthy()
		expect(within(list).queryByText('fix(move): name the export')).toBeNull()
		fireEvent.click(within(group).getByRole('radio', { name: 'Settings · 1' }))
		expect(within(list).queryByText('feat: a thing')).toBeNull()
		expect(within(list).getByText('New memory for Web')).toBeTruthy()
		fireEvent.click(within(group).getByRole('radio', { name: 'Code · 2' }))
		expect(within(list).getByText('feat: a thing')).toBeTruthy()
		expect(within(list).queryByText('New memory for Web')).toBeNull()
	})

	it('has one footnote on Replaced and the time zone, and the deploy requests collapsed', async () => {
		api('developer', [code, settings])
		renderAt('/w1/apps/telema/deployments')
		await screen.findByRole('region', { name: 'Release history' })
		expect(
			screen.getByText(
				/Replaced means a newer deploy took its place; you can roll back to it\. Times are in your time \(UTC/,
			),
		).toBeTruthy()
		expect(screen.queryByText('What asked for a deploy')).toBeNull()
		expect(screen.queryByText('ignored: tag v3.0.0 does not match v2.*')).toBeNull()
		expect(screen.queryByText(/sha256/)).toBeNull()
	})

	it('says so when a filter finds nothing', async () => {
		api('developer', [code])
		renderAt('/w1/apps/telema/deployments')
		fireEvent.click(await screen.findByRole('radio', { name: 'Settings · 0' }))
		expect(await screen.findByText('No deployments match this filter.')).toBeTruthy()
	})
})

describe('Deployments tab, Deploy requests', () => {
	const triggers = {
		triggers: [
			{
				id: 't1',
				at: '2026-11-06T09:00:00Z',
				source: 'registry',
				outcome: 'ignored',
				reason: 'ignored: tag v3.0.0 does not match v2.*',
				deployId: null,
				parts: [{ id: 'web1', name: 'Web' }],
				startedBy: '',
			},
			{
				id: 't2',
				at: '2026-11-06T10:00:00Z',
				source: 'ci',
				outcome: 'deployed',
				reason: 'deployed v2.3.1',
				deployId: 'd2',
				parts: [],
				startedBy: '',
			},
			{
				id: 't3',
				at: '2026-11-06T11:00:00Z',
				source: 'dashboard',
				outcome: 'deployed',
				reason: `deployed 2.8.2@sha256:${'ab'.repeat(32)}`,
				deployId: null,
				parts: [],
				startedBy: 'someone.with.a.long.name@example.com',
			},
		],
		registry: [],
	}

	it('is a quiet section below Earlier deploys, collapsed behind Show deploy requests', async () => {
		api('developer', [code], { [`GET ${W}/environments/e1/triggers`]: { body: triggers } })
		renderAt('/w1/apps/telema/deployments')
		const sec = await screen.findByRole('region', { name: 'Deploy requests' })
		expect(within(sec).getByRole('heading', { name: 'Deploy requests' })).toBeTruthy()
		expect(within(sec).queryByText('ignored: tag v3.0.0 does not match v2.*')).toBeNull()
		fireEvent.click(within(sec).getByRole('button', { name: 'Show deploy requests' }))
		expect(await within(sec).findByText('ignored: tag v3.0.0 does not match v2.*')).toBeTruthy()
		const row = within(sec).getByText('ignored: tag v3.0.0 does not match v2.*').closest('li') as HTMLElement
		expect(within(row).getByText('Registry')).toBeTruthy()
		expect(within(row).getByText('Ignored')).toBeTruthy()
		expect(within(row).queryByRole('link', { name: 'See the deployment' })).toBeNull()
		const done = within(sec).getByText('deployed v2.3.1').closest('li') as HTMLElement
		expect(within(done).getByText('CI')).toBeTruthy()
		expect(within(done).getByRole('link', { name: 'See the deployment' }).getAttribute('href')).toBe(
			'/w1/deployments/dep-web-2',
		)
		// A long email is cut, never drawn over the outcome (#2187); the digest is left out.
		const mine = within(sec).getByText('deployed 2.8.2').closest('li') as HTMLElement
		const who = within(mine).getByText('someone.with.a.long.name@example.com')
		expect(who).toHaveClass('truncate')
		expect(who).toHaveAttribute('title', 'someone.with.a.long.name@example.com')
		fireEvent.click(within(sec).getByRole('button', { name: 'Hide deploy requests' }))
		expect(within(sec).queryByText('deployed v2.3.1')).toBeNull()
	})
})
