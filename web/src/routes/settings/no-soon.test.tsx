// What is not built is not drawn: no Settings page, of the workspace, a server or the
// control server, shows "Coming soon" in any group.
import { screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { CONTROL_SECTIONS } from '@/routes/settings/ws/ControlServerSettings'
import { WORKSPACE_SECTIONS } from '@/routes/settings/ws/WorkspaceSettings'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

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

function api() {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin: true } } },
		[`GET ${W}/servers`]: { body: { servers: [SERVER] } },
		[`GET ${W}/servers/sv1`]: { body: SERVER },
		[`GET ${W}/alerts/count`]: { body: { open: 0, outage: 0 } },
		'GET /api/v1/admin/control': {
			body: { primary: 'a.example', hosts: ['a.example'], publicUrl: 'https://a.example', tls: 'auto' },
		},
		'GET /api/v1/admin/updates': {
			body: { running: 'v0.3.0', channel: 'final', sourceSet: false, days: [], progress: { step: '' } },
		},
	})
}

describe('Settings pages', () => {
	for (const sec of WORKSPACE_SECTIONS)
		it(`the workspace's ${sec} shows no "Coming soon"`, async () => {
			api()
			renderAt(`/w1/settings/${sec}`)
			await waitFor(() => expect(document.querySelector('section[data-sec], h1')).not.toBeNull())
			await screen.findByRole('heading', { level: 1 })
			expect(screen.queryByText(/Coming soon/)).not.toBeInTheDocument()
		})

	for (const sec of CONTROL_SECTIONS)
		it(`the control server's ${sec} shows no "Coming soon"`, async () => {
			api()
			renderAt(`/w1/control/settings?sec=${sec}`)
			await screen.findAllByRole('region')
			expect(screen.queryByText(/Coming soon/)).not.toBeInTheDocument()
		})

	it('a server\'s Settings show no "Coming soon"', async () => {
		api()
		renderAt('/w1/servers/sv1/settings')
		await screen.findByRole('navigation', { name: 'Groups' })
		expect(screen.queryByText(/Coming soon/)).not.toBeInTheDocument()
	})
})
