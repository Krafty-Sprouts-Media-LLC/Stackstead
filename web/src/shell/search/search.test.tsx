// Tests for Find anything: it opens with Ctrl K and the sidebar button, shows
// what waits for you and the last places with nothing typed, groups what it
// finds, opens a whole commit at once, shows a service's sections on Tab
// (never Delete), and says what it looked through when nothing matches.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'
import { rememberPlace } from './recent'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

const group = (
	kind: string,
	total: number,
	items: { id: string; label: string; hint?: string; state?: string; to: string }[],
) => ({
	kind,
	total,
	items: items.map((i) => ({ hint: '', ...i })),
})

const looked = { services: 11, servers: 4, deployments: 37, people: 3, projects: 3 }

function api(extra: Record<string, Reply> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/servers`]: { body: { servers: [] } },
		[`GET ${W}/projects`]: { body: { projects: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?limit=50`]: {
			body: {
				deployments: [
					{
						id: 'd2',
						serviceIds: ['s2'],
						serviceNames: ['portal-web'],
						projectId: 'p1',
						projectName: 'Customer Portal',
						environmentId: 'e1',
						environmentName: 'production',
						status: 'failed',
						createdAt: '2026-11-10T22:00:00Z',
						commit: 'abc',
						commitMessage: '',
						tag: '1',
						label: '',
						trigger: 'git',
						startedBy: 'ada',
						source: 'git',
					},
				],
			},
		},
		[`GET ${W}/activity?limit=5`]: { body: { items: [] } },
		...extra,
	})
}

const open = async () => {
	await screen.findByRole('navigation', { name: 'Stackstead' })
	await userEvent.keyboard('{Control>}k{/Control}')
	return screen.findByRole('dialog', { name: 'Find anything' })
}

describe('Find anything', () => {
	it('Ctrl K opens it and Escape closes it', async () => {
		api()
		renderAt('/w/w1')
		const dialog = await open()
		expect(within(dialog).getByRole('combobox')).toHaveFocus()
		await userEvent.keyboard('{Escape}')
		await waitFor(() =>
			expect(screen.queryByRole('dialog', { name: 'Find anything' })).not.toBeInTheDocument(),
		)
	})

	it('with nothing typed it shows what waits for you, then the last places', async () => {
		rememberPlace('w1', { label: 'booking-api', hint: 'Customer Portal', href: '/w/w1/services/s1' })
		api()
		renderAt('/w/w1')
		const dialog = await open()
		const waiting = await within(dialog).findByRole('group', { name: 'Waiting for you' })
		expect(within(waiting).getByText("portal-web's last deploy failed")).toBeInTheDocument()
		const recent = within(dialog).getByRole('group', { name: 'Recent' })
		expect(within(recent).getByText('booking-api')).toBeInTheDocument()
	})

	it('typing groups what it finds, five each, and says how many more', async () => {
		api({
			[`GET ${W}/search?q=api`]: {
				body: {
					query: 'api',
					groups: [
						group(
							'services',
							8,
							[1, 2, 3, 4, 5].map((n) => ({
								id: `s${n}`,
								label: `api-${n}`,
								state: 'running',
								to: `/w/w1/services/s${n}`,
							})),
						),
						group('people', 0, []),
					],
					looked,
				},
			},
		})
		renderAt('/w/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'api')
		const services = await within(dialog).findByRole('group', { name: 'Services' })
		expect(within(services).getAllByRole('option')).toHaveLength(5)
		expect(within(services).getByText('3 more')).toBeInTheDocument()
		expect(within(dialog).queryByRole('group', { name: 'People' })).not.toBeInTheDocument()
	})

	it('a whole commit opens its deployment at once', async () => {
		api({
			[`GET ${W}/search?q=e5d9a40`]: {
				body: {
					query: 'e5d9a40',
					exact: { kind: 'deployment', id: 'd9', to: '/w/w1/deployments/d9' },
					groups: [],
					looked,
				},
			},
			[`GET ${W}/deployments/d9`]: {
				status: 404,
				body: { error: { code: 'not_found', message: 'Not found.' } },
			},
		})
		const router = renderAt('/w/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'e5d9a40{Enter}')
		await waitFor(() => expect(router.state.location.pathname).toBe('/w/w1/deployments/d9'))
	})

	it('Tab on a service shows its sections and Deploy, never Delete', async () => {
		api({
			[`GET ${W}/search?q=book`]: {
				body: {
					query: 'book',
					groups: [
						group('services', 1, [
							{ id: 's1', label: 'booking-api', state: 'running', to: '/w/w1/services/s1' },
						]),
					],
					looked,
				},
			},
		})
		renderAt('/w/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'book')
		await within(dialog).findByRole('option', { name: /booking-api/ })
		await userEvent.keyboard('{Tab}')
		const acts = await within(dialog).findByRole('group', { name: 'What to do with booking-api' })
		expect(within(acts).getByRole('option', { name: /Environment variables/ })).toBeInTheDocument()
		expect(within(acts).getByRole('option', { name: /^Deploy…/ })).toBeInTheDocument()
		expect(within(acts).queryByRole('option', { name: /Delete/ })).not.toBeInTheDocument()
	})

	it('nothing found says what it looked through', async () => {
		api({ [`GET ${W}/search?q=zzz`]: { body: { query: 'zzz', groups: [], looked } } })
		renderAt('/w/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'zzz')
		expect(await within(dialog).findByText('Nothing is called "zzz"')).toBeInTheDocument()
		expect(within(dialog).getByText(/11 services, 4 servers, 37 deployments, 3 people/)).toBeInTheDocument()
	})

	it('a failing search says it could not search, not "nothing"', async () => {
		api({
			[`GET ${W}/search?q=boom`]: {
				status: 500,
				body: { error: { code: 'internal', message: 'Something went wrong.' } },
			},
		})
		renderAt('/w/w1')
		const dialog = await open()
		await userEvent.type(within(dialog).getByRole('combobox'), 'boom')
		expect(await within(dialog).findByText(/Could not search/)).toBeInTheDocument()
		expect(within(dialog).queryByText(/Nothing is called/)).not.toBeInTheDocument()
	})
})

describe('Find anything, final review', () => {
	it('Enter typed before the pause opens the first thing found, not what was on screen', async () => {
		api({
			[`GET ${W}/search?q=api`]: {
				body: {
					query: 'api',
					groups: [
						group('services', 1, [
							{ id: 's1', label: 'booking-api', state: 'running', to: '/w/w1/services/s1' },
						]),
					],
					looked,
				},
			},
		})
		const router = renderAt('/w/w1')
		const dialog = await open()
		await within(dialog).findByRole('group', { name: 'Waiting for you' })
		await userEvent.type(within(dialog).getByRole('combobox'), 'api{Enter}')
		await waitFor(() => expect(router.state.location.pathname).toBe('/w/w1/services/s1'))
	})
})
