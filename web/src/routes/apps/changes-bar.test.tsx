// Tests for the changes-waiting bar and its Review (#951): only the person's
// changes count, an app never deployed says so, Review groups by part with
// Undo, what deploying does and what blocks it, a dot on tabs with changes,
// and Deploy hands the changes to that deploy and the bar follows it.
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Role } from '@/api/types'
import { endFollow } from '@/routes/apps/changes'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

vi.mock('sonner', async (orig) => {
	const real = await orig<typeof import('sonner')>()
	return { ...real, toast: Object.assign(vi.fn(), real.toast) }
})

const W = '/api/v1/workspaces/w1'

afterEach(() => {
	endFollow('e1')
	cleanup()
})

const part = (id: string, name: string, kind = 'app') => ({
	id,
	name,
	kind,
	status: 'running',
	image: 'ghcr.io/hp/x',
	tag: 'v1',
	groupId: null,
})

const projectsWith = (services = [part('s1', 'web'), part('s2', 'worker')]) => [
	{
		id: 'p1',
		name: 'Telema',
		createdAt: '2026-11-01T10:00:00Z',
		environments: [{ id: 'e1', name: 'production', serverId: 'sv1', serverName: 'edge-01', services }],
	},
]

const MEMORY = {
	id: 'settings:s1:memoryBytes',
	kind: 'settings',
	serviceId: 's1',
	serviceName: 'web',
	target: 'Memory',
	change: 'changed',
	before: '512 MB',
	after: '768 MB',
}
const BUCKET = {
	id: 'v1',
	kind: 'variable',
	serviceId: null,
	target: 'S3_BUCKET',
	change: 'changed',
	before: 'telema-local',
	after: 'telema-files',
}
const ADDED = (id: string, name: string, extra = {}) => ({
	id: `service:${id}`,
	kind: 'service',
	serviceId: id,
	serviceName: name,
	target: name,
	change: 'added',
	...extra,
})

