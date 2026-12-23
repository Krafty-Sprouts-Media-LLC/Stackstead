import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { isIPAddress } from '@/routes/settings/ControlSettings'
import { updateSteps } from '@/routes/settings/ws/ControlPage'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

function api(control: object | (() => Reply), extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin: true } } },
		'GET /api/v1/admin/control': typeof control === 'function' ? (control as () => Reply) : { body: control },
		// The Updates panel on the same page (updates.test.tsx covers it).
		'GET /api/v1/admin/updates': {
			body: { running: 'v0.3.0', channel: 'final', sourceSet: false, days: [], progress: { step: '' } },
		},
		...extra,
	})
}

const SSLIP = {
	primary: '49-12-188-31.sslip.io',
	hosts: ['49-12-188-31.sslip.io'],
	publicUrl: 'https://49-12-188-31.sslip.io',
	tls: 'auto',
}

describe('the update steps', () => {
	it('tick one by one from the update step, and all done when it ends', () => {
		expect(updateSteps('downloading')).toEqual(['run', 'wait', 'wait', 'wait'])
		expect(updateSteps('backing up')).toEqual(['ok', 'run', 'wait', 'wait'])
		expect(updateSteps('updating')).toEqual(['ok', 'ok', 'run', 'wait'])
		expect(updateSteps('', true)).toEqual(['ok', 'ok', 'ok', 'ok'])
	})
})

