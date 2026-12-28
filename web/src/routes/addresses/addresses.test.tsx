// Tests for Addresses (in place of Uptime): every address under its app with
// its state and 90 daily bars, Needs you, an address opened in place with its
// incidents and what the check asks (admins change it), and check-ins: made by
// admins, their URL shown once with a copy button and a curl example, and
// missed ones shown as missed.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Checkin, UptimeCheck } from '@/api/uptime'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const days = Array.from({ length: 90 }, (_, i) => ({
	day: new Date(Date.now() - (90 - i) * 86_400_000).toISOString().slice(0, 10),
	upShare: i === 40 ? 0.9 : 1,
	slowestMs: 400,
}))

const check = (over: Partial<UptimeCheck> = {}): UptimeCheck => ({
	id: 'c1',
	address: 'shop.example.com',
	path: '/',
	word: '',
	serviceId: 's1',
	serviceName: 'shop-web',
	certExpiresAt: null,
	state: 'up',
	lastAt: new Date().toISOString(),
	lastStatus: 200,
	lastMs: 180,
	lastError: null,
	days,
	...over,
})

const checkin = (over: Partial<Checkin> = {}): Checkin => ({
	id: 'k1',
	serviceId: null,
	name: 'nightly import',
	everyMinutes: 0,
	dailyAt: '02:00',
	timeZone: 'Europe/London',
	graceMinutes: 0,
	graceUsedMinutes: 144,
	lastOkAt: null,
	lastFailAt: null,
	state: 'missed',
	...over,
})

