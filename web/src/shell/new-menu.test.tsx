// Tests for the New menu: what fits the page comes first, what a person may
// not make is greyed with who can, what needs a server first says so, and
// each item opens its dialog or its page.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Role } from '@/api/types'
import { ME, mockApi, renderAt } from '@/test/app'
import { newItems } from './new-menu'

afterEach(() => localStorage.clear())

describe('newItems', () => {
	it('inside a project, Service comes first with the project chosen', () => {
		const items = newItems({
			role: 'owner',
			serverCount: 1,
			inProject: { name: 'Customer Portal', envId: 'e1' },
		})
		expect(items[0]).toMatchObject({ id: 'service', line: expect.stringContaining('Customer Portal') })
		expect(items.map((i) => i.id)).toContain('compose')
	})

	it('a developer sees Server, Project and Person greyed with who can', () => {
		const items = newItems({ role: 'developer', serverCount: 1 })
		const by = (id: string) => items.find((i) => i.id === id)
		expect(by('server')?.disabled).toBe('Owners and admins add servers.')
		expect(by('project')?.disabled).toBe('Owners and admins make projects.')
		expect(by('person')?.disabled).toBe('Owners and admins invite people.')
		expect(by('service')?.disabled).toBeUndefined()
		expect(by('compose')).toBeUndefined()
	})

	it('with no server yet, Service and Database say to join one first', () => {
		const items = newItems({ role: 'owner', serverCount: 0 })
		expect(items.find((i) => i.id === 'service')?.disabled).toBe('Join a server first.')
		expect(items.find((i) => i.id === 'database')?.disabled).toBe('Join a server first.')
		expect(items.find((i) => i.id === 'server')?.disabled).toBeUndefined()
	})
})

const W = '/api/v1/workspaces/w1'

function api(role: Role, servers: unknown[] = []) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/servers`]: { body: { servers } },
		[`GET ${W}/projects`]: { body: { projects: [] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
	})
}

describe('the New menu', () => {
	it('opens from the sidebar, and Server opens adding a server', async () => {
		api('owner')
		const router = renderAt('/w/w1')
		await userEvent.click(await screen.findByRole('button', { name: /^New/ }))
		const menu = await screen.findByRole('menu', { name: 'New' })
		await userEvent.click(within(menu).getByRole('menuitem', { name: /Server/ }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/w/w1/new/server'))
		expect(await screen.findByRole('heading', { level: 1, name: 'Add a server' })).toBeInTheDocument()
	})

	it('a greyed item says who can', async () => {
		api('developer', [{ id: 'sv1', name: 'edge-01', status: 'online' }])
		renderAt('/w/w1')
		await userEvent.click(await screen.findByRole('button', { name: /^New/ }))
		const menu = await screen.findByRole('menu', { name: 'New' })
		const server = within(menu).getByRole('menuitem', { name: /Server/ })
		expect(server).toHaveAttribute('aria-disabled', 'true')
		expect(within(server).getByText('Owners and admins add servers.')).toBeInTheDocument()
	})
})
