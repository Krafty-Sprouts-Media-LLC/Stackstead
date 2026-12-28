// A server's Terminal tab (Phase 9, task 5): owners only, under one plain
// warning; not offered to anyone else.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Role } from '@/api/types'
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
const SERVER = {
	id: 'sv1',
	name: 'apps-01',
	hostname: 'apps-01.example',
	os: 'Ubuntu',
	osVersion: '24.04',
	arch: 'amd64',
	agentVersion: '0.9.0',
	cpuCount: 4,
	memTotalBytes: 8 * 2 ** 30,
	diskTotalBytes: 160 * 2 ** 30,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online.',
	latest: null,
}

function api(role: Role) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, workspaces: [{ ...ME.workspaces[0], role }] } },
		[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
		[`GET ${W}/servers/sv1`]: { body: SERVER },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
	})
}

describe("a server's Terminal tab", () => {
	it('shows an owner the warning and opens a shell on the server', async () => {
		api('owner')
		renderAt('/w1/servers/apps-01/terminal')
		expect(
			await screen.findByText(
				'This is the server itself, under every app on it. What you do here goes around Stackstead, and nothing undoes it. Owners only.',
			),
		).toBeInTheDocument()
		const s = await waitFor(() => FakeSocket.last())
		expect(s.url).toContain('/terminals?server=sv1')
		s.emit({ type: 'opened', as: 'stackstead', closesAfter: 900 })
		expect(await screen.findByText(/Connected · closes after 15 minutes without input/)).toBeInTheDocument()
		expect(screen.getByText(/^Everything typed here is written to Activity\./)).toBeInTheDocument()
	})

	it('the first line names the real user the shell runs as, and says Type help', async () => {
		api('owner')
		renderAt('/w1/servers/apps-01/terminal')
		await screen.findByText(/^Everything typed here/)
		;(await waitFor(() => FakeSocket.last())).emit({
			type: 'opened',
			as: 'stackstead-term',
			closesAfter: 900,
		})
		await waitFor(() =>
			expect(screenLog.written).toContain('A shell on apps-01 as the stackstead-term user. Type help.'),
		)
	})

	it('a command to try is typed at the prompt, not run; Clear empties the screen', async () => {
		api('owner')
		renderAt('/w1/servers/apps-01/terminal')
		await screen.findByText(/^Everything typed here/)
		;(await waitFor(() => FakeSocket.last())).emit({ type: 'opened', as: 'stackstead', closesAfter: 900 })
		await screen.findByText(/Connected · closes after/)
		await waitFor(() => expect(screenLog.written).toContain('A shell on'))
		await userEvent.click(screen.getByRole('button', { name: /^df -h/ }))
		expect(screenLog.pasted).toEqual(['df -h'])
		expect(FakeSocket.last().sent).not.toContainEqual(expect.objectContaining({ data: 'df -h\r' }))
		await userEvent.click(screen.getByRole('button', { name: 'Clear' }))
		expect(screenLog.cleared).toBe(1)
	})

	it('an ended session says Session ended, with End gone and the reason under the bar', async () => {
		api('owner')
		renderAt('/w1/servers/apps-01/terminal')
		await screen.findByText(/^Everything typed here/)
		const sock = await waitFor(() => FakeSocket.last())
		sock.emit({ type: 'opened', as: 'stackstead', closesAfter: 900 })
		await screen.findByText(/Connected · closes after/)
		sock.emit({ type: 'closed', reason: 'idle', words: 'The session closed after 15 minutes without input.' })
		expect(await screen.findByText(/Session ended/)).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'End' })).not.toBeInTheDocument()
		expect(screen.getByRole('status')).toHaveTextContent('The session closed after 15 minutes without input.')
	})

	it('is not offered to an admin', async () => {
		api('admin')
		renderAt('/w1/servers/apps-01')
		const tabs = await screen.findByRole('navigation', { name: 'Server sections' })
		expect(within(tabs).queryByRole('link', { name: 'Terminal' })).not.toBeInTheDocument()
		expect(FakeSocket.all).toHaveLength(0)
	})
})

it('stays open when one read of the server fails (#2425)', async () => {
	let down = false
	const calls = mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
		[`GET ${W}/servers/sv1`]: () =>
			down
				? { status: 500, body: { error: { code: 'internal', message: 'Something went wrong.' } } }
				: { body: SERVER },
	})
	renderAt('/w1/servers/apps-01/terminal')
	const s = await waitFor(() => FakeSocket.last())
	s.emit({ type: 'opened', as: 'stackstead', closesAfter: 900 })
	await screen.findByText(/^Connected/)
	down = true
	const reads = () => calls.filter((c) => c.path === `${W}/servers/sv1`).length
	const before = reads()
	window.dispatchEvent(new Event('visibilitychange'))
	await waitFor(() => expect(reads()).toBeGreaterThan(before))
	await new Promise((r) => setTimeout(r, 100))
	expect(screen.getByText(/^Connected/)).toBeInTheDocument()
})
