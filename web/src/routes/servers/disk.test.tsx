// What fills a server's disk (#845): the groups in the drawing's order with
// Free, System as what is left of the disk used, Clear only for admins and
// owners, and Clear lists what it removes and asks before it sends the ids.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Role } from '@/api/types'
import { say } from '@/components/toast7'
import { ME, mockApi, renderAt } from '@/test/app'

vi.mock('@/components/toast7', async (orig) => ({
	...(await orig<typeof import('@/components/toast7')>()),
	say: vi.fn(),
}))

afterEach(() => {
	localStorage.clear()
	vi.mocked(say).mockClear()
})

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
const IMG = `sha256:${'a'.repeat(64)}`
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

/** The disk as the page reads it, and as it reads it while a clear goes on: waiting for a new measure. */
const diskRoutes = (reply: () => { status?: number; body: unknown }) => ({
	[`GET ${W}/servers/sv1/disk`]: reply,
	[`GET ${W}/servers/sv1/disk?fresh=1`]: reply,
})

function api(role: Role) {
	const admin = role === 'admin' || role === 'owner'
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, workspaces: [{ ...ME.workspaces[0], role }] } },
		[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
		[`GET ${W}/servers/sv1`]: { body: SERVER },
		[`GET ${W}/servers/sv1/disk`]: {
			body: {
				...DISK,
				canClear: admin,
				...(admin ? { clearable: [{ id: IMG, name: 'ghcr.io/acme/web:v0', bytes: 9.4 * GiB }] } : {}),
			},
		},
		[`POST ${W}/servers/sv1/disk/clear`]: { status: 202, body: { clearing: true } },
	})
}

