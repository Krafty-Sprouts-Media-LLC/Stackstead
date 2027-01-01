// Settings, Notifications and the platform's own backup: a new channel is
// off until its test message arrives, a failed test says why, developers do
// not see Notifications, and the platform kit is for instance admins only.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

/** Channels open from Settings, Where alerts go, in a side panel. */
async function openPanel() {
	renderAt('/w1/settings/alerts')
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
	it('the add channel dialog has Cancel beside its save button (#886)', async () => {
		api('admin')
		await openPanel()
		await userEvent.click(await screen.findByRole('button', { name: /Add Telegram/ }))
		const dialog = await screen.findByRole('dialog')
		expect(within(dialog).getByRole('button', { name: 'Cancel' })).toBeInTheDocument()
	})

	// #2322: it asked for the mail server again, and what was typed replaced the mail service.
	it('changes who else gets email without touching the mail service', async () => {
		const email = {
			...OFF,
			id: 'm1',
			kind: 'email',
			name: 'Email',
			config: { others: 'team@example.com' },
			on: true,
		}
		const calls = api('admin', {
			[`GET ${W}/notifications`]: {
				body: { ...SETTINGS, mail: { configured: true, host: 'smtp.example.com' } },
			},
			[`GET ${W}/notifications/channels`]: { body: { channels: [email] } },
			[`PUT ${W}/notifications/channels/m1`]: { body: { id: 'm1' } },
			[`POST ${W}/notifications/channels/m1/test`]: { body: { ok: true } },
		})
		await openPanel()
		await userEvent.click(await screen.findByRole('button', { name: /^Edit/ }))
		const dialog = await screen.findByRole('dialog', { name: /email/i })
		const others = await within(dialog).findByLabelText('Other addresses')
		expect(within(dialog).queryByLabelText('Mail server')).not.toBeInTheDocument()
		await userEvent.clear(others)
		await userEvent.type(others, 'ops@example.com')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Save and send a test' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({
				name: 'Email',
				others: 'ops@example.com',
				kind: 'email',
			}),
		)
	})

	it('wraps the email server and port fields in a narrow dialog', async () => {
		api('admin', { [`GET ${W}/notifications`]: { body: SETTINGS } })
		await openPanel()
		await userEvent.click(await screen.findByRole('button', { name: 'Add email' }))
		const dialog = await screen.findByRole('dialog', { name: /email/i })
		const host = within(dialog).getByLabelText('Mail server')
		expect(host.parentElement?.parentElement?.parentElement).toHaveClass('flex-wrap')
	})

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
		expect(await within(panel).findByText('Tested')).toBeInTheDocument()
	})

	it('gives each channel its state, description and actions in the side panel', async () => {
		const recipient = 'long-recipient-name@operations.example.com'
		api('admin', {
			[`GET ${W}/notifications/channels`]: {
				body: { channels: [{ ...TESTED, kind: 'email', config: { others: recipient } }] },
			},
		})
		await openPanel()
		const panel = await screen.findByRole('dialog')
		const entry = await within(panel).findByRole('listitem')
		const name = within(entry).getByText('Ops chat')
		expect(name.parentElement).toContainElement(within(entry).getByText('Tested'))
		expect(within(entry).getByText(`Email to people by their choice, and ${recipient}`)).toHaveClass(
			'break-words',
		)
		for (const action of ['Send test', 'Edit', 'Remove']) {
			expect(within(entry).getByRole('button', { name: action })).toBeInTheDocument()
		}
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
		expect(await within(panel).findByText('Waiting for a test')).toBeInTheDocument()
		await userEvent.click(within(panel).getByRole('button', { name: 'Send test' }))
		expect(await screen.findByText(/chat not found/)).toBeInTheDocument()
	})

	it('developers do not see Notifications', async () => {
		api('developer', { [`GET ${W}/members`]: { body: { members: [], invites: [] } } })
		renderAt('/w1/settings/people')
		await waitFor(() => expect(screen.getAllByRole('link').length).toBeGreaterThan(0))
		expect(screen.queryByRole('link', { name: 'Notifications' })).not.toBeInTheDocument()
	})

	it("the storage for Stackstead's own backup has Cancel beside Choose a storage's save button (#886)", async () => {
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
		renderAt('/w1/control/settings?sec=backup')
		expect(await screen.findByRole('region', { name: 'Its own backup' })).toBeInTheDocument()
		await userEvent.click(await screen.findByRole('button', { name: 'Choose a storage' }))
		const dialog = await screen.findByRole('dialog', { name: "Storage for Stackstead's own backup" })
		expect(within(dialog).getByRole('button', { name: 'Cancel' })).toBeInTheDocument()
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
		renderAt('/w1/control/settings?sec=backup')
		expect(await screen.findByRole('region', { name: 'Its own backup' })).toBeInTheDocument()
		expect(screen.getByRole('button', { name: /Get the platform recovery kit/ })).toBeInTheDocument()
	})
})

