// Tests for Alerts and the bell: an alert shows what happened, whether it
// matters and what to do, with a link; developers snooze, admins turn a rule
// off; the bell counts what is open; Home lists open alerts first.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { Alert } from '@/api/alerts'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const alert = (over: Partial<Alert> = {}): Alert => ({
	id: 'a1',
	kind: 'stopped',
	subjectKind: 'service',
	subjectId: 's1',
	serviceId: 's1',
	name: 'shop-web',
	severity: 'outage',
	state: 'open',
	openedAt: new Date(Date.now() - 12 * 60_000).toISOString(),
	resolvedAt: null,
	snoozedUntil: null,
	snoozedTillResolved: false,
	title: 'Stopped: shop-web',
	what: 'shop-web has had no running copy for 12 minutes.',
	matters: 'Its site, and anything that depends on it, is down.',
	todo: 'Open its logs to see why it cannot start.',
	detail: 'The last copy ended with exit code 137.',
	link: '/w/w1/projects/p1/logs?part=s1',
	...over,
})

function api(role = 'owner', extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 2, outage: 1 } },
		[`GET ${W}/alerts?state=open`]: {
			body: {
				alerts: [
					alert(),
					alert({
						id: 'a2',
						kind: 'disk-filling',
						subjectKind: 'server',
						subjectId: 'sv1',
						serviceId: null,
						name: 'edge-01',
						severity: 'action',
						title: 'Disk filling: edge-01',
						what: 'The disk of edge-01 is 87% full.',
						detail: '',
					}),
				],
			},
		},
		...extra,
	})
}

describe('Alerts', () => {
	it('open alerts show what, matters and todo with a link', async () => {
		api()
		renderAt('/w/w1/alerts')
		const detail = await screen.findByRole('region', { name: 'Stopped: shop-web' })
		expect(within(detail).getByText('shop-web has had no running copy for 12 minutes.')).toBeInTheDocument()
		expect(
			within(detail).getByText('Its site, and anything that depends on it, is down.'),
		).toBeInTheDocument()
		expect(within(detail).getByText('Open its logs to see why it cannot start.')).toBeInTheDocument()
		expect(within(detail).getByText('The last copy ended with exit code 137.')).toBeInTheDocument()
		expect(within(detail).getByRole('link', { name: 'Open it' })).toHaveAttribute(
			'href',
			'/w/w1/projects/p1/logs?part=s1',
		)
		expect(screen.getByRole('listbox', { name: 'Outage' })).toBeInTheDocument()
		expect(screen.getByRole('listbox', { name: 'Action needed' })).toBeInTheDocument()
		fireEvent.click(screen.getByRole('option', { name: /Disk filling: edge-01/ }))
		expect(await screen.findByRole('region', { name: 'Disk filling: edge-01' })).toBeInTheDocument()
	})

	it('snooze is offered to developers, not viewers', async () => {
		const calls = api('developer', { [`POST ${W}/alerts/a1/snooze`]: { body: { id: 'a1' } } })
		renderAt('/w/w1/alerts')
		await screen.findByRole('region', { name: 'Stopped: shop-web' })
		fireEvent.click(screen.getByRole('button', { name: 'Quiet for an hour' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${W}/alerts/a1/snooze`)).toBe(true))
		expect(calls.find((c) => c.path === `${W}/alerts/a1/snooze`)?.body).toEqual({ until: '1h' })
		expect(screen.queryByRole('button', { name: /Turn this rule off/ })).not.toBeInTheDocument()
	})

	it('a viewer sees the alert but cannot quiet it', async () => {
		api('viewer')
		renderAt('/w/w1/alerts')
		await screen.findByRole('region', { name: 'Stopped: shop-web' })
		expect(screen.queryByRole('button', { name: 'Quiet for an hour' })).not.toBeInTheDocument()
	})

	it('mute is offered to admins only', async () => {
		const calls = api('admin', { [`POST ${W}/alerts/mute`]: { body: {} } })
		renderAt('/w/w1/alerts')
		await screen.findByRole('region', { name: 'Stopped: shop-web' })
		fireEvent.click(screen.getByRole('button', { name: 'Turn this rule off for shop-web' }))
		fireEvent.click(await screen.findByRole('button', { name: 'Turn it off' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${W}/alerts/mute`)).toBe(true))
		expect(calls.find((c) => c.path === `${W}/alerts/mute`)?.body).toEqual({
			kind: 'stopped',
			subjectId: 's1',
		})
	})

	it('nothing open says so', async () => {
		api('owner', { [`GET ${W}/alerts?state=open`]: { body: { alerts: [] } } })
		renderAt('/w/w1/alerts')
		expect(await screen.findByText('Nothing is open')).toBeInTheDocument()
	})

	it('history lists what ended and how long it lasted', async () => {
		api('owner', {
			[`GET ${W}/alerts?state=resolved`]: {
				body: {
					alerts: [
						alert({
							state: 'resolved',
							openedAt: '2026-11-18T10:00:00Z',
							resolvedAt: '2026-11-18T10:12:00Z',
						}),
					],
				},
			},
		})
		renderAt('/w/w1/alerts/history')
		expect(await screen.findByText('Stopped: shop-web')).toBeInTheDocument()
		expect(screen.getByText(/, for 12 minutes/)).toBeInTheDocument()
	})
})

