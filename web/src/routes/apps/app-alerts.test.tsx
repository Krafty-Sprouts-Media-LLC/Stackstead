// An app's own alerts (#2530): what is open now, what ended in the last 90 days by day, part and
// kind, what keeps coming back, and the story of one; the app's Overview keeps what ended.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Alert } from '@/api/alerts'
import type { Role } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const MIN = 60_000
const DAY = 86_400_000
const ago = (ms: number) => new Date(Date.now() - ms).toISOString()
const svc = (id: string, name: string) => ({
	id,
	name,
	kind: 'app',
	status: 'running',
	image: 'x',
	tag: '1',
	groupId: null,
})
const project = {
	id: 'p1',
	slug: 'teme',
	name: 'Teme',
	createdAt: '2026-11-01T10:00:00Z',
	environments: [
		{
			id: 'e1',
			name: 'production',
			serverId: 'sv1',
			serverName: 'apps-01',
			services: [svc('s1', 'web'), svc('s2', 'worker')],
		},
	],
}
const alert = (id: string, began: number, minutes: number, over: Partial<Alert> = {}): Alert => ({
	id,
	kind: 'crashing',
	subjectKind: 'service',
	subjectId: 's1',
	serviceId: 's1',
	projectId: 'p1',
	environmentId: 'e1',
	times: 1,
	name: 'web',
	severity: 'outage',
	state: 'resolved',
	openedAt: ago(began),
	resolvedAt: ago(began - minutes * MIN),
	snoozedUntil: null,
	snoozedTillResolved: false,
	title: 'Crashing: web',
	what: 'web stopped 3 times.',
	matters: '',
	todo: '',
	detail: '',
	link: '/w1/apps/teme/logs',
	...over,
})
const ENDED = [
	alert('a1', 3 * 3_600_000, 12, { times: 3 }),
	alert('a2', 5 * DAY, 9, { times: 2 }),
	alert('a3', 20 * DAY, 8),
	alert('a4', 50 * DAY, 130, {
		kind: 'slow',
		subjectId: 's2',
		serviceId: 's2',
		name: 'worker',
		severity: 'action',
		title: 'Slow: worker',
	}),
]

function api(role: Role, open: Alert[], ended: Alert[], extra: Record<string, Reply> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, workspaces: [{ ...ME.workspaces[0], role }] } },
		[`GET ${W}/projects`]: { body: { projects: [project] } },
		[`GET ${W}/alerts?state=open`]: { body: { alerts: open } },
		[`GET ${W}/alerts?state=open&project=p1&env=e1&limit=500`]: { body: { alerts: open } },
		[`GET ${W}/alerts?state=resolved&project=p1&env=e1&limit=500`]: { body: { alerts: ended } },
		[`GET ${W}/alerts/a1`]: {
			body: {
				alert: ENDED[0],
				story: [
					{ at: ENDED[0].openedAt, step: 'began', text: 'web stopped 3 times.' },
					{ at: ENDED[0].openedAt, step: 'told', text: 'Ops' },
					{ at: ENDED[0].resolvedAt, step: 'ended', text: 'web is back after 12 minutes.' },
				],
			},
		},
		...extra,
	})
}
const list = () => screen.findByRole('region', { name: 'Ended' })
const rows = async () => within(await list()).findAllByRole('button', { name: /lasted/ })

describe("an app's alerts", () => {
	it('says nothing is wrong, and lists what ended with how long and how often', async () => {
		api('viewer', [], ENDED)
		renderAt('/w1/apps/teme/alerts')
		expect(await screen.findByText('Nothing is wrong now.')).toBeInTheDocument()
		const all = await rows()
		expect(all).toHaveLength(4)
		expect(all[0]).toHaveTextContent('Crashing: web')
		expect(all[0]).toHaveTextContent('12 min')
		expect(all[0]).toHaveTextContent('3rd time in 30 days')
		expect(all[3]).toHaveTextContent('2 h 10 min')
		expect(all[3]).not.toHaveTextContent('time in 30 days')
	})

	it('narrows by part, by kind and by day, and shows all again', async () => {
		api('owner', [], ENDED)
		renderAt('/w1/apps/teme/alerts')
		await rows()
		await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Part' }), 'worker')
		expect(await rows()).toHaveLength(1)
		await userEvent.click(screen.getByRole('button', { name: 'Show all' }))
		await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Kind' }), 'crashing')
		expect(await rows()).toHaveLength(3)
		await userEvent.click(screen.getByRole('button', { name: 'Show all' }))
		const days = within(screen.getByRole('group', { name: /by day/ })).getAllByRole('button')
		expect(days).toHaveLength(4)
		await userEvent.click(days[0])
		expect(await rows()).toHaveLength(1)
		expect((await rows())[0]).toHaveTextContent('Slow: worker')
	})

	it('says what keeps coming back in 30 days, the one open now counted', async () => {
		api('owner', [alert('o1', 5 * MIN, 0, { state: 'open', resolvedAt: null, times: 4 })], ENDED)
		renderAt('/w1/apps/teme/alerts')
		const back = await screen.findByRole('region', { name: 'Keeps coming back' })
		const one = await within(back).findByRole('button', { name: /Crashing/ })
		expect(one).toHaveTextContent('4 times')
		expect(one).toHaveTextContent('open now')
		await userEvent.click(one)
		expect(await rows()).toHaveLength(3)
		// Open now, with the same block as on Alerts.
		const now = screen.getByRole('region', { name: 'Open now' })
		expect(within(now).getByRole('article', { name: 'Crashing: web' })).toBeInTheDocument()
	})

	it('tells the story of one, with the log from then for a developer', async () => {
		api('developer', [], ENDED)
		const router = renderAt('/w1/apps/teme/alerts')
		await userEvent.click((await rows())[0])
		const panel = await screen.findByRole('dialog', { name: /Crashing: web/ })
		expect(await within(panel).findByText('web is back after 12 minutes.')).toBeInTheDocument()
		expect(within(panel).getByText('Ops')).toBeInTheDocument()
		const log = within(panel).getByRole('link', { name: 'Log from then' })
		expect(log.getAttribute('href')).toContain('/w1/apps/teme/logs?')
		expect(log.getAttribute('href')).toContain('part=web')
		expect(log.getAttribute('href')).toContain('at=')
		// The address names it, so it can be passed on; an older one opens from it.
		expect(router.state.location.search).toMatchObject({ alert: 'a1' })
		expect(within(panel).getAllByRole('button', { name: /min$/ })).toHaveLength(2)
	})

	it('opens the one an email names, and offers a viewer no log', async () => {
		api('viewer', [], ENDED)
		renderAt('/w1/apps/teme/alerts?alert=a1')
		const panel = await screen.findByRole('dialog', { name: /Crashing: web/ })
		expect(await within(panel).findByText('web is back after 12 minutes.')).toBeInTheDocument()
		expect(within(panel).queryByRole('link', { name: 'Log from then' })).not.toBeInTheDocument()
		await userEvent.click(within(panel).getByRole('button', { name: 'Close' }))
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
	})

	it('says so when they cannot be read, never that there are none', async () => {
		api('owner', [], [], {
			[`GET ${W}/alerts?state=resolved&project=p1&env=e1&limit=500`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w1/apps/teme/alerts')
		expect(await within(await list()).findByText(/could not be read/)).toBeInTheDocument()
		expect(screen.queryByText(/no alerts in 90 days/)).not.toBeInTheDocument()
	})
})
