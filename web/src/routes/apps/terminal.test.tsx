// An app's Terminal tab, V7 (the v7 drawing tabTerminal7): the parts across the top
// with what opens in each (a stopped one cannot be chosen), the commands to
// try for that kind of part (typed, not run), the note of where it opens
// (without the files sentence for a database), Copy 1 / Copy 2 for a part
// with two copies, and what it says when nothing runs.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'
import { FakeSocket, screenLog, useFakeTerminal } from '@/test/terminal'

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

/** The map's part for a service: its role from its kind and image, its copies. */
const mapPart = (s: ReturnType<typeof part>, replicas = 1) => ({
	id: s.id,
	name: s.name,
	kind: s.kind,
	role: s.kind === 'database' ? (/redis/.test(s.image) ? 'cache' : 'database') : 'web',
	engine: /mariadb/.test(s.image) ? 'mariadb' : undefined,
	replicas,
	status: s.status,
	port: 3000,
	public: false,
	domains: [],
	memBytes: 0,
	limitBytes: 0,
	cpuPct: null,
	reaches: [],
})

function api(
	services: ReturnType<typeof part>[],
	role = 'developer',
	copies: Record<string, number> = {},
	mapFails = () => false,
) {
	return mockApi({
		[`GET ${W}/projects/p1/map?env=e1`]: () =>
			mapFails()
				? { status: 400, body: { error: { code: 'bad', message: 'Not now.' } } }
				: {
						body: {
							environment: { id: 'e1', name: 'production', serverId: 'sv1', serverName: 'apps-01' },
							environments: [{ id: 'e1', name: 'production' }],
							parts: services.map((s) => mapPart(s, copies[s.name])),
						},
					},
		[`GET ${W}/services/db/inside/tables`]: {
			body: { tables: [{ name: 'tasks', sizeBytes: 8192, rows: 12, estimated: false }] },
		},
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
	// #2319: one look that failed closed the terminal and said nothing was running.
	it('keeps the open terminal when a later look at the parts fails', async () => {
		let fails = false
		const calls = api([part('w1p', 'web', 'app', 'running')], 'developer', {}, () => fails)
		renderAt('/w1/apps/telema/terminal')
		await waitFor(() => expect(FakeSocket.all).toHaveLength(1))
		fails = true
		const looks = () => calls.filter((c) => c.path.includes('/map?')).length
		const before = looks()
		window.dispatchEvent(new Event('visibilitychange'))
		await waitFor(() => expect(looks()).toBeGreaterThan(before))
		await new Promise((r) => setTimeout(r, 50))
		expect(screen.queryByText('Nothing is running')).not.toBeInTheDocument()
		expect(FakeSocket.all).toHaveLength(1)
	})

	it('lists the parts with what opens in each, a stopped one not chosen, and opens in the first', async () => {
		api([
			part('w1p', 'web', 'app', 'running'),
			part('w2p', 'worker', 'app', 'stopped'),
			part('db', 'orders-db', 'database', 'running', 'postgres'),
		])
		renderAt('/w1/apps/telema/terminal')
		const bar = within(await screen.findByRole('navigation', { name: 'Which part' }))
		// One part at a time: the whole app is not a choice here.
		expect(bar.queryByText('All of Telema')).toBeNull()
		expect(bar.getByRole('link', { name: 'web Opens a shell' })).toHaveAttribute('aria-current', 'true')
		expect(bar.getByRole('button', { name: 'worker Not running' })).toBeDisabled()
		expect(bar.getByRole('link', { name: 'orders-db Opens psql' })).toBeInTheDocument()
		expect(
			screen.getByText(
				'It opens inside the running part on apps-01. Everything typed is in Activity. A command that deletes data is stopped and asks first. Files changed here are gone at the next deploy.',
			),
		).toBeInTheDocument()
		expect(screen.getByText('Its variables, secrets hidden')).toBeInTheDocument()
		await waitFor(() => expect(FakeSocket.last().url).toContain('terminals?app=p1&env=e1&part=web'))
	})

	it('a database part offers its own commands and leaves out the sentence about files', async () => {
		api([part('w1p', 'web', 'app', 'running'), part('db', 'orders-db', 'database', 'running', 'postgres')])
		renderAt('/w1/apps/telema/terminal?part=orders-db')
		expect(
			await screen.findByText(
				'It opens inside the running part on apps-01. Everything typed is in Activity. A command that deletes data is stopped and asks first.',
			),
		).toBeInTheDocument()
		expect(screen.getByText('Its tables')).toBeInTheDocument()
		expect(await screen.findByText('Rows in tasks')).toBeInTheDocument()
		await waitFor(() => expect(FakeSocket.last().url).toContain('part=orders-db'))
	})

	it('choosing a part opens a terminal in it; a command to try is typed, not run', async () => {
		api([part('w1p', 'web', 'app', 'running'), part('w2p', 'worker', 'app', 'running')])
		renderAt('/w1/apps/telema/terminal')
		await userEvent.click(await screen.findByRole('link', { name: /^worker/ }))
		await waitFor(() => expect(FakeSocket.last().url).toContain('part=worker'))
		FakeSocket.last().emit({ type: 'opened', as: 'root', closesAfter: 900 })
		await userEvent.click(await screen.findByRole('button', { name: /^free -m/ }))
		expect(screenLog.pasted).toEqual(['free -m'])
	})

	it('a part with two copies offers Copy 1 and Copy 2, and opens in the one chosen', async () => {
		api([part('w1p', 'web', 'app', 'running')], 'developer', { web: 2 })
		renderAt('/w1/apps/telema/terminal')
		const copies = await screen.findByRole('radiogroup', { name: 'Copy' })
		await waitFor(() => expect(FakeSocket.last().url).toContain('part=web&copy=1'))
		await userEvent.click(within(copies).getByRole('radio', { name: 'Copy 2' }))
		await waitFor(() => expect(FakeSocket.last().url).toContain('part=web&copy=2'))
	})

	it('with nothing running, says so and opens nothing', async () => {
		api([part('w1p', 'web', 'app', 'stopped')])
		renderAt('/w1/apps/telema/terminal')
		expect(
			await screen.findByText('Nothing is running, so there is nothing to open a shell in.'),
		).toBeInTheDocument()
		expect(FakeSocket.all).toHaveLength(0)
	})
})

describe("a MariaDB or MySQL part's terminal (decision 0020)", () => {
	it('never asks for the tables list the server refuses for it (#1463)', async () => {
		const calls = api([part('db', 'shopdb', 'database', 'running', 'mariadb:12.3')])
		renderAt('/w1/apps/telema/terminal?part=shopdb')
		await waitFor(() => expect(FakeSocket.all).toHaveLength(1))
		expect(calls.some((c) => c.path.endsWith('/inside/tables'))).toBe(false)
	})

	it("opens the engine's own client, with its own commands to try", async () => {
		const { opens, triesFor } = await import('@/routes/apps/part/Terminal')
		const p = {
			id: 'my',
			name: 'shopdb',
			kind: 'database',
			role: 'database',
			engine: 'mysql',
			replicas: 1,
			status: 'running',
			port: 3306,
			public: false,
			domains: [],
			memBytes: 0,
			limitBytes: 0,
			cpuPct: null,
			reaches: [],
		} as const
		expect(opens(p)).toBe('mysql')
		expect(opens({ ...p, engine: 'mariadb' })).toBe('mariadb')
		expect(opens({ ...p, engine: 'postgres' })).toBe('psql')
		expect(triesFor({ ...p, domains: [], reaches: [] }, undefined, undefined).map((t) => t.command)).toEqual([
			'show tables;',
			'show databases;',
		])
	})
})
