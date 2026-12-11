// The app's Deployments tab (#973): the live deploy once under a filter, the
// roll back and cancel gates by role, Cancel asking first, Explain on the part
// that failed, and the top line from each part's real source.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

// The page lays itself out by its width; nothing lays out in tests, so a test sets the width it needs.
const room = vi.hoisted(() => ({ width: 0 }))
vi.mock('@/hooks/use-width', () => ({ useWidth: () => room.width }))

afterEach(() => {
	localStorage.clear()
	room.width = 0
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
	it('a deploy built on GitHub says so on its row, and links to the run beside it (#1800)', async () => {
		const gh = entry('d5', 'succeeded', [part('web1', 'Web', 'live', 'dep-web-5')], {
			label: 'On GitHub one',
			builtOn: 'github',
			ciRun: 'https://github.com/acme/telema/actions/runs/1234',
		})
		room.width = 1400
		api('developer', [gh, older])
		renderAt('/w1/apps/telema/deployments')
		const rows = await screen.findAllByRole('button', { name: /On GitHub one|Older one/ })
		expect(within(rows[0]).getByText(/Built on GitHub, run 1234/)).toBeInTheDocument()
		expect(within(rows[1]).queryByText(/Built on GitHub/)).not.toBeInTheDocument()
		expect(await screen.findByRole('link', { name: 'Built on GitHub, run 1234' })).toHaveAttribute(
			'href',
			'https://github.com/acme/telema/actions/runs/1234',
		)
	})

	it('shows the live deploy once when a filter is on', async () => {
		api('developer', [live, older], {
			[`GET ${W}/environments/e1/deploys?state=failed`]: { body: [live, older] },
		})
		renderAt('/w1/apps/telema/deployments')
		await screen.findByText('Older one')
		fireEvent.change(screen.getByLabelText('State'), { target: { value: 'failed' } })
		const rows = () => within(screen.getByRole('list', { name: 'Deploys' }))
		await waitFor(() => expect(rows().getAllByText('Live one')).toHaveLength(1))
		await screen.findAllByText('Older one')
		expect(rows().getAllByText('Live one')).toHaveLength(1)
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
		const rows = within(screen.getByRole('list', { name: 'Deploys' }))
		expect(rows.getAllByText(/^(Partly|Live|Older) one$/).map((x) => x.textContent)).toEqual([
			'Partly one',
			'Live one',
			'Older one',
		])
	})

	// V7 (redesign/v7/views/deploys7.js): what is live now leads, then one line per deploy, newest first.
	it("puts what is live now first with today's numbers, then one line per deploy, newest first", async () => {
		api('developer', [partly, live, older])
		renderAt('/w1/apps/telema/deployments')
		await screen.findByText('Older one')
		const now = screen.getByRole('region', { name: 'Live now' })
		expect(within(now).getByText('Live one')).toBeTruthy()
		const sum = within(now).getByLabelText('These deploys')
		expect(within(sum).getByText('Today')).toBeTruthy()
		expect(within(sum).getByText('Failed')).toBeTruthy()
		expect(within(sum).getByText('Usually takes')).toBeTruthy()
		const list = screen.getByRole('list', { name: 'Deploys' })
		const rows = within(list).getAllByRole('button', { pressed: undefined, name: /one/ })
		expect(rows.map((r) => r.textContent?.match(/(Partly|Live|Older) one/)?.[0])).toEqual([
			'Partly one',
			'Live one',
			'Older one',
		])
	})

	it('says which branch a push came from, cut with an ellipsis when long, whole on hover (#859)', async () => {
		const long = 'feature/a-very-long-branch-name-that-goes-on-and-on-for-a-while'
		api('developer', [
			entry('p1', 'succeeded', [part('web1', 'Web', 'live', 'dep-web-1')], {
				label: 'From main',
				trigger: 'git',
				startedBy: 'kofi',
				branch: 'main',
			}),
			entry('p2', 'succeeded', [part('web1', 'Web', 'live', 'dep-web-2')], {
				label: 'From a long one',
				trigger: 'git',
				startedBy: 'kofi',
				branch: long,
			}),
			entry('p3', 'succeeded', [part('web1', 'Web', 'live', 'dep-web-3')], {
				label: 'Before it was kept',
				trigger: 'git',
				startedBy: 'kofi',
			}),
		])
		renderAt('/w1/apps/telema/deployments')
		const byOf = async (label: string) =>
			(await screen.findByText(label)).closest('button')?.querySelector('[data-v7="d7-by"]') as HTMLElement
		expect((await byOf('From main')).textContent).toBe('A push to main')
		const cut = await byOf('From a long one')
		expect(cut.textContent).toBe(`A push to ${long}`)
		expect(cut.className).toContain('truncate')
		expect(cut).toHaveAttribute('data-tip', `A push to ${long}`)
		expect((await byOf('Before it was kept')).textContent).toBe('kofi')
	})

	it('marks each part of a deploy with a dot and its name', async () => {
		api('developer', [partly])
		renderAt('/w1/apps/telema/deployments')
		const row = (await screen.findByText('Partly one')).closest('button') as HTMLElement
		// The dashboard's own tooltip (data-tip), not the browser's title.
		expect(row.querySelector('[data-tip="Worker: failed its health check"]')).toBeTruthy()
		expect(row.querySelector('[data-tip="Web: live"]')).toBeTruthy()
		expect(row.querySelector('[title]')).toBeNull()
	})

	it('opens the chosen deploy beside the list on a wide page, with its heading', async () => {
		room.width = 1400
		api('developer', [partly, live, older])
		renderAt('/w1/apps/telema/deployments')
		const side = await screen.findByRole('complementary', { name: 'The chosen deploy' })
		expect(within(side).getByText('Partly one')).toBeTruthy()
		expect(within(side).getByRole('link', { name: /Every step and log/ })).toBeTruthy()
	})

	it('opens the chosen deploy, the newest first, and another when its line is pressed', async () => {
		api('developer', [partly, live, older])
		renderAt('/w1/apps/telema/deployments')
		const first = (await screen.findByText('Partly one')).closest('button') as HTMLElement
		expect(first.getAttribute('aria-pressed')).toBe('true')
		expect(screen.getAllByRole('link', { name: /Every step and log/ })).toHaveLength(1)
		const other = screen.getByText('Older one').closest('button') as HTMLElement
		fireEvent.click(other)
		expect(other.getAttribute('aria-pressed')).toBe('true')
		expect(first.getAttribute('aria-pressed')).toBe('false')
	})

	it('offers Roll back and Cancel to a developer', async () => {
		api('developer', [going, live, older])
		renderAt('/w1/apps/telema/deployments')
		expect(await screen.findByRole('button', { name: 'Cancel' })).toBeTruthy()
		fireEvent.click(screen.getByText('Older one').closest('button') as HTMLElement)
		expect(await screen.findByRole('button', { name: 'Roll back to this' })).toBeTruthy()
	})

	it('offers neither Roll back, Cancel nor Deploy to a viewer', async () => {
		api('viewer', [going, live, older])
		renderAt('/w1/apps/telema/deployments')
		await screen.findByText('Older one')
		fireEvent.click(screen.getByText('Older one').closest('button') as HTMLElement)
		expect(screen.queryByRole('button', { name: 'Roll back to this' })).toBeNull()
		expect(screen.queryByRole('button', { name: 'Cancel' })).toBeNull()
		expect(screen.queryByRole('button', { name: /^Deploy/ })).toBeNull()
	})

	it('cancels a running deploy with its Cancel button, as drawn', async () => {
		const calls = api('developer', [going, live])
		renderAt('/w1/apps/telema/deployments')
		fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/deploys/d4/cancel`)).toBe(true),
		)
	})

	it('keeps the Deploy button as Deploy, off with the drawn tooltip while a deploy runs', async () => {
		api('developer', [going, live])
		renderAt('/w1/apps/telema/deployments')
		await screen.findAllByText('Going one')
		const now = screen.getByRole('region', { name: 'Live now' })
		const b = within(now).getByRole('button', { name: 'Deploy' })
		await waitFor(() => expect(b).toBeDisabled())
		expect(b.getAttribute('data-tip')).toBe('A deploy is running; another waits until it ends')
		expect(screen.queryByText(/Another waits until it ends\./)).toBeNull()
	})

	it('names the steps as drawn, folded from the engine: done ticked, running in bold', async () => {
		api('developer', [going, live])
		renderAt('/w1/apps/telema/deployments')
		const steps = (await screen.findByText('Pulled the image')).closest('ol') as HTMLElement
		const names = within(steps)
			.getAllByRole('listitem')
			.map((li) => [li.textContent?.replace(/^(done|failed|running|waiting|skipped)/, ''), li.dataset.state])
		expect(names).toEqual([
			['Pulled the image', 'ok'],
			['Backed up the databases', 'ok'],
			['Release step', 'ok'],
			['Started Web', 'run'],
			['Started Worker', 'wait'],
			['Visitors moved', 'wait'],
		])
		expect(within(steps).getByText('Started Web').closest('li')?.className).toContain('font-semibold')
	})

	it('marks Visitors moved skipped when every part failed', async () => {
		const bad = entry('d5', 'failed', [part('web1', 'Web', 'failed', 'dep-web-5')], { label: 'Bad one' })
		api('developer', [bad])
		renderAt('/w1/apps/telema/deployments')
		const li = (await screen.findByText('Visitors moved')).closest('li') as HTMLElement
		expect(li.dataset.state).toBe('skip')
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

	it('shows no last-lines block and no extra line when a failed part wrote nothing', async () => {
		const quiet = entry('d5', 'failed', [part('web1', 'Web', 'failed', 'dep-web-5')], { label: 'Quiet one' })
		api('developer', [quiet])
		renderAt('/w1/apps/telema/deployments')
		await screen.findAllByText('Quiet one')
		expect(screen.queryByText('Its last lines')).toBeNull()
		expect(screen.queryByText(/It wrote nothing/)).toBeNull()
	})

	it('shows The last lines for a deploy that worked and wrote some', async () => {
		const ok = entry(
			'd6',
			'succeeded',
			[part('web1', 'Web', 'live', 'dep-web-6', { lastLines: ['ready'] })],
			{
				live: true,
				label: 'Fine one',
			},
		)
		api('developer', [ok])
		renderAt('/w1/apps/telema/deployments')
		expect(await screen.findByText('The last lines')).toBeTruthy()
		expect(screen.getByText('ready')).toBeTruthy()
	})

	it('hides an empty Scheduled runs and the registry line when nothing is watched', async () => {
		api('developer', [live])
		renderAt('/w1/apps/telema/deployments')
		await screen.findAllByText('Live one')
		expect(screen.queryByRole('heading', { name: 'Scheduled runs' })).toBeNull()
		expect(screen.queryByText(/Registry: last checked/)).toBeNull()
	})
})

describe('Deployments tab: how new versions arrive (#890)', () => {
	it('says pushes deploy when a part builds from Git, and keeps the button Deploy', async () => {
		api('developer', [live], {}, 'git')
		renderAt('/w1/apps/telema/deployments')
		expect(await screen.findByText(/Every push to main deploys Web by itself/)).toBeTruthy()
		expect(
			within(screen.getByRole('region', { name: 'Live now' })).getByRole('button', { name: 'Deploy' }),
		).toBeTruthy()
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
		await screen.findAllByText('Old git deploy')
		expect(screen.queryByText(/Every push to/)).toBeNull()
		expect(screen.getByText(/You can always press Deploy\./)).toBeTruthy()
		expect(screen.getAllByRole('button', { name: 'Deploy' }).length).toBeGreaterThan(0)
		expect(screen.queryByRole('button', { name: 'Deploy main' })).toBeNull()
	})

	it('says what an image update did, with no commit (#1638)', async () => {
		const update = entry('d8', 'succeeded', [part('web1', 'Web', 'live', 'x')], {
			live: true,
			commit: '388ac71f0aa1',
			commitMessage: 'Fix the footer',
			label: 'Updated to Redis 8.12.2',
		})
		api('developer', [update])
		renderAt('/w1/apps/telema/deployments')
		await screen.findAllByText('Updated Redis to 8.12.2')
		expect(screen.queryByText(/388ac71/)).toBeNull()
		expect(screen.queryByText('Fix the footer')).toBeNull()
		expect(screen.queryByText('Updated to Redis 8.12.2')).toBeNull()
	})

	it('still shows the commit of an ordinary code deploy', async () => {
		const code = entry('d7', 'succeeded', [part('web1', 'Web', 'live', 'x')], {
			live: true,
			source: 'git',
			trigger: 'git',
			commit: '4f2a9c81d0aa',
			commitMessage: 'Fix the footer',
		})
		api('developer', [code])
		renderAt('/w1/apps/telema/deployments')
		await screen.findAllByText('Fix the footer')
	})

	it('says Updating, not Deploying, while an image update runs (#1638)', async () => {
		const going = entry('d8', 'running', [part('web1', 'Web', 'deploying', 'x')], {
			commit: '388ac71f0aa1',
			label: 'Updated to Redis 8.12.2',
		})
		api('developer', [going])
		renderAt('/w1/apps/telema/deployments')
		await screen.findAllByText('Updating Redis to 8.12.2')
		expect(screen.queryByText(/388ac71/)).toBeNull()
		expect(screen.queryByText('Deploying')).toBeNull()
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
		await waitFor(() =>
			expect(document.querySelector('[data-v7="d7-src"]')?.textContent).toMatch(
				/^New versions come from ghcr\.io\/a\/web, tag .*, checked every minute\.$/,
			),
		)
		// The image and its tag are set in mono, as drawn.
		expect(document.querySelector('[data-v7="d7-src"] .font-mono')?.textContent).toBe('ghcr.io/a/web')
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
		room.width = 1400
		api('developer', [failedGit], {}, 'git')
		renderAt('/w1/apps/telema/deployments')
		await screen.findAllByText('Git one')
		const line = screen.getByTestId('deploy-details').textContent ?? ''
		expect(line).toMatch(/^Failed · hello@kraftysprouts\.com, built here from Git · .+ · took 50 s$/)
	})
})