describe('The bell', () => {
	it('the bell counts open alerts', async () => {
		api()
		renderAt('/w/w1/alerts')
		const bell = await screen.findByRole('button', { name: '2 open alerts' })
		fireEvent.click(bell)
		expect(await screen.findByRole('link', { name: 'All alerts' })).toBeInTheDocument()
		expect(screen.getAllByText('Stopped: shop-web').length).toBeGreaterThan(0)
	})
})

describe('The bell, updates', () => {
	it('an instance admin is told once in the bell that an update is waiting', async () => {
		api('owner', {
			'GET /api/v1/admin/updates': {
				body: {
					running: 'v0.3.0-rc.1',
					offer: { version: 'v0.3.0-rc.2', date: '2026-11-22', changelog: '' },
					progress: { step: '' },
				},
			},
		})
		renderAt('/w/w1/alerts')
		fireEvent.click(await screen.findByRole('button', { name: '2 open alerts' }))
		const link = await screen.findByRole('link', { name: /Stackstead v0\.3\.0-rc\.2 is available/ })
		expect(link).toHaveAttribute('href', '/w/w1/settings/control')
	})
})

describe('Home', () => {
	it('home lists open alerts first', async () => {
		api('owner', {
			[`GET ${W}/servers`]: { body: { servers: [] } },
			[`GET ${W}/projects`]: {
				body: { projects: [{ id: 'p1', name: 'Shop', createdAt: '', environments: [] }] },
			},
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w/w1')
		await screen.findByRole('heading', { name: /^For you/ })
		const items = await screen.findAllByRole('article')
		expect(items[0]).toHaveTextContent('Stopped: shop-web')
	})
})

describe('Paused checks', () => {
	it('home says checks are paused instead of calling servers not reporting', async () => {
		api('owner', {
			[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0, paused: true, cutOff: true } },
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [] } },
			[`GET ${W}/servers`]: {
				body: {
					servers: [
						{
							id: 'sv1',
							name: 'edge-01',
							status: 'offline',
							statusSentence: 'Not reporting.',
							diskTotalBytes: 1,
							latest: null,
						},
					],
				},
			},
			[`GET ${W}/projects`]: {
				body: { projects: [{ id: 'p1', name: 'Shop', createdAt: '', environments: [] }] },
			},
			[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		})
		renderAt('/w/w1')
		expect(await screen.findByRole('heading', { name: 'Checks are paused' })).toBeInTheDocument()
		expect(screen.queryByText('edge-01 is not reporting')).not.toBeInTheDocument()
	})
})