/** The API for a signed-in person with role in w1, on Telema's page. */
function api(role: Role, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/projects`]: { body: { projects: projectsWith() } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [MEMORY, BUCKET] } },
		[`GET ${W}/environments/e1/deploys`]: { body: [] },
		[`GET ${W}/services/s1/deploy-check`]: { body: { problems: [] } },
		[`GET ${W}/services/s2/deploy-check`]: { body: { problems: [] } },
		[`GET ${W}/services/s1`]: { body: { ...part('s1', 'web'), source: { active: 'registry' } } },
		[`GET ${W}/services/s2`]: { body: { ...part('s2', 'worker'), source: { active: 'registry' } } },
		...extra,
	})
}

const bar = async () => (await screen.findByRole('status', { name: /Changes waiting/ })) as HTMLElement

describe('the changes bar', () => {
	it('says how many changes wait and which kinds, and puts a dot on those tabs', async () => {
		api('developer')
		renderAt('/w1/apps/p1')
		const b = await bar()
		expect(within(b).getByText('2 changes waiting')).toBeInTheDocument()
		expect(within(b).getByText(/Variables, Settings/)).toBeInTheDocument()
		const nav = screen.getByRole('navigation', { name: 'App sections' })
		expect(within(nav).getByRole('link', { name: /Variables/ })).toHaveTextContent('has changes waiting')
		expect(within(nav).getByRole('link', { name: /Settings/ })).toHaveTextContent('has changes waiting')
		expect(within(nav).getByRole('link', { name: /Metrics/ })).not.toHaveTextContent('has changes waiting')
	})

	it("the header's Deploy shows how many changes wait (#1092)", async () => {
		api('developer')
		renderAt('/w1/apps/p1')
		await bar()
		expect(screen.getByRole('button', { name: /^Deploy\s*, 2 changes waiting$/ })).toBeInTheDocument()
	})

	it('does not count values that only changed since a deploy', async () => {
		api('developer', {
			[`GET ${W}/environments/e1/staged`]: {
				body: {
					changes: [
						{
							id: 'waiting:s1',
							kind: 'waiting',
							serviceId: 's1',
							serviceName: 'web',
							target: 'MODE',
							change: 'changed',
						},
					],
				},
			},
		})
		renderAt('/w1/apps/p1')
		await screen.findByRole('heading', { level: 1, name: /Telema/ })
		expect(screen.queryByRole('status', { name: /Changes waiting/ })).not.toBeInTheDocument()
	})

	it('shows nothing to a viewer', async () => {
		api('viewer')
		renderAt('/w1/apps/p1')
		await screen.findByRole('heading', { level: 1, name: /Telema/ })
		expect(screen.queryByRole('status')).not.toBeInTheDocument()
	})

	it('an app never deployed says so, with no count and no tab dots', async () => {
		api('developer', {
			[`GET ${W}/environments/e1/staged`]: { body: { changes: [ADDED('s1', 'web'), ADDED('s2', 'worker')] } },
		})
		renderAt('/w1/apps/p1')
		const b = await bar()
		expect(within(b).getByText('Telema has not been deployed yet')).toBeInTheDocument()
		expect(within(b).getByText(/2 parts, set up by Add an app/)).toBeInTheDocument()
		expect(within(b).getByRole('button', { name: 'Deploy for the first time' })).toBeInTheDocument()
		expect(within(b).queryByText(/change/)).not.toBeInTheDocument()
		const nav = screen.getByRole('navigation', { name: 'App sections' })
		expect(nav).not.toHaveTextContent('has changes waiting')
	})

	it("another app's never-deployed set-up shows no bar on this app's page (#1018)", async () => {
		const other = {
			id: 'p2',
			name: 'Bingegy',
			createdAt: '2026-11-02T10:00:00Z',
			environments: [
				{
					id: 'e2',
					name: 'production',
					serverId: 'sv1',
					serverName: 'edge-01',
					services: [{ ...part('s9', 'app'), status: 'new' }],
				},
			],
		}
		api('developer', {
			[`GET ${W}/projects`]: { body: { projects: [...projectsWith(), other] } },
			[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
			[`GET ${W}/environments/e2/staged`]: {
				body: {
					changes: [
						ADDED('s9', 'app'),
						{ ...BUCKET, id: 'v9', serviceId: 's9' },
						{ ...MEMORY, id: 'm9', serviceId: 's9' },
					],
				},
			},
		})
		renderAt('/w1/apps/p1')
		await screen.findByRole('heading', { level: 1, name: /Telema/ })
		expect(screen.queryByRole('status', { name: /Changes waiting/ })).not.toBeInTheDocument()
		expect(screen.queryByText(/Bingegy has not been deployed yet/)).not.toBeInTheDocument()
	})

	it('a part added to an app that runs is a change, not a first deploy', async () => {
		api('developer', {
			[`GET ${W}/projects`]: { body: { projects: projectsWith([part('s1', 'web'), part('s3', 'cache')]) } },
			[`GET ${W}/environments/e1/staged`]: { body: { changes: [ADDED('s3', 'cache')] } },
		})
		renderAt('/w1/apps/p1')
		expect(await screen.findByText('1 change waiting')).toBeInTheDocument()
	})
})

// #1190: the bar, and its Deploy, belong to the app whose changes wait. With
// changes waiting in Telema, no other page shows them; Home lists them.
describe('only on its own app', () => {
	const other = {
		id: 'p2',
		name: 'Bingegy',
		createdAt: '2026-11-02T10:00:00Z',
		environments: [
			{
				id: 'e2',
				name: 'production',
				serverId: 'sv1',
				serverName: 'edge-01',
				services: [part('s9', 'app')],
			},
		],
	}
	const deployment = (id: string, serviceId: string, environmentId: string) => ({
		id,
		trigger: 'dashboard',
		tag: 'v2',
		status: 'succeeded',
		failedStep: null,
		reason: null,
		startedBy: 'Kingsley',
		createdAt: '2026-12-01T10:00:00Z',
		startedAt: '2026-12-01T10:00:00Z',
		finishedAt: '2026-12-01T10:00:40Z',
		groupId: null,
		serviceId,
		serviceIds: [serviceId],
		log: '',
		source: 'registry',
		commit: '',
		label: '',
		environmentId,
		environmentName: 'production',
		projectId: environmentId === 'e1' ? 'p1' : 'p2',
		serverName: 'edge-01',
		groupName: '',
		services: [{ id: serviceId, name: 'web' }],
		images: {},
	})
	const setup = () =>
		api('developer', {
			[`GET ${W}/projects`]: { body: { projects: [...projectsWith(), other] } },
			[`GET ${W}/environments/e2/staged`]: { body: { changes: [] } },
			[`GET ${W}/deployments/d9`]: { body: deployment('d9', 's9', 'e2') },
			[`GET ${W}/deployments/d1`]: { body: deployment('d1', 's1', 'e1') },
			[`GET ${W}/deployments/d9/steps`]: { body: { steps: [] } },
			[`GET ${W}/deployments/d1/steps`]: { body: { steps: [] } },
		})
	const none = async (path: string) => {
		renderAt(path)
		// Long enough for every list the bar reads to have answered.
		await waitFor(() => expect(screen.getAllByRole('navigation').length).toBeGreaterThan(0))
		await new Promise((r) => setTimeout(r, 50))
		expect(screen.queryByRole('status', { name: /Changes waiting/ })).not.toBeInTheDocument()
		expect(screen.queryByText(/changes waiting/)).not.toBeInTheDocument()
	}

	it("not on another app's pages", async () => {
		setup()
		renderAt('/w1/apps/p2')
		await screen.findByRole('heading', { level: 1, name: /Bingegy/ })
		expect(screen.queryByRole('status', { name: /Changes waiting/ })).not.toBeInTheDocument()
		expect(screen.queryByText(/changes waiting/)).not.toBeInTheDocument()
	})

	it("not on another app's deployment", async () => {
		setup()
		await none('/w1/deployments/d9')
	})

	it('not on Add an app, and an app whose address is "new" keeps its bar (#1218)', async () => {
		const named = projectsWith()
		Object.assign(named[0], { slug: 'new' })
		api('developer', { [`GET ${W}/projects`]: { body: { projects: named } } })
		renderAt('/w1/new/app')
		await waitFor(() => expect(screen.getAllByRole('navigation').length).toBeGreaterThan(0))
		await new Promise((r) => setTimeout(r, 50))
		expect(screen.queryByRole('status', { name: /Changes waiting/ })).not.toBeInTheDocument()
		cleanup()
		renderAt('/w1/apps/new')
		expect(within(await bar()).getByText('2 changes waiting')).toBeInTheDocument()
	})

	it('not on Add an app, Servers or Settings', async () => {
		setup()
		await none('/w1/new/app')
		cleanup()
		await none('/w1/servers')
		cleanup()
		await none('/w1/settings')
	})

	it("on a copy the page shows, only that copy's changes, so Deploy never takes another", async () => {
		const two = projectsWith()
		two[0].environments.push({
			id: 'e3',
			name: 'staging',
			serverId: 'sv1',
			serverName: 'edge-01',
			services: [part('s3', 'web')],
		})
		api('developer', {
			[`GET ${W}/projects`]: { body: { projects: two } },
			[`GET ${W}/environments/e3/staged`]: { body: { changes: [] } },
		})
		await none('/w1/apps/p1?env=staging')
		cleanup()
		renderAt('/w1/apps/p1?env=production')
		expect(within(await bar()).getByText('2 changes waiting')).toBeInTheDocument()
	})

	it("with no ?env=, an app tab's bar is the first copy's, as the tab shows", async () => {
		const two = projectsWith()
		two[0].environments.unshift({
			id: 'e3',
			name: 'staging',
			serverId: 'sv1',
			serverName: 'edge-01',
			services: [part('s3', 'web')],
		})
		api('developer', {
			[`GET ${W}/projects`]: { body: { projects: two } },
			[`GET ${W}/environments/e3/staged`]: { body: { changes: [] } },
		})
		// The tab shows staging (first), so production's changes are not offered,
		// on the overview either: its header shows staging too.
		await none('/w1/apps/p1/variables')
		cleanup()
		await none('/w1/apps/p1')
		cleanup()
		// An exact name, as the tabs match it.
		await none('/w1/apps/p1/variables?env=Production')
		cleanup()
		renderAt('/w1/apps/p1/variables?env=production')
		expect(within(await bar()).getByText('2 changes waiting')).toBeInTheDocument()
	})

	it("on the app's own pages and its own deployment", async () => {
		setup()
		renderAt('/w1/apps/p1')
		expect(within(await bar()).getByText('2 changes waiting')).toBeInTheDocument()
		cleanup()
		renderAt('/w1/deployments/d1')
		expect(within(await bar()).getByText('2 changes waiting')).toBeInTheDocument()
	})
})

describe('Review', () => {
	it('lists changes by part, before and after, and undoes one or all', async () => {
		let staged = [MEMORY, BUCKET]
		const calls = api('developer', {
			[`GET ${W}/environments/e1/staged`]: () => ({ body: { changes: staged } }),
			[`POST ${W}/environments/e1/staged/discard`]: (b) => {
				const ids = (b as { ids?: string[] }).ids
				staged = ids ? staged.filter((c) => !ids.includes(c.id)) : []
				return { body: { discarded: 1, pending: staged.length } }
			},
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Review' }))
		const sheet = await screen.findByRole('dialog')
		expect(within(sheet).getByRole('heading', { name: '2 changes waiting' })).toBeInTheDocument()
		expect(
			within(sheet).getByText(/Saved, not live. Kept until you deploy or undo them, on any device./),
		).toBeInTheDocument()
		expect(within(sheet).getByText('Every part')).toBeInTheDocument()
		expect(within(sheet).getByText('S3_BUCKET')).toBeInTheDocument()
		expect(within(sheet).getByText('telema-local')).toBeInTheDocument()
		expect(within(sheet).getByText('telema-files')).toBeInTheDocument()
		expect(
			within(sheet).getByText(/A deploy from CI or the registry takes only the new image/),
		).toBeInTheDocument()
		// The bar steps aside while Review is open.
		expect(screen.queryByRole('status', { name: /Changes waiting/ })).not.toBeInTheDocument()

		await userEvent.click(within(sheet).getByRole('button', { name: 'Undo web · Memory' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path === `${W}/environments/e1/staged/discard`)?.body).toEqual({
				ids: ['settings:s1:memoryBytes'],
			}),
		)
		expect(await within(sheet).findByRole('heading', { name: '1 change waiting' })).toBeInTheDocument()
		await userEvent.click(within(sheet).getByRole('button', { name: 'Undo all' }))
		await waitFor(() => expect(calls.filter((c) => c.path.endsWith('/staged/discard'))[1].body).toEqual({}))
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
	})

	it('says what deploying does to each part, and that nothing is built', async () => {
		api('developer')
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Review' }))
		const sheet = await screen.findByRole('dialog')
		expect(within(sheet).getByText('What deploying does')).toBeInTheDocument()
		expect(await within(sheet).findByText('Restarts with the new Memory and S3_BUCKET')).toBeInTheDocument()
		expect(within(sheet).getByText('Restarts with the new S3_BUCKET')).toBeInTheDocument()
		expect(within(sheet).getByText('Nothing is built: the image stays the same')).toBeInTheDocument()
	})

	it('leaves the page readable beside Review, and Deploy is the brand button (#986)', async () => {
		api('developer')
		renderAt('/w1/apps/p1')
		const deployInBar = within(await bar()).getByRole('button', { name: 'Deploy' })
		expect(deployInBar.className).toMatch(/\bbg-brand\b/)
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Review' }))
		const sheet = await screen.findByRole('dialog')
		const backdrop = document.querySelector('[data-slot="sheet-overlay"]') as HTMLElement
		expect(backdrop.className).toMatch(/\bbg-transparent\b/)
		expect(backdrop.className).toMatch(/backdrop-blur-none/)
		expect(within(sheet).getByRole('button', { name: 'Deploy' }).className).toMatch(/\bbg-brand\b/)
	})

	it('a shared variable leaves a database alone', async () => {
		api('developer', {
			[`GET ${W}/projects`]: {
				body: { projects: projectsWith([part('s1', 'web'), part('s5', 'PostgreSQL 18', 'database')]) },
			},
			[`GET ${W}/environments/e1/staged`]: { body: { changes: [BUCKET] } },
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Review' }))
		const sheet = await screen.findByRole('dialog')
		expect(await within(sheet).findByText('Not touched')).toBeInTheDocument()
	})

	it('a required variable with no value blocks the deploy and links to set it', async () => {
		const calls = api('developer', {
			[`GET ${W}/services/s1/deploy-check`]: {
				body: {
					problems: [
						{ what: 'web is missing STRIPE_SECRET_KEY', matters: 'It fails to start.', todo: 'Set it.' },
					],
				},
			},
		})
		renderAt('/w1/apps/p1')
		// Deploy from the bar: a problem opens Review instead of deploying.
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Deploy' }))
		const sheet = await screen.findByRole('dialog')
		expect(await within(sheet).findByText(/web is missing STRIPE_SECRET_KEY/)).toBeInTheDocument()
		expect(within(sheet).getByRole('button', { name: 'Deploy' })).toBeDisabled()
		expect(within(sheet).getByRole('link', { name: 'Set the variables' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/variables',
		)
		expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/deploy'))).toBe(false)
	})

	it('a first deploy that comes from GitHub says so under each part, and the button is not the way forward (#1906)', async () => {
		const calls = api('developer', {
			[`GET ${W}/environments/e1/staged`]: { body: { changes: [ADDED('s1', 'web'), ADDED('s2', 'worker')] } },
			[`GET ${W}/services/s1/deploy-check`]: {
				body: {
					problems: ['web', 'worker'].map((p) => ({
						what: `${p} is built on GitHub, and GitHub has not built it yet.`,
						matters: 'The first deploy comes from GitHub, not from this button.',
						todo: 'Push to main, or run the Stackstead workflow on GitHub.',
						part: p,
						code: 'first_deploy_on_github',
					})),
				},
			},
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Deploy for the first time' }))
		const sheet = await screen.findByRole('dialog')
		expect(await within(sheet).findByText(/web is built on GitHub/)).toBeInTheDocument()
		expect(within(sheet).getByText(/worker is built on GitHub/)).toBeInTheDocument()
		expect(within(sheet).queryByText(/deploy group/)).not.toBeInTheDocument()
		expect(within(sheet).queryByText('Blocks the deploy')).not.toBeInTheDocument()
		expect(within(sheet).getAllByText('Comes from GitHub')).toHaveLength(2)
		expect(
			within(sheet).getByText('The first deploy comes from GitHub, not from this button.', {
				selector: 'span',
			}),
		).toBeInTheDocument()
		expect(within(sheet).getByRole('button', { name: 'Deploy for the first time' })).toBeDisabled()
		expect(calls.some((c) => c.method === 'POST' && c.path.endsWith('/deploy'))).toBe(false)
	})

	// #1956: the switch to GitHub's image cannot be undone, and says why.
	// #1968: when the switch to GitHub is the only change, there is nothing Undo all could do.
	it('offers no Undo all when every change is the switch to GitHub', async () => {
		const SWITCH = {
			id: 'image:s1',
			kind: 'image',
			serviceId: 's1',
			serviceName: 'web',
			target: 'image',
			change: 'changed',
			before: 'stackstead/abc:1',
			after: 'ghcr.io/org/web:main',
			locked: "Switching to GitHub's image; it is replaced on the next GitHub build.",
		}
		api('developer', { [`GET ${W}/environments/e1/staged`]: { body: { changes: [SWITCH] } } })
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Review' }))
		const sheet = await screen.findByRole('dialog')
		expect(within(sheet).getByText(/it is replaced on the next GitHub build/)).toBeInTheDocument()
		expect(within(sheet).queryByRole('button', { name: 'Undo all' })).not.toBeInTheDocument()
		expect(within(sheet).queryByRole('button', { name: /^Undo web/ })).not.toBeInTheDocument()
	})

	it('offers no Undo for the switch to GitHub, and says why', async () => {
		const SWITCH = {
			id: 'image:s1',
			kind: 'image',
			serviceId: 's1',
			serviceName: 'web',
			target: 'image',
			change: 'changed',
			before: 'stackstead/abc:1',
			after: 'ghcr.io/org/web:main',
			locked: "Switching to GitHub's image; it is replaced on the next GitHub build.",
		}
		api('developer', {
			[`GET ${W}/environments/e1/staged`]: { body: { changes: [SWITCH, MEMORY] } },
			[`POST ${W}/environments/e1/staged/discard`]: { body: { discarded: 1 } },
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Review' }))
		const sheet = await screen.findByRole('dialog')
		expect(within(sheet).getByText(/it is replaced on the next GitHub build/)).toBeInTheDocument()
		expect(within(sheet).getAllByRole('button', { name: /^Undo web/ })).toHaveLength(1)
		expect(within(sheet).getByRole('button', { name: 'Undo web · Memory' })).toBeInTheDocument()

		// Undo all leaves the switch, and says so rather than "Every change undone".
		await userEvent.click(within(sheet).getByRole('button', { name: 'Undo all' }))
		await waitFor(() =>
			expect(toast).toHaveBeenCalledWith(
				"Changes undone, except the switch to GitHub's image. Nothing changed on the server.",
			),
		)
	})

	it('names the first deploy: what starts first, then the rest', async () => {
		api('developer', {
			[`GET ${W}/projects`]: {
				body: { projects: projectsWith([part('s1', 'web'), part('s5', 'PostgreSQL 18', 'database')]) },
			},
			[`GET ${W}/environments/e1/staged`]: {
				body: { changes: [ADDED('s1', 'web', { tried: true }), ADDED('s5', 'PostgreSQL 18')] },
			},
			[`GET ${W}/services/s5/deploy-check`]: { body: { problems: [] } },
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Review' }))
		const sheet = await screen.findByRole('dialog')
		expect(within(sheet).getByRole('heading', { name: 'First deploy' })).toBeInTheDocument()
		expect(within(sheet).getByText(/PostgreSQL 18, each waited for until ready/)).toBeInTheDocument()
		expect(within(sheet).getByText(/A first deploy was tried and failed/)).toBeInTheDocument()
		expect(within(sheet).queryByRole('button', { name: /^Undo/ })).not.toBeInTheDocument()
	})
})

describe('Deploy', () => {
	it('hands the changes to that deploy: they leave the list, the bar follows it to live', async () => {
		let staged = [MEMORY, BUCKET]
		let entries: unknown[] = []
		const calls = api('developer', {
			[`GET ${W}/environments/e1/staged`]: () => ({ body: { changes: staged } }),
			[`GET ${W}/environments/e1/deploys`]: () => ({ body: entries }),
			[`POST ${W}/environments/e1/deploy`]: () => {
				entries = [entry('running', 'starting')]
				return { body: { deployId: 'b1', deploymentIds: ['d1'] } }
			},
		})
		const entry = (state: string, part: string) => ({
			id: 'b1',
			deploymentIds: ['d1'],
			state,
			startedAt: '2026-11-29T10:00:00Z',
			finishedAt: state === 'succeeded' ? '2026-11-29T10:00:38Z' : null,
			parts: [
				{ serviceId: 's1', name: 'web', kind: 'app', deploymentId: 'd1', state: part },
				{ serviceId: 's2', name: 'worker', kind: 'app', deploymentId: 'd2', state: 'waiting' },
			],
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Deploy' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path === `${W}/environments/e1/deploy`)?.body).toEqual({
				serviceIds: ['s1', 's2'],
			}),
		)
		// Gone from waiting at once, even though the server still lists them.
		expect(await screen.findByText('Deploying your 2 changes')).toBeInTheDocument()
		expect(screen.queryByText('2 changes waiting')).not.toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Watch' })).toHaveAttribute('href', '/w1/apps/p1/deployments')
		// It ends: live for a moment, and the changes do not come back.
		entries = [entry('succeeded', 'live')]
		staged = []
		expect(
			await screen.findByText('Your 2 changes in Telema are live', {}, { timeout: 5000 }),
		).toBeInTheDocument()
		expect(screen.queryByText(/changes waiting/)).not.toBeInTheDocument()
	})

	// #1092: "live" was kept by every re-render of the bar, and a change made
	// after the deploy did not replace it.
	const liveSetup = () => {
		const state = { staged: [MEMORY, BUCKET] as unknown[], entries: [] as unknown[] }
		const done = {
			id: 'b1',
			deploymentIds: ['d1'],
			state: 'succeeded',
			startedAt: '2026-11-29T10:00:00Z',
			finishedAt: '2026-11-29T10:00:48Z',
			parts: [{ serviceId: 's1', name: 'web', kind: 'app', deploymentId: 'd1', state: 'live' }],
		}
		api('developer', {
			[`GET ${W}/environments/e1/staged`]: () => ({ body: { changes: state.staged } }),
			[`GET ${W}/environments/e1/deploys`]: () => ({ body: state.entries }),
			[`POST ${W}/environments/e1/deploy`]: () => {
				state.entries = [done]
				state.staged = []
				return { body: { deployId: 'b1', deploymentIds: ['d1'] } }
			},
		})
		return state
	}

	it('"live" goes after a moment, whatever re-renders the bar meanwhile', async () => {
		liveSetup()
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Deploy' }))
		expect(
			await screen.findByText('Your 2 changes in Telema are live', {}, { timeout: 5000 }),
		).toBeInTheDocument()
		await waitFor(
			() => expect(screen.queryByText('Your 2 changes in Telema are live')).not.toBeInTheDocument(),
			{
				timeout: 9000,
			},
		)
	}, 15000)

	it('a change made after the deploy replaces "live" at once', async () => {
		const state = liveSetup()
		const router = renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Deploy' }))
		expect(
			await screen.findByText('Your 2 changes in Telema are live', {}, { timeout: 5000 }),
		).toBeInTheDocument()
		// web's Memory is changed again in Settings: its save refreshes the staged list.
		state.staged = [{ ...MEMORY, id: 'settings:s1:memoryBytes', after: '1 GB' }]
		await router.options.context.queryClient.invalidateQueries({ queryKey: ['staged', 'w1', 'e1'] })
		expect(await screen.findByText('1 change waiting', {}, { timeout: 1500 })).toBeInTheDocument()
		expect(screen.queryByText('Your 2 changes in Telema are live')).not.toBeInTheDocument()
	})

	it('a deploy that fails says so, links to it, and the changes are not lost', async () => {
		const failed = {
			id: 'b1',
			deploymentIds: ['d1'],
			state: 'failed',
			parts: [{ serviceId: 's1', name: 'web', kind: 'app', deploymentId: 'd1', state: 'failed' }],
		}
		let entries: unknown[] = []
		api('developer', {
			[`GET ${W}/environments/e1/deploys`]: () => ({ body: entries }),
			[`POST ${W}/environments/e1/deploy`]: () => {
				entries = [failed]
				return { body: { deployId: 'b1', deploymentIds: ['d1'] } }
			},
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Deploy' }))
		// The result names its app (#1190).
		expect(
			await screen.findByText('Your 2 changes in Telema did not go live', {}, { timeout: 5000 }),
		).toBeInTheDocument()
		expect(screen.getByText(/web failed. Nothing is lost/)).toBeInTheDocument()
		// The deploy itself, its failed part's deployment (#1060).
		expect(screen.getByRole('link', { name: 'See the deploy' })).toHaveAttribute('href', '/w1/deployments/d1')
		// Dismissed, the changes (still on the server) are back in the bar.
		await userEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
		expect(await screen.findByText('2 changes waiting')).toBeInTheDocument()
	})

	it('a later deploy of the same app that goes live clears the failure (#1190)', async () => {
		const failed = {
			id: 'b1',
			deploymentIds: ['d1'],
			state: 'failed',
			createdAt: '2026-12-01T10:00:00Z',
			parts: [{ serviceId: 's1', name: 'web', kind: 'app', deploymentId: 'd1', state: 'failed' }],
		}
		const live = {
			id: 'b2',
			deploymentIds: ['d2'],
			state: 'succeeded',
			createdAt: '2026-12-01T10:05:00Z',
			parts: [{ serviceId: 's1', name: 'web', kind: 'app', deploymentId: 'd2', state: 'live' }],
		}
		let entries: unknown[] = []
		api('developer', {
			[`GET ${W}/environments/e1/staged`]: () => ({
				body: { changes: entries.length ? [] : [MEMORY, BUCKET] },
			}),
			[`GET ${W}/environments/e1/deploys`]: () => ({ body: entries }),
			[`POST ${W}/environments/e1/deploy`]: () => {
				entries = [failed]
				return { body: { deployId: 'b1', deploymentIds: ['d1'] } }
			},
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Deploy' }))
		expect(
			await screen.findByText('Your 2 changes in Telema did not go live', {}, { timeout: 5000 }),
		).toBeInTheDocument()
		entries = [live, failed]
		await waitFor(() => expect(screen.queryByText(/did not go live/)).not.toBeInTheDocument(), {
			timeout: 5000,
		})
	})

	it('a later deploy that leaves out the failed part does not clear the failure (#1190)', async () => {
		const failed = {
			id: 'b1',
			deploymentIds: ['d1'],
			state: 'failed',
			createdAt: '2026-12-01T10:00:00Z',
			parts: [{ serviceId: 's1', name: 'web', kind: 'app', deploymentId: 'd1', state: 'failed' }],
		}
		const other = {
			id: 'b2',
			deploymentIds: ['d2'],
			state: 'succeeded',
			createdAt: '2026-12-01T10:05:00Z',
			parts: [{ serviceId: 's2', name: 'db', kind: 'database', deploymentId: 'd2', state: 'live' }],
		}
		let entries: unknown[] = []
		api('developer', {
			[`GET ${W}/environments/e1/deploys`]: () => ({ body: entries }),
			[`POST ${W}/environments/e1/deploy`]: () => {
				entries = [failed]
				return { body: { deployId: 'b1', deploymentIds: ['d1'] } }
			},
		})
		const router = renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Deploy' }))
		expect(
			await screen.findByText('Your 2 changes in Telema did not go live', {}, { timeout: 5000 }),
		).toBeInTheDocument()
		entries = [other, failed]
		await router.options.context.queryClient.invalidateQueries()
		await new Promise((r) => setTimeout(r, 300))
		expect(screen.getByText('Your 2 changes in Telema did not go live')).toBeInTheDocument()
	})

	it('a failure with no part marked failed stays until a deploy of all its parts goes live (#1218)', async () => {
		const failed = {
			id: 'b1',
			deploymentIds: ['d1', 'd3'],
			state: 'failed',
			createdAt: '2026-12-01T10:00:00Z',
			parts: [
				{ serviceId: 's1', name: 'web', kind: 'app', deploymentId: 'd1', state: 'notStarted' },
				{ serviceId: 's2', name: 'worker', kind: 'app', deploymentId: 'd3', state: 'notStarted' },
			],
		}
		const some = {
			id: 'b2',
			deploymentIds: ['d2'],
			state: 'succeeded',
			createdAt: '2026-12-01T10:05:00Z',
			parts: [{ serviceId: 's2', name: 'worker', kind: 'app', deploymentId: 'd2', state: 'live' }],
		}
		const all = {
			id: 'b3',
			deploymentIds: ['d4', 'd5'],
			state: 'succeeded',
			createdAt: '2026-12-01T10:10:00Z',
			parts: [
				{ serviceId: 's1', name: 'web', kind: 'app', deploymentId: 'd4', state: 'live' },
				{ serviceId: 's2', name: 'worker', kind: 'app', deploymentId: 'd5', state: 'live' },
			],
		}
		let entries: unknown[] = []
		api('developer', {
			[`GET ${W}/environments/e1/deploys`]: () => ({ body: entries }),
			[`POST ${W}/environments/e1/deploy`]: () => {
				entries = [failed]
				return { body: { deployId: 'b1', deploymentIds: ['d1', 'd3'] } }
			},
		})
		const router = renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Deploy' }))
		expect(
			await screen.findByText('Your 2 changes in Telema did not go live', {}, { timeout: 5000 }),
		).toBeInTheDocument()
		entries = [some, failed]
		await router.options.context.queryClient.invalidateQueries()
		await new Promise((r) => setTimeout(r, 300))
		expect(screen.getByText('Your 2 changes in Telema did not go live')).toBeInTheDocument()
		entries = [all, some, failed]
		await waitFor(() => expect(screen.queryByText(/did not go live/)).not.toBeInTheDocument(), {
			timeout: 5000,
		})
	})

	it('a partial deploy is cleared by a later one of the part that did not go live (#1218)', async () => {
		const partial = {
			id: 'b1',
			deploymentIds: ['d1', 'd3'],
			state: 'partial',
			createdAt: '2026-12-01T10:00:00Z',
			parts: [
				{ serviceId: 's1', name: 'web', kind: 'app', deploymentId: 'd1', state: 'live' },
				{ serviceId: 's2', name: 'worker', kind: 'app', deploymentId: 'd3', state: 'kept' },
			],
		}
		const worker = {
			id: 'b2',
			deploymentIds: ['d2'],
			state: 'succeeded',
			createdAt: '2026-12-01T10:05:00Z',
			parts: [{ serviceId: 's2', name: 'worker', kind: 'app', deploymentId: 'd2', state: 'live' }],
		}
		let entries: unknown[] = []
		api('developer', {
			[`GET ${W}/environments/e1/deploys`]: () => ({ body: entries }),
			[`POST ${W}/environments/e1/deploy`]: () => {
				entries = [partial]
				return { body: { deployId: 'b1', deploymentIds: ['d1', 'd3'] } }
			},
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Deploy' }))
		expect(
			await screen.findByText('Part of your 2 changes in Telema did not go live', {}, { timeout: 5000 }),
		).toBeInTheDocument()
		entries = [worker, partial]
		await waitFor(() => expect(screen.queryByText(/did not go live/)).not.toBeInTheDocument(), {
			timeout: 5000,
		})
	})

	it('cannot start while a deploy of the same parts runs', async () => {
		api('developer', {
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							id: 'd9',
							serviceIds: ['s1'],
							serviceNames: ['web'],
							projectId: 'p1',
							environmentId: 'e1',
							status: 'running',
							tag: 'v1',
							trigger: 'dashboard',
							startedBy: 'you',
							createdAt: '2026-11-20T10:00:00Z',
						},
					],
				},
			},
		})
		renderAt('/w1/apps/p1')
		const b = await screen.findByText('A deploy is running')
		const line = b.closest('[role="status"]') as HTMLElement
		expect(within(line).getByText(/your 2 changes wait for it/)).toBeInTheDocument()
		expect(within(line).getByRole('button', { name: 'Deploy' })).toBeDisabled()
	})

	it('a shared variable does not deploy a database', async () => {
		const calls = api('developer', {
			[`GET ${W}/projects`]: {
				body: { projects: projectsWith([part('s1', 'web'), part('s5', 'PostgreSQL 18', 'database')]) },
			},
			[`GET ${W}/environments/e1/staged`]: { body: { changes: [BUCKET] } },
			[`POST ${W}/environments/e1/deploy`]: { body: { deployId: 'b1', deploymentIds: ['d1'] } },
		})
		renderAt('/w1/apps/p1')
		await userEvent.click(within(await bar()).getByRole('button', { name: 'Deploy' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path === `${W}/environments/e1/deploy`)?.body).toEqual({
				serviceIds: ['s1'],
			}),
		)
		expect(calls.some((c) => c.path === `${W}/services/s5/deploy-check`)).toBe(false)
	})
})
