// Tests for Alerts and the bell: each open problem shows its cause and what to
// do, its fix as buttons; developers quiet it, admins turn its rule off, from
// the row; Ended is on the same page; the bell counts what is open; Home lists
// open alerts first.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Alert } from '@/api/alerts'
import { apiError, ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

/** The part the fix is for, and what already waits on it (the question box reads both). */
const partIs = (changes: unknown[] = [], status = 'running'): Record<string, Reply> => ({
	[`GET ${W}/services/s1`]: {
		body: { id: 's1', name: 'shop-web', status, environmentId: 'e1', projectId: 'p1' },
	},
	[`GET ${W}/environments/e1/staged`]: { body: { changes } },
})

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
	link: '/w1/apps/p1/logs?part=s1',
	...over,
})

function api(role = 'owner', extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 2, outage: 1 } },
		[`GET ${W}/alerts?state=resolved`]: { body: { alerts: [] } },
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

/** An open problem on the Alerts page, by its title. */
const problem = (title: string) => screen.findByRole('article', { name: title })

describe('Alerts', () => {
	it('each open problem shows its cause and what to do, worst first, its title a link', async () => {
		api()
		renderAt('/w1/alerts')
		const p = await problem('Stopped: shop-web')
		expect(within(p).getByText(/shop-web has had no running copy for 12 minutes\./)).toBeInTheDocument()
		expect(within(p).getByText(/Open its logs to see why it cannot start\./)).toBeInTheDocument()
		expect(within(p).getByRole('link', { name: 'Stopped: shop-web' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/logs?part=s1',
		)
		const all = screen.getAllByRole('article').map((x) => x.textContent ?? '')
		expect(all[0]).toContain('Stopped: shop-web')
		expect(all[1]).toContain('Disk filling: edge-01')
	})

	it('the level on a row is the route\u2019s: Backup failing wakes though it is an action (#1828)', async () => {
		api('owner', {
			[`GET ${W}/alerts?state=open`]: {
				body: {
					alerts: [
						alert({
							kind: 'backup-failing',
							severity: 'action',
							level: 'wake',
							title: 'Backup failing: web',
							name: 'web',
						}),
					],
				},
			},
		})
		renderAt('/w1/alerts')
		const p = await problem('Backup failing: web')
		expect(within(p).getByText('Wake me')).toBeInTheDocument()
		expect(within(p).queryByText('Tell me today')).not.toBeInTheDocument()
	})

	it('a developer quiets a problem for an hour from its row, and has no rule to turn off', async () => {
		const calls = api('developer', { [`POST ${W}/alerts/a1/snooze`]: { body: { id: 'a1' } } })
		renderAt('/w1/alerts')
		const p = await problem('Stopped: shop-web')
		fireEvent.click(within(p).getByRole('button', { name: 'Quiet for an hour' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${W}/alerts/a1/snooze`)).toBe(true))
		expect(calls.find((c) => c.path === `${W}/alerts/a1/snooze`)?.body).toEqual({ until: '1h' })
		await userEvent.click(within(p).getByRole('button', { name: 'More: Stopped: shop-web' }))
		await screen.findByRole('menu')
		expect(screen.queryByRole('menuitem', { name: /Turn this rule off/ })).not.toBeInTheDocument()
	})

	it('a viewer sees the problem but cannot quiet it', async () => {
		api('viewer')
		renderAt('/w1/alerts')
		const p = await problem('Stopped: shop-web')
		expect(within(p).queryByRole('button', { name: 'Quiet for an hour' })).not.toBeInTheDocument()
		expect(within(p).queryByRole('button', { name: /^More/ })).not.toBeInTheDocument()
	})

	it("an admin turns a problem's rule off from its row", async () => {
		const calls = api('admin', { [`POST ${W}/alerts/mute`]: { body: {} } })
		renderAt('/w1/alerts')
		const p = await problem('Stopped: shop-web')
		await userEvent.click(within(p).getByRole('button', { name: 'More: Stopped: shop-web' }))
		await userEvent.click(await screen.findByRole('menuitem', { name: 'Turn this rule off for shop-web' }))
		fireEvent.click(await screen.findByRole('button', { name: 'Turn it off' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${W}/alerts/mute`)).toBe(true))
		expect(calls.find((c) => c.path === `${W}/alerts/mute`)?.body).toEqual({
			kind: 'stopped',
			subjectId: 's1',
		})
	})

	it('a part that ran out of memory offers the sizes that fit and applies the one picked', async () => {
		const MB = 1024 * 1024
		const crashed = alert({
			kind: 'crashing',
			title: 'Crashing: shop-web',
			cause: {
				strength: 'known',
				text: 'It ran out of memory.',
				short: 'out of memory',
				facts: [],
				held: false,
			},
			fix: {
				kind: 'memory',
				serviceId: 's1',
				service: 'shop-web',
				serverId: 'sv1',
				server: 'edge-01',
				currentMb: 512,
				sizes: [{ mb: 512, current: true }, { mb: 768 }, { mb: 1024, suggested: true }, { mb: 2048 }],
			},
		})
		const calls = api('developer', {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [crashed] } },
			[`PATCH ${W}/services/s1/settings`]: { body: {} },
			[`POST ${W}/services/s1/deploy`]: { body: {} },
			...partIs(),
		})
		renderAt('/w1/alerts')
		const p = await problem('Crashing: shop-web')
		// The sizes, the current one greyed, the suggested one marked and chosen.
		const choices = within(p).getAllByRole('radio')
		expect(choices.map((c) => c.textContent)).toEqual(['512 MB', '768 MB', '1 GBsuggested', '2 GB'])
		expect(choices[2]).toBeChecked()
		expect(choices[0]).toHaveAttribute('aria-disabled', 'true')
		// Another size, then Apply: the part's memory is staged, then it is deployed.
		await userEvent.click(choices[3])
		await userEvent.click(within(p).getByRole('button', { name: 'Apply and restart' }))
		// It asks first, and says what will change; nothing is sent until the box's own button.
		const box = await screen.findByRole('alertdialog')
		expect(within(box).getByText('Give shop-web 2 GB and restart it')).toBeInTheDocument()
		expect(within(box).getByText(/It is down for a moment while it restarts/)).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PATCH')).toBe(false)
		await userEvent.click(within(box).getByRole('button', { name: 'Apply and restart' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${W}/services/s1/deploy`)).toBe(true))
		expect(calls.find((c) => c.path === `${W}/services/s1/settings`)?.body).toEqual({
			settings: { memoryBytes: 2048 * MB },
		})
		const order = calls.filter((c) => c.method !== 'GET').map((c) => `${c.method} ${c.path}`)
		expect(order).toEqual([`PATCH ${W}/services/s1/settings`, `POST ${W}/services/s1/deploy`])
	})

	const memoryAlert = () =>
		alert({
			kind: 'crashing',
			title: 'Crashing: shop-web',
			cause: {
				strength: 'known',
				text: 'It ran out of memory.',
				short: 'out of memory',
				facts: [],
				held: false,
			},
			fix: {
				kind: 'memory',
				serviceId: 's1',
				service: 'shop-web',
				serverId: 'sv1',
				server: 'edge-01',
				currentMb: 512,
				sizes: [
					{ mb: 512, current: true },
					{ mb: 1024, suggested: true },
				],
			},
		})
	// #1992: a database's memory goes through its own call, which restarts it; an app's calls refuse it.
	const databaseAlert = () => {
		const a = memoryAlert()
		const action = { label: 'Change its memory', link: '/w1/apps/a1' }
		return {
			...a,
			title: 'Crashing: redis',
			cause: { ...a.cause, action },
			fix: { ...a.fix, service: 'redis', database: true },
		}
	}

	it("applies a database's memory through the database's own call, with no deploy", async () => {
		const calls = api('admin', {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [databaseAlert()] } },
			[`PUT ${W}/databases/s1/size`]: { body: {} },
			...partIs(),
		})
		renderAt('/w1/alerts')
		const p = await problem('Crashing: redis')
		await userEvent.click(within(p).getByRole('button', { name: 'Apply and restart' }))
		const box = await screen.findByRole('alertdialog')
		await userEvent.click(within(box).getByRole('button', { name: 'Apply and restart' }))
		await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
		const sent = calls.filter((c) => c.method !== 'GET')
		expect(sent.map((c) => `${c.method} ${c.path}`)).toEqual([`PUT ${W}/databases/s1/size`])
		expect(sent[0].body).toEqual({ memoryBytes: 1024 * 1024 * 1024 })
	})

	it("offers a developer Open it, not a database's memory, which is an admin's to change", async () => {
		api('developer', {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [databaseAlert()] } },
			...partIs(),
		})
		renderAt('/w1/alerts')
		const p = await problem('Crashing: redis')
		expect(within(p).getByRole('link', { name: 'Open it' })).toHaveAttribute('href', '/w1/apps/a1')
		expect(within(p).queryByRole('button', { name: 'Apply and restart' })).not.toBeInTheDocument()
	})

	const waitingChange = {
		id: 'c1',
		kind: 'setting',
		serviceId: 's1',
		serviceName: 'shop-web',
		target: 'port',
		change: 'changed',
	}

	async function applyMemory(extra: Record<string, Reply>, changes: unknown[] = []) {
		const calls = api('developer', {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [memoryAlert()] } },
			...partIs(changes),
			...extra,
		})
		renderAt('/w1/alerts')
		const p = await problem('Crashing: shop-web')
		await userEvent.click(within(p).getByRole('button', { name: 'Apply and restart' }))
		return { calls, box: await screen.findByRole('alertdialog') }
	}

	it('says what else is waiting and lets the person apply only the memory change', async () => {
		const { calls, box } = await applyMemory(
			{
				[`PATCH ${W}/services/s1/settings`]: { body: {} },
				[`POST ${W}/services/s1/deploy`]: { body: {} },
			},
			[waitingChange],
		)
		expect(within(box).getByText(/One other change is already waiting on shop-web/)).toBeInTheDocument()
		expect(within(box).getByText('shop-web: port changed')).toBeInTheDocument()
		await userEvent.click(within(box).getByRole('radio', { name: 'Only the memory change' }))
		expect(within(box).getByText(/goes live with the next deploy/)).toBeInTheDocument()
		await userEvent.click(within(box).getByRole('button', { name: 'Apply' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'PATCH')).toBe(true))
		expect(calls.some((c) => c.path === `${W}/services/s1/deploy`)).toBe(false)
	})

	it('deploys what is waiting only after showing it', async () => {
		const { calls, box } = await applyMemory(
			{
				[`PATCH ${W}/services/s1/settings`]: { body: {} },
				[`POST ${W}/services/s1/deploy`]: { body: {} },
			},
			[waitingChange],
		)
		expect(within(box).getByRole('radio', { name: 'Deploy everything waiting' })).toBeChecked()
		await userEvent.click(within(box).getByRole('button', { name: 'Apply and restart' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${W}/services/s1/deploy`)).toBe(true))
	})

	it('a deploy that fails after the memory was set says so, and that it goes live with the next deploy', async () => {
		const err = vi.spyOn(toast, 'error')
		const { box } = await applyMemory({
			[`PATCH ${W}/services/s1/settings`]: { body: {} },
			[`POST ${W}/services/s1/deploy`]: apiError(422, 'invalid', 'The server is full.'),
		})
		await userEvent.click(within(box).getByRole('button', { name: 'Apply and restart' }))
		await waitFor(() =>
			expect(err).toHaveBeenCalledWith(
				'The memory was set, but the deploy failed: The server is full. It goes live with the next deploy.',
			),
		)
		err.mockRestore()
	})

	it('a memory change that fails says nothing was changed or deployed, and keeps the box open', async () => {
		const { calls, box } = await applyMemory({
			[`PATCH ${W}/services/s1/settings`]: apiError(422, 'invalid', 'That is more than the server has.'),
		})
		await userEvent.click(within(box).getByRole('button', { name: 'Apply and restart' }))
		expect(
			await within(box).findByText(
				'The memory was not changed and nothing was deployed: That is more than the server has.',
			),
		).toBeInTheDocument()
		expect(calls.some((c) => c.path === `${W}/services/s1/deploy`)).toBe(false)
	})

	it('does not offer to apply when what is waiting cannot be read', async () => {
		const err = vi.spyOn(toast, 'error')
		const calls = api('developer', {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [memoryAlert()] } },
			[`GET ${W}/services/s1`]: apiError(500, 'internal', 'down'),
		})
		renderAt('/w1/alerts')
		const p = await problem('Crashing: shop-web')
		await userEvent.click(within(p).getByRole('button', { name: 'Apply and restart' }))
		await waitFor(() => expect(err).toHaveBeenCalled())
		expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
		expect(calls.some((c) => c.method !== 'GET')).toBe(false)
		err.mockRestore()
	})

	it('a build fix the server refuses changes nothing, deploys nothing and keeps the box open', async () => {
		const failed = alert({
			kind: 'deploy-failed',
			title: 'Deploy failed: shop-web',
			cause: { strength: 'likely', text: 'x', short: 'the build ran out of memory', facts: [], held: false },
			fix: {
				kind: 'build-memory',
				serviceId: 's1',
				service: 'shop-web',
				serverId: 'sv1',
				server: 'edge-01',
				currentMb: 1024,
				toMb: 2048,
			},
		})
		const calls = api('admin', {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [failed] } },
			[`PUT ${W}/servers/sv1/build-limits`]: apiError(403, 'forbidden', 'Your role does not allow this.'),
			...partIs(),
		})
		renderAt('/w1/alerts')
		const p = await problem('Deploy failed: shop-web')
		await userEvent.click(within(p).getByRole('button', { name: 'Give builds 2 GB and retry' }))
		const box = await screen.findByRole('alertdialog')
		await userEvent.click(within(box).getByRole('button', { name: 'Apply and retry' }))
		expect(
			await within(box).findByText(
				'The build memory was not changed and nothing was deployed: Your role does not allow this.',
			),
		).toBeInTheDocument()
		expect(calls.some((c) => c.path === `${W}/services/s1/deploy`)).toBe(false)
		expect(screen.getByRole('alertdialog')).toBeInTheDocument()
	})

	it('a build fix that fails after the build memory was set says so', async () => {
		const err = vi.spyOn(toast, 'error')
		const failed = alert({
			kind: 'deploy-failed',
			title: 'Deploy failed: shop-web',
			cause: { strength: 'likely', text: 'x', short: 'the build ran out of memory', facts: [], held: false },
			fix: {
				kind: 'build-memory',
				serviceId: 's1',
				service: 'shop-web',
				serverId: 'sv1',
				server: 'edge-01',
				currentMb: 1024,
				toMb: 2048,
			},
		})
		api('admin', {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [failed] } },
			[`PUT ${W}/servers/sv1/build-limits`]: { body: {} },
			[`POST ${W}/services/s1/deploy`]: apiError(422, 'invalid', 'Busy.'),
			...partIs(),
		})
		renderAt('/w1/alerts')
		const p = await problem('Deploy failed: shop-web')
		await userEvent.click(within(p).getByRole('button', { name: 'Give builds 2 GB and retry' }))
		const box = await screen.findByRole('alertdialog')
		await userEvent.click(within(box).getByRole('button', { name: 'Apply and retry' }))
		await waitFor(() =>
			expect(err).toHaveBeenCalledWith(
				'Builds on edge-01 now have more memory, but the deploy failed: Busy. Deploy shop-web again to use it.',
			),
		)
		err.mockRestore()
	})

	it("a viewer is not offered the memory fix, and sees the cause's link instead", async () => {
		const crashed = alert({
			kind: 'crashing',
			title: 'Crashing: shop-web',
			cause: {
				strength: 'known',
				text: 'It ran out of memory.',
				short: 'out of memory',
				facts: [],
				held: false,
				action: { label: 'Change its memory', link: '/w1/apps/p1/settings' },
			},
			fix: {
				kind: 'memory',
				serviceId: 's1',
				service: 'shop-web',
				serverId: 'sv1',
				server: 'edge-01',
				currentMb: 512,
				sizes: [
					{ mb: 512, current: true },
					{ mb: 1024, suggested: true },
				],
			},
		})
		api('viewer', { [`GET ${W}/alerts?state=open`]: { body: { alerts: [crashed] } } })
		renderAt('/w1/alerts')
		const p = await problem('Crashing: shop-web')
		expect(within(p).queryByRole('button', { name: 'Apply and restart' })).not.toBeInTheDocument()
		expect(within(p).getByRole('link', { name: 'Change its memory' })).toBeInTheDocument()
	})

	it('a build that ran out of memory is given 2 GB and retried, by an admin', async () => {
		const MB = 1024 * 1024
		const failed = alert({
			kind: 'deploy-failed',
			title: 'Deploy failed: shop-web',
			cause: {
				strength: 'likely',
				text: 'The build ran out of memory.',
				short: 'the build ran out of memory',
				facts: [],
				held: false,
			},
			fix: {
				kind: 'build-memory',
				serviceId: 's1',
				service: 'shop-web',
				serverId: 'sv1',
				server: 'edge-01',
				currentMb: 1024,
				toMb: 2048,
			},
		})
		const calls = api('admin', {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [failed] } },
			[`PUT ${W}/servers/sv1/build-limits`]: { body: {} },
			[`POST ${W}/services/s1/deploy`]: { body: {} },
			...partIs(),
		})
		renderAt('/w1/alerts')
		const p = await problem('Deploy failed: shop-web')
		expect(within(p).getByRole('link', { name: 'See the log' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/logs?part=s1',
		)
		await userEvent.click(within(p).getByRole('button', { name: 'Give builds 2 GB and retry' }))
		const box = await screen.findByRole('alertdialog')
		expect(
			within(box).getByText(/Builds on edge-01 get 2 GB, for every app that builds there/),
		).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PUT')).toBe(false)
		await userEvent.click(within(box).getByRole('button', { name: 'Apply and retry' }))
		await waitFor(() => expect(calls.some((c) => c.path === `${W}/services/s1/deploy`)).toBe(true))
		expect(calls.find((c) => c.path === `${W}/servers/sv1/build-limits`)?.body).toEqual({
			memoryBytes: 2048 * MB,
		})
		const order = calls.filter((c) => c.method !== 'GET').map((c) => `${c.method} ${c.path}`)
		expect(order).toEqual([`PUT ${W}/servers/sv1/build-limits`, `POST ${W}/services/s1/deploy`])
	})

	it('a developer, who may not change build limits, is not offered the build fix', async () => {
		const failed = alert({
			kind: 'deploy-failed',
			title: 'Deploy failed: shop-web',
			cause: {
				strength: 'likely',
				text: 'The build ran out of memory.',
				short: 'the build ran out of memory',
				facts: [],
				held: false,
			},
			fix: {
				kind: 'build-memory',
				serviceId: 's1',
				service: 'shop-web',
				serverId: 'sv1',
				server: 'edge-01',
				currentMb: 1024,
				toMb: 2048,
			},
		})
		api('developer', { [`GET ${W}/alerts?state=open`]: { body: { alerts: [failed] } } })
		renderAt('/w1/alerts')
		const p = await problem('Deploy failed: shop-web')
		expect(within(p).queryByRole('button', { name: /Give builds/ })).not.toBeInTheDocument()
	})

	it('nothing open says so', async () => {
		api('owner', { [`GET ${W}/alerts?state=open`]: { body: { alerts: [] } } })
		renderAt('/w1/alerts')
		expect(await screen.findByText(/^All clear\./)).toBeInTheDocument()
		expect(screen.getByRole('radio', { name: 'Open · 0' })).toBeChecked()
	})

	it('the rules list the usual-level alerts and say where usual comes from', async () => {
		api('owner', { [`GET ${W}/alerts?state=open`]: { body: { alerts: [] } } })
		renderAt('/w1/alerts')
		for (const name of [
			'An app answers much slower than usual',
			'Many more requests fail than usual',
			'Visitors stop coming',
			'A disk will be full soon',
		]) {
			expect(await screen.findByText(name)).toBeInTheDocument()
		}
		expect(
			screen.getByText(/learned from the app’s last 4 weeks, hour by hour of the week/),
		).toBeInTheDocument()
		expect(screen.getByText(/fixed numbers \(3 seconds, 5% failing\)/)).toBeInTheDocument()
	})

	it('Resolved lists what ended and how long it lasted, on the same page (#2530: 90 days, not 7)', async () => {
		api('owner', {
			[`GET ${W}/alerts?state=open`]: { body: { alerts: [] } },
			[`GET ${W}/alerts?state=resolved`]: {
				body: {
					alerts: [
						alert({
							state: 'resolved',
							openedAt: new Date(Date.now() - 86_400_000).toISOString(),
							resolvedAt: new Date(Date.now() - 86_400_000 + 12 * 60_000).toISOString(),
						}),
						alert({
							id: 'old',
							title: 'Stopped: old-web',
							state: 'resolved',
							openedAt: new Date(Date.now() - 9 * 86_400_000).toISOString(),
							resolvedAt: new Date(Date.now() - 8 * 86_400_000).toISOString(),
						}),
					],
				},
			},
		})
		renderAt('/w1/alerts')
		await userEvent.click(await screen.findByRole('radio', { name: 'Resolved · 2' }))
		const ended = await screen.findByRole('region', { name: 'Resolved alerts' })
		expect(
			await within(ended).findByRole('button', { name: /Stopped: shop-web.*lasted 12 min$/ }),
		).toBeVisible()
		expect(within(ended).getByRole('button', { name: /Stopped: old-web.*lasted 24 h$/ })).toBeVisible()
	})

	it('shows one app’s alerts alone when it is chosen (#2530)', async () => {
		const project = (id: string, name: string) => ({ id, name, createdAt: '', environments: [] })
		api('owner', {
			[`GET ${W}/projects`]: { body: { projects: [project('p1', 'Shop'), project('p2', 'Blog')] } },
			[`GET ${W}/alerts?state=open`]: {
				body: {
					alerts: [
						alert({ projectId: 'p1' }),
						alert({ id: 'a3', title: 'Stopped: blog-web', projectId: 'p2' }),
					],
				},
			},
		})
		renderAt('/w1/alerts')
		await problem('Stopped: shop-web')
		await screen.findByRole('option', { name: 'Blog' })
		await userEvent.selectOptions(screen.getByRole('combobox', { name: 'App' }), 'Blog')
		expect(await problem('Stopped: blog-web')).toBeInTheDocument()
		expect(screen.queryByRole('article', { name: 'Stopped: shop-web' })).not.toBeInTheDocument()
		expect(screen.getByRole('radio', { name: 'Open · 1' })).toBeInTheDocument()
	})

	// #2325: a rule turned off was shown nowhere, and nothing turned it back on.
	it('lists the rules turned off, and an admin turns one back on', async () => {
		let mutes = [{ kind: 'site-down', subjectId: 'c1', name: 'shop.example' }]
		const calls = api('admin', {
			[`GET ${W}/alerts/mutes`]: () => ({ body: { mutes } }),
			[`DELETE ${W}/alerts/mute`]: () => {
				mutes = []
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/alerts')
		const off = await screen.findByRole('region', { name: /Rules turned off/ })
		expect(off).toHaveTextContent('shop.example')
		await userEvent.click(within(off).getByRole('button', { name: /^Turn on .* for shop\.example$/ }))
		expect(calls.find((c) => c.method === 'DELETE')?.body).toEqual({ kind: 'site-down', subjectId: 'c1' })
		await waitFor(() =>
			expect(screen.queryByRole('region', { name: /Rules turned off/ })).not.toBeInTheDocument(),
		)
	})

	it('draws nothing it has not built: no Waiting for your OK, no Coming soon', async () => {
		api()
		renderAt('/w1/alerts')
		await problem('Stopped: shop-web')
		expect(screen.queryByText('Coming soon')).not.toBeInTheDocument()
		expect(screen.queryByText('Waiting for your OK')).not.toBeInTheDocument()
	})

	it('the old history address is not a page', async () => {
		api('owner')
		renderAt('/w1/alerts/history')
		expect(await screen.findByText('This page is unavailable')).toBeInTheDocument()
	})
})

describe('The bell', () => {
	it('the bell is a link to Alerts that counts open alerts', async () => {
		api()
		renderAt('/w1/alerts')
		const bell = await screen.findByRole('link', { name: 'Alerts, 2 open' })
		expect(bell).toHaveAttribute('href', '/w1/alerts')
	})
})

describe('The control server line, updates', () => {
	it('an instance admin sees an Update tag in the sidebar when a version is waiting', async () => {
		api('owner', {
			'GET /api/v1/admin/updates': {
				body: {
					running: 'v0.3.0-rc.1',
					channel: 'rc',
					offer: { version: 'v0.3.0-rc.2', date: '2026-11-22', changelog: '' },
					progress: { step: '' },
				},
			},
			'GET /api/v1/control': { body: { name: 'control-01', running: 'v0.3.0-rc.1', newerReady: true } },
		})
		renderAt('/w1/alerts')
		expect(await screen.findByText('Update')).toBeInTheDocument()
		expect(screen.getByRole('link', { name: /control-01/ })).toHaveAttribute('href', '/w1/control')
	})
})

describe('Home', () => {
	it('home lists open alerts first', async () => {
		api('owner', {
			[`GET ${W}/servers`]: { body: { servers: [] } },
			[`GET ${W}/projects`]: {
				body: { projects: [{ id: 'p1', name: 'Shop', createdAt: '', environments: [] }] },
			},
			// An app that has deployed, so Home is the main one, not the first-run guide (#1801).
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							id: 'd0',
							projectId: 'p1',
							environmentId: 'e1',
							serviceIds: [],
							serviceNames: [],
							status: 'succeeded',
							trigger: 'manual',
							createdAt: '2026-11-10T22:00:00Z',
						},
					],
				},
			},
		})
		renderAt('/w1')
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
			// An app that has deployed, so Home is the main one, not the first-run guide (#1801).
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							id: 'd0',
							projectId: 'p1',
							environmentId: 'e1',
							serviceIds: [],
							serviceNames: [],
							status: 'succeeded',
							trigger: 'manual',
							createdAt: '2026-11-10T22:00:00Z',
						},
					],
				},
			},
		})
		renderAt('/w1')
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
			action: { label: 'Change its memory', link: '/w1/apps/p1/settings?part=s1&sec=parts' },
			held: false,
		},
	})
	const one = (a: Alert) => api('owner', { [`GET ${W}/alerts?state=open`]: { body: { alerts: [a] } } })

	it('a problem shows its cause and its fix as a button', async () => {
		one(oom)
		renderAt('/w1/alerts')
		const p = await problem('Stopped: shop-web')
		expect(
			within(p).getByText(/It ran out of memory\. Docker stopped it at its 1 GB limit\./),
		).toBeInTheDocument()
		expect(within(p).getByRole('link', { name: 'Change its memory' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings?part=s1&sec=parts',
		)
	})

	it('a likely cause says it is a match in time', async () => {
		one(
			alert({
				cause: {
					strength: 'likely',
					text: 'Began 2 minutes after Adaeze: Set variable DATABASE_URL for shop-web.',
					short: 'a variables change',
					facts: [],
					action: { label: 'See that change', link: '/w1/apps/p1/variables?part=s1' },
					held: false,
				},
			}),
		)
		renderAt('/w1/alerts')
		const p = await problem('Stopped: shop-web')
		expect(within(p).getByText(/A match in time, not proof\./)).toBeInTheDocument()
	})

	it('with no clear cause, it says what happened and offers Ask why', async () => {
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
								facts: [],
								action: { label: 'See its last log lines', link: '/w1/apps/p1/logs?part=s1' },
								held: false,
							},
						}),
					],
				},
			},
		})
		renderAt('/w1/alerts')
		const p = await problem('Stopped: shop-web')
		expect(within(p).getByText(/shop-web has had no running copy/)).toBeInTheDocument()
		expect(await within(p).findByRole('button', { name: /Ask why/ })).toBeInTheDocument()
	})

	it('a held alert says which alert covers it, and links to it', async () => {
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
				action: { label: "Open edge-01's alert", link: '/w1/alerts?alert=a9' },
				causedBy: 'a9',
				held: true,
			},
		})
		api('owner', { [`GET ${W}/alerts?state=open`]: { body: { alerts: [held, server] } } })
		const router = renderAt('/w1/alerts')
		const p = await problem('Stopped: shop-web')
		expect(within(p).getByText(/Not sent on its own: edge-01's alert covers it/)).toBeInTheDocument()
		fireEvent.click(within(p).getByRole('link', { name: "Open edge-01's alert" }))
		await waitFor(() => expect(router.state.location.search).toEqual({ alert: 'a9' }))
		expect(await problem('Not reporting: edge-01')).toBeInTheDocument()
	})
})

it('a quieted alert with nothing left to do has no empty menu (#2398)', async () => {
	api('developer', {
		[`GET ${W}/alerts?state=open`]: { body: { alerts: [alert({ snoozedTillResolved: true })] } },
	})
	renderAt('/w1/alerts')
	const p = await problem('Stopped: shop-web')
	expect(within(p).queryByRole('button', { name: /^More/ })).not.toBeInTheDocument()
})
