// Tests for the frame, v10 (redesign/v10 navigation.js, workspace.js; #2046 step 2): the workspace
// menu lists only what is built, counts what is open and running, pins apps and folds; the top bar
// says where you are; an app's and a server's own column lists the sections its page lists, kept to
// what the person's role may open.
import { act, createEvent, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Role } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const settings = {
	port: 8080,
	health: { kind: 'http', path: '/health', port: 8080, timeout: '5m0s' },
	replicas: 1,
	stopGrace: '30s',
}

const service = (name = 'booking-api') => ({
	id: 's1',
	name,
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/hp/booking-api',
	tag: 'v2.3.1',
	groupId: null,
	environmentId: 'e1',
	projectId: 'p1',
	settings,
	liveSettings: settings,
	createdAt: '2026-11-01T10:00:00Z',
})

const projects = (name = 'booking-api') => [
	{
		id: 'p1',
		name: 'Customer Portal',
		createdAt: '2026-11-01T10:00:00Z',
		environments: [
			{
				id: 'e1',
				name: 'production',
				serverId: 'sv1',
				serverName: 'edge-01',
				services: [
					{ id: 's1', name, kind: 'app', status: 'running', image: 'x', tag: '1', groupId: null },
					{
						id: 's2',
						name: 'portal-web',
						kind: 'app',
						status: 'running',
						image: 'y',
						tag: '1',
						groupId: null,
					},
				],
			},
		],
	},
]

function api(role: Role, extra: Record<string, Reply> = {}, name = 'booking-api') {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/servers`]: { body: { servers: [] } },
		[`GET ${W}/projects`]: { body: { projects: projects(name) } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?limit=10`]: { body: { deployments: [] } },
		[`GET ${W}/activity?limit=5`]: { body: { items: [] } },
		[`GET ${W}/services/s1`]: { body: service(name) },
		[`GET ${W}/services/s1/deployments`]: { body: { deployments: [] } },
		[`GET ${W}/services/s1/addresses`]: { body: { addresses: [] } },
		[`GET ${W}/environments/e1/staged`]: { body: { items: [] } },
		'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: false } },
		...extra,
	})
}

/** Seven apps, the fourth with an open alert on its part, for the sidebar's list. */
const seven = () =>
	['Alpha', 'Bravo', 'Charlie', 'Delta', 'Echo', 'Foxtrot', 'Golf'].map((name, i) => ({
		id: `p${i + 1}`,
		name,
		createdAt: '2026-11-01T10:00:00Z',
		environments: [
			{
				id: `e${i + 1}`,
				name: 'production',
				serverId: 'sv1',
				serverName: 'edge-01',
				services: [
					{
						id: `s${i + 1}`,
						name: 'web',
						kind: 'app',
						status: 'running',
						image: 'x',
						tag: '1',
						groupId: null,
					},
				],
			},
		],
	}))

/** A deploy of Customer Portal is running. */
const deploying = (): Record<string, Reply> => ({
	[`GET ${W}/deployments?status=running`]: {
		body: {
			deployments: [
				{
					id: 'd9',
					serviceNames: ['booking-api'],
					status: 'running',
					projectId: 'p1',
					projectName: 'Customer Portal',
				},
			],
		},
	},
})

/** Sets the screen's width for the frame's own check (matchMedia max-width 1000px). */
/** Moves the mouse on an element: jsdom does not carry how far it moved. */
function move(el: Element, movementX: number, movementY: number) {
	const e = createEvent.pointerMove(el)
	Object.defineProperties(e, { movementX: { value: movementX }, movementY: { value: movementY } })
	fireEvent(el, e)
}

function phone(on: boolean) {
	window.matchMedia = (query: string) =>
		({
			matches: on && query.includes('max-width: 1000px'),
			media: query,
			onchange: null,
			addListener: () => {},
			removeListener: () => {},
			addEventListener: () => {},
			removeEventListener: () => {},
			dispatchEvent: () => false,
		}) as MediaQueryList
}

