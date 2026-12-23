// A server's Settings on the engine: its build limits beside the defaults for
// its size, which only owners and admins change or reset, and its build cache;
// the owners' switch for terminals on the server; its tabs Overview,
// Terminal (owners only) and Settings.
import { cleanup, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Role } from '@/api/types'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const GiB = 2 ** 30
const W = '/api/v1/workspaces/w1'
const SERVER = {
	id: 'sv1',
	name: 'edge-01',
	hostname: 'edge-01.example',
	os: 'Ubuntu',
	osVersion: '24.04',
	arch: 'amd64',
	agentVersion: '0.4.1',
	cpuCount: 16,
	memTotalBytes: 32 * GiB,
	diskTotalBytes: 320 * GiB,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online.',
	latest: null,
	builds: {
		limits: { cpu: 4, memoryBytes: 12 * GiB, cacheBytes: 32 * GiB, slots: 3 },
		defaults: { cpu: 8, memoryBytes: 12 * GiB, cacheBytes: 32 * GiB, slots: 3 },
		cacheUsedBytes: 9 * GiB,
		running: [],
	},
}

function api(role: Role, server: Record<string, unknown> = SERVER) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, workspaces: [{ ...ME.workspaces[0], role }] } },
		[`GET ${W}/servers`]: { body: { servers: [server] } },
		[`GET ${W}/servers/sv1`]: { body: server },
		[`PUT ${W}/servers/sv1/build-limits`]: { body: { ok: true } },
		[`DELETE ${W}/servers/sv1/build-limits`]: { body: { ok: true } },
		[`DELETE ${W}/servers/sv1/build-cache`]: { status: 202, body: { ok: true } },
		[`PUT ${W}/servers/sv1/terminals`]: { body: { terminalsOn: false } },
		[`PUT ${W}/servers/sv1/control-apps`]: { body: { controlApps: true } },
	})
}

