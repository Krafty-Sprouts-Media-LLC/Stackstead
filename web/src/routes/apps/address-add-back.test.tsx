// #1249 item 1: a DNS record the owner removed at Cloudflare is not made
// again; the address says so and offers one action, Add it back, to admins.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { AppMap } from '@/api/app-map'
import type { Project } from '@/api/apps'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const REMOVED = 'You removed this record at Cloudflare, so Stackstead stopped managing it.'

const shop: Project = {
	id: 'p1',
	name: 'Shop',
	slug: 'shop',
	description: '',
	createdAt: '2026-11-01T10:00:00Z',
	environments: [
		{
			id: 'e1',
			name: 'production',
			serverId: 's1',
			serverName: 'main-01',
			services: [
				{ id: 'v1', name: 'web', kind: 'app', status: 'running', image: 'web', tag: '1', groupId: null },
			],
		},
	],
}

const map: AppMap = {
	environment: { id: 'e1', name: 'production', serverId: 's1', serverName: 'main-01' },
	environments: [{ id: 'e1', name: 'production' }],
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
			domains: ['shop.example.com'],
			memBytes: 0,
			limitBytes: 0,
			cpuPct: 0,
			reaches: [],
		},
	],
}

const addresses = (removed: boolean) => ({
	appHasPassword: false,
	addresses: [
		{
			host: 'web.203-0-113-7.sslip.io',
			kind: 'temporary',
			role: 'serves',
			note: 'for testing',
		},
		{
			id: 'd1',
			host: 'shop.example.com',
			kind: 'own',
			role: 'main',
			forceHttps: true,
			wwwRedirect: false,
			dns: { state: 'not-found', records: [], fix: 'Add an A record pointing to 203.0.113.7.' },
			...(removed ? { note: REMOVED, addBack: 'shop.example.com' } : {}),
		},
	],
})

function api(role: string, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/projects`]: { body: { projects: [shop] } },
		[`GET ${W}/servers`]: {
			body: { servers: [{ id: 's1', name: 'main-01', status: 'online', publicIp: '203.0.113.7' }] },
		},
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
		[`GET ${W}/services/v1/addresses`]: { body: addresses(true) },
		...extra,
	})
}

describe('an address whose DNS record was removed at Cloudflare', () => {
	it('says so and adds it back with one action', async () => {
		let added: unknown
		const calls = api('owner', {
			[`POST ${W}/dns-records/add-back`]: (b) => {
				added = b
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/apps/p1/domains')
		const row = (await screen.findByText(REMOVED, { exact: false })).closest(
			'[data-match="dm7-row"]',
		) as HTMLElement
		expect(row).toHaveAttribute('data-host', 'shop.example.com')
		await userEvent.click(within(row).getByRole('button', { name: 'Add it back' }))
		await waitFor(() => expect(added).toEqual({ host: 'shop.example.com' }))
		expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/dns-records/add-back`)).toBe(true)
	})

	it('offers nothing to a developer, and nothing on a record still managed', async () => {
		api('developer')
		renderAt('/w1/apps/p1/domains')
		await screen.findByText(REMOVED, { exact: false })
		expect(screen.queryByRole('button', { name: 'Add it back' })).toBeNull()
		expect(screen.getByText(/Ask an admin to add it back\./)).toBeInTheDocument()
	})

	it('offers nothing on a record Stackstead still manages', async () => {
		api('owner', { [`GET ${W}/services/v1/addresses`]: { body: addresses(false) } })
		renderAt('/w1/apps/p1/domains')
		await screen.findAllByText('shop.example.com')
		expect(screen.queryByRole('button', { name: 'Add it back' })).toBeNull()
	})
})