describe('Disk space', () => {
	// #2193: the largest apps in a line, and every one in a panel, with what takes the room.
	it('says what each app keeps, largest first', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
			[`GET ${W}/servers/sv1`]: { body: SERVER },
			[`GET ${W}/servers/sv1/disk`]: {
				body: {
					...DISK,
					canClear: true,
					clearable: [{ id: IMG, name: 'ghcr.io/acme/web@sha256', bytes: 4 * GiB, unsure: true }],
					apps: [
						{
							name: 'plantnimals',
							slug: 'plantnimals',
							bytes: 27 * GiB,
							items: [{ part: 'web, worker', what: 'wordpress', bytes: 25 * GiB }],
						},
						{
							name: 'Deleted or moved apps',
							gone: true,
							bytes: GiB,
							items: [{ part: '', what: 'ss-vol-x-db', bytes: GiB }],
						},
						// Too small to say "0.0 GB" of (#2491): in the panel alone.
						{
							name: 'Stackstead itself',
							bytes: 1024,
							items: [{ part: '', what: 'stackstead-proxy-data', bytes: 1024 }],
						},
					],
				},
			},
		})
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		expect(
			await within(sec).findByText(/Apps’ data: plantnimals 27 GB, Deleted or moved apps/),
		).toBeInTheDocument()
		// An image nobody has a record of is not in Clear, but is offered with a warning (#2083).
		expect(within(sec).queryByRole('button', { name: /^Clear/ })).not.toBeInTheDocument()
		await userEvent.click(within(sec).getByRole('button', { name: 'See them' }))
		expect(await screen.findByRole('alertdialog')).toHaveTextContent('no record of downloading them')
		await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
		await userEvent.click(within(sec).getByRole('button', { name: 'See each app' }))
		const list = await screen.findByRole('list', { name: 'Apps by size' })
		expect(list).toHaveTextContent('web, worker · wordpress')
		expect(within(sec).queryByText(/Stackstead itself/)).not.toBeInTheDocument()
		const [, gone, own] = within(list)
			.getAllByRole('listitem')
			.filter((li) => li.parentElement === list)
		expect(gone).toHaveTextContent('Remove it from Review')
		expect(own).not.toHaveTextContent('Review')
		expect(within(list).getByRole('link', { name: 'plantnimals' })).toHaveAttribute(
			'href',
			'/w1/apps/plantnimals',
		)
	})

	it('shows every group with its size, with System and what is free; a viewer cannot clear', async () => {
		api('viewer')
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		const legend = await within(sec).findByRole('list')
		const rows = within(legend)
			.getAllByRole('listitem')
			.map((li) => li.textContent)
		expect(rows).toEqual([
			'Apps’ data61 GB',
			'Images kept for rolling back22 GB',
			'Logs6.0 GB',
			'Old images nothing uses9.4 GB',
			'What Dokploy left12 GB',
			'System, and what is not measured20 GB', // an older helper
		])
		// What is free is in the middle of the ring.
		expect(within(sec).getByText('30 GB')).toBeInTheDocument()
		expect(within(sec).getByText('free of 160 GB')).toBeInTheDocument()
		expect(
			within(sec).getByText(/What Dokploy left is not Stackstead’s, so the clean-up leaves it\./),
		).toBeInTheDocument()
		expect(within(sec).queryByRole('button', { name: /Clear/ })).not.toBeInTheDocument()
	})

	// #2521, #2524: the last figures stay while a newer measure runs, and what no file explains is a line.
	it('shows the last measure while it measures again, and what is not accounted for', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
			[`GET ${W}/servers/sv1`]: { body: SERVER },
			[`GET ${W}/servers/sv1/disk`]: {
				body: {
					...DISK,
					at: new Date(Date.now() - 3 * 3_600_000).toISOString(),
					measuring: true,
					system: 8 * GiB,
					canClear: false,
				},
			},
		})
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		expect(await within(sec).findByText('Measured 3 h ago. Measuring again…')).toBeInTheDocument()
		const legend = within(sec).getByRole('list')
		expect(legend).toHaveTextContent('System8.0 GB')
		expect(legend).toHaveTextContent('Not accounted for12 GB')
	})

	it('says the first measure can take some minutes', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
			[`GET ${W}/servers/sv1`]: { body: SERVER },
			[`GET ${W}/servers/sv1/disk`]: { body: { measuring: true, canClear: true } },
		})
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		expect(await within(sec).findByText(/the first time can take some minutes/)).toBeInTheDocument()
	})

	it('says why images with neither a name nor a digest are never cleared', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: { ...ME, workspaces: [{ ...ME.workspaces[0], role: 'admin' }] } },
			[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
			[`GET ${W}/servers/sv1`]: { body: SERVER },
			[`GET ${W}/servers/sv1/disk`]: { body: { ...DISK, nameless: 2 * GiB, canClear: true, clearable: [] } },
		})
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		expect(
			await within(sec).findByText(
				/2\.0 GB of it is images with neither a name nor a digest: nothing says whose they are, so Stackstead never removes them\./,
			),
		).toBeInTheDocument()
	})

	it('an admin sees what Clear removes and agrees first', async () => {
		const calls = api('admin')
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		await userEvent.click(await within(sec).findByRole('button', { name: 'Clear 9.4 GB of unused images' }))
		const dlg = await screen.findByRole('alertdialog')
		expect(within(dlg).getByText('ghcr.io/acme/web:v0')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'POST')).toBe(false)
		await userEvent.click(within(dlg).getByRole('button', { name: 'Clear 9.4 GB' }))
		expect(calls.find((c) => c.method === 'POST' && c.path.endsWith('/disk/clear'))?.body).toEqual({
			images: [IMG],
		})
	})

	it('a clear that keeps an image ends once the disk is measured again, and says why to look at Activity', async () => {
		let cleared = false
		let after = 0 // measures answered since the clear was sent
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: { ...ME, workspaces: [{ ...ME.workspaces[0], role: 'admin' }] } },
			[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
			[`GET ${W}/servers/sv1`]: { body: SERVER },
			...diskRoutes(() => ({
				body: {
					...DISK,
					// The first measure after the clear may come before the
					// helper starts it; the next one is after it, and the helper
					// kept the image.
					at: !cleared
						? '2026-12-01T00:00:00Z'
						: ++after === 1
							? '2026-12-01T00:01:00Z'
							: '2099-01-01T00:00:00Z',
					canClear: true,
					clearable: [{ id: IMG, name: 'ghcr.io/acme/web:v0', bytes: 9.4 * GiB }],
				},
			})),
			[`POST ${W}/servers/sv1/disk/clear`]: () => {
				cleared = true
				return { status: 202, body: { clearing: true } }
			},
		})
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		await userEvent.click(await within(sec).findByRole('button', { name: 'Clear 9.4 GB of unused images' }))
		const dlg = await screen.findByRole('alertdialog')
		await userEvent.click(within(dlg).getByRole('button', { name: 'Clear 9.4 GB' }))
		await waitFor(() => expect(after).toBe(1))
		await new Promise((r) => setTimeout(r, 100))
		expect(say).not.toHaveBeenCalled() // one measure may be from before the clear began
		await waitFor(
			() =>
				expect(say).toHaveBeenCalledWith(
					'Some images were kept on apps-01',
					expect.stringMatching(/Activity says why each was kept/),
					'warn',
				),
			{ timeout: 8000 },
		)
		expect(await within(sec).findByRole('button', { name: 'Clear 9.4 GB of unused images' })).toBeEnabled()
	}, 15_000)

	it('a clear stops waiting when the disk cannot be looked at any more', async () => {
		let cleared = false
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: { ...ME, workspaces: [{ ...ME.workspaces[0], role: 'admin' }] } },
			[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
			[`GET ${W}/servers/sv1`]: { body: SERVER },
			...diskRoutes(() =>
				cleared
					? { status: 503, body: { code: 'unavailable', message: 'apps-01 is not connected.' } }
					: {
							body: {
								...DISK,
								canClear: true,
								clearable: [{ id: IMG, name: 'ghcr.io/acme/web:v0', bytes: 9.4 * GiB }],
							},
						},
			),
			[`POST ${W}/servers/sv1/disk/clear`]: () => {
				cleared = true
				return { status: 202, body: { clearing: true } }
			},
		})
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'Disk space' })
		await userEvent.click(await within(sec).findByRole('button', { name: 'Clear 9.4 GB of unused images' }))
		const dlg = await screen.findByRole('alertdialog')
		await userEvent.click(within(dlg).getByRole('button', { name: 'Clear 9.4 GB' }))
		await waitFor(() =>
			expect(say).toHaveBeenCalledWith(
				'Still clearing on apps-01',
				expect.stringMatching(/Activity says what was removed once it is done/),
				'warn',
			),
		)
		expect(within(sec).queryByRole('button', { name: 'Clearing…' })).not.toBeInTheDocument()
	})
})
