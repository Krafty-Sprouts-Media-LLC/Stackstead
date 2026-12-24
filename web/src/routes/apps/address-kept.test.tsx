// #1351: a part's old address, from before its bare address followed the
// production mark, is kept answering; it says so, and the owner removes it.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { AppMap } from '@/api/app-map'
import type { Project } from '@/api/apps'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const blog: Project = {
	id: 'p1',
	name: 'Blog',
	slug: 'blog',
	description: '',
	createdAt: '2026-11-01T10:00:00Z',
	environments: [
		{
			id: 'e1',
			name: 'live',
			production: true,
			serverId: 's1',
			serverName: 'main-01',
			services: [
				{ id: 'v1', name: 'web', kind: 'app', status: 'running', image: 'web', tag: '1', groupId: null },
			],
		},
	],
}

const map: AppMap = {
	environment: { id: 'e1', name: 'live', serverId: 's1', serverName: 'main-01' },
	environments: [{ id: 'e1', name: 'live' }],
	parts: [
		{
			id: 'v1',
			name: 'web',
			kind: 'app',
			role: 'web',
			replicas: 1,
			status: 'running',
			port: 3000,
			public: true,
			domains: [],
			memBytes: 0,
			limitBytes: 0,
			cpuPct: 0,
			reaches: [],
		},
	],
}

function api(role: string, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/projects`]: { body: { projects: [blog] } },
		[`GET ${W}/servers`]: {
			body: { servers: [{ id: 's1', name: 'main-01', status: 'online', publicIp: '203.0.113.7' }] },
		},
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
		[`GET ${W}/services/v1/addresses`]: {
			body: {
				appHasPassword: false,
				addresses: [
					{ host: 'web.203-0-113-7.sslip.io', kind: 'temporary', role: 'main', note: 'for testing' },
					{ host: 'web-live.203-0-113-7.sslip.io', kind: 'kept', role: 'serves', removable: true },
				],
			},
		},
		...extra,
	})
}

describe('a kept address', () => {
	it('says it is kept, and the owner removes it', async () => {
		let removed: unknown
		api('owner', {
			[`POST ${W}/services/v1/kept-addresses/remove`]: (b) => {
				removed = b
				return { body: { host: 'web-live.203-0-113-7.sslip.io' } }
			},
		})
		renderAt('/w1/apps/p1/domains')
		const row = (await screen.findByText(/^Kept address/)).closest('[data-match="dm7-row"]') as HTMLElement
		expect(row).toHaveAttribute('data-host', 'web-live.203-0-113-7.sslip.io')
		expect(within(row).queryByRole('button', { name: 'Make main' })).toBeNull()
		await userEvent.click(within(row).getByRole('button', { name: 'Remove' }))
		const dialog = await screen.findByRole('alertdialog')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Remove' }))
		await waitFor(() => expect(removed).toEqual({ host: 'web-live.203-0-113-7.sslip.io' }))
	})

	it.each(['admin', 'developer'])('as %s, it shows and cannot be removed', async (role) => {
		api(role)
		renderAt('/w1/apps/p1/domains')
		const row = (await screen.findByText(/^Kept address/)).closest('[data-match="dm7-row"]') as HTMLElement
		expect(within(row).queryByRole('button', { name: 'Remove' })).toBeNull()
		expect(within(row).queryByRole('button', { name: /more|actions/i })).toBeNull()
	})
})
