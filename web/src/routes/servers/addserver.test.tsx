// Tests for Add a server, v10 (redesign/v10 core/views/servers.js VIEWS.joinServer):
// the next free name is offered; what the server cannot do yet (choosing what
// the machine will do) is left out, not drawn as Coming soon.
import { screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

describe('Add a server', () => {
	it('offers the next free name and draws nothing that is not built', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/servers`]: { body: { servers: [{ id: 's1', name: 'apps-01', status: 'online' }] } },
			[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		})
		renderAt('/w1/new/server')
		expect(await screen.findByRole('heading', { level: 2, name: 'Server details' })).toBeInTheDocument()
		expect(await screen.findByLabelText('Server name')).toHaveValue('apps-02')
		expect(screen.queryByRole('radiogroup', { name: 'What it will do' })).not.toBeInTheDocument()
		expect(screen.queryByText('Coming soon')).not.toBeInTheDocument()
	})

	it('shows the command at once, then the way on when the server calls in', async () => {
		let called = false
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/servers`]: () => ({
				body: { servers: called ? [{ id: 's9', name: 'apps-01', status: 'online' }] : [] },
			}),
			[`POST ${W}/servers/join-codes`]: () => {
				setTimeout(() => {
					called = true
				})
				return {
					body: { command: 'curl https://x/join/AB | sudo sh', expiresAt: '2026-12-23T11:00:00Z' },
				}
			},
			[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		})
		renderAt('/w1/new/server')
		expect(await screen.findByText('curl https://x/join/AB | sudo sh')).toBeInTheDocument()
		const steps = screen.getByRole('list', { name: 'Progress' })
		expect(steps.querySelector('[aria-current="step"]')).toHaveTextContent('Run the command')
		expect(await screen.findByText('apps-01 called in.', {}, { timeout: 4500 })).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Add its first app' })).toHaveAttribute(
			'href',
			'/w1/new/app?server=s9',
		)
		expect(steps.querySelector('[aria-current="step"]')).toBeNull()
	})
})
