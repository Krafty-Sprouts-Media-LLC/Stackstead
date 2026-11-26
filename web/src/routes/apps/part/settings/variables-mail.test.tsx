// An app part's "Send email through the workspace's mail" (Phase 10, mail,
// task 4): its line, the switch, the app's own mail variable replacing the
// workspace's, and a workspace with no key for apps.
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const settings = {
	port: 8080,
	health: { kind: 'http', path: '/health', port: 8080, timeout: '5m0s' },
	replicas: 1,
}
const service = (active: 'registry' | 'git') => ({
	id: 's1',
	name: 'booking-api',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/hp/booking-api',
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

function api(
	svc: () => object = () => service('registry'),
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/projects`]: { body: { projects } },
		[`GET ${W}/services/s1`]: () => ({ body: svc() }),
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
		...extra,
	})
}

const MAIL = {
	on: false,
	ready: true,
	provider: 'ZeptoMail',
	from: 'noreply@kraftysprouts.com',
	framework: 'laravel',
	own: [] as string[],
	line: 'ZeptoMail, from noreply@kraftysprouts.com. Takes effect at its next deploy.',
}

describe('Send email through the workspace’s mail', () => {
	it('says where mail would come from, and the switch turns it on for the next deploy', async () => {
		let on = false
		const calls = api(undefined, {
			[`GET ${W}/services/s1/mail`]: () => ({ body: { ...MAIL, on } }),
			[`PUT ${W}/services/s1/mail`]: (b) => {
				on = (b as { on: boolean }).on
				return { body: { ok: true, on } }
			},
		})
		renderAt('/w1/apps/p1/settings?part=s1&sec=variables')
		const sw = await screen.findByRole('switch', { name: 'Send email through the workspace’s mail' })
		expect(
			screen.getByText('ZeptoMail, from noreply@kraftysprouts.com. Takes effect at its next deploy.'),
		).toBeInTheDocument()
		await userEvent.click(sw)
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/services/s1/mail'))?.body).toEqual({
				on: true,
			}),
		)
		await waitFor(() => expect(sw).toBeChecked())
	})

	it('an app that sets its own mail variable keeps it, and the line says so', async () => {
		api(undefined, {
			[`GET ${W}/services/s1/mail`]: {
				body: {
					...MAIL,
					on: true,
					own: ['MAIL_HOST'],
					line: 'portal sets its own mail settings; the workspace’s are not used.',
				},
			},
		})
		renderAt('/w1/apps/p1/settings?part=s1&sec=variables')
		expect(
			await screen.findByText('portal sets its own mail settings; the workspace’s are not used.'),
		).toBeInTheDocument()
		expect(screen.getByText('MAIL_HOST', { selector: 'span' }).closest('p')).toHaveTextContent(
			'Your MAIL_HOST replaces the workspace’s.',
		)
	})

	it('without a key for apps the switch is off and points to Settings, Mail', async () => {
		api(undefined, {
			[`GET ${W}/services/s1/mail`]: {
				body: { ...MAIL, ready: false, line: 'Add a key for apps in Settings, Mail' },
			},
		})
		renderAt('/w1/apps/p1/settings?part=s1&sec=variables')
		expect(
			await screen.findByRole('switch', { name: 'Send email through the workspace’s mail' }),
		).toHaveAttribute('aria-disabled', 'true')
		expect(screen.getByRole('link', { name: 'Settings, Mail' })).toHaveAttribute('href', '/w1/settings/mail')
	})
})
