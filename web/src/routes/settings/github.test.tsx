// Settings, GitHub: connecting the app is for instance admins; workspace
// owners and admins add the accounts it can read.
import { screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

function api(instanceAdmin: boolean, connected: boolean) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin } } },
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

describe('github settings', () => {
	it('connect GitHub is for instance admins only', async () => {
		api(true, false)
		const first = renderAt('/w/w1/settings?tab=github')
		expect(await screen.findByRole('button', { name: 'Connect GitHub' })).toBeInTheDocument()
		first.history.destroy()
	})

	it('a workspace owner who is not an instance admin is told who connects it', async () => {
		api(false, false)
		renderAt('/w/w1/settings?tab=github')
		expect(await screen.findByText(/An instance admin connects GitHub/)).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Connect GitHub' })).not.toBeInTheDocument()
	})

	it('once connected, owners add accounts and see what each can read', async () => {
		api(false, true)
		renderAt('/w/w1/settings?tab=github')
		expect(await screen.findByText('harbourpine')).toBeInTheDocument()
		expect(screen.getByText('3 repositories')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Add an account or organisation' })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Replace' })).not.toBeInTheDocument()
	})
})
