// What fills a server's disk (#845): the groups in the drawing's order with
// Free, System as what is left of the disk used, Clear only for admins and
// owners, and Clear lists what it removes and asks before it sends the ids.
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Role } from '@/api/types'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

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

describe('What fills the disk', () => {
	it('shows every group with its size, System and Free; a viewer cannot clear', async () => {
		api('viewer')
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'What fills the disk' })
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
			'System20 GB',
			'Free30 GB',
		])
		expect(within(sec).getByText(/What Dokploy left is not Stackstead’s to delete/)).toBeInTheDocument()
		expect(within(sec).queryByRole('button', { name: /Clear/ })).not.toBeInTheDocument()
	})

	it('an admin sees what Clear removes and agrees first', async () => {
		const calls = api('admin')
		renderAt('/w1/servers/sv1')
		const sec = await screen.findByRole('region', { name: 'What fills the disk' })
		await userEvent.click(await within(sec).findByRole('button', { name: 'Clear 9.4 GB' }))
		const dlg = await screen.findByRole('alertdialog')
		expect(within(dlg).getByText('ghcr.io/acme/web:v0')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'POST')).toBe(false)
		await userEvent.click(within(dlg).getByRole('button', { name: 'Clear 9.4 GB' }))
		expect(calls.find((c) => c.method === 'POST' && c.path.endsWith('/disk/clear'))?.body).toEqual({
			images: [IMG],
		})
	})
})
