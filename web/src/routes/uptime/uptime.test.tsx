// Tests for Uptime: every address with its state and 90 daily bars, a check's
// page with its path and word for admins, and check-ins: made by admins,
// their URL shown with a copy button and a curl example, and missed ones
// shown as missed.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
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

describe('Uptime', () => {
	it('uptime lists checks with 90 bars', async () => {
		api()
		renderAt('/w/w1/uptime')
		const row = (await screen.findByText('shop.example.com')).closest('li') as HTMLElement
		const strip = within(row).getByRole('img', { name: /^90 days,/ })
		expect(strip.querySelectorAll('[title]')).toHaveLength(90)
		expect(within(row).getByText('Up')).toBeInTheDocument()
		const down = screen.getByText('api.example.com').closest('li') as HTMLElement
		expect(within(down).getByText('Down')).toBeInTheDocument()
	})

	it("a row's link is named by its address alone, and its numbers say what they are", async () => {
		api()
		renderAt('/w/w1/uptime')
		const link = await screen.findByRole('link', { name: 'shop.example.com' })
		const row = link.closest('li') as HTMLElement
		expect(within(row).getByText(/Up over 90 days/)).toBeInTheDocument()
		expect(within(row).getByText(/Last answer/)).toBeInTheDocument()
		expect(screen.getByRole('heading', { level: 1, name: 'Uptime' })).toBeInTheDocument()
	})

	it("a check's path and word are for admins", async () => {
		const calls = api('admin', { [`PUT ${W}/uptime/c1`]: { body: {} } })
		renderAt('/w/w1/uptime/c1')
		expect(await screen.findByText('it answered 502')).toBeInTheDocument()
		fireEvent.change(screen.getByLabelText('Path'), { target: { value: '/health' } })
		fireEvent.change(screen.getByLabelText('A word the page must hold'), { target: { value: 'ok' } })
		fireEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ path: '/health', word: 'ok' }),
		)
	})

	it('a developer sees a check but cannot change it', async () => {
		api('developer')
		renderAt('/w/w1/uptime/c1')
		expect(await screen.findByText('it answered 502')).toBeInTheDocument()
		expect(screen.queryByLabelText('Path')).not.toBeInTheDocument()
	})

	it('a new check-in shows its URL once', async () => {
		const calls = api('owner', {
			[`POST ${W}/checkins`]: { body: { id: 'k2', url: 'https://control.example.com/c/SECRET-TOKEN' } },
		})
		renderAt('/w/w1/uptime')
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
		renderAt('/w/w1/uptime')
		const row = (await screen.findByText('nightly import')).closest('li') as HTMLElement
		expect(within(row).getByText('Missed')).toBeInTheDocument()
		expect(within(row).getByText('Every day at 02:00 (Europe/London)')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Add a check-in' })).not.toBeInTheDocument()
	})
})
