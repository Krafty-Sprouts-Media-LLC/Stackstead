// Settings, AI clients (Phase 7, redesign/v3/ai-clients-2.html): MCP off
// says who can turn it on, a new key is shown once with the Claude Code
// line, logs are off unless ticked, the keys list, the workspace switch and
// whose calls each person sees; and the installation switch.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

/** AI clients live under Settings, Your account, in a side panel. */
async function aiClients() {
	renderAt('/w1/settings/account')
	await userEvent.click(await screen.findByRole('button', { name: 'Manage: AI clients' }))
}

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const as = (role: string) => ({ ...ME, workspaces: [{ ...ME.workspaces[0], role }] })
const ADDRESS = 'https://panel.example.com/mcp'
const state = (enabled: boolean, canSwitch: boolean) => ({
	body: { enabled, installationEnabled: true, address: ADDRESS, canSwitch },
})
const KEY = {
	id: 'k1',
	userId: 'u1',
	name: 'Claude Code on my laptop',
	scope: 'mcp',
	targetId: null,
	expiresAt: '2027-02-10T10:00:00Z',
	lastUsedAt: '2026-11-20T08:00:00Z',
	createdAt: '2026-11-12T10:00:00Z',
	allProjects: false,
	projectIds: ['p1'],
	logs: true,
}
const PERSONAL = {
	...KEY,
	id: 't9',
	name: 'cli',
	scope: 'personal',
	allProjects: false,
	projectIds: [],
	logs: false,
}
const PROJECTS = {
	body: {
		projects: [
			{ id: 'p1', name: 'Shop', createdAt: '2026-11-01T10:00:00Z', environments: [] },
			{ id: 'p2', name: 'Blog', createdAt: '2026-11-01T10:00:00Z', environments: [] },
		],
	},
}
const CALL = (person: string, tool: string, result: string, reason = '') => ({
	id: `${person}-${tool}`,
	at: '2026-11-20T08:12:00Z',
	person,
	key: 'Claude Code',
	client: 'claude-code',
	tool,
	targetKind: 'service',
	target: 'booking-api',
	result,
	reason,
	durationMs: 40,
})

function api(role: string, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role) },
		[`GET ${W}/tokens`]: { body: { tokens: [KEY, PERSONAL] } },
		[`GET ${W}/projects`]: PROJECTS,
		[`GET ${W}/mcp`]: state(true, role === 'owner' || role === 'admin'),
		[`GET ${W}/mcp/calls`]: { body: { calls: [] } },
		...extra,
	})
}