describe('the workspace menu, v10 (redesign/v10 navigation.js global82)', () => {
	const matchMedia = window.matchMedia
	afterEach(() => {
		window.matchMedia = matchMedia
	})

	it('lists Create, the workspace pages in two groups, the pinned apps, then the control server, Settings and you', async () => {
		api('owner')
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(within(nav).getByRole('button', { name: /^Create/ })).toBeInTheDocument()
		expect(await within(nav).findByRole('link', { name: /Customer Portal/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1',
		)
		await within(nav).findByRole('link', { name: /control-01/ })
		const hrefs = within(nav)
			.getAllByRole('link')
			.map((a) => a.getAttribute('href'))
		expect(hrefs).toEqual([
			'/w1',
			'/w1',
			'/w1/apps',
			'/w1/deployments',
			'/w1/servers',
			'/w1/addresses',
			'/w1/backups',
			'/w1/alerts',
			'/w1/activity',
			'/w1/ai',
			'/w1/apps/p1',
			'/w1/control',
			'/w1/settings',
		])
		expect(within(nav).getByRole('link', { name: 'Overview' })).toHaveAttribute('aria-current', 'page')
		expect(within(nav).getByText(/^Pinned apps/)).toBeInTheDocument()
		expect(within(nav).getByRole('button', { name: /Your account: ada@example.com/ })).toBeInTheDocument()
		// The assistant is the top bar's Ask AI and Ctrl J; the AI row is what AIs ask for (3.2.0).
		expect(within(nav).queryByRole('button', { name: /Ask AI|Assistant/ })).not.toBeInTheDocument()
		expect(screen.getByTitle('Ask the assistant (Ctrl J)')).toBeInTheDocument()
	})

	it('counts open alerts beside Alerts, and the deploys running beside Deployments', async () => {
		api('owner', { [`GET ${W}/alerts/count`]: { body: { open: 2, outage: 0 } }, ...deploying() })
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(await within(nav).findByRole('link', { name: /^Alerts\s*2$/ })).toHaveAttribute(
			'href',
			'/w1/alerts',
		)
		expect(await within(nav).findByRole('link', { name: /^Deployments\s*1$/ })).toBeInTheDocument()
		// What deploys stays in the top bar too, with its link.
		expect(await screen.findByRole('link', { name: 'Customer Portal deploying' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/deployments',
		)
	})

	it('keeps the Alerts count amber while only backup alerts are open, red once an outage is (#1637)', async () => {
		api('owner', { [`GET ${W}/alerts/count`]: { body: { open: 2, outage: 0 } } })
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const count = await within(within(nav).getByRole('link', { name: /^Alerts/ })).findByText('2')
		expect(count).toHaveClass('text-warn')
		expect(count).not.toHaveClass('text-rail-count')
	})

	it('turns the Alerts count red while an outage is open', async () => {
		api('owner', { [`GET ${W}/alerts/count`]: { body: { open: 2, outage: 1 } } })
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const count = await within(within(nav).getByRole('link', { name: /^Alerts/ })).findByText('2')
		expect(count).toHaveClass('text-rail-count')
	})

	it('pins the apps that need you first, five of them, until you choose; the choice stays in this browser', async () => {
		api('owner', {
			[`GET ${W}/projects`]: { body: { projects: seven() } },
			[`GET ${W}/alerts?state=open`]: {
				body: {
					alerts: [
						{
							id: 'a1',
							kind: 'down',
							subjectKind: 'service',
							subjectId: 's4',
							serviceId: 's4',
							name: 'web',
							severity: 'outage',
							state: 'open',
							openedAt: '2026-11-30T10:00:00Z',
							resolvedAt: null,
							snoozedUntil: null,
							snoozedTillResolved: false,
							title: 'Delta is down',
							what: 'web stopped answering.',
							matters: 'Visitors see an error.',
							todo: 'Look at its logs.',
							detail: '',
							link: '/w1/apps/p4',
						},
					],
				},
			},
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const first = await within(nav).findByRole('link', { name: /^Delta/ })
		expect(within(first).getByRole('img', { name: /needs you/ })).toBeInTheDocument()
		const pinned = () =>
			within(nav)
				.getAllByRole('link')
				.filter((a) => a.getAttribute('href')?.match(/^\/w1\/apps\/p\d$/))
				.map((a) => a.textContent?.match(/Alpha|Bravo|Charlie|Delta|Echo|Foxtrot|Golf/)?.[0])
		expect(pinned()).toEqual(['Delta', 'Alpha', 'Bravo', 'Charlie', 'Echo'])
		await userEvent.click(within(nav).getByRole('button', { name: 'Manage pinned apps' }))
		const dialog = await screen.findByRole('dialog', { name: 'Pinned apps' })
		await userEvent.click(within(dialog).getByRole('button', { name: /Golf/ }))
		await userEvent.click(within(dialog).getByRole('button', { name: /Alpha/ }))
		await userEvent.keyboard('{Escape}')
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
		expect(pinned()).toEqual(['Delta', 'Bravo', 'Charlie', 'Echo', 'Golf'])
		expect(JSON.parse(localStorage.getItem('stackstead.pins.w1') ?? '[]')).toEqual([
			'p4',
			'p2',
			'p3',
			'p5',
			'p7',
		])
	})

	it('spins beside a pinned app while it deploys', async () => {
		api('owner', deploying())
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const app = await within(nav).findByRole('link', { name: /Customer Portal/ })
		expect(await within(app).findByLabelText('Deploying')).toBeInTheDocument()
	})

	it('shows Update on the control server when one is ready', async () => {
		api('owner', {
			'GET /api/v1/admin/updates': { body: { running: '0.8.0', channel: 'rc', offer: null } },
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const row = await within(nav).findByRole('link', { name: /control-01/ })
		expect(await within(row).findByText('Update')).toBeInTheDocument()
	})

	// Owner's decision: the Update tag is for owners and admins only.
	it.each(['developer', 'viewer'] as Role[])('shows no Update tag to a %s', async (role) => {
		api(role, {
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const row = await within(nav).findByRole('link', { name: /control-01/ })
		expect(within(row).queryByText('Update')).toBeNull()
	})

	it('shows the Update tag to an admin', async () => {
		api('admin', {
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const row = await within(nav).findByRole('link', { name: /control-01/ })
		expect(await within(row).findByText('Update')).toBeInTheDocument()
	})

	it('shows how far an update has gone, live', async () => {
		api('owner', {
			'GET /api/v1/admin/updates': {
				body: {
					running: '0.8.0',
					channel: 'rc',
					offer: null,
					progress: { version: '0.8.1', step: 'backing up', error: '' },
				},
			},
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const row = await within(nav).findByRole('link', { name: /control-01/ })
		expect(await within(row).findByText('50%')).toBeInTheDocument()
		expect(within(row).queryByText('Update')).not.toBeInTheDocument()
	})

	it('names the control server, and leads an instance admin to its page', async () => {
		api('developer')
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const row = await within(nav).findByRole('link', { name: /Control server.*control-01/ })
		expect(row).toHaveAttribute('href', '/w1/control')
	})

	// The control server's page is for instance admins (#1742): a workspace owner who is not one
	// sees it by its name, but not as a link to a page that would say it is not there, and with no
	// Update they could not do.
	it('shows a workspace owner who is not an instance admin the control server, not a link to it', async () => {
		api('owner', {
			'GET /api/v1/me': {
				body: {
					user: { ...ME.user, instanceAdmin: false },
					workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }],
				},
			},
			'GET /api/v1/control': { body: { name: 'control-01', running: '0.8.0', newerReady: true } },
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const name = await within(nav).findByText(/control-01/)
		expect(name.closest('a')).toBeNull()
		expect(within(nav).queryByText('Update')).toBeNull()
	})

	// #1778: to someone who is not an instance admin it says Running, never a Healthy nobody checked,
	// and that it updates while it does.
	it('says Running, or that it updates, to someone who is not an instance admin (#1778)', async () => {
		api('owner', {
			'GET /api/v1/me': {
				body: {
					user: { ...ME.user, instanceAdmin: false },
					workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }],
				},
			},
			'GET /api/v1/control': {
				body: { name: 'control-01', running: '0.8.0', newerReady: false, updating: false },
			},
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(await within(nav).findByRole('img', { name: 'Running, 0.8.0' })).toBeInTheDocument()
		expect(within(nav).queryByRole('img', { name: /Healthy/ })).toBeNull()
	})

	it('marks the control server Updating, to someone who is not an instance admin, while it updates (#1778)', async () => {
		api('owner', {
			'GET /api/v1/me': {
				body: {
					user: { ...ME.user, instanceAdmin: false },
					workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }],
				},
			},
			'GET /api/v1/control': {
				body: { name: 'control-01', running: '0.8.0', newerReady: false, updating: true },
			},
		})
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(await within(nav).findByRole('img', { name: 'Updating' })).toBeInTheDocument()
	})

	it('a viewer, who can make nothing, sees no New button', async () => {
		api('viewer')
		renderAt('/w1')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(screen.queryByRole('button', { name: /^Create/ })).not.toBeInTheDocument()
	})

	it("an app's, a server's or a deployment's page lights the workspace page it belongs to", async () => {
		api('owner')
		renderAt('/w1/servers')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(within(nav).getByRole('link', { name: /^Servers/ })).toHaveAttribute('aria-current', 'page')
		expect(within(nav).getByRole('link', { name: /^Overview/ })).not.toHaveAttribute('aria-current')
	})

	it('folds to a strip of icons on a wide screen when its button says so, and opens again', async () => {
		api('owner')
		renderAt('/w1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const button = screen.getByRole('button', { name: 'Menu' })
		expect(button).toHaveAttribute('aria-expanded', 'true')
		await userEvent.click(button)
		expect(button).toHaveAttribute('aria-expanded', 'false')
		expect(nav).toHaveAttribute('data-compact', 'true')
		// Folded, each icon is still named.
		expect(within(nav).getByRole('link', { name: 'Apps' })).toHaveAttribute('href', '/w1/apps')
		expect(within(nav).queryByText('Pinned apps')).not.toBeInTheDocument()
		expect(localStorage.getItem('stackstead.menu.folded')).toBe('1')
		await userEvent.click(button)
		expect(nav).not.toHaveAttribute('data-compact')
		expect(localStorage.getItem('stackstead.menu.folded')).toBeNull()
	})

	it('stays folded on the next visit', async () => {
		localStorage.setItem('stackstead.menu.folded', '1')
		api('owner')
		renderAt('/w1')
		expect(await screen.findByRole('navigation', { name: 'Stackstead' })).toHaveAttribute(
			'data-compact',
			'true',
		)
		localStorage.removeItem('stackstead.menu.folded')
	})

	it('opens when the mouse settles on the strip, and closes when it leaves (#2156)', async () => {
		api('owner')
		renderAt('/w1/apps/p1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const apps = within(nav).getByRole('link', { name: 'Apps' })
		expect(apps).toHaveAttribute('data-tip', 'Apps')
		move(apps, 0, 2)
		expect(nav).not.toHaveAttribute('data-wide')
		await waitFor(() => expect(nav).toHaveAttribute('data-wide', 'true'))
		move(screen.getByRole('main'), 9, 0)
		await waitFor(() => expect(nav).not.toHaveAttribute('data-wide'))
	})

	it("stays closed when the mouse only crosses it, is on the page's own menu, or does not move (#2122)", async () => {
		api('owner')
		renderAt('/w1/apps/p1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		const apps = within(nav).getByRole('link', { name: 'Apps' })
		const wait = () => new Promise((r) => setTimeout(r, 350))
		// Crossing: fast sideways, then out.
		move(apps, 20, 1)
		fireEvent.pointerLeave(nav)
		await wait()
		expect(nav).not.toHaveAttribute('data-wide')
		// On the app's own menu.
		move(screen.getByRole('complementary', { name: 'Sidebar' }), 1, 1)
		await wait()
		expect(nav).not.toHaveAttribute('data-wide')
		// The page changed under a still mouse.
		move(apps, 0, 0)
		await wait()
		expect(nav).not.toHaveAttribute('data-wide')
	})

	it('Escape closes the strip the keyboard opened, and gives the keyboard to the Menu button', async () => {
		api('owner')
		renderAt('/w1/apps/p1')
		const nav = await screen.findByRole('navigation', { name: 'Stackstead' })
		await userEvent.tab()
		await waitFor(() => expect(nav).toHaveAttribute('data-wide', 'true'))
		await userEvent.keyboard('{Escape}')
		expect(nav).not.toHaveAttribute('data-wide')
		expect(screen.getByRole('button', { name: 'Menu' })).toHaveFocus()
	})

	it('slides in over a veil on a phone: the keyboard goes into it, Escape closes it and gives the keyboard back', async () => {
		phone(true)
		api('owner')
		renderAt('/w1')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		const side = screen.getByRole('complementary', { name: 'Sidebar' })
		const button = screen.getByRole('button', { name: 'Menu' })
		expect(side).toHaveAttribute('data-open', 'false')
		expect(side).toHaveClass('max-side:invisible')
		expect(button).toHaveAttribute('aria-expanded', 'false')
		await userEvent.click(button)
		expect(side).toHaveAttribute('data-open', 'true')
		expect(button).toHaveAttribute('aria-expanded', 'true')
		await waitFor(() => expect(side).toContainElement(document.activeElement as HTMLElement))
		await userEvent.keyboard('{Escape}')
		expect(side).toHaveAttribute('data-open', 'false')
		expect(button).toHaveFocus()
		await userEvent.click(button)
		await userEvent.click(screen.getByRole('button', { name: 'Close the menu' }))
		expect(side).toHaveAttribute('data-open', 'false')
	})

	// #1190 replaced #951's "on any page": another app's changes, and their
	// Deploy, never float over a page that is not about that app.
	it('the changes bar stays off pages that are not its app', async () => {
		api('owner', {
			[`GET ${W}/environments/e1/staged`]: {
				body: {
					changes: [
						{
							id: 'c1',
							kind: 'variable',
							target: 'LOG_LEVEL',
							change: 'changed',
							before: 'info',
							after: 'debug',
							serviceId: null,
							secret: false,
						},
					],
				},
			},
		})
		renderAt('/w1/alerts')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		await new Promise((r) => setTimeout(r, 50))
		expect(screen.queryByText(/change waiting/)).not.toBeInTheDocument()
	})
})

describe('the top bar, v10 (redesign/v10 workspace.js top8)', () => {
	it('says where you are, two levels deep: the control server is one of the servers', async () => {
		api('owner')
		renderAt('/w1/control')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		const crumbs = screen.getByRole('navigation', { name: 'You are here' })
		expect(within(crumbs).getByRole('link', { name: 'Servers' })).toHaveAttribute('href', '/w1/servers')
		expect(await within(crumbs).findByText('control-01')).toBeInTheDocument()
		expect(screen.queryByText('This page is unavailable')).not.toBeInTheDocument()
		expect(
			within(document.querySelector('header[data-match="top"]') as HTMLElement)
				.getByTitle('Alerts')
				.closest('a'),
		).toHaveAttribute('href', '/w1/alerts')
	})

	it('an address that leads nowhere says "Not found" to the screen reader, the page says the rest', async () => {
		api('owner')
		renderAt('/w1/nowhere')
		await screen.findByText('This page is unavailable')
		const crumbs = screen.getByRole('navigation', { name: 'You are here' })
		expect(within(crumbs).getByText('Not found')).toHaveClass('sr-only')
		expect(within(crumbs).queryByText('Page not found')).not.toBeInTheDocument()
	})

	it('Search anything opens Find anything', async () => {
		api('owner')
		renderAt('/w1')
		await userEvent.click(await screen.findByRole('button', { name: /^Search anything/ }))
		expect(await screen.findByRole('dialog', { name: 'Find anything' })).toBeInTheDocument()
	})

	it('the workspace button switches workspace and opens its Settings and People and access', async () => {
		api('owner')
		renderAt('/w1')
		await userEvent.click(await screen.findByRole('button', { name: /Switch workspace/ }))
		expect(await screen.findByRole('menuitem', { name: /Harbour & Pine/ })).toBeInTheDocument()
		expect(screen.getByRole('menuitem', { name: 'Workspace settings' })).toBeInTheDocument()
		expect(screen.getByRole('menuitem', { name: 'People and access' })).toBeInTheDocument()
	})

	it('the theme button switches light and dark', async () => {
		api('owner')
		renderAt('/w1')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		const dark = () => document.documentElement.classList.contains('dark')
		const before = dark()
		await userEvent.click(screen.getByRole('button', { name: /colours$/ }))
		expect(dark()).toBe(!before)
	})
})

describe("an app's and a server's own column, v10 (redesign/v10 navigation.js resource82)", () => {
	it("folds the workspace menu to its strip, and lists the app's sections, the setup ones under Change it", async () => {
		api('owner')
		renderAt('/w1/apps/p1/metrics')
		const column = await screen.findByRole('navigation', { name: 'Customer Portal menu' })
		await waitFor(() =>
			expect(within(column).getByRole('link', { name: 'Metrics' })).toHaveAttribute('aria-current', 'page'),
		)
		expect(
			within(column)
				.getAllByRole('link')
				.map((a) => a.textContent),
		).toEqual([
			'Overview',
			'Deployments',
			'Alerts',
			'Metrics',
			'Logs',
			'Terminal',
			'Files',
			'Settings',
			'Environments',
			'Setup checklist',
			'Variables',
			'Addresses',
		])
		expect(within(column).getByText('Change it')).toBeInTheDocument()
		// The page's own tabs step aside where the column stands, and stay on a narrow screen.
		expect(screen.getByRole('navigation', { name: 'App sections' })).toHaveClass('side:hidden')
		expect(screen.getByRole('navigation', { name: 'Stackstead' })).toHaveAttribute('data-compact', 'true')
		expect(screen.getByRole('link', { name: 'All apps' })).toHaveAttribute('href', '/w1/apps')
		expect(screen.getByRole('link', { name: /Runs on edge-01/ })).toHaveAttribute(
			'href',
			'/w1/servers/edge-01',
		)
	})

	it('keeps to what the role may open: a viewer sees no Logs, Terminal, Variables, Addresses or Settings', async () => {
		api('viewer')
		renderAt('/w1/apps/p1')
		const column = await screen.findByRole('navigation', { name: 'Customer Portal menu' })
		await within(column).findByRole('link', { name: 'Overview' })
		for (const label of ['Logs', 'Terminal', 'Variables', 'Addresses', 'Settings'])
			expect(within(column).queryByRole('link', { name: label })).not.toBeInTheDocument()
	})

	it('counts the app’s open alerts beside Alerts, and no other app’s (#2530)', async () => {
		const open = (id: string, serviceId: string) => ({
			id,
			kind: 'stopped',
			subjectKind: 'service',
			state: 'open',
			serviceId,
		})
		api('owner', {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [open('a1', 's1'), open('a2', 'other')] } },
		})
		renderAt('/w1/apps/p1/metrics')
		const column = await screen.findByRole('navigation', { name: 'Customer Portal menu' })
		const link = await within(column).findByRole('link', { name: /^Alerts\s*1\s*open$/ })
		expect(link).toHaveAttribute('href', '/w1/apps/p1/alerts')
	})

	it('switches to another app at the same section', async () => {
		api('owner', { [`GET ${W}/projects`]: { body: { projects: seven() } } })
		renderAt('/w1/apps/p1/metrics')
		await userEvent.click(await screen.findByRole('button', { name: 'Switch app, currently Alpha' }))
		const dialog = await screen.findByRole('dialog', { name: 'Switch app' })
		await userEvent.type(within(dialog).getByRole('searchbox', { name: 'Find app' }), 'golf')
		expect(within(dialog).getByRole('link', { name: /Golf/ })).toHaveAttribute('href', '/w1/apps/p7/metrics')
		expect(within(dialog).queryByRole('link', { name: /Bravo/ })).not.toBeInTheDocument()
	})

	it("lists a server's sections and the apps it hosts", async () => {
		api('owner', {
			[`GET ${W}/servers`]: { body: { servers: [{ id: 'sv1', name: 'edge-01', status: 'online' }] } },
			[`GET ${W}/servers/sv1`]: { body: { id: 'sv1', name: 'edge-01', status: 'online' } },
		})
		renderAt('/w1/servers/edge-01')
		const column = await screen.findByRole('navigation', { name: 'edge-01 menu' })
		expect(await within(column).findByRole('link', { name: /Customer Portal/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1',
		)
		expect(within(column).getByText(/Hosted apps/)).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'All servers' })).toHaveAttribute('href', '/w1/servers')
	})

	it("gives nobody but an instance admin the control server's column", async () => {
		api('owner', {
			'GET /api/v1/me': {
				body: {
					user: { ...ME.user, instanceAdmin: false },
					workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }],
				},
			},
		})
		renderAt('/w1/control')
		await screen.findByRole('navigation', { name: 'Stackstead' })
		expect(screen.queryByRole('navigation', { name: 'Control server menu' })).not.toBeInTheDocument()
	})
})

describe("a thing's sections", () => {
	it("an app's tabs are the drawing's, each at the app's own address", async () => {
		api('owner')
		renderAt('/w1/apps/p1')
		const tabs = await screen.findByRole('navigation', { name: 'App sections' })
		const names = within(tabs)
			.getAllByRole('link')
			.map((a) => a.textContent)
		expect(names).toEqual([
			'Overview',
			'Deployments',
			'Alerts',
			'Metrics',
			'Logs',
			'Terminal',
			'Files',
			'Settings',
			'Variables',
			'Addresses',
		])
		// Environments and the Setup checklist are in the column, not in this row.
		expect(within(tabs).queryByRole('link', { name: 'Environments' })).not.toBeInTheDocument()
		expect(within(tabs).getByRole('link', { name: 'Addresses' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/domains',
		)
		expect(within(tabs).getByRole('link', { name: 'Overview' })).toHaveAttribute('aria-current', 'page')
		expect(within(tabs).getByRole('link', { name: 'Settings' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings',
		)
	})

	// #2463: the menu never changes; Settings is one page under it.
	it("an app's Settings keeps the app's own menu, with Settings lit", async () => {
		api('owner')
		renderAt('/w1/apps/p1/settings')
		const column = await screen.findByRole('navigation', { name: 'Customer Portal menu' })
		await waitFor(() =>
			expect(within(column).getByRole('link', { name: 'Settings' })).toHaveAttribute('aria-current', 'page'),
		)
		expect(within(column).getByRole('link', { name: 'Overview' })).toBeInTheDocument()
		expect(screen.queryByRole('list', { name: 'Groups' })).not.toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'All apps' })).toHaveAttribute('href', '/w1/apps')
	})

	// #2197: the page area is one element for every page, so it kept the place of the page before.
	it('opens another page at its top, returns to the place on Back, and stays put on the same page', async () => {
		api('owner')
		const router = renderAt('/w1/apps')
		await screen.findByRole('heading', { level: 1, name: 'Apps' })
		const main = screen.getByRole('main')
		const scroll = (y: number) => {
			main.scrollTop = y
			main.dispatchEvent(new Event('scroll'))
		}
		scroll(400)
		await act(() => router.navigate({ href: '/w1/apps?q=x' }))
		expect(main.scrollTop).toBe(400)
		await act(() => router.navigate({ href: '/w1/servers' }))
		await waitFor(() => expect(main.scrollTop).toBe(0))
		await act(async () => router.history.back())
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/apps'))
		await waitFor(() => expect(main.scrollTop).toBe(400))
	})

	it('a viewer sees no Logs, Terminal, Variables, Addresses or Settings', async () => {
		api('viewer')
		renderAt('/w1/apps/p1')
		const nav = await screen.findByRole('navigation', { name: 'App sections' })
		expect(within(nav).getByRole('link', { name: 'Overview' })).toBeInTheDocument()
		for (const label of ['Logs', 'Terminal', 'Variables', 'Addresses', 'Settings'])
			expect(within(nav).queryByRole('link', { name: label })).not.toBeInTheDocument()
	})

	it('a long part name wraps in its settings instead of widening the page', async () => {
		const long = 'a-very-long-service-name-that-goes-on-and-on-past-sixty-chars'
		api('owner', {}, long)
		renderAt('/w1/apps/p1/settings?part=s1&sec=danger')
		const labels = await screen.findAllByText(`Delete ${long}`)
		for (const label of labels) expect(label).toHaveClass('min-w-0')
	})
})

describe('an app in the sidebar', () => {
	it("an app's tabs offer no Services section: the parts are on its Overview", async () => {
		api('owner')
		renderAt('/w1/apps/p1/environments')
		// The Environments page stays reachable at its address, though it has no tab.
		expect(await screen.findByRole('heading', { level: 1, name: 'Environments' })).toBeInTheDocument()
		expect(screen.getAllByRole('link', { name: /Customer Portal/ }).length).toBeGreaterThan(0)
		const tabs = await screen.findByRole('navigation', { name: 'App sections' })
		expect(within(tabs).queryByRole('link', { name: 'Services' })).not.toBeInTheDocument()
		expect(within(tabs).queryByRole('link', { name: 'Backups' })).not.toBeInTheDocument()
	})
})

describe('the crumbs of an app opened by its id (#1052)', () => {
	it('name the app, not "Not found", when the address carries the id and the app has a slug', async () => {
		api('owner', {
			[`GET ${W}/projects`]: {
				body: { projects: projects().map((p) => ({ ...p, slug: 'customer-portal' })) },
			},
		})
		renderAt('/w1/apps/p1')
		const crumbs = await screen.findByRole('navigation', { name: 'You are here' })
		expect(await within(crumbs).findByText('Customer Portal')).toBeInTheDocument()
		expect(within(crumbs).queryByText('Not found')).not.toBeInTheDocument()
	})
})

describe('the column of one deployment (#2046 step 4b)', () => {
	const row = (id: string, status: string, over: object = {}) => ({
		id,
		projectId: 'p1',
		environmentId: 'e1',
		status,
		serviceIds: ['s1'],
		services: ['booking-api'],
		source: 'git',
		tag: id,
		commit: `${id}00000000`,
		commitMessage: `Message ${id}`,
		createdAt: '2026-11-10T10:00:00Z',
		...over,
	})

	it('names its app and lists that copy’s recent deployments, the open one marked', async () => {
		const all = [
			row('aaaaaaa', 'failed'),
			row('bbbbbbb', 'succeeded'),
			row('ccccccc', 'succeeded'),
			row('ddddddd', 'succeeded', { environmentId: 'e2' }),
			row('eeeeeee', 'succeeded', { projectId: 'p2' }),
		]
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/projects`]: { body: { projects: projects() } },
			[`GET ${W}/servers`]: { body: { servers: [] } },
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: all } },
			[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
			[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
			[`GET ${W}/deployments/bbbbbbb`]: {
				body: {
					...all[1],
					environmentName: 'production',
					services: [{ id: 's1', name: 'x' }],
					images: {},
					log: '',
				},
			},
			[`GET ${W}/deployments/bbbbbbb/steps`]: { body: { steps: [] } },
		})
		renderAt('/w1/deployments/bbbbbbb')
		const nav = await screen.findByRole('navigation', { name: 'Customer Portal deployments' })
		expect(screen.getByRole('link', { name: 'All deployments' })).toHaveAttribute('href', '/w1/deployments')
		expect(within(nav).getByRole('link', { name: 'Deployment history' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/deployments',
		)
		const links = await within(nav).findAllByRole('link', { name: /ago$/ })
		expect(links.map((l) => l.getAttribute('href'))).toEqual([
			'/w1/deployments/aaaaaaa',
			'/w1/deployments/bbbbbbb',
			'/w1/deployments/ccccccc',
		])
		expect(links[0]).toHaveTextContent('Failed')
		expect(links[1]).toHaveTextContent('Live')
		expect(links[2]).toHaveTextContent('Replaced')
		expect(links[1]).toHaveAttribute('aria-current', 'page')
	})
})
