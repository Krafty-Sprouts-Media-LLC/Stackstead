// #2093: one address split between two parts by path, from the app's Addresses
// page: More options has Only this path, a path typed after the host counts too,
// and a row for a path says so, with no Make main (the server refuses it).
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { AppMap, MapPart } from '@/api/app-map'
import type { Project } from '@/api/apps'
import { cleanPath, typedAddress } from '@/routes/apps/AppDomains'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const service = (id: string, name: string) =>
	({ id, name, kind: 'app', status: 'running', image: name, tag: '1', groupId: null }) as const
const count: Project = {
	id: 'p1',
	name: 'Countlytics',
	slug: 'countlytics',
	description: '',
	createdAt: '2026-12-22T10:00:00Z',
	environments: [
		{
			id: 'e1',
			name: 'live',
			production: true,
			serverId: 's1',
			serverName: 'main-01',
			services: [service('v1', 'jobs'), service('v2', 'web')],
		},
	],
}
const part = (id: string, name: string, port: number): MapPart => ({
	id,
	name,
	kind: 'app',
	role: 'web',
	replicas: 1,
	status: 'running',
	port,
	public: true,
	domains: [],
	memBytes: 0,
	limitBytes: 0,
	cpuPct: 0,
	reaches: [],
})
const map: AppMap = {
	environment: { id: 'e1', name: 'live', serverId: 's1', serverName: 'main-01' },
	environments: [{ id: 'e1', name: 'live' }],
	parts: [part('v1', 'jobs', 8788), part('v2', 'web', 8790)],
}
const own = (id: string, extra: object) => ({
	id,
	kind: 'own',
	host: 'count.example.com',
	forceHttps: true,
	wwwRedirect: false,
	dns: { state: 'points-here', records: [] },
	cert: { host: 'count.example.com', notAfter: '2099-01-01T00:00:00Z' },
	...extra,
})

function api(jobs: object[] = []) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'W', role: 'owner' }] } },
		[`GET ${W}/projects`]: { body: { projects: [count] } },
		[`GET ${W}/servers`]: { body: { servers: [{ id: 's1', name: 'main-01', status: 'online' }] } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/projects/p1/map?env=e1`]: { body: map },
		[`GET ${W}/services/v1/addresses`]: { body: { appHasPassword: false, addresses: jobs } },
		[`GET ${W}/services/v2/addresses`]: {
			body: { appHasPassword: false, addresses: [own('d1', { role: 'main' })] },
		},
		[`POST ${W}/services/v1/domains`]: { status: 201, body: { id: 'd2', host: 'count.example.com' } },
	})
}
const open = async () => {
	renderAt('/w1/apps/countlytics/domains')
	return screen.findByRole('form', { name: 'Add a domain' }, { timeout: 5000 })
}

describe('Only this path (#2093)', () => {
	it('More options sends the path for the part chosen, never as a main address', async () => {
		const calls = api()
		const form = await open()
		await userEvent.type(within(form).getByLabelText('Add a domain'), 'count.example.com')
		await userEvent.selectOptions(within(form).getByLabelText('For which part'), 'For jobs')
		await userEvent.click(within(form).getByRole('button', { name: 'More options' }))
		await userEvent.type(within(form).getByPlaceholderText('/api'), 'ingest/')
		expect(within(form).getByText('count.example.com/ingest')).toBeInTheDocument()
		expect(within(form).queryByLabelText('Make it the main address')).toBeNull()
		await userEvent.click(within(form).getByRole('button', { name: 'Add' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			host: 'count.example.com',
			forceHttps: true,
			role: 'serves',
			pathPrefix: '/ingest',
		})
	}, 20_000)

	it('a path typed after the host is kept, and the other options are sent', async () => {
		const calls = api()
		const form = await open()
		await userEvent.selectOptions(within(form).getByLabelText('For which part'), 'For jobs')
		await userEvent.type(within(form).getByLabelText('Add a domain'), 'https://Count.example.com/ingest')
		await userEvent.click(within(form).getByRole('button', { name: 'More options' }))
		expect(within(form).getByPlaceholderText('/api')).toHaveValue('/ingest')
		await userEvent.click(within(form).getByLabelText('Send www here too'))
		await userEvent.click(within(form).getByLabelText('Send http to https'))
		await userEvent.type(within(form).getByLabelText('User name visitors give'), 'kim')
		await userEvent.type(within(form).getByLabelText('Password visitors give'), 'a long password')
		await userEvent.click(within(form).getByRole('button', { name: 'Add' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			host: 'count.example.com',
			forceHttps: false,
			role: 'serves',
			pathPrefix: '/ingest',
			wwwRedirect: true,
			basicAuth: { username: 'kim', password: 'a long password' },
		})
	}, 20_000)

	it('without a path the add is as before', async () => {
		const calls = api()
		const form = await open()
		await userEvent.selectOptions(within(form).getByLabelText('For which part'), 'For jobs')
		await userEvent.type(within(form).getByLabelText('Add a domain'), 'jobs.example.com/')
		await userEvent.click(within(form).getByRole('button', { name: 'Add' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			host: 'jobs.example.com',
			forceHttps: true,
			role: 'main',
		})
	}, 20_000)

	it('a row for a path shows it and does not offer Make main', async () => {
		api([own('d2', { role: 'serves', pathPrefix: '/ingest' })])
		await open()
		const row = (await screen.findByText('count.example.com/ingest')).closest<HTMLElement>(
			'[data-match="dm7-row"]',
		)
		if (!row) throw new Error('no row')
		expect(within(row).getByText('Only this path, to jobs')).toBeInTheDocument()
		expect(within(row).queryByRole('button', { name: 'Make main' })).toBeNull()
		await userEvent.click(within(row).getByRole('button', { name: 'More' }))
		expect(within(row).getByRole('menuitem', { name: 'Remove' })).toBeInTheDocument()
		expect(within(row).queryByRole('menuitem', { name: /main address/ })).toBeNull()
	}, 20_000)
})

describe('Public addresses and Private network', () => {
	it('shows one at a time, with the main address as a link beside the switch', async () => {
		api()
		await open()
		expect(screen.getByRole('region', { name: 'From the internet' })).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Inside the server' })).toBeNull()
		expect(screen.getByRole('link', { name: 'count.example.com' })).toHaveAttribute(
			'href',
			'https://count.example.com',
		)
		await userEvent.click(screen.getByRole('radio', { name: 'Private network' }))
		expect(screen.getByRole('region', { name: 'Inside the server' })).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'From the internet' })).toBeNull()
	}, 20_000)
})

describe('typed addresses', () => {
	it('reads a host and a path the way people paste them', () => {
		expect(typedAddress(' https://Shop.example.com/api/ ')).toEqual({
			host: 'shop.example.com',
			path: '/api',
		})
		expect(typedAddress('shop.example.com')).toEqual({ host: 'shop.example.com', path: '' })
		expect(typedAddress('shop.example.com/?utm=1')).toEqual({ host: 'shop.example.com', path: '' })
		expect(cleanPath('v1/ingest/')).toBe('/v1/ingest')
		expect(cleanPath(' / ')).toBe('')
	})
})