// The cause on every alert (redesign/v3/alert-cause.html).
describe('Alert causes', () => {
	const oom = alert({
		cause: {
			strength: 'known',
			text: 'It ran out of memory. Docker stopped it at its 1 GB limit.',
			short: 'out of memory',
			facts: [
				{ at: '2026-11-20T17:52:00Z', text: 'Stopped by Docker for memory (exit 137)' },
				{ text: 'Before that change it used about 400 MB' },
			],
			action: { label: 'Change its memory', link: '/w/w1/projects/p1/settings?part=s1&sec=parts' },
			held: false,
		},
	})
	const one = (a: Alert) => api('owner', { [`GET ${W}/alerts?state=open`]: { body: { alerts: [a] } } })

	it('an alert shows its cause and facts', async () => {
		one(oom)
		renderAt('/w/w1/alerts')
		const detail = await screen.findByRole('region', { name: 'Stopped: shop-web' })
		const cause = within(detail).getByRole('group', { name: 'Cause' })
		expect(
			within(cause).getByText('It ran out of memory. Docker stopped it at its 1 GB limit.'),
		).toBeInTheDocument()
		expect(within(cause).getByText(/Stopped by Docker for memory \(exit 137\)/)).toBeInTheDocument()
		expect(within(cause).getByText('Before that change it used about 400 MB')).toBeInTheDocument()
		const first = within(detail).getAllByRole('link')[0]
		expect(first).toHaveTextContent('Change its memory')
		expect(first).toHaveAttribute('href', '/w/w1/projects/p1/settings?part=s1&sec=parts')
	})

	it('a likely cause says it is a match in time', async () => {
		one(
			alert({
				cause: {
					strength: 'likely',
					text: 'Began 2 minutes after Adaeze: Set variable DATABASE_URL for shop-web.',
					short: 'a variables change',
					facts: [],
					action: { label: 'See that change', link: '/w/w1/projects/p1/variables?part=s1' },
					held: false,
				},
			}),
		)
		renderAt('/w/w1/alerts')
		const cause = await screen.findByRole('group', { name: 'Likely cause' })
		expect(within(cause).getByText('A match in time, not proof.')).toBeInTheDocument()
	})

	it('no clear cause puts Investigate with AI first', async () => {
		const ready = {
			on: true,
			provider: 'anthropic',
			model: 'claude-sonnet-5-5',
			capCents: 2000,
			keySet: true,
			installationOn: true,
			spentMicros: 0,
			allKnown: true,
			models: {},
			canChange: true,
		}
		api('owner', {
			[`GET ${W}/assistant/settings`]: { body: ready },
			[`GET ${W}/alerts?state=open`]: {
				body: {
					alerts: [
						alert({
							cause: {
								strength: 'none',
								text: 'Nothing Stackstead checks explains it.',
								short: 'no clear cause',
								facts: [{ text: 'Nothing changed in the hour before: no deploy, setting or variable' }],
								action: { label: 'See its last log lines', link: '/w/w1/projects/p1/logs?part=s1' },
								held: false,
							},
						}),
					],
				},
			},
		})
		renderAt('/w/w1/alerts')
		const detail = await screen.findByRole('region', { name: 'Stopped: shop-web' })
		expect(within(detail).getByRole('group', { name: 'No clear cause' })).toBeInTheDocument()
		const buttons = await within(detail).findAllByRole('button')
		await waitFor(() =>
			expect(within(detail).getAllByRole('button')[0]).toHaveTextContent('Investigate with AI'),
		)
		expect(buttons.length).toBeGreaterThan(0)
	})

	it('the list shows each cause in a few words', async () => {
		one(oom)
		renderAt('/w/w1/alerts')
		const row = await screen.findByRole('option', { name: /Stopped: shop-web/ })
		expect(within(row).getByText('Cause: out of memory')).toBeInTheDocument()
	})

	it('a held alert links to the alert that explains it', async () => {
		const server = alert({
			id: 'a9',
			kind: 'server-silent',
			subjectKind: 'server',
			subjectId: 'sv1',
			serviceId: null,
			name: 'edge-01',
			title: 'Not reporting: edge-01',
			what: 'edge-01 has not reported for 6 minutes.',
		})
		const held = alert({
			cause: {
				strength: 'known',
				text: 'Its server, edge-01, stopped reporting.',
				short: 'edge-01 stopped reporting',
				facts: [],
				action: { label: "Open edge-01's alert", link: '/w/w1/alerts?alert=a9' },
				causedBy: 'a9',
				held: true,
			},
		})
		api('owner', { [`GET ${W}/alerts?state=open`]: { body: { alerts: [held, server] } } })
		renderAt('/w/w1/alerts')
		const detail = await screen.findByRole('region', { name: 'Stopped: shop-web' })
		expect(within(detail).getByText(/Not sent on its own: edge-01's alert covers it/)).toBeInTheDocument()
		fireEvent.click(within(detail).getByRole('link', { name: "Open edge-01's alert" }))
		expect(await screen.findByRole('region', { name: 'Not reporting: edge-01' })).toBeInTheDocument()
	})
})