function api(role = 'owner', extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		[`GET ${W}/uptime`]: {
			body: { checks: [check(), check({ id: 'c2', address: 'api.example.com', state: 'down' })] },
		},
		[`GET ${W}/checkins`]: { body: { checkins: [checkin()] } },
		[`GET ${W}/projects`]: {
			body: {
				projects: [
					{
						id: 'p1',
						name: 'Shop',
						createdAt: '',
						environments: [
							{
								id: 'e1',
								name: 'production',
								serverId: 'sv1',
								serverName: 'edge-01',
								services: [
									{
										id: 's1',
										name: 'shop-web',
										kind: 'app',
										status: 'running',
										image: 'x',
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
		[`GET ${W}/uptime/c1`]: {
			body: {
				...check(),
				results: [{ at: new Date().toISOString(), up: true, status: 200, ms: 180, error: '' }],
				incidents: [
					{ startedAt: '2026-11-17T10:00:00Z', endedAt: '2026-11-17T10:12:00Z', cause: 'it answered 502' },
				],
			},
		},
		...extra,
	})
}

describe('Addresses', () => {
	it('lists each address with its app, its state and 90 bars, those that need you first', async () => {
		api()
		renderAt('/w1/addresses')
		expect(await screen.findByRole('heading', { level: 1, name: 'Addresses' })).toBeInTheDocument()
		const list = await screen.findByRole('region', { name: 'The addresses' })
		const row = await within(list).findByRole('article', { name: 'shop.example.com' })
		expect(
			within(row)
				.getByRole('img', { name: /^90 days,/ })
				.querySelectorAll('[title]'),
		).toHaveLength(90)
		expect(within(row).getByText('Answering')).toBeInTheDocument()
		await waitFor(() => expect(row).toHaveTextContent('Shop · Your domain'))
		expect(within(list).getByRole('article', { name: 'api.example.com' })).toHaveTextContent('Not answering')
		expect(
			within(list)
				.getAllByRole('article')
				.map((a) => a.getAttribute('aria-label')),
		).toEqual(['api.example.com', 'shop.example.com'])
		expect(within(list).getByText(/^1 of 2 answering · /)).toBeInTheDocument()
	})

	it('Needs attention shows only what needs you', async () => {
		api()
		const router = renderAt('/w1/addresses')
		await userEvent.click(await screen.findByRole('radio', { name: 'Needs attention · 1' }))
		await waitFor(() => expect(router.state.location.search).toEqual({ needs: '1' }))
		expect(screen.queryByRole('button', { name: /shop\.example\.com/ })).not.toBeInTheDocument()
		expect(screen.getByRole('button', { name: /api\.example\.com/ })).toBeInTheDocument()
	})

	it('finds an address by its name or its app', async () => {
		api()
		renderAt('/w1/addresses')
		const find = await screen.findByRole('searchbox', { name: 'Find an address or app' })
		await userEvent.type(find, 'api.')
		expect(screen.queryByRole('article', { name: 'shop.example.com' })).not.toBeInTheDocument()
		await userEvent.clear(find)
		await userEvent.type(find, 'zzz')
		expect(screen.getByText(/^No matches\./)).toBeInTheDocument()
	})

	it('an address opens in place, with when it was not simply up', async () => {
		api()
		const router = renderAt('/w1/addresses')
		await userEvent.click(await screen.findByRole('button', { name: /shop\.example\.com/ }))
		await waitFor(() => expect(router.state.location.search).toEqual({ open: 'c1' }))
		const opened = await screen.findByRole('region', { name: 'shop.example.com' })
		expect(await within(opened).findByText(/it answered 502/)).toBeInTheDocument()
		expect(within(opened).getByText('Asks for')).toBeInTheDocument()
	})

	it('a certificate that should have renewed says so, with no button for what is not built', async () => {
		api('admin', {
			[`GET ${W}/uptime`]: {
				body: { checks: [check({ certExpiresAt: new Date(Date.now() + 10 * 86_400_000).toISOString() })] },
			},
		})
		renderAt('/w1/addresses?open=c1')
		const opened = await screen.findByRole('article', { name: 'shop.example.com' })
		expect(
			within(opened).getByRole('heading', {
				name: /^The certificate for shop\.example\.com ends in \d+ days$/,
			}),
		).toBeInTheDocument()
		expect(within(opened).getByText(/Renewal is failing/)).toBeInTheDocument()
		expect(within(opened).queryByRole('button', { name: /proxy answer it/ })).not.toBeInTheDocument()
		expect(within(opened).queryByText(/coming soon/i)).not.toBeInTheDocument()
	})

	it('an address off its DNS gets a strip with the record to copy', async () => {
		const copied = vi.fn()
		Object.defineProperty(navigator, 'clipboard', {
			value: { writeText: copied.mockResolvedValue(undefined) },
			configurable: true,
		})
		api('owner', {
			[`GET ${W}/uptime`]: {
				body: { checks: [check({ state: 'failing', lastError: 'its name does not resolve' })] },
			},
			[`GET ${W}/services/s1/addresses`]: {
				body: {
					addresses: [
						{
							kind: 'own',
							id: 'd1',
							host: 'shop.example.com',
							forceHttps: true,
							wwwRedirect: false,
							dns: {
								state: 'missing',
								records: [],
								fix: 'Add a CNAME record for shop.example.com pointing to control.example.com.',
							},
						},
					],
				},
			},
		})
		renderAt('/w1/addresses')
		await screen.findByRole('heading', { name: 'shop.example.com does not point here yet' })
		const strip = screen.getByRole('article', { name: 'shop.example.com' })
		await userEvent.click(within(strip).getByRole('button', { name: 'Copy the record' }))
		expect(copied).toHaveBeenCalledWith('shop.example.com CNAME control.example.com')
	})

	it('an admin changes what a check asks for, in place', async () => {
		const calls = api('admin', { [`PUT ${W}/uptime/c1`]: { body: {} } })
		renderAt('/w1/addresses?open=c1')
		const opened = await screen.findByRole('region', { name: 'shop.example.com' })
		await userEvent.click(within(opened).getByRole('button', { name: 'Change Asks for' }))
		const box = within(opened).getByRole('textbox', { name: 'Asks for' })
		await userEvent.clear(box)
		await userEvent.type(box, '/health')
		await userEvent.click(within(opened).getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ path: '/health', word: '' }),
		)
	})

	it('a developer sees what a check asks for but cannot change it', async () => {
		api('developer')
		renderAt('/w1/addresses?open=c1')
		const opened = await screen.findByRole('region', { name: 'shop.example.com' })
		expect(within(opened).getByText('Asks for')).toBeInTheDocument()
		expect(within(opened).queryByRole('button', { name: 'Change Asks for' })).not.toBeInTheDocument()
	})

	it('the old Uptime address is not a page', async () => {
		api()
		renderAt('/w1/uptime')
		expect(await screen.findByText('This page is unavailable')).toBeInTheDocument()
	})

	it('the add check-in dialog has Cancel beside Make it (#886)', async () => {
		api('owner')
		renderAt('/w1/addresses')
		fireEvent.click(await screen.findByRole('button', { name: 'Add a check-in' }))
		const dialog = await screen.findByRole('dialog', { name: 'Add a check-in' })
		expect(within(dialog).getByRole('button', { name: 'Cancel' })).toBeInTheDocument()
		expect(within(dialog).getByRole('button', { name: 'Make it' })).toBeInTheDocument()
	})

	it('a new check-in shows its URL once', async () => {
		const calls = api('owner', {
			[`POST ${W}/checkins`]: { body: { id: 'k2', url: 'https://control.example.com/c/SECRET-TOKEN' } },
		})
		renderAt('/w1/addresses')
		fireEvent.click(await screen.findByRole('button', { name: 'Add a check-in' }))
		fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'hourly sync' } })
		fireEvent.change(screen.getByLabelText('Every how many minutes'), { target: { value: '60' } })
		fireEvent.click(screen.getByRole('button', { name: 'Make it' }))
		expect(await screen.findByText('https://control.example.com/c/SECRET-TOKEN')).toBeInTheDocument()
		expect(screen.getByText(/curl -fsS https:\/\/control\.example\.com\/c\/SECRET-TOKEN/)).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Copy the URL' })).toBeInTheDocument()
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ name: 'hourly sync', everyMinutes: 60 })
	})

	it('a missed check-in shows as missed', async () => {
		api('developer')
		renderAt('/w1/addresses')
		const row = (await screen.findByText('nightly import')).closest('li') as HTMLElement
		expect(within(row).getByText('Missed')).toBeInTheDocument()
		expect(
			within(row).getByText(/^Every day at 02:00 \(Europe\/London\), \d+ min of grace$/),
		).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Add a check-in' })).not.toBeInTheDocument()
	})
})

it('says a check-in’s URL is copied only when it was (#2395)', async () => {
	const said = vi.spyOn(toast, 'success')
	const failed = vi.spyOn(toast, 'error')
	Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true })
	api('owner', {
		[`GET ${W}/checkins`]: { body: { checkins: [checkin({ url: 'https://control.example.com/c/T' })] } },
		[`POST ${W}/checkins`]: { body: { id: 'k2', url: 'https://control.example.com/c/NEW' } },
	})
	renderAt('/w1/addresses')
	fireEvent.click(await screen.findByRole('button', { name: 'Its URL' }))
	await waitFor(() => expect(failed).toHaveBeenCalledTimes(1))
	fireEvent.click(screen.getByRole('button', { name: 'Add a check-in' }))
	fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'sync' } })
	fireEvent.change(screen.getByLabelText('Every how many minutes'), { target: { value: '60' } })
	fireEvent.click(screen.getByRole('button', { name: 'Make it' }))
	fireEvent.click(await screen.findByRole('button', { name: 'Copy the URL' }))
	await waitFor(() => expect(failed).toHaveBeenCalledTimes(2))
	expect(said).not.toHaveBeenCalledWith(expect.stringMatching(/copied/i))
})