describe('AI clients', () => {
	it('MCP off says ask an owner', async () => {
		api('developer', { [`GET ${W}/mcp`]: state(false, false) })
		await aiClients()
		expect(await screen.findByText('Ask an owner to turn on AI clients.')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Make the key' })).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /Turn on/ })).not.toBeInTheDocument()
	})

	it('keys and calls stay when MCP is off, so a key can still be revoked', async () => {
		api('owner', {
			[`GET ${W}/mcp`]: state(false, true),
			[`GET ${W}/mcp/calls`]: {
				body: {
					calls: [
						{
							...CALL('ada@example.com', 'uptime', 'refused', 'MCP is off in this workspace; ask an owner.'),
							key: '',
						},
					],
				},
			},
		})
		await aiClients()
		const row = (await screen.findByText('Claude Code on my laptop')).closest('li') as HTMLElement
		expect(within(row).getByRole('button', { name: 'Revoke Claude Code on my laptop' })).toBeInTheDocument()
		expect(await screen.findByText(/A deleted key/)).toBeInTheDocument()
		expect(screen.queryByRole('form', { name: 'Make a key' })).not.toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Turn on for the workspace' })).toBeInTheDocument()
		const sheet = within(screen.getByRole('dialog', { name: 'AI clients' }))
		expect(sheet.getAllByText('Off')).toHaveLength(1)
		expect(screen.queryByRole('button', { name: 'Make a key' })).not.toBeInTheDocument()
	})

	it('making a key shows it once with the Claude Code line and a copy button', async () => {
		const line = `claude mcp add --transport http stackstead ${ADDRESS} --header "Authorization: Bearer ss_m_oncevalue"`
		const calls = api('developer', {
			[`POST ${W}/tokens`]: {
				body: { id: 'k2', token: 'ss_m_oncevalue', scope: 'mcp', claudeCode: line, address: ADDRESS },
			},
		})
		await aiClients()
		await userEvent.click(await screen.findByRole('button', { name: 'Make a key' }))
		const form = await screen.findByRole('form', { name: 'Make a key' })
		await userEvent.type(within(form).getByLabelText('Name'), 'Cursor at work')
		await userEvent.click(within(form).getByRole('radio', { name: 'Chosen projects' }))
		await userEvent.click(within(form).getByRole('checkbox', { name: 'Blog' }))
		await userEvent.click(within(form).getByRole('button', { name: 'Make the key' }))
		const shown = await screen.findByRole('dialog')
		expect(within(shown).getByText(line)).toBeInTheDocument()
		expect(within(shown).getByText(/Shown once/)).toBeInTheDocument()
		expect(within(shown).getAllByRole('button', { name: /Copy/ }).length).toBeGreaterThan(0)
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			name: 'Cursor at work',
			scope: 'mcp',
			allProjects: false,
			projectIds: ['p2'],
			logs: false,
			expiresInDays: 90,
		})
		await userEvent.click(within(shown).getByRole('button', { name: 'Done' }))
		await waitFor(() => expect(screen.queryByText(line)).not.toBeInTheDocument())
	})

	it('logs are off by default', async () => {
		api('developer')
		await aiClients()
		await userEvent.click(await screen.findByRole('button', { name: 'Make a key' }))
		const form = await screen.findByRole('form', { name: 'Make a key' })
		expect(within(form).getByRole('checkbox', { name: 'Logs and deploy output' })).not.toBeChecked()
		expect(within(form).getByRole('radio', { name: 'All my projects' })).toBeChecked()
	})

	it('keys show projects, logs, last used and Revoke', async () => {
		const calls = api('developer', { [`DELETE ${W}/tokens/k1`]: { body: { ok: true } } })
		await aiClients()
		const row = (await screen.findByText('Claude Code on my laptop')).closest('li') as HTMLElement
		expect(within(row).getByText('Shop')).toBeInTheDocument()
		expect(within(row).getByText('Can read logs')).toBeInTheDocument()
		expect(screen.queryByText('cli')).not.toBeInTheDocument()
		await userEvent.click(within(row).getByRole('button', { name: 'Revoke Claude Code on my laptop' }))
		await userEvent.click(
			within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Revoke key' }),
		)
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'DELETE' && c.path === `${W}/tokens/k1`)).toBe(true),
		)
	})

	it('owners and admins switch MCP and see all calls', async () => {
		let on = true
		const calls = api('owner', {
			[`GET ${W}/mcp`]: () => state(on, true),
			[`PUT ${W}/mcp`]: (b) => {
				on = (b as { enabled: boolean }).enabled
				return { body: { enabled: on } }
			},
			[`GET ${W}/mcp/calls`]: {
				body: {
					calls: [
						CALL('ada@example.com', 'search_logs', 'answered'),
						CALL('tomasz@example.com', 'service_settings', 'refused', 'This key cannot read logs.'),
					],
				},
			},
		})
		await aiClients()
		expect(await screen.findByText(/Everyone's/)).toBeInTheDocument()
		expect(await screen.findByText(/tomasz@example.com/)).toBeInTheDocument()
		expect(screen.getByText('This key cannot read logs.')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Turn off for the workspace' }))
		await userEvent.click(
			within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Turn off' }),
		)
		await waitFor(() => expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ enabled: false }))
		expect(await screen.findByRole('button', { name: 'Turn on for the workspace' })).toBeInTheDocument()
	})

	it('a developer sees only their own calls', async () => {
		api('developer', {
			[`GET ${W}/mcp/calls`]: { body: { calls: [CALL('ada@example.com', 'search_logs', 'answered')] } },
		})
		await aiClients()
		expect(await screen.findByText('Your calls')).toBeInTheDocument()
		expect(screen.queryByText(/Everyone's/)).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /Turn off/ })).not.toBeInTheDocument()
		expect(await screen.findByText("booking-api's logs")).toBeInTheDocument()
	})

	it('an instance admin switches MCP for the installation', async () => {
		const calls = mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: as('owner') },
			[`GET ${W}/mcp`]: state(true, true),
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
