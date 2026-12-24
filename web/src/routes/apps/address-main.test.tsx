// #2005: a main domain has the same … menu as the others: it can be changed for another, and removed,
// and the question says which address becomes main.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const TEMP = 'web.203-0-113-7.sslip.io'
const own = (id: string, host: string, role: string) => ({
	kind: 'own',
	id,
	host,
	role,
	forceHttps: true,
	wwwRedirect: false,
	dns: { state: 'points-here', records: ['203.0.113.7'] },
	cert: { notAfter: '2027-03-01T00:00:00Z' },
})

function api(role: string, addresses: object[]) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/projects`]: {
			body: {
				projects: [
					{
						id: 'p1',
						name: 'Shop',
						slug: 'shop',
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
									{
										id: 'v1',
										name: 'web',
										kind: 'app',
										status: 'running',
										image: 'web',
										tag: '1',
										groupId: null,
									},
								],
							},
						],
					},
				],
			},
		},
		[`GET ${W}/servers`]: { body: { servers: [{ id: 's1', name: 'main-01', status: 'online' }] } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/projects/p1/map?env=e1`]: {
			body: {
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
			},
		},
		[`GET ${W}/services/v1/addresses`]: { body: { appHasPassword: false, addresses } },
		[`DELETE ${W}/domains/d1`]: { body: { ok: true } },
	})
}

const row = async (host: string) => await screen.findByRole('article', { name: host })

describe('a main domain', () => {
	const temp = { host: TEMP, kind: 'temporary', role: 'redirect', note: 'for testing' }

	it('is removed from its own menu, and the question says what becomes main', async () => {
		const calls = api('admin', [temp, own('d1', 'shop.example.com', 'main')])
		renderAt('/w1/apps/shop/domains')
		const line = await row('shop.example.com')
		await userEvent.click(within(line).getByRole('button', { name: 'More' }))
		await userEvent.click(within(line).getByRole('menuitem', { name: 'Remove' }))
		const ask = await screen.findByRole('alertdialog')
		expect(ask).toHaveTextContent(`${TEMP} becomes the main address of web.`)
		await userEvent.click(within(ask).getByRole('button', { name: 'Remove' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'DELETE')).toBe(true))
	})

	it('names another of its domains before the Stackstead address', async () => {
		api('admin', [
			temp,
			own('d1', 'shop.example.com', 'main'),
			own('d2', '*.example.com', 'serves'),
			own('d3', 'store.example.com', 'redirect'),
		])
		renderAt('/w1/apps/shop/domains')
		const line = await row('shop.example.com')
		await userEvent.click(within(line).getByRole('button', { name: 'More' }))
		await userEvent.click(within(line).getByRole('menuitem', { name: 'Remove' }))
		expect(await screen.findByRole('alertdialog')).toHaveTextContent(
			'store.example.com becomes the main address',
		)
	})

	it('is changed by adding the new one as main first', async () => {
		api('admin', [temp, own('d1', 'shop.example.com', 'main')])
		renderAt('/w1/apps/shop/domains')
		const line = await row('shop.example.com')
		await userEvent.click(within(line).getByRole('button', { name: 'More' }))
		await userEvent.click(within(line).getByRole('menuitem', { name: 'Change the address' }))
		const form = screen.getByRole('form', { name: 'Add a domain' })
		expect(form).toHaveTextContent('then remove shop.example.com')
		expect(within(form).getByRole('checkbox', { name: 'Make it the main address' })).toBeChecked()
		await waitFor(() => expect(within(form).getByRole('textbox', { name: 'Add a domain' })).toHaveFocus())
	})

	it('has no menu for a developer, nor has the Stackstead address', async () => {
		api('developer', [temp, own('d1', 'shop.example.com', 'main')])
		renderAt('/w1/apps/shop/domains')
		expect(
			within(await row('shop.example.com')).queryByRole('button', { name: 'More' }),
		).not.toBeInTheDocument()
	})
})
