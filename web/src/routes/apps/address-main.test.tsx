// #2005: a main domain has the same … menu as the others: it can be changed for another, and removed,
// and the question says which address becomes main.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { isSiteName, twinNote } from '@/routes/apps/AppDomains'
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
		[`PUT ${W}/domains/d1/www`]: { body: { on: true } },
		[`POST ${W}/services/v1/domains`]: { status: 201, body: { id: 'd9', host: 'example.com' } },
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

// #2267: the other www name of a site.
describe('the www name', () => {
	const twin = (on: boolean, here: boolean) => ({ host: 'www.example.com', on, here, proxied: false })

	it('that leads nowhere is said, and sent here with one press', async () => {
		const calls = api('admin', [{ ...own('d1', 'example.com', 'main'), twin: twin(false, true) }])
		renderAt('/w1/apps/shop/domains')
		const line = await row('example.com')
		expect(
			within(line).getByText(/www\.example\.com points here too, but leads nowhere\./),
		).toBeInTheDocument()
		await userEvent.click(within(line).getByRole('button', { name: 'Send it here' }))
		await waitFor(() => expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ on: true }))
	})

	it('is a switch in the menu of a domain that is there', async () => {
		const calls = api('admin', [
			{ ...own('d1', 'example.com', 'main'), wwwRedirect: true, twin: twin(true, true) },
		])
		renderAt('/w1/apps/shop/domains')
		const line = await row('example.com')
		expect(within(line).getByText(/www\.example\.com sends here/)).toBeInTheDocument()
		await userEvent.click(within(line).getByRole('button', { name: 'More' }))
		const item = within(line).getByRole('menuitemcheckbox', { name: 'Send www.example.com here too' })
		expect(item).toHaveAttribute('aria-checked', 'true')
		await userEvent.click(item)
		await waitFor(() => expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ on: false }))
	})

	it('a developer reads it and cannot change it', async () => {
		api('developer', [{ ...own('d1', 'example.com', 'main'), twin: twin(false, true) }])
		renderAt('/w1/apps/shop/domains')
		const line = await row('example.com')
		expect(within(line).getByText(/leads nowhere/)).toBeInTheDocument()
		expect(within(line).queryByRole('button', { name: 'Send it here' })).toBeNull()
	})

	it.each([
		['comes with a new site', false],
		['can be left out of a new site', true],
	])('%s', async (_, leave) => {
		const calls = api('admin', [{ host: TEMP, kind: 'temporary', role: 'main', note: 'for testing' }])
		renderAt('/w1/apps/shop/domains')
		await userEvent.type(await screen.findByPlaceholderText(/Add a domain/), 'example.com')
		expect(screen.getByText(/www\.example\.com will send visitors here too/)).toBeInTheDocument()
		if (leave) await userEvent.click(screen.getByRole('button', { name: 'Leave it out' }))
		await userEvent.click(screen.getByRole('button', { name: 'Add' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
		const sent = calls.find((c) => c.method === 'POST')?.body as { wwwRedirect?: boolean }
		expect(sent.wwwRedirect).toBe(leave ? undefined : true)
	})

	it('is for a site, not a part of one', () => {
		expect(['example.com', 'www.example.com', 'example.com.ng'].every(isSiteName)).toBe(true)
		expect(['app.example.com', 'example', 'www.app.example.com'].some(isSiteName)).toBe(false)
		expect(twinNote(twin(true, false))).toMatch(/does not point to this server yet/)
		expect(twinNote({ ...twin(true, false), proxied: true })).toBe('')
		expect(twinNote(twin(false, false))).toBe('')
	})
})
