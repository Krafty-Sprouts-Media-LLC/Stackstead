// Stackstead's own logs (#880): the control server's on its Logs tab for
// instance admins, each helper's on its server's Logs tab for admins and
// owners; Find asks the control server, the level filters, and a helper too
// old to keep a log says to update it.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Role } from '@/api/types'
import { LOCAL_TIMES_NOTE, localStamp } from '@/lib/format'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const SERVER = {
	id: 'sv1',
	name: 'edge-01',
	status: 'online',
	statusSentence: 'Online.',
	agentVersion: 'v1.6.1',
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	latest: null,
}
const now = new Date().toISOString()
const PAGE = {
	lines: [
		{
			at: now,
			stream: 'stderr',
			text: 'Docker is not available, so this server cannot run apps.',
			container: 'helper',
			level: 'error',
			cursor: '2026-12-03.2',
		},
		{
			at: now,
			stream: 'stderr',
			text: 'Connected to the control server.',
			container: 'helper',
			level: 'info',
			cursor: '2026-12-03.1',
		},
	],
	buckets: [{ at: now, matches: 2, errors: 1 }],
}

/** Answers own-log searches whatever their range; records the queries asked. */
function routes(
	role: Role,
	base: string,
	reply: Reply,
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
) {
	const asked: URLSearchParams[] = []
	mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: { ...ME, user: { ...ME.user, instanceAdmin: true }, workspaces: [{ ...ME.workspaces[0], role }] },
		},
		[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
		[`GET ${W}/servers/sv1`]: { body: SERVER },
		...extra,
	})
	const inner = globalThis.fetch
	vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
		const url = typeof input === 'string' ? input : input.toString()
		const [path, q] = url.split('?')
		if (path === base) {
			asked.push(new URLSearchParams(q))
			return new Response(JSON.stringify(reply.body ?? {}), { status: reply.status ?? 200 })
		}
		return inner(input, init)
	})
	return asked
}

describe("a server's helper log", () => {
	it('is a Logs tab for admins, with the lines, Find and the level filter', async () => {
		const asked = routes('admin', `${W}/servers/sv1/logs`, { body: PAGE })
		renderAt('/w1/servers/sv1/logs')
		const tabs = await screen.findByRole('navigation', { name: 'Server sections' })
		expect(within(tabs).getByRole('link', { name: 'Logs' })).toHaveAttribute('aria-current', 'page')
		const box = await screen.findByRole('log', { name: 'Lines' })
		expect(
			await within(box).findByText('Docker is not available, so this server cannot run apps.'),
		).toBeInTheDocument()
		expect(screen.getByRole('region', { name: 'Helper log' })).toHaveTextContent(/1 error here\./)
		// Every line says its level in words, never by its colour alone.
		expect(within(box).getAllByText('error')).toHaveLength(1)
		expect(within(box).getAllByText('info')).toHaveLength(1)
		await userEvent.click(screen.getByRole('radio', { name: 'Errors' }))
		expect(within(box).queryByText('Connected to the control server.')).not.toBeInTheDocument()
		await userEvent.type(screen.getByRole('searchbox', { name: 'Find in log' }), 'docker{Enter}')
		await waitFor(() => expect(asked.at(-1)?.get('q')).toBe('docker'))
	})

	it('tells the control server when its lines are downloaded, for Activity (#880)', async () => {
		let said: unknown = null
		routes(
			'admin',
			`${W}/servers/sv1/logs`,
			{ body: PAGE },
			{
				[`POST ${W}/servers/sv1/logs/downloaded`]: (b: unknown) => {
					said = b
					return { body: { ok: true } }
				},
			},
		)
		URL.createObjectURL ??= () => 'blob:x'
		URL.revokeObjectURL ??= () => {}
		renderAt('/w1/servers/sv1/logs')
		const box = await screen.findByRole('log', { name: 'Lines' })
		await within(box).findByText('Connected to the control server.')
		await userEvent.click(screen.getByRole('button', { name: 'Copy or download' }))
		await userEvent.click(await screen.findByRole('menuitem', { name: 'Download as a table (.csv)' }))
		await waitFor(() => expect(said).toEqual({ format: 'csv', lines: 2 }))
	})

	it("copies the lines in the viewer's time, under a note that says so (#1792)", async () => {
		routes('admin', `${W}/servers/sv1/logs`, { body: PAGE })
		const writeText = vi.fn(async () => {})
		Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
		renderAt('/w1/servers/sv1/logs')
		const box = await screen.findByRole('log', { name: 'Lines' })
		await within(box).findByText('Connected to the control server.')
		await userEvent.click(screen.getByRole('button', { name: 'Copy or download' }))
		await userEvent.click(await screen.findByRole('menuitem', { name: 'Copy the lines shown' }))
		await waitFor(() => expect(writeText).toHaveBeenCalled())
		const copied = String((writeText.mock.calls[0] as unknown[])[0])
		expect(copied.startsWith(`${LOCAL_TIMES_NOTE()}\n`)).toBe(true)
		expect(copied).toContain(`${localStamp(now)} `)
		expect(copied).toContain('Connected to the control server.')
		expect(copied).not.toContain(now)
	})

	it('is not a tab for developers', async () => {
		routes('developer', `${W}/servers/sv1/logs`, { body: PAGE })
		renderAt('/w1/servers/sv1/settings')
		const tabs = await screen.findByRole('navigation', { name: 'Server sections' })
		expect(within(tabs).queryByRole('link', { name: 'Logs' })).not.toBeInTheDocument()
	})

	it('says to update a helper too old to keep its log', async () => {
		const msg =
			"This server's helper is older than Stackstead 1.6.1, so it keeps no log of its own yet. Update the helper on the server's Settings, Updates; its log starts then."
		routes('owner', `${W}/servers/sv1/logs`, {
			status: 422,
			body: { error: { code: 'invalid', message: msg } },
		})
		renderAt('/w1/servers/sv1/logs')
		expect(await screen.findByText(msg)).toBeInTheDocument()
	})
})

describe("the control server's own log", () => {
	it('is a Logs tab on its page', async () => {
		routes(
			'owner',
			'/api/v1/admin/control/logs',
			{
				body: {
					...PAGE,
					lines: [
						{
							...PAGE.lines[1],
							text: 'Stackstead control server v1.6.1 starting',
							container: 'control server',
						},
					],
				},
			},
			{
				'GET /api/v1/admin/control': {
					body: { primary: 'a.example', hosts: [], publicUrl: 'https://a.example', tls: 'auto' },
				},
				'GET /api/v1/admin/updates': {
					body: { running: 'v1.6.1', channel: 'final', sourceSet: false, days: [], progress: { step: '' } },
				},
			},
		)
		renderAt('/w1/control/logs')
		const box = await screen.findByRole('log', { name: 'Lines' })
		expect(await within(box).findByText('Stackstead control server v1.6.1 starting')).toBeInTheDocument()
		expect(screen.getByRole('heading', { name: /^Control server log/ })).toBeInTheDocument()
	})
})
