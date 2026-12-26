// Whether AI clients may connect to this installation at all: an instance admin's switch, in the
// control server's Settings. The page a workspace connects them on is routes/ai/ai.test.tsx.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

const W = '/api/v1/workspaces/w1'

describe('AI clients on the installation', () => {
	it('an instance admin switches MCP for the installation', async () => {
		const calls = mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/mcp`]: {
				body: {
					enabled: true,
					installationEnabled: true,
					address: 'https://panel.example.com/mcp',
					canSwitch: true,
				},
			},
			'PUT /api/v1/platform/mcp': { body: { enabled: false } },
		})
		renderAt('/w1/control/settings?sec=ai')
		const panel = await screen.findByRole('region', { name: 'AI for the installation' })
		await userEvent.click(within(panel).getByRole('switch', { name: 'MCP on this installation' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path === '/api/v1/platform/mcp')?.body).toEqual({
				enabled: false,
			}),
		)
	})
})
