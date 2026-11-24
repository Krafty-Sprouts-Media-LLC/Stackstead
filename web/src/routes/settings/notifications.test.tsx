// Settings, Notifications and the platform's own backup: a new channel is
// off until its test message arrives, a failed test says why, developers do
// not see Notifications, and the platform kit is for instance admins only.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

/** Channels open from Settings, Where alerts go, in a side panel. */
async function openPanel() {
	renderAt('/w/w1/settings/alerts')
	await userEvent.click(await screen.findByRole('button', { name: 'Manage: Where alerts go' }))
}

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const as = (role: string, instanceAdmin = false) => ({
	...ME,
	user: { ...ME.user, instanceAdmin },
	workspaces: [{ ...ME.workspaces[0], role }],
})
const OFF = {
	id: 'c1',
	kind: 'telegram',
	name: 'Ops chat',
	config: { chatId: '-100123' },
	on: false,
	failsInARow: 0,
	lastError: '',
	status: 'off',
	hasSecret: true,
}

function api(
	role: string,
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
	instanceAdmin = false,
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role, instanceAdmin) },
		[`GET ${W}/projects`]: { body: { projects: [] } },
		...extra,
	})
}

describe('Settings, Notifications', () => {
	it('a new channel is off until its test succeeds', async () => {
		let channels = [] as object[]
		api('admin', {
			[`GET ${W}/notifications/channels`]: () => ({ body: { channels } }),
			[`POST ${W}/notifications/channels`]: () => {
				channels = [OFF]
				return { body: { id: 'c1' } }
			},
			[`POST ${W}/notifications/channels/c1/test`]: () => {
				channels = [{ ...OFF, on: true, status: 'on' }]
				return { body: { ok: true } }
			},
		})
		await openPanel()
		await userEvent.click(await screen.findByRole('button', { name: /Add Telegram/ }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Name'), 'Ops chat')
		await userEvent.type(within(dialog).getByLabelText('Chat ID'), '-100123')
		await userEvent.type(within(dialog).getByLabelText('Bot token'), '123:ABC')
		await userEvent.click(within(dialog).getByRole('button', { name: /Save and send a test/ }))
		// The channel's state shows in the side panel (the first dialog), beside its line.
		const panel = screen.getAllByRole('dialog')[0]
		expect(await within(panel).findByText('On')).toBeInTheDocument()
	})

	it('a failing test shows the reason', async () => {
		api('admin', {
			[`GET ${W}/notifications/channels`]: { body: { channels: [OFF] } },
			[`POST ${W}/notifications/channels/c1/test`]: {
				body: { ok: false, message: 'Telegram said: chat not found' },
			},
		})
		await openPanel()
		const panel = await screen.findByRole('dialog')
		expect(await within(panel).findByText('Off until a test arrives')).toBeInTheDocument()
		await userEvent.click(within(panel).getByRole('button', { name: 'Send test' }))
		expect(await screen.findByText(/chat not found/)).toBeInTheDocument()
	})

	it('developers do not see Notifications', async () => {
		api('developer', { [`GET ${W}/members`]: { body: { members: [], invites: [] } } })
		renderAt('/w/w1/settings/people')
		await waitFor(() => expect(screen.getAllByRole('link').length).toBeGreaterThan(0))
		expect(screen.queryByRole('link', { name: 'Notifications' })).not.toBeInTheDocument()
	})

	it('the platform kit is for instance admins only', async () => {
		api(
			'owner',
			{
				'GET /api/v1/instance/backup': {
					body: {
						coverage: {
							name: 'Stackstead itself',
							kind: 'platform',
							state: 'covered',
							reason: 'Backed up within the hour.',
							parts: [],
							lastOk: '2026-11-17T09:00:00Z',
						},
						storage: null,
					},
				},
				'GET /api/v1/instance/notifications/channels': { body: { channels: [] } },
				'GET /api/v1/admin/users': { body: { users: [] } },
				'GET /api/v1/admin/workspaces': { body: { workspaces: [] } },
			},
			true,
		)
		renderAt('/w/w1/control/settings?sec=backup')
		expect(await screen.findByText("Stackstead's own backup")).toBeInTheDocument()
		expect(screen.getByRole('button', { name: /Get the platform recovery kit/ })).toBeInTheDocument()
	})
})
