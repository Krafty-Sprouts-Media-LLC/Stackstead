// "Where app comes from" (#885): the panel opened from Settings, Code & build.
// Picking an image shows the image and its tag in the panel and changes nothing
// until Save; Deploy now appears only after a save that left an image set; the
// repository rows show owner/name with the branch under it.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const settings = {
	port: 8080,
	health: { kind: 'http', path: '/health', port: 8080, timeout: '5m0s' },
	replicas: 1,
	source: 'repo',
}
const service = (active: 'registry' | 'git', image = 'ghcr.io/hp/booking-api') => ({
	id: 's1',
	name: 'booking-api',
	kind: 'app',
	status: 'running',
	image,
	tag: 'v2.3.1',
	groupId: null,
	environmentId: 'e1',
	projectId: 'p1',
	settings,
	liveSettings: settings,
	createdAt: '2026-11-01T10:00:00Z',
	source: {
		active,
		git: {
			installationId: 42,
			repoId: 7,
			fullName: 'harbourpine/booking',
			dockerfile: 'Dockerfile',
			context: '.',
		},
	},
	sourceAccessLost: false,
})
const projects = [
	{
		id: 'p1',
		name: 'portal',
		createdAt: '2026-11-01T10:00:00Z',
		environments: [
			{
				id: 'e1',
				name: 'production',
				serverId: 'sv1',
				serverName: 'edge-01',
				gitBranch: 'main',
				services: [
					{
						id: 's1',
						name: 'booking-api',
						kind: 'app',
						status: 'running',
						image: 'ghcr.io/hp/booking-api',
						tag: 'v2.3.1',
						groupId: null,
					},
				],
			},
		],
	},
]

function api(active: 'registry' | 'git', extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/services/s1`]: { body: service(active) },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/services/s1/addresses`]: { body: { addresses: [] } },
		[`GET ${W}/services/s1/variables`]: { body: { variables: [] } },
		[`GET ${W}/environments/e1/variables`]: { body: { variables: [] } },
		[`GET ${W}/github/repositories`]: {
			body: {
				repositories: [
					{
						installationId: 42,
						repoId: 7,
						fullName: 'harbourpine/booking',
						defaultBranch: 'main',
						private: true,
					},
				],
			},
		},
		[`PATCH ${W}/services/s1/settings`]: { body: {} },
		[`PUT ${W}/services/s1/source/active`]: { body: {} },
		...extra,
	})
}

/** Opens the Source panel from Settings, Code & build. */
async function openPanel() {
	renderAt('/w1/apps/p1/settings?sec=code')
	await userEvent.click(await screen.findByRole('button', { name: 'Change Comes from' }))
	return screen.findByRole('dialog')
}

describe('Where app comes from', () => {
	it('picking an image shows its image and tag, and changes nothing until Save', async () => {
		const calls = api('git')
		const panel = await openPanel()
		await userEvent.click(within(panel).getByLabelText('A ready-made image'))
		expect(within(panel).getByRole('textbox', { name: 'Image' })).toHaveValue('ghcr.io/hp/booking-api')
		expect(within(panel).getByLabelText('Version (tag)')).toHaveValue('v2.3.1')
		expect(calls.some((c) => c.method === 'PUT' && c.path.endsWith('/source/active'))).toBe(false)
		expect(within(panel).queryByRole('button', { name: 'Deploy now' })).not.toBeInTheDocument()
	})

	it('Save sends the image and tag, switches the source, and then offers Deploy now', async () => {
		const calls = api('git')
		const panel = await openPanel()
		await userEvent.click(within(panel).getByLabelText('A ready-made image'))
		await userEvent.click(within(panel).getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(
				calls.find((c) => c.method === 'PATCH' && c.path.endsWith('/services/s1/settings'))?.body,
			).toEqual({
				image: 'ghcr.io/hp/booking-api',
				tag: 'v2.3.1',
			}),
		)
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/source/active'))?.body).toEqual({
				to: 'registry',
			}),
		)
		expect(await within(panel).findByRole('button', { name: 'Deploy now' })).toBeInTheDocument()
	})

	it('Save is off, and Deploy now never appears, while no image is set', async () => {
		api('git', {
			[`GET ${W}/services/s1`]: { body: service('git', '') },
		})
		const panel = await openPanel()
		await userEvent.click(within(panel).getByLabelText('A ready-made image'))
		await userEvent.clear(within(panel).getByRole('textbox', { name: 'Image' }))
		expect(within(panel).getByRole('button', { name: 'Save' })).toBeDisabled()
		expect(within(panel).queryByRole('button', { name: 'Deploy now' })).not.toBeInTheDocument()
	})

	it('repository rows show owner/name with the branch under it', async () => {
		api('git')
		const panel = await openPanel()
		const row = await within(panel).findByRole('button', { name: /harbourpine\/booking/ })
		expect(within(row).getByText('harbourpine/booking')).toBeInTheDocument()
		expect(within(row).getByText('main')).toBeInTheDocument()
	})

	it('a pinned tag is also said short beside its field (#1014)', async () => {
		api('git', {
			[`GET ${W}/services/s1`]: {
				body: {
					...service('git'),
					tag: '8@sha256:56a1737794e36c3ebe8a4544a8ab421af3ab1a6488fb2238aec228c404933fed',
				},
			},
		})
		const panel = await openPanel()
		await userEvent.click(within(panel).getByLabelText('A ready-made image'))
		expect(within(panel).getByText('8 · 56a1737')).toBeInTheDocument()
	})
})
