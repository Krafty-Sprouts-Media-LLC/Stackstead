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
	link: '/w/w1/services/s1/logs',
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
			'/w/w1/services/s1/logs',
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
		await screen.findByRole('heading', { name: 'Needs attention' })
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
