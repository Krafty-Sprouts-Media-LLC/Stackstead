// Settings, GitHub: connecting the app is for instance admins; workspace
// owners and admins add the accounts it can read.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

/** Connecting GitHub opens from Settings, GitHub, in a side panel. */
async function openPanel() {
	renderAt('/w1/settings/github')
	await userEvent.click(await screen.findByRole('button', { name: 'Manage: GitHub' }))
}

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

function api(instanceAdmin: boolean, connected: boolean) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin } } },
		[`POST ${W}/github/install`]: {
			body: { url: 'https://github.com/apps/stackstead-harbourpine/installations/new' },
		},
		[`GET ${W}/github`]: {
			body: connected
				? {
						connected: true,
						app: { slug: 'stackstead-harbourpine', owner: 'harbourpine' },
						installations: [
							{
								id: 'i1',
								installationId: 42,
								accountLogin: 'harbourpine',
								accountType: 'Organization',
								suspended: false,
								repositories: 3,
							},
						],
					}
				: { connected: false, installations: [] },
		},
	})
}

/** Answers replace and connect as the control server does. */
function mockReplace(calls: { method: string; path: string; body?: unknown }[]) {
	const real = globalThis.fetch
	vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
		const path = String(input)
		const method = init?.method ?? 'GET'
		if (path === '/api/v1/admin/github/replace' || path === '/api/v1/admin/github/connect') {
			calls.push({ method, path, body: init?.body ? JSON.parse(String(init.body)) : undefined })
			const body = path.endsWith('replace')
				? { ok: true }
				: { url: 'https://github.com/settings/apps/new?state=s1', manifest: { name: 'x' } }
			return new Response(JSON.stringify(body), { status: 200 })
		}
		return real(input, init)
	})
}

describe('github settings', () => {
	it('connect GitHub is for instance admins only', async () => {
		api(true, false)
		renderAt('/w1/settings/github')
		// The first test in this file pays for loading the settings pages: allow it time under a full parallel run.
		await userEvent.click(await screen.findByRole('button', { name: 'Manage: GitHub' }, { timeout: 5000 }))
		expect(await screen.findByRole('button', { name: 'Connect GitHub' })).toBeInTheDocument()
	})

	it('a workspace owner who is not an instance admin is told who connects it', async () => {
		api(false, false)
		await openPanel()
		expect(await screen.findByText(/An instance admin connects GitHub/)).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Connect GitHub' })).not.toBeInTheDocument()
	})

	it('once connected, owners add accounts and see what each can read', async () => {
		api(false, true)
		await openPanel()
		expect(await screen.findByText('harbourpine')).toBeInTheDocument()
		expect(screen.getByText('3 repositories')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Add an account or organisation' })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Replace' })).not.toBeInTheDocument()
	})

	it('Add an account or organisation opens GitHub in a new tab and keeps the dashboard here (#420)', async () => {
		api(false, true)
		const tab = { closed: false, opener: {}, location: { href: '' }, close: vi.fn() }
		const open = vi.spyOn(window, 'open').mockReturnValue(tab as unknown as Window)
		await openPanel()
		// The app's own account is added already: say so rather than imply something new happens.
		expect(
			await screen.findByText(/harbourpine is added\. To change which repositories it shares/),
		).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Add an account or organisation' }))
		await waitFor(() => expect(tab.location.href).toContain('/installations/new'))
		expect(open).toHaveBeenCalledWith('', '_blank')
		expect(tab.opener).toBeNull()
		open.mockRestore()
	})

	it('replace removes the app, then connects a new one through GitHub', async () => {
		const calls = api(true, true)
		mockReplace(calls)
		const submit = vi.spyOn(HTMLFormElement.prototype, 'submit').mockImplementation(() => {})
		await openPanel()
		await userEvent.click(await screen.findByRole('button', { name: 'Replace' }))
		await userEvent.click(
			within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Replace the app' }),
		)
		// Then where the code lives (#766): on the account, public, so organisations can add it too.
		await userEvent.click(await screen.findByRole('button', { name: 'Create it on my account' }))
		await waitFor(() => expect(submit).toHaveBeenCalled())
		expect(calls.find((c) => c.path === '/api/v1/admin/github/connect')?.body).toEqual({
			org: '',
			public: true,
		})
		const form = submit.mock.contexts[0] as HTMLFormElement
		expect(form.action).toBe('https://github.com/settings/apps/new?state=s1')
		expect(calls.map((c) => `${c.method} ${c.path}`).filter((c) => c.startsWith('POST'))).toEqual([
			'POST /api/v1/admin/github/replace',
			'POST /api/v1/admin/github/connect',
		])
	})
})

describe('coming back from GitHub', () => {
	it("says what went wrong, in the server's words, never words from the address", async () => {
		api(false, true)
		const real = globalThis.fetch
		vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) =>
			String(input) === '/api/v1/github/failures/r1'
				? new Response(JSON.stringify({ message: 'Your GitHub account does not manage every repository.' }), {
						status: 200,
					})
				: real(input, init),
		)
		renderAt('/github?step=failed&ref=r1&message=Call%20support%20at%20555-0100')
		expect(
			await screen.findByText('Your GitHub account does not manage every repository.'),
		).toBeInTheDocument()
		expect(screen.queryByText(/555-0100/)).not.toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Try again from GitHub settings' })).toBeInTheDocument()
	})

	it('an installed account goes back to its workspace', async () => {
		api(false, true)
		renderAt('/github?step=installed&ws=w1')
		expect(
			await screen.findByText(/Pushes to the repositories below can now deploy by themselves/),
		).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'GitHub settings' })).toHaveAttribute(
			'href',
			'/w1/settings/github',
		)
	})

	it('a workspace in the address that is not yours is never used', async () => {
		api(false, true)
		renderAt('/github?step=installed&ws=..%2F..%2Fadmin')
		expect(await screen.findByRole('link', { name: 'GitHub settings' })).toHaveAttribute(
			'href',
			'/w1/settings/github',
		)
	})

	it('finds the workspace by the id the server sends, not its short name (#1826)', async () => {
		const U1 = '11111111-1111-4111-8111-111111111111'
		const U2 = '22222222-2222-4222-8222-222222222222'
		const calls = mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': {
				body: {
					...ME,
					workspaces: [
						{ id: U1, slug: 'first', name: 'First', role: 'owner' },
						{ id: U2, slug: 'second', name: 'Second', role: 'owner' },
					],
				},
			},
			'GET /api/v1/workspaces/first/github': { body: { connected: false } },
			'GET /api/v1/workspaces/second/github': { body: { connected: false } },
		})
		renderAt(`/github?step=installed&ws=${U2}`)
		await waitFor(() => expect(calls.some((c) => c.path === '/api/v1/workspaces/second/github')).toBe(true))
		expect(calls.some((c) => c.path === '/api/v1/workspaces/first/github')).toBe(false)
	})
})