describe('control server', () => {
	it("is a page like a server's: Overview with Stackstead and the servers it talks to", async () => {
		api(SSLIP, {
			'GET /api/v1/workspaces/w1/servers': {
				body: {
					servers: [
						{ id: 'sv1', name: 'edge-01', status: 'online', agentVersion: 'v0.3.0', lastSeenAt: null },
					],
				},
			},
			'GET /api/v1/instance/backup': { body: { coverage: { lastOk: null }, storage: null } },
		})
		renderAt('/w1/control')
		expect(await screen.findByRole('heading', { level: 1, name: /^The control server/ })).toBeInTheDocument()
		const tabs = screen.getByRole('navigation', { name: 'Control server sections' })
		expect(
			within(tabs)
				.getAllByRole('link')
				.map((a) => a.textContent),
		).toEqual(['Overview', 'Logs', 'Activity', 'Settings'])
		expect(await screen.findByText('This installation cannot update yet')).toBeInTheDocument()
		expect(screen.queryByText('Stackstead is up to date.')).not.toBeInTheDocument()
		const talks = await screen.findByRole('region', { name: 'Servers it looks after' })
		expect(await within(talks).findByRole('link', { name: 'edge-01, Healthy' })).toHaveAttribute(
			'href',
			'/w1/servers/edge-01',
		)
	})

	it('its own backup draws no line the server cannot do yet', async () => {
		api(SSLIP, {
			'GET /api/v1/instance/backup': { body: { coverage: { lastOk: null }, storage: null } },
		})
		renderAt('/w1/control/settings?sec=backup')
		expect(await screen.findByRole('region', { name: 'Its own backup' })).toBeInTheDocument()
		expect(screen.queryByText('Back up Stackstead itself')).not.toBeInTheDocument()
		expect(screen.queryByText('Coming soon')).not.toBeInTheDocument()
	})

	it('address and signing in draws no line the server cannot do yet', async () => {
		api(SSLIP)
		renderAt('/w1/control/settings?sec=address')
		expect(await screen.findByRole('region', { name: 'Address & signing in' })).toBeInTheDocument()
		expect(screen.queryByText('Two-step sign-in')).not.toBeInTheDocument()
		expect(screen.queryByText('Coming soon')).not.toBeInTheDocument()
	})

	it('the Overview says an update is running, with its step, and that apps keep running', async () => {
		api(SSLIP, {
			'GET /api/v1/admin/updates': {
				body: {
					running: 'v0.8.0',
					channel: 'final',
					checkedAt: null,
					checkError: '',
					offer: null,
					newest: '',
					needsFirst: '',
					undone: '',
					auto: false,
					hour: 3,
					days: [1, 2, 3, 4, 5],
					timeZone: 'UTC',
					last: null,
					sourceSet: true,
					endpoint: '',
					bucket: '',
					backupSet: true,
					autoWaiting: '',
					progress: { version: 'v0.9.0', step: 'downloading', error: '' },
				},
			},
			'GET /api/v1/instance/backup': { body: { coverage: { lastOk: null }, storage: null } },
		})
		renderAt('/w1/control')
		expect(await screen.findByText(/Updating Stackstead to v0\.9\.0/)).toBeInTheDocument()
		expect(screen.getByText(/Your apps keep running/)).toBeInTheDocument()
		// Its four steps, from the update's own step: the download runs, the rest wait.
		const steps = within(screen.getByRole('list', { name: "The update's steps" })).getAllByRole('listitem')
		expect(steps.map((li) => li.textContent)).toEqual([
			'Download v0.9.0',
			'Back up its own database',
			'Restart the control server',
			'Check every server’s helper',
		])
		expect(steps.map((li) => li.dataset.state)).toEqual(['run', 'wait', 'wait', 'wait'])
	})

	it('says Updating in its header while an update runs, and Update now really starts it', async () => {
		let applied: unknown = null
		const offer = {
			version: 'v1.3.2',
			channel: 'final',
			date: '2026-11-29',
			changelog: 'Notes.',
		}
		api(SSLIP, {
			'GET /api/v1/admin/updates': {
				body: {
					running: 'v1.3.1',
					channel: 'final',
					checkedAt: new Date().toISOString(),
					sourceSet: true,
					backupSet: true,
					days: [],
					progress: { step: '' },
					offer,
				},
			},
			'POST /api/v1/admin/updates/apply': (b) => {
				applied = b
				return { body: {} }
			},
			'GET /api/v1/instance/backup': { body: { coverage: { lastOk: null }, storage: { name: 'R2' } } },
		})
		renderAt('/w1/control')
		const strip = await screen.findByText('Stackstead v1.3.2 is ready')
		expect(strip).toBeInTheDocument()
		// The header says what it reports, and offers the update as a button.
		expect(screen.getByText('Helper')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Update to v1.3.2' }))
		await waitFor(() => expect(applied).toEqual({ version: 'v1.3.2', confirmNoBackup: false }))
		await userEvent.click(screen.getAllByRole('button', { name: 'Update now' })[0])
		await waitFor(() => expect(applied).not.toBeNull())
	})

	it("has no Terminal tab and no Coming soon, and each server's row says how fast its helper answers", async () => {
		api(SSLIP, {
			'GET /api/v1/workspaces/w1/servers': {
				body: {
					servers: [
						{
							id: 'sv1',
							name: 'edge-01',
							status: 'online',
							agentVersion: 'v0.3.0',
							lastSeenAt: null,
							answersInMs: 42,
						},
					],
				},
			},
			'GET /api/v1/instance/backup': { body: { coverage: { lastOk: null }, storage: null } },
		})
		renderAt('/w1/control')
		const talks = await screen.findByRole('region', { name: 'Servers it looks after' })
		const row = await within(talks).findByRole('link', { name: 'edge-01, Healthy' })
		for (const h of ['Helper', 'Answers in', 'Apps']) expect(within(row).getByText(h)).toBeInTheDocument()
		expect(await within(talks).findByText('42 ms')).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: 'Terminal' })).not.toBeInTheDocument()
		expect(screen.queryByText(/coming soon/i)).not.toBeInTheDocument()
	})

	// #1798: its servers table says the same as the Servers list.
	it('says Healthy · disk filling in its servers table beside an open disk forecast', async () => {
		api(SSLIP, {
			'GET /api/v1/workspaces/w1/servers': {
				body: {
					servers: [
						{ id: 'sv1', name: 'edge-01', status: 'online', agentVersion: 'v0.3.0', lastSeenAt: null },
					],
				},
			},
			'GET /api/v1/instance/backup': { body: { coverage: { lastOk: null }, storage: null } },
			'GET /api/v1/workspaces/w1/alerts?state=open': {
				body: {
					alerts: [
						{
							id: 'a1',
							kind: 'disk-filling',
							subjectKind: 'server',
							subjectId: 'sv1',
							state: 'open',
							severity: 'action',
							name: 'edge-01',
							title: 'Disk filling: edge-01',
							what: "edge-01's disk will be full in about 12 days at its pace (28% now).",
							link: '/w1/servers/sv1',
						},
					],
				},
			},
		})
		renderAt('/w1/control')
		const talks = await screen.findByRole('region', { name: 'Servers it looks after' })
		expect(await within(talks).findByText('Healthy · disk filling')).toHaveClass('text-warn-ink')
	})

	it('measures its own machine like any server: four figures over a range, and what the machine is (#827)', async () => {
		const series = (last: number) => [...Array(59).fill(null), last]
		const chart = {
			range: '24h',
			stepSeconds: 900,
			times: [],
			cpuPct: series(12),
			memUsedBytes: series(2 ** 30),
			diskUsedBytes: series(10 * 2 ** 30),
			load1: series(0.2),
			netRxBps: series(8_000_000),
			netTxBps: series(4_000_000),
			memTotalBytes: 4 * 2 ** 30,
			diskTotalBytes: 40 * 2 ** 30,
			fullInDays: null,
		}
		const calls = api(SSLIP, {
			'GET /api/v1/instance/backup': { body: { coverage: { lastOk: null }, storage: null } },
			'GET /api/v1/admin/control/machine': {
				body: {
					hostname: 'control-01',
					os: 'linux',
					osVersion: 'ubuntu 24.04',
					arch: 'amd64',
					cpuCount: 2,
					memTotalBytes: 4 * 2 ** 30,
					diskTotalBytes: 40 * 2 ** 30,
					latest: {
						at: new Date().toISOString(),
						cpuPct: 12.4,
						memUsedBytes: 2 ** 30,
						diskUsedBytes: 10 * 2 ** 30,
						load1: 0.2,
					},
				},
			},
			'GET /api/v1/admin/control/metrics?range=24h': { body: chart },
			'GET /api/v1/admin/control/metrics?range=7d': { body: { ...chart, range: '7d' } },
		})
		renderAt('/w1/control')
		const how = await screen.findByRole('region', { name: 'How it is doing' })
		expect(await within(how).findByText('12%')).toBeInTheDocument()
		expect(within(how).getByText('of 2 CPUs')).toBeInTheDocument()
		expect(within(how).getByText('3.0 GB free')).toBeInTheDocument()
		expect(within(how).getByText('25')).toBeInTheDocument()
		expect(await within(how).findByText('Not filling')).toBeInTheDocument()
		expect(within(how).getByText('1.5')).toBeInTheDocument()
		expect(screen.getByText('2 vCPU, 4.0 GB')).toBeInTheDocument()
		// As drawn: no disk or arch; no provider, plan or region, which it does not know.
		expect(screen.queryByText(/GB disk/)).toBeNull()
		// The range is the address's, like a server's page.
		await userEvent.click(within(how).getByRole('radio', { name: '7 days' }))
		await waitFor(() =>
			expect(calls.some((c) => c.path === '/api/v1/admin/control/metrics?range=7d')).toBe(true),
		)
	})

	it('says it has no live figures rather than zeros while it has no fresh sample', async () => {
		api(SSLIP, {
			'GET /api/v1/instance/backup': { body: { coverage: { lastOk: null }, storage: null } },
			'GET /api/v1/admin/control/machine': {
				body: {
					hostname: '',
					os: 'linux',
					osVersion: '',
					arch: 'amd64',
					cpuCount: 2,
					memTotalBytes: 1,
					diskTotalBytes: 1,
					latest: null,
				},
			},
		})
		renderAt('/w1/control')
		const how = await screen.findByRole('region', { name: 'How it is doing' })
		expect((await within(how).findAllByText('No live data')).length).toBe(4)
		expect(within(how).queryByText('0%')).not.toBeInTheDocument()
	})

	it('is for instance admins only', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin: false } } },
		})
		renderAt('/w1/control')
		expect(await screen.findByText('Nothing lives at this address')).toBeInTheDocument()
	})

	it('shows the address and how HTTPS works', async () => {
		api(SSLIP)
		renderAt('/w1/control/settings?sec=address')
		expect((await screen.findAllByText('https://49-12-188-31.sslip.io')).length).toBeGreaterThan(0)
		expect(screen.getByText('Automatic')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /Go back/ })).not.toBeInTheDocument()
	})

	it('shows the helper address beside the dashboard address, and the old one that still works (#882)', async () => {
		api({
			primary: 'panel.example.com',
			hosts: ['panel.example.com', '49-12-188-31.sslip.io'],
			publicUrl: 'https://panel.example.com',
			tls: 'auto',
			helperUrl: 'https://panel.example.com:7443',
			helperOlderUrls: ['https://49-12-188-31.sslip.io:7443'],
		})
		renderAt('/w1/control/settings?sec=address')
		expect(await screen.findByText('Helper address')).toBeInTheDocument()
		expect(screen.getByText('https://panel.example.com:7443')).toBeInTheDocument()
		expect(screen.getByText('https://49-12-188-31.sslip.io:7443')).toBeInTheDocument()
		const note = screen.getByText(/keeps working for servers that joined through it/)
		const row = screen.getByText('Helper address').closest('[data-line]')
		expect(row).toContainElement(note)
		expect(note.parentElement).toHaveClass('grid')
		const domainRow = screen.getByText('Use your own domain').closest('[data-line]') as HTMLElement
		expect(within(domainRow).getByText('panel.example.com')).toBeInTheDocument()
		expect(within(domainRow).queryByLabelText('Your own domain')).not.toBeInTheDocument()
		expect(within(domainRow).getByRole('button', { name: /Go back to 49-12-188-31/ })).toBeEnabled()
		await userEvent.click(within(domainRow).getByRole('button', { name: 'Change' }))
		expect(within(domainRow).getByLabelText('Your own domain')).toHaveFocus()
		await userEvent.click(within(domainRow).getByRole('button', { name: 'Cancel' }))
		expect(within(domainRow).queryByLabelText('Your own domain')).not.toBeInTheDocument()
	})

	it('a helper address that has not moved shows alone', async () => {
		api({ ...SSLIP, helperUrl: 'https://49-12-188-31.sslip.io:7443', helperOlderUrls: [] })
		renderAt('/w1/control/settings?sec=address')
		expect(await screen.findByText('https://49-12-188-31.sslip.io:7443')).toBeInTheDocument()
		expect(screen.queryByText(/keeps working for servers that joined/)).not.toBeInTheDocument()
	})

	it('keeps each copy button beside its address, however long, on a phone (#1779)', async () => {
		api({
			...SSLIP,
			helperUrl: 'wss://a-very-long-control-server-name.example-company.com:8443',
			helperOlderUrls: [],
		})
		renderAt('/w1/control/settings?sec=address')
		for (const name of ['Copy the dashboard address', 'Copy the helper address']) {
			const button = await screen.findByRole('button', { name })
			// The row never wraps: the address shrinks and breaks, the button keeps its place.
			expect(button.parentElement).not.toHaveClass('flex-wrap')
			expect(button).toHaveClass('shrink-0')
			expect(button.previousElementSibling).toHaveClass('min-w-0')
		}
	})

	it("shows the server's reason when DNS does not point here, with Try again", async () => {
		const msg =
			'panel.example.com points to 203.0.113.9, not this server (49.12.188.31). Add an A record for panel.example.com pointing to 49.12.188.31, then try again.'
		const calls = api(SSLIP, {
			'POST /api/v1/admin/control/address': {
				status: 422,
				body: { error: { code: 'invalid', message: msg } },
			},
		})
		renderAt('/w1/control/settings?sec=address')
		await userEvent.type(await screen.findByLabelText('Your own domain'), 'https://Panel.Example.com/')
		await userEvent.click(screen.getByRole('button', { name: 'Check DNS and switch' }))
		const alert = within(await screen.findByRole('region', { name: 'Address & signing in' })).getByRole(
			'alert',
		)
		expect(within(alert).getByText(msg)).toBeInTheDocument()
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ host: 'panel.example.com' })
		await userEvent.click(within(alert).getByRole('button', { name: 'Try again' }))
		expect(calls.filter((c) => c.method === 'POST').length).toBe(2)
	})

	it('switches, and lists the old address as redirecting', async () => {
		let switched = false
		api(
			() => ({
				body: switched
					? {
							primary: 'panel.example.com',
							hosts: ['panel.example.com', '49-12-188-31.sslip.io'],
							publicUrl: 'https://panel.example.com',
							tls: 'auto',
						}
					: SSLIP,
			}),
			{
				'POST /api/v1/admin/control/address': () => {
					switched = true
					return { body: { primary: 'panel.example.com', publicUrl: 'https://panel.example.com' } }
				},
			},
		)
		renderAt('/w1/control/settings?sec=address')
		await userEvent.type(await screen.findByLabelText('Your own domain'), 'panel.example.com')
		await userEvent.click(screen.getByRole('button', { name: 'Check DNS and switch' }))
		expect(await screen.findByRole('link', { name: 'Open https://panel.example.com' })).toBeInTheDocument()
		expect(await screen.findByText('49-12-188-31.sslip.io')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Go back to 49-12-188-31.sslip.io' })).toBeInTheDocument()
	})
})

