// Regressions found in the Phase 1 review (#19): an ended session, leaving
// the workspace on screen, and Add server matching a server by name only.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Server } from '@/api/types'
import { apiError, ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const twoWorkspaces = {
	user: ME.user,
	workspaces: [
		{ id: 'w1', name: 'Harbour & Pine', role: 'admin' },
		{ id: 'w2', name: 'Okafor Bakeries', role: 'viewer' },
	],
}

const server = (id: string, name: string): Server => ({
	id,
	name,
	hostname: name,
	os: 'ubuntu',
	osVersion: '26.04',
	arch: 'amd64',
	agentVersion: '0.1.0',
	cpuCount: 2,
	memTotalBytes: 4 * 1024 ** 3,
	diskTotalBytes: 80 * 1024 ** 3,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online. The helper checked in 3 s ago.',
	latest: null,
})

describe('a session that ends while the dashboard is open', () => {
	it('goes to sign in and remembers the page', async () => {
		// The session was valid when the page opened, then ended (expired, or
		// signed out elsewhere): from then on every request answers 401.
		let ended = false
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': () =>
				ended ? apiError(401, 'unauthenticated', 'Please sign in.') : { body: twoWorkspaces },
			'GET /api/v1/workspaces/w1/servers': () => {
				ended = true
				return apiError(401, 'unauthenticated', 'Please sign in.')
			},
		})
		const router = renderAt('/w1/servers')
		await waitFor(() => expect(router.state.location.pathname).toBe('/signin'))
		expect(router.state.location.search).toEqual({ redirect: '/w1/servers' })
	})

	it('leaves a wrong password on the sign-in page alone', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': apiError(401, 'unauthenticated', 'Please sign in.'),
			'POST /api/v1/auth/login': apiError(401, 'unauthenticated', 'That email and password don’t match.'),
		})
		const router = renderAt('/signin?redirect=%2Fw1')
		await userEvent.type(await screen.findByLabelText('Email'), 'ada@example.com')
		await userEvent.type(screen.getByLabelText('Password'), 'wrong')
		await userEvent.click(screen.getByRole('button', { name: 'Sign in' }))
		expect(await screen.findByText('That email and password don’t match.')).toBeInTheDocument()
		expect(router.state.location.search).toEqual({ redirect: '/w1' })
	})
})

describe('leaving the workspace you are looking at', () => {
	it('lands in another workspace instead of breaking', async () => {
		let left = false
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': () => ({
				body: left ? { ...twoWorkspaces, workspaces: [twoWorkspaces.workspaces[1]] } : twoWorkspaces,
			}),
			'GET /api/v1/workspaces/w1/members': { body: { members: [] } },
			'GET /api/v1/workspaces/w1/invites': { body: { invites: [] } },
			'GET /api/v1/workspaces/w2/servers': { body: { servers: [] } },
			'GET /api/v1/workspaces/w2/activity?limit=5': { body: { items: [] } },
			'POST /api/v1/workspaces/w1/leave': () => {
				left = true
				return { body: { ok: true } }
			},
		})
		const router = renderAt('/w1/settings/people')
		await userEvent.click(await screen.findByRole('button', { name: 'Leave Harbour & Pine' }))
		const dialog = await screen.findByRole('alertdialog')
		await userEvent.type(within(dialog).getByLabelText(/to confirm/), 'Harbour & Pine')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Leave workspace' }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/w2'))
		expect(screen.queryByText(/not answering/)).not.toBeInTheDocument()
	})
})

describe('Add server', () => {
	it('says Connected only for a server that appeared after the command', async () => {
		let joined = false
		const calls = mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: twoWorkspaces },
			'GET /api/v1/workspaces/w1/servers': () => ({
				body: {
					servers: joined ? [server('old', 'app-02'), server('new', 'app-02')] : [server('old', 'app-02')],
				},
			}),
			'POST /api/v1/workspaces/w1/servers/join-codes': {
				body: { code: 'K7QM-4WZP', expiresAt: '2026-11-06T12:00:00Z', command: 'curl … --join K7QM-4WZP' },
			},
		})
		renderAt('/w1/new/server')
		const field = await screen.findByLabelText('Server name')
		await waitFor(() => expect(field).toHaveValue('apps-01'))
		await userEvent.clear(field)
		await userEvent.type(field, 'app-02')
		// v6: the command shows by itself, a new one for the name once typing pauses.
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && (c.body as { name: string }).name === 'app-02')).toBe(
				true,
			),
		)
		expect(await screen.findByText(/this page moves on by itself/)).toBeInTheDocument()
		expect(screen.queryByText(/called in\./)).not.toBeInTheDocument()
		joined = true
		expect(await screen.findByText('app-02 called in.', {}, { timeout: 5000 })).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Open app-02' })).toHaveAttribute('href', '/w1/servers/app-02')
		expect(calls.some((c) => c.method === 'POST')).toBe(true)
	})
})