const SETTINGS = {
	outage: {
		nobody: false,
		sentence: 'An outage reaches the Telegram chat Ops chat and email to ada@example.com, at any hour.',
	},
	quiet: {
		on: true,
		from: '23:00',
		until: '07:00',
		zone: 'Europe/London',
		now: false,
		next: null,
		says: 'Starts at 23:00.',
	},
	roleDefaults: { owner: 'all', admin: 'all', developer: 'mine', viewer: 'mine' },
	admin: true,
	channels: [] as object[],
	mail: { configured: false },
}
const TESTED = { ...OFF, on: true, status: 'on', levels: ['wake', 'today'] }

describe('Where alerts go: who hears about which alert', () => {
	it('opens with where an outage goes, then each channel with its state and levels', async () => {
		let levels: unknown
		api('admin', {
			[`GET ${W}/notifications`]: { body: { ...SETTINGS, channels: [TESTED] } },
			[`GET ${W}/notifications/channels`]: { body: { channels: [TESTED] } },
			[`PUT ${W}/notifications/channels/c1/levels`]: (b) => {
				levels = b
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/settings/alerts')
		const sentence = await screen.findByText(/An outage reaches the Telegram chat Ops chat/)
		expect(sentence).not.toHaveClass('text-warn-ink')
		expect(await screen.findByText('Tested')).toBeInTheDocument()
		const wake = screen.getByRole('switch', { name: 'Ops chat: Wake me' })
		expect(wake).toBeChecked()
		expect(screen.getByRole('switch', { name: 'Ops chat: Just keep it' })).not.toBeChecked()
		await userEvent.click(screen.getByRole('switch', { name: 'Ops chat: Just keep it' }))
		await waitFor(() => expect(levels).toEqual({ levels: ['wake', 'today', 'keep'] }))
		expect(screen.getByText(/^Starts at 23:00\. In Europe\/London\./)).toBeInTheDocument()
		expect(screen.getByRole('combobox', { name: 'Quiet hours' })).toHaveValue('23')
		expect(screen.queryByText('Quiet now')).not.toBeInTheDocument()
		expect(screen.queryByText('Quiet hours are in')).not.toBeInTheDocument()
		expect(screen.getByText('By role')).toBeInTheDocument()
		expect(
			screen.getByText(/Owners and admins: Everything\. Developers and viewers: Only what is mine\./),
		).toBeInTheDocument()
	})

	it('quiet hours are one line; the time zone changes in a side panel', async () => {
		let quiet: unknown
		api('admin', {
			[`GET ${W}/notifications`]: { body: SETTINGS },
			[`GET ${W}/notifications/channels`]: { body: { channels: [] } },
			[`PUT ${W}/notifications/quiet`]: (b) => {
				quiet = b
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/settings/alerts')
		await userEvent.click(await screen.findByRole('button', { name: 'Change: time zone' }))
		const zone = await screen.findByRole('combobox', { name: 'Time zone' })
		expect(zone).toHaveValue('Europe/London')
		await userEvent.selectOptions(zone, 'UTC')
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() => expect(quiet).toEqual({ on: true, from: '23:00', until: '07:00', zone: 'UTC' }))
	})

	it('says in the warning colour when an outage would reach nobody, and a refused level shows why', async () => {
		api('admin', {
			[`GET ${W}/notifications`]: {
				body: {
					...SETTINGS,
					outage: { nobody: true, sentence: 'An outage would reach nobody.' },
					channels: [TESTED],
				},
			},
			[`GET ${W}/notifications/channels`]: { body: { channels: [{ ...TESTED, levels: ['wake'] }] } },
			[`PUT ${W}/notifications/channels/c1/levels`]: {
				status: 422,
				body: { error: { message: 'A channel takes at least one level.' } },
			},
		})
		const refused = vi.spyOn(toast, 'error')
		renderAt('/w1/settings/alerts')
		expect(await screen.findByText('An outage would reach nobody.')).toHaveClass('text-warn-ink')
		await userEvent.click(await screen.findByRole('switch', { name: 'Ops chat: Wake me' }))
		await waitFor(() =>
			expect(refused).toHaveBeenCalledWith('Ops chat was not changed', {
				description: 'A channel takes at least one level.',
			}),
		)
		refused.mockRestore()
	})

	it('the mail service form saves, then sends a test', async () => {
		const sent: string[] = []
		api('owner', {
			[`GET ${W}/notifications`]: { body: SETTINGS },
			[`GET ${W}/notifications/channels`]: { body: { channels: [] } },
			[`PUT ${W}/notifications/mail`]: (b) => {
				sent.push(`save ${JSON.stringify(b)}`)
				return { body: { id: 'm1' } }
			},
			[`POST ${W}/notifications/mail/test`]: () => {
				sent.push('test')
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/settings/alerts')
		await userEvent.click(await screen.findByRole('button', { name: 'Set up: Mail service' }))
		const panel = await screen.findByRole('dialog')
		await userEvent.type(within(panel).getByLabelText('Mail server'), 'smtp.zeptomail.com')
		await userEvent.type(within(panel).getByLabelText('Password'), 'pw')
		await userEvent.type(within(panel).getByLabelText('From'), 'alerts@example.com')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save and send a test' }))
		await waitFor(() => expect(sent).toHaveLength(2))
		expect(sent[0]).toContain('"host":"smtp.zeptomail.com"')
		expect(sent[1]).toBe('test')
	})

	it('Your account: alerts by email is your own choice, from your role’s default', async () => {
		let chose: unknown
		api('developer', {
			'GET /api/v1/me/notifications': {
				body: {
					workspaces: [{ workspaceId: 'w1', name: 'W', role: 'developer', choice: 'mine', default: 'mine' }],
				},
			},
			[`GET ${W}/tokens`]: { body: { tokens: [] } },
			[`PUT ${W}/notifications/me`]: (b) => {
				chose = b
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/settings/account')
		const pick = await screen.findByRole('combobox', { name: 'Alerts by email' })
		await waitFor(() => expect(pick).toHaveValue('mine'))
		await userEvent.selectOptions(pick, 'wake')
		await waitFor(() => expect(chose).toEqual({ choice: 'wake' }))
	})

	// The dashboard knows a workspace by its short name; /me/notifications rows carry its id (#1826).
	const UUID = '3f0c6d52-8a41-4c57-9a55-0e6b1f2d7a10'
	const slugged = (role: string) => ({
		...ME,
		workspaces: [{ id: UUID, slug: 'w1', name: 'W', role }],
	})

	it('Your account shows Alerts by email when the workspace has a short name (#1826)', async () => {
		api('owner', {
			'GET /api/v1/me': { body: slugged('owner') },
			'GET /api/v1/me/notifications': {
				body: {
					workspaces: [{ workspaceId: UUID, name: 'W', role: 'owner', choice: 'wake', default: 'all' }],
				},
			},
			[`GET ${W}/tokens`]: { body: { tokens: [] } },
		})
		renderAt('/w1/settings/account')
		const pick = await screen.findByRole('combobox', { name: 'Alerts by email' })
		await waitFor(() => expect(pick).toHaveValue('wake'))
	})

	it('Your account says so when it cannot read your choice, instead of hiding the line (#1826)', async () => {
		api('owner', {
			'GET /api/v1/me': { body: slugged('owner') },
			'GET /api/v1/me/notifications': { status: 500, body: { error: 'broken' } },
			[`GET ${W}/tokens`]: { body: { tokens: [] } },
		})
		renderAt('/w1/settings/account')
		expect((await screen.findAllByText(/Could not read your choice/)).length).toBeGreaterThan(0)
		expect(screen.getAllByText('Alerts by email').length).toBeGreaterThan(0)
	})

	it('Where alerts go has a line for your own email choice that leads to Your account (#1826)', async () => {
		api('developer', {
			[`GET ${W}/notifications`]: {
				body: {
					outage: { nobody: false, sentence: 'x' },
					quiet: { on: false, from: '23:00', until: '07:00', zone: 'UTC', now: false, next: null, says: '' },
					roleDefaults: { owner: 'all', developer: 'mine' },
					admin: false,
				},
			},
		})
		renderAt('/w1/settings/alerts')
		const go = await screen.findByRole('link', { name: 'Choose: Alerts by email' })
		expect(go).toHaveAttribute('href', '/w1/settings/account')
	})

	it('Where alerts go says so when your choice has no row, instead of reading for good (#1826)', async () => {
		api('developer', {
			'GET /api/v1/me/notifications': { body: { workspaces: [] } },
			[`GET ${W}/notifications`]: {
				body: {
					outage: { nobody: false, sentence: 'x' },
					quiet: { on: false, from: '23:00', until: '07:00', zone: 'UTC', now: false, next: null, says: '' },
					roleDefaults: { owner: 'all', developer: 'mine' },
					admin: false,
				},
			},
		})
		renderAt('/w1/settings/alerts')
		expect((await screen.findAllByText('Could not read your choice')).length).toBeGreaterThan(0)
		expect(screen.queryByText('Reading your choice…')).not.toBeInTheDocument()
	})
})
