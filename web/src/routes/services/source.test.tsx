// Tests for a service's source: switching between a registry image and a
// build from Git is staged until Save, then says nothing changes until a deploy, and the server's own
// words come back when the repository has no Dockerfile where it was said.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { apiError, ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const settings = {
	port: 8080,
	health: { kind: 'http', path: '/health', port: 8080, timeout: '5m0s' },
	replicas: 1,
}
const service = (active: 'registry' | 'git') => ({
	id: 's1',
	name: 'booking-api',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/hp/booking-api',
	tag: 'v2.3.1',
	groupId: null,
	environmentId: 'e1',
	projectId: 'p1',
	settings,
	liveSettings: settings,
	createdAt: '2026-11-01T10:00:00Z',
	source: {
		active,
		git: {
			installationId: 42,
			repoId: 7,
			fullName: 'harbourpine/booking',
			dockerfile: 'Dockerfile',
			context: '.',
		},
	},
	sourceAccessLost: false,
})
const projects = [
	{
		id: 'p1',
		name: 'portal',
		createdAt: '2026-11-01T10:00:00Z',
		environments: [
			{
				id: 'e1',
				name: 'production',
				serverId: 'sv1',
				serverName: 'edge-01',
				gitBranch: 'main',
				services: [
					{
						id: 's1',
						name: 'booking-api',
						kind: 'app',
						status: 'running',
						image: 'ghcr.io/hp/booking-api',
						tag: 'v2.3.1',
						groupId: null,
					},
				],
			},
		],
	},
]

function api(svc: () => object, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/services/s1`]: () => ({ body: svc() }),
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/services/s1/addresses`]: { body: { addresses: [] } },
		[`GET ${W}/services/s1/variables`]: { body: { variables: [] } },
		[`GET ${W}/environments/e1/variables`]: { body: { variables: [] } },
		[`GET ${W}/github/repositories`]: {
			body: {
				repositories: [
					{
						installationId: 42,
						repoId: 7,
						fullName: 'harbourpine/booking',
						defaultBranch: 'main',
						private: true,
					},
				],
			},
		},
		...extra,
	})
}

/** The part's old Settings address opens the app's Settings, Code & build; Change opens where it comes from. */
async function openSource() {
	renderAt('/w1/apps/p1/settings?part=s1&sec=code')
	await userEvent.click(await screen.findByRole('button', { name: 'Change Comes from' }))
	await screen.findByRole('dialog')
}

describe('service source', () => {
	it('switching to Git is staged until Save, then says nothing changes until a deploy', async () => {
		let active: 'registry' | 'git' = 'registry'
		const calls = api(() => service(active), {
			[`PUT ${W}/services/s1/source`]: { body: { ok: true } },
			[`PUT ${W}/services/s1/source/active`]: (b) => {
				active = (b as { to: 'git' }).to
				return { body: { ok: true } }
			},
			[`POST ${W}/services/s1/deploy`]: { body: { deploymentId: 'd9' } },
		})
		await openSource()
		await userEvent.click(await screen.findByRole('radio', { name: 'Its GitHub repository' }))
		expect(calls.some((c) => c.path.endsWith('/source/active'))).toBe(false)
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/source/active'))?.body).toEqual({
				to: 'git',
			}),
		)
		const note = await screen.findByRole('status', { name: 'Source switched' })
		expect(within(note).getByText(/Nothing changes until the next deploy/)).toBeInTheDocument()
		await userEvent.click(within(note).getByRole('button', { name: 'Deploy now' }))
		expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/services/s1/deploy`)).toBe(true)
	})

	it('saving the Git source while Its GitHub repository is chosen also uses it (#422)', async () => {
		// An image service with no repository saved yet, as on the test server.
		const fresh = () => ({ ...service('registry'), source: { active: 'registry', git: {} } })
		const calls = api(fresh, {
			[`PUT ${W}/services/s1/source`]: { body: { ok: true } },
			[`PUT ${W}/services/s1/source/active`]: { body: { ok: true } },
		})
		await openSource()
		await userEvent.click(await screen.findByRole('radio', { name: 'Its GitHub repository' }))
		expect(calls.some((c) => c.path.endsWith('/source/active'))).toBe(false)
		await userEvent.type(await screen.findByLabelText('Find a repository'), 'book')
		await userEvent.click(screen.getByRole('button', { name: /booking/ }))
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/source/active'))?.body).toEqual({
				to: 'git',
			}),
		)
	})

	it("a missing Dockerfile shows the server's message", async () => {
		const msg =
			'There is no file docker/Dockerfile.api in harbourpine/booking on main. Check the path, or choose the folder to build from.'
		const calls = api(() => service('git'), {
			[`PUT ${W}/services/s1/source`]: apiError(422, 'invalid', msg),
		})
		await openSource()
		const df = await screen.findByLabelText('Dockerfile')
		await userEvent.clear(df)
		await userEvent.type(df, 'docker/Dockerfile.api')
		await userEvent.type(screen.getByLabelText('Watch paths'), 'api/**')
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		expect(await screen.findByText(msg)).toBeInTheDocument()
		const put = calls.find((c) => c.method === 'PUT' && c.path === `${W}/services/s1/source`)
		expect(put?.body).toMatchObject({
			git: { repoId: 7, dockerfile: 'docker/Dockerfile.api', watchPaths: ['api/**'] },
		})
	})

	it('source settings offer Railpack when there is no Dockerfile', async () => {
		let active: 'registry' | 'git' = 'registry'
		let tries = 0
		const calls = api(() => service(active), {
			[`PUT ${W}/services/s1/source/active`]: () => {
				tries++
				if (tries === 1)
					return apiError(422, 'invalid', 'Dockerfile was not found on main in harbourpine/booking.')
				active = 'git'
				return { body: { ok: true } }
			},
			[`PUT ${W}/services/s1/source`]: { body: { ok: true } },
		})
		await openSource()
		await userEvent.click(await screen.findByRole('radio', { name: 'Its GitHub repository' }))
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await userEvent.click(
			await screen.findByRole('button', { name: 'Build without a Dockerfile (Railpack)' }),
		)
		await waitFor(() => expect(tries).toBe(2))
		const put = calls.filter((c) => c.method === 'PUT' && c.path === `${W}/services/s1/source`).at(-1)
		expect(put?.body).toMatchObject({ git: { repoId: 7, builder: 'railpack' } })
		expect(await screen.findByRole('status', { name: 'Source switched' })).toBeInTheDocument()
	})
})
