// The installation's own Activity (#1331): a tab of the control server's page
// for instance admins, between Logs and Settings, with a filter by kind.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => {
	localStorage.clear()
	vi.unstubAllGlobals()
})

const at = new Date(Date.now() - 3600_000).toISOString()
const UPDATE = {
	id: 2,
	at,
	actorKind: 'system',
	actorLabel: 'Stackstead',
	action: 'platform.update.result',
	targetKind: '',
	targetId: '',
	summary: 'Updated Stackstead to 1.10.0',
	tag: '',
	detail: null,
}
const READ = {
	...UPDATE,
	id: 1,
	actorKind: 'person',
	actorLabel: 'k@example.com',
	action: 'log.control.read',
	summary: "Read the control server's log",
}

function world(instanceAdmin: boolean) {
	const asked: string[] = []
	mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin } } },
		'GET /api/v1/admin/control': {
			body: { primary: 'a.example', hosts: [], publicUrl: 'https://a.example', tls: 'auto' },
		},
		'GET /api/v1/admin/updates': {
			body: { running: 'v1.10.0', channel: 'final', ownStorage: false, days: [], progress: { step: '' } },
		},
	})
	const inner = globalThis.fetch
	vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
		const url = typeof input === 'string' ? input : input.toString()
		const [path, q] = url.split('?')
		if (path === '/api/v1/admin/activity') {
			const kind = new URLSearchParams(q).get('kind') ?? ''
			asked.push(kind)
			const items = kind === '' ? [UPDATE, READ] : kind === 'logs' ? [READ] : []
			return new Response(JSON.stringify({ items }), { status: 200 })
		}
		return inner(input, init)
	})
	return asked
}

describe("the installation's Activity", () => {
	it('is a tab between Logs and Settings, with every kind and a filter', async () => {
		const asked = world(true)
		renderAt('/w1/control/activity')
		const tabs = await screen.findByRole('navigation', { name: 'Control server sections' })
		expect(
			within(tabs)
				.getAllByRole('link')
				.map((a) => a.textContent),
		).toEqual(['Overview', 'Logs', 'Activity', 'Settings'])
		const table = await screen.findByRole('table', { name: "This installation's Activity" })
		expect(await within(table).findByText(/updated Stackstead to 1.10.0/)).toBeInTheDocument()
		expect(within(table).getByText(/read the control server's log/)).toBeInTheDocument()
		expect(screen.getByText(/Only instance admins see this/)).toBeInTheDocument()

		await userEvent.click(screen.getByRole('radio', { name: 'Log reads' }))
		await waitFor(() => expect(asked).toContain('logs'))
		await waitFor(() => expect(within(table).queryByText(/updated Stackstead/)).not.toBeInTheDocument())

		await userEvent.click(screen.getByRole('radio', { name: 'Address' }))
		expect(
			await screen.findByText('Nothing of this kind has happened to this installation yet.'),
		).toBeInTheDocument()
	})

	it('is not there for someone who is not an instance admin', async () => {
		world(false)
		renderAt('/w1/control/activity')
		await waitFor(() =>
			expect(screen.queryByRole('table', { name: "This installation's Activity" })).not.toBeInTheDocument(),
		)
		expect(screen.queryByRole('navigation', { name: 'Control server sections' })).not.toBeInTheDocument()
	})
})
