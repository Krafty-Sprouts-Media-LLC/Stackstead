// An app's Terminal tab (Phase 9, task 5): running parts only, the sentence
// of where it opens (without the files sentence for a database), and what it
// says when nothing runs.
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'
import { FakeSocket, useFakeTerminal } from '@/test/terminal'

vi.mock('@/components/terminal/xterm', async () => ({
	makeScreen: (await import('@/test/terminal')).fakeScreen,
}))

beforeEach(() => {
	localStorage.clear()
	useFakeTerminal()
})

const W = '/api/v1/workspaces/w1'
const part = (id: string, name: string, kind: string, status: string, image = 'ghcr.io/acme/app') => ({
	id,
	name,
	kind,
	status,
	image,
	tag: '1',
	groupId: null,
})

function api(services: ReturnType<typeof part>[], role = 'developer') {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/projects`]: {
			body: {
				projects: [
					{
						id: 'p1',
						slug: 'telema',
						name: 'Telema',
						createdAt: '2026-11-01T10:00:00Z',
						environments: [
							{ id: 'e1', name: 'production', serverId: 'sv1', serverName: 'apps-01', services },
						],
					},
				],
			},
		},
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
	})
}

describe("an app's Terminal tab", () => {
	it('offers running parts only, and opens in the first', async () => {
		api([
			part('w1p', 'web', 'app', 'running'),
			part('w2p', 'worker', 'app', 'paused'),
			part('db', 'orders-db', 'database', 'running', 'postgres'),
		])
		renderAt('/w1/apps/telema/terminal')
		const sw = await screen.findByRole('radiogroup', { name: 'Part' })
		expect(
			within(sw)
				.getAllByRole('radio')
				.map((r) => r.textContent),
		).toEqual(['web', 'orders-db'])
		expect(
			screen.getByText(
				'Opens inside the running part, on apps-01. Everything typed is in Activity. Files changed here go at the next deploy.',
			),
		).toBeInTheDocument()
		expect(FakeSocket.last().url).toContain('terminals?app=p1&env=e1&part=web')
	})

	it('a database part leaves out the sentence about files', async () => {
		api([part('w1p', 'web', 'app', 'running'), part('db', 'orders-db', 'database', 'running', 'postgres')])
		renderAt('/w1/apps/telema/terminal?part=orders-db')
		expect(
			await screen.findByText('Opens inside the running part, on apps-01. Everything typed is in Activity.'),
		).toBeInTheDocument()
		expect(FakeSocket.last().url).toContain('part=orders-db')
	})

	it('switching part opens a terminal in it', async () => {
		api([part('w1p', 'web', 'app', 'running'), part('w2p', 'worker', 'app', 'running')])
		renderAt('/w1/apps/telema/terminal')
		await userEvent.click(await screen.findByRole('radio', { name: 'worker' }))
		expect(FakeSocket.last().url).toContain('part=worker')
	})

	it('with nothing running, says so and opens nothing', async () => {
		api([part('w1p', 'web', 'app', 'paused')])
		renderAt('/w1/apps/telema/terminal')
		expect(
			await screen.findByText('Nothing is running, so there is nothing to open a shell in.'),
		).toBeInTheDocument()
		expect(FakeSocket.all).toHaveLength(0)
	})
})