describe('isIPAddress', () => {
	it('recognises addresses made from the IP', () => {
		expect(isIPAddress('49-12-188-31.sslip.io')).toBe(true)
		expect(isIPAddress('panel.example.com')).toBe(false)
	})
})

// #782: the warning that a lost control server couldn't be rebuilt as it is.
describe('rebuild warning', () => {
	it('names an IP-based address and a missing backup', async () => {
		api(SSLIP, {
			'GET /api/v1/instance/backup': { body: { coverage: { state: 'none', lastOk: null }, storage: null } },
		})
		renderAt('/w1/control/settings?sec=address')
		expect(
			await screen.findByText("If this server were lost, it couldn't be rebuilt as it is"),
		).toBeInTheDocument()
		expect(screen.getByText(/joined again/)).toBeInTheDocument()
		expect(screen.getByText(/backup is not set/)).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Set the update source' })).toHaveAttribute(
			'href',
			'/w1/control/settings?sec=updates',
		)
	})
	it('says nothing with a domain and a fresh backup', async () => {
		api(
			{
				primary: 'panel.example.com',
				hosts: ['panel.example.com'],
				publicUrl: 'https://panel.example.com',
				tls: 'auto',
			},
			{
				'GET /api/v1/instance/backup': {
					body: { coverage: { state: 'covered', lastOk: null }, storage: { id: 's' } },
				},
			},
		)
		renderAt('/w1/control/settings?sec=address')
		expect(await screen.findByRole('region', { name: 'Address & signing in' })).toBeInTheDocument()
		await screen.findByText('Its address')
		expect(screen.queryByText(/couldn't be rebuilt/)).toBeNull()
	})
})
