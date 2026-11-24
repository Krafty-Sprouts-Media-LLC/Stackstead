// Tests for Add a server, v6 (redesign/v6/views/servers.js VIEWS.joinServer):
// the next free name is offered, and what the server cannot do yet (choosing
// what the machine will do) is shown greyed and marked Coming soon.
import { screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

describe('Add a server', () => {
	it('offers the next free name and shows what it will do as coming soon', async () => {
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/servers`]: { body: { servers: [{ id: 's1', name: 'apps-01', status: 'online' }] } },
			[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		})
		renderAt('/w1/new/server')
		expect(
			await screen.findByRole('heading', { level: 2, name: 'Name it, and what it will do' }),
		).toBeInTheDocument()
		expect(await screen.findByLabelText('Server name')).toHaveValue('apps-02')
		expect(screen.getByRole('radiogroup', { name: 'What it will do' })).toBeInTheDocument()
		expect(screen.getByText('Coming soon')).toBeInTheDocument()
	})
})