describe("a server's Settings", () => {
	it('builds are lines in Settings, beside their defaults, read-only for a developer', async () => {
		api('developer')
		renderAt('/w1/servers/sv1/settings?sec=builds')
		const panel = await screen.findByRole('region', { name: 'Builds' })
		const cpu = panel.querySelector('#set-bcpu') as HTMLElement
		expect(within(cpu).getByText('4 CPUs')).toBeInTheDocument()
		expect(within(cpu).getByRole('img', { name: 'Changed from the default' })).toBeInTheDocument()
		expect(within(panel).queryByRole('combobox')).not.toBeInTheDocument()
		expect(within(panel).queryByRole('button', { name: 'Clear' })).toBeDisabled()
	})

	it('a line of plain text reads from the left once it wraps under its name on a phone (#1779)', async () => {
		api('developer')
		renderAt('/w1/servers/sv1/settings?sec=security')
		const said = await screen.findByText(/^Set by the helper/)
		expect(said).toHaveClass('text-right', '@max-tool:text-left')
	})

	it('an admin changes a limit, resets it, and clears the cache', async () => {
		const calls = api('admin')
		renderAt('/w1/servers/sv1/settings?sec=builds')
		const panel = await screen.findByRole('region', { name: 'Builds' })
		await userEvent.selectOptions(within(panel).getByRole('combobox', { name: 'CPUs for a build' }), '6')
		expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({
			cpu: 6,
			memoryBytes: 12 * GiB,
			cacheBytes: 32 * GiB,
			slots: 3,
		})
		const cpu = panel.querySelector('#set-bcpu') as HTMLElement
		await userEvent.click(within(cpu).getByRole('button', { name: 'Reset CPUs for a build' }))
		expect(calls.filter((c) => c.method === 'PUT').at(-1)?.body).toMatchObject({ cpu: 8 })
		await userEvent.click(within(panel).getByRole('button', { name: 'Clear' }))
		await userEvent.click(
			within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Clear the cache' }),
		)
		expect(calls.some((c) => c.method === 'DELETE' && c.path.endsWith('/build-cache'))).toBe(true)
	})

	it('a small server is told to turn builds off, and an admin does', async () => {
		const small = {
			...SERVER,
			cpuCount: 1,
			memTotalBytes: GiB,
			builds: { ...SERVER.builds, suggestOff: true, off: false },
		}
		const calls = api('admin', small)
		renderAt('/w1/servers/sv1/settings?sec=builds')
		const panel = await screen.findByRole('region', { name: 'Builds' })
		const line = panel.querySelector('#set-bon') as HTMLElement
		expect(within(line).getByText(/under 2 GB of memory/)).toBeInTheDocument()
		await userEvent.click(within(line).getByRole('switch', { name: 'Builds run here' }))
		expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ off: true })
	})

	it('a small server shows the notice in the open, with one click to turn builds off (#1014)', async () => {
		const small = { ...SERVER, builds: { ...SERVER.builds, suggestOff: true, off: false } }
		const calls = api('admin', small)
		renderAt('/w1/servers/sv1/settings?sec=builds')
		const panel = await screen.findByRole('region', { name: 'Builds' })
		expect(within(panel).getByText('edge-01 has under 2 GB of memory')).toBeInTheDocument()
		await userEvent.click(within(panel).getByRole('button', { name: 'Turn builds off' }))
		expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ off: true })
	})

	it('a server that has not said its size yet still has the switch (#1014)', async () => {
		const { builds: _builds, ...unknown } = SERVER
		api('admin', unknown)
		renderAt('/w1/servers/sv1/settings?sec=builds')
		const panel = await screen.findByRole('region', { name: 'Builds' })
		expect(within(panel).getByRole('switch', { name: 'Builds run here' })).toBeChecked()
	})

	it('a server that does not build says so and hides the limits that no longer apply', async () => {
		api('admin', { ...SERVER, builds: { ...SERVER.builds, off: true } })
		renderAt('/w1/servers/sv1/settings?sec=builds')
		const panel = await screen.findByRole('region', { name: 'Builds' })
		expect(within(panel).getByText('This server does not build')).toBeInTheDocument()
		expect(within(panel).getByRole('switch', { name: 'Builds run here' })).not.toBeChecked()
		expect(panel.querySelector('#set-bcpu')).toBeNull()
	})

	it('a developer sees whether builds are on, without a switch', async () => {
		api('developer')
		renderAt('/w1/servers/sv1/settings?sec=builds')
		const panel = await screen.findByRole('region', { name: 'Builds' })
		const line = panel.querySelector('#set-bon') as HTMLElement
		expect(within(line).queryByRole('switch')).not.toBeInTheDocument()
		expect(within(line).getByText('On')).toBeInTheDocument()
	})

	it('an owner switches terminals off for the server, under the plain tip', async () => {
		const calls = api('owner')
		renderAt('/w1/servers/sv1/settings?sec=security')
		const panel = await screen.findByRole('region', { name: 'Security' })
		const sw = within(panel).getByRole('switch', { name: 'Terminals on this server' })
		expect(sw).toBeChecked()
		const line = panel.querySelector('#set-term') as HTMLElement
		expect(
			within(line).getByText(
				/^Off closes the server's terminal and every app's terminal on it, for everyone, owners too\./,
			),
		).toBeInTheDocument()
		await userEvent.click(sw)
		expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/terminals'))?.body).toEqual({
			on: false,
		})
	})

	it('only owners switch terminals; an admin sees how it is', async () => {
		api('admin')
		renderAt('/w1/servers/sv1/settings?sec=security')
		const panel = await screen.findByRole('region', { name: 'Security' })
		expect(within(panel).queryByRole('switch', { name: 'Terminals on this server' })).not.toBeInTheDocument()
		const line = panel.querySelector('#set-term') as HTMLElement
		expect(within(line).getByText('On')).toBeInTheDocument()
	})

	it("apps on the control server's own machine: an instance admin allows them (#1448)", async () => {
		const calls = api('owner', { ...SERVER, controlMachine: true, controlApps: false })
		renderAt('/w1/servers/sv1/settings?sec=security')
		const panel = await screen.findByRole('region', { name: 'Security' })
		const sw = within(panel).getByRole('switch', { name: 'Apps on this machine' })
		expect(sw).not.toBeChecked()
		await userEvent.click(sw)
		expect(calls.find((c) => c.path.endsWith('/control-apps'))?.body).toEqual({ on: true })
	})

	it('an instance admin who is only a developer here is not offered the switch the action refuses (#1462)', async () => {
		api('developer', { ...SERVER, controlMachine: true, controlApps: false })
		renderAt('/w1/servers/sv1/settings?sec=security')
		const panel = await screen.findByRole('region', { name: 'Security' })
		expect(within(panel).queryByRole('switch', { name: 'Apps on this machine' })).not.toBeInTheDocument()
	})

	it('any other server has no such line', async () => {
		api('owner')
		renderAt('/w1/servers/sv1/settings?sec=security')
		const panel = await screen.findByRole('region', { name: 'Security' })
		expect(within(panel).queryByText('Apps on this machine')).not.toBeInTheDocument()
	})

	it('the tabs are Overview, Logs, Terminal and Settings; Builds is a section of Settings', async () => {
		api('owner')
		renderAt('/w1/servers/sv1')
		const tabs = await screen.findByRole('navigation', { name: 'Server sections' })
		expect(
			within(tabs)
				.getAllByRole('link')
				.map((a) => a.textContent),
		).toEqual(['Overview', 'Logs', 'Terminal', 'Settings'])
		cleanup()
		renderAt('/w1/servers/sv1/settings')
		const groups = await screen.findByRole('list', { name: 'Groups' })
		expect(within(groups).getByRole('link', { name: /^Builds/ })).toBeInTheDocument()
	})

	it('the old Builds address is not a page', async () => {
		api('admin')
		renderAt('/w1/servers/sv1/builds')
		expect(await screen.findByText('Nothing lives at this address')).toBeInTheDocument()
	})
})
