// Volumes nothing uses (#227): their own group out of "Other", the line
// under the bar, the Review panel (largest first, Keep, ticks, Kept and the
// held-back group without Remove), the confirm that names each volume, its
// app and size, and the Swarm notice in place of the list.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

vi.mock('@/components/toast7', async (orig) => ({
	...(await orig<typeof import('@/components/toast7')>()),
	say: vi.fn(),
}))

const GiB = 2 ** 30
const W = '/api/v1/workspaces/w1'
const SERVER = {
	id: 'sv1',
	name: 'apps-01',
	hostname: 'apps-01.example',
	os: 'Ubuntu',
	osVersion: '24.04',
	arch: 'amd64',
	agentVersion: '1.6.1',
	cpuCount: 4,
	memTotalBytes: 8 * GiB,
	diskTotalBytes: 160 * GiB,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online.',
	latest: {
		at: new Date().toISOString(),
		cpuPct: 10,
		memUsedBytes: 2 * GiB,
		diskUsedBytes: 130 * GiB,
		load1: 0.2,
	},
}
const DISK = {
	at: new Date().toISOString(),
	appsData: 61 * GiB,
	kept: 22 * GiB,
	logs: 6 * GiB,
	unused: 9.4 * GiB,
	other: 11.6 * GiB,
	otherName: 'Dokploy',
	buildCache: 0,
	backups: 0,
}

const A = 'a'.repeat(64)
const B = 'b'.repeat(64)
const VOLS = {
	at: '2026-12-05T08:00:00Z',
	unused: [
		{
			name: A,
			size: 1.8 * GiB,
			guess: 'PostgreSQL data',
			createdAt: '2026-10-01T00:00:00Z',
			changed: '2026-10-03T00:00:00Z',
			removable: true,
		},
		{
			name: 'shop_db-data',
			size: 2.3 * GiB,
			guess: 'MySQL data',
			createdAt: '2026-09-01T00:00:00Z',
			labels: { 'com.docker.compose.project': 'shop' },
			app: 'shop',
			stopped: true,
			removable: true,
		},
		{ name: 'cache', size: -1, guess: 'Unknown', createdAt: '2026-09-01T00:00:00Z', removable: false },
	],
	held: [
		{
			name: B,
			size: GiB,
			guess: 'Files',
			createdAt: '2026-11-01T00:00:00Z',
			held: 'may be shop-db’s data, stopped since 2 Oct',
			removable: false,
		},
		{
			name: 'ss-vol-blog-files',
			size: 24 * GiB,
			guess: 'Files',
			createdAt: '2026-11-01T00:00:00Z',
			left: 'left by Blog, deleted 24 Dec',
			held: 'the container silly_name still uses it',
			removable: false,
		},
	],
	kept: [],
}

function api(vols: unknown) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, workspaces: [{ ...ME.workspaces[0], role: 'admin' }] } },
		[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
		[`GET ${W}/servers/sv1`]: { body: SERVER },
		[`GET ${W}/servers/sv1/disk`]: { body: { ...DISK, canClear: true, clearable: [] } },
		[`GET ${W}/servers/sv1/volumes`]: { body: vols },
		[`POST ${W}/servers/sv1/volumes/keep`]: { body: { kept: true } },
		[`POST ${W}/servers/sv1/volumes/remove`]: { status: 202, body: { removing: true } },
	})
}

describe('Volumes nothing uses', () => {
	it('takes them out of Other and offers Review', async () => {
		api(VOLS)
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		expect(await within(sec).findByText(/3 volumes nothing uses, 4\.1 GB\./)).toBeInTheDocument()
		const rows = within(within(sec).getByRole('list'))
			.getAllByRole('listitem')
			.map((li) => li.textContent)
		expect(rows).toContain('Volumes nothing uses4.1 GB')
		expect(rows).toContain('What Dokploy left7.5 GB')
	})

	it('removes only ticked volumes, after a confirm naming each, its app and size', async () => {
		const calls = api(VOLS)
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		await userEvent.click(await within(sec).findByRole('button', { name: 'Review' }))
		const panel = await screen.findByRole('dialog')
		const names = within(panel)
			.getAllByRole('listitem')
			.map((li) => li.textContent ?? '')
		expect(names[0]).toMatch(/^aaaaaaaaaaaa…/)
		expect(within(panel).getByRole('checkbox', { name: 'Remove cache' })).toHaveAttribute(
			'aria-disabled',
			'true',
		)
		expect(within(panel).getByRole('button', { name: 'Remove' })).toBeDisabled()
		await userEvent.click(within(panel).getByRole('checkbox', { name: 'Remove shop_db-data' }))
		await userEvent.click(within(panel).getByRole('button', { name: 'Remove 1 volume, 2.3 GB' }))
		const dlg = await screen.findByRole('alertdialog')
		expect(
			within(dlg).getByText(
				'shop_db-data (Compose project shop, MySQL data, 2.3 GB): the app shop is stopped, and its data goes with this volume',
			),
		).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'POST')).toBe(false)
		await userEvent.click(within(dlg).getByRole('button', { name: 'Remove 1 volume, 2.3 GB' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/volumes/remove'))?.body).toEqual({
				volumes: [{ name: 'shop_db-data', size: 2.3 * GiB }],
			}),
		)
	})

	it('keeps a volume, and shows the held-back ones without Remove', async () => {
		const calls = api(VOLS)
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		await userEvent.click(await within(sec).findByRole('button', { name: 'Review' }))
		const panel = await screen.findByRole('dialog')
		await userEvent.click(within(panel).getAllByRole('button', { name: 'Keep' })[0])
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/volumes/keep'))?.body).toEqual({ name: A, keep: true }),
		)
		await userEvent.click(within(panel).getByRole('radio', { name: /Held back/ }))
		// What an app left is held back with the reason, never in silence (#2491).
		expect(
			within(panel).getByText('left by Blog, deleted 24 Dec; the container silly_name still uses it'),
		).toBeInTheDocument()
		expect(within(panel).getByText('may be shop-db’s data, stopped since 2 Oct')).toBeInTheDocument()
		expect(within(panel).queryByRole('checkbox')).not.toBeInTheDocument()
		expect(within(panel).queryByRole('button', { name: 'Keep' })).not.toBeInTheDocument()
	})

	it('says why nothing is offered on a Swarm worker', async () => {
		api({
			at: '2026-12-05T08:00:00Z',
			unused: [],
			held: [],
			kept: [],
			blocked:
				'apps-01 is a Swarm worker, so Stackstead cannot see which volumes its services use. Nothing is offered for removal here.',
			nothingMounts: 3 * GiB,
		})
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		expect(await within(sec).findByText(/apps-01 is a Swarm worker/)).toBeInTheDocument()
		expect(within(sec).queryByRole('button', { name: 'Review' })).not.toBeInTheDocument()
		await waitFor(() =>
			expect(
				within(within(sec).getByRole('list'))
					.getAllByRole('listitem')
					.map((li) => li.textContent),
			).toContain('Volumes nothing mounts3.0 GB'),
		)
	})
})
