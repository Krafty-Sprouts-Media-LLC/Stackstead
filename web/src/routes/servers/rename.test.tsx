// Renaming a server from its Settings (#1920): the page moves to the new
// name, on the same section, instead of staying on an address no server has.
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const GiB = 2 ** 30
const base = {
	id: 'sv1',
	hostname: 'edge-01.example',
	os: 'Ubuntu',
	osVersion: '24.04',
	arch: 'amd64',
	agentVersion: '0.4.1',
	cpuCount: 4,
	memTotalBytes: 8 * GiB,
	diskTotalBytes: 100 * GiB,
	lastSeenAt: new Date().toISOString(),
	createdAt: '2026-11-01T10:00:00Z',
	status: 'online',
	statusSentence: 'Online.',
	latest: null,
}

describe('renaming a server', () => {
	it('moves the page to the new name, on the same section', async () => {
		let name = 'biokposerver'
		const notFound = (n: string) => ({
			status: 404,
			body: { error: { code: 'not_found', message: `No server ${n}.` } },
		})
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/servers`]: () => ({ body: { servers: [{ ...base, name }] } }),
			[`GET ${W}/servers/sv1`]: () => ({ body: { ...base, name } }),
			[`GET ${W}/servers/biokposerver`]: notFound('biokposerver'),
			[`PATCH ${W}/servers/sv1`]: (b) => {
				name = (b as { name: string }).name
				return { body: { ok: true } }
			},
		})
		const router = renderAt('/w1/servers/biokposerver/settings?sec=danger')
		await userEvent.click(await screen.findByRole('button', { name: 'Change Rename the server' }))
		const box = await screen.findByRole('textbox', { name: 'Rename the server' })
		await userEvent.clear(box)
		await userEvent.type(box, 'biokpo')
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await screen.findByRole('heading', { level: 1, name: /^biokpo/ })
		expect(router.state.location.pathname).toBe('/w1/servers/biokpo/settings')
		expect(router.state.location.search).toMatchObject({ sec: 'danger' })
		expect(screen.queryByText('Server not found')).not.toBeInTheDocument()
	})
})
