import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Account, Member, Role } from '@/api/types'
import { ROLE_TEXT } from '@/roles'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const member = (email: string, role: Role, userId = email): Member => ({
	userId,
	email,
	role,
	totpEnabled: false,
	lastLoginAt: null,
	joinedAt: '2026-11-01T10:00:00Z',
})

/** A signed-in person (u1, ada@example.com) with role in w1. */
function api(
	role: Role,
	members: Member[],
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
	admin = false,
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: {
				user: { ...ME.user, instanceAdmin: admin },
				workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }],
			},
		},
		'GET /api/v1/workspaces/w1/members': { body: { members } },
		'GET /api/v1/workspaces/w1/invites': { body: { invites: [] } },
		...extra,
	})
}

const team = [
	member('ada@example.com', 'owner', 'u1'),
	member('bo@example.com', 'owner', 'u2'),
	member('cy@example.com', 'developer', 'u3'),
]

describe('members', () => {
	it('viewer sees no role selectors', async () => {
		api('viewer', team)
		renderAt('/w1/settings/people')
		const people = await screen.findByRole('list', { name: 'People' })
		expect(within(people).getAllByText(/@example.com/).length).toBeGreaterThan(0)
		expect(screen.queryByRole('combobox')).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Invite' })).not.toBeInTheDocument()
	})

	it('role descriptions match copy', async () => {
		api('owner', team)
		renderAt('/w1/settings/people')
		await userEvent.click(await screen.findByRole('button', { name: 'Invite' }))
		const dialog = await screen.findByRole('dialog')
		for (const r of ['owner', 'admin', 'developer', 'viewer'] as Role[])
			expect(within(dialog).getByText(ROLE_TEXT[r][1])).toBeInTheDocument()
		expect(ROLE_TEXT.owner[1]).toBe('Everything, including removing servers and deleting the workspace.')
		expect(ROLE_TEXT.viewer[1]).toBe(
			'See status, charts, uptime and backups. Cannot change anything, and cannot read logs or secret values.',
		)
	})

	it('admins cannot change owners or offer the owner role', async () => {
		api('admin', [
			member('ada@example.com', 'admin', 'u1'),
			member('bo@example.com', 'owner', 'u2'),
			member('cy@example.com', 'developer', 'u3'),
		])
		renderAt('/w1/settings/people')
		expect(await screen.findByRole('combobox', { name: 'Role for cy@example.com' })).toBeInTheDocument()
		expect(screen.queryByRole('combobox', { name: 'Role for bo@example.com' })).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Actions for bo@example.com' })).not.toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Invite' }))
		const dialog = await screen.findByRole('dialog')
		expect(within(dialog).queryByText('Owner')).not.toBeInTheDocument()
		expect(within(dialog).getByText('Only owners can grant or remove the owner role.')).toBeInTheDocument()
	})

	it('says where instance admins are made, with a link for an instance admin (#1779)', async () => {
		api('owner', team, {}, true)
		renderAt('/w1/settings/people')
		const link = await screen.findByRole('link', { name: 'People on this installation' })
		expect(link).toHaveAttribute('href', expect.stringMatching(/\/control\/settings\?sec=people$/))
		cleanup()
		api('owner', team)
		renderAt('/w1/settings/people')
		expect(await screen.findByText(/An instance admin makes another/)).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: 'People on this installation' })).not.toBeInTheDocument()
	})

	it('the last owner cannot leave', async () => {
		api('owner', [member('ada@example.com', 'owner', 'u1'), member('cy@example.com', 'developer', 'u3')])
		renderAt('/w1/settings/people')
		expect(
			await screen.findByText('A workspace needs at least one owner. Make someone else owner first.'),
		).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /^Leave/ })).not.toBeInTheDocument()
	})

	it('invites several people and shows a link for each', async () => {
		const calls = api('owner', team, {
			'POST /api/v1/workspaces/w1/invites': (b) => ({
				body: { inviteUrl: `https://ctl.example/invite/${(b as { email: string }).email}` },
			}),
		})
		renderAt('/w1/settings/people')
		await userEvent.click(await screen.findByRole('button', { name: 'Invite' }))
		await userEvent.type(screen.getByLabelText('Email addresses'), 'dee@example.com, eli@example.com')
		await userEvent.click(screen.getByRole('button', { name: 'Create invite links' }))
		expect(await screen.findByText('https://ctl.example/invite/dee@example.com')).toBeInTheDocument()
		expect(screen.getByText('https://ctl.example/invite/eli@example.com')).toBeInTheDocument()
		expect(calls.filter((c) => c.method === 'POST').map((c) => c.body)).toEqual([
			{ email: 'dee@example.com', role: 'developer' },
			{ email: 'eli@example.com', role: 'developer' },
		])
	})

	it('sends a waiting invitation again, and shows a link only when it was not emailed (#11)', async () => {
		const waiting = {
			id: 'i1',
			email: 'dee@example.com',
			role: 'developer',
			invitedBy: 'ada@example.com',
			createdAt: '2026-12-01T10:00:00Z',
			expiresAt: '2026-12-08T10:00:00Z',
			emailedAt: null,
		}
		let emailed = false
		const calls = api(
			'owner',
			[...team, { ...member('fay@example.com', 'viewer', 'u9'), emailConfirmed: false }],
			{
				'GET /api/v1/workspaces/w1/invites': { body: { invites: [waiting] } },
				'POST /api/v1/workspaces/w1/invites/i1/resend': () => ({
					body: emailed ? { emailed: true } : { emailed: false, inviteUrl: 'https://ctl.example/invite/new' },
				}),
			},
		)
		renderAt('/w1/settings/people')
		expect(await screen.findByText(/by a link you passed on/)).toBeInTheDocument()
		expect(screen.getByText(/email not confirmed/)).toBeInTheDocument()
		const again = screen.getByRole('button', { name: 'Send the invitation to dee@example.com again' })
		await userEvent.click(again)
		const dialog = await screen.findByRole('dialog')
		expect(within(dialog).getByText('https://ctl.example/invite/new')).toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Done' }))
		emailed = true
		await userEvent.click(
			screen.getByRole('button', { name: 'Send the invitation to dee@example.com again' }),
		)
		await waitFor(() => expect(calls.filter((c) => c.path.endsWith('/resend')).length).toBe(2))
		expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
	})

	it('an address typed on the page opens in the invite dialog', async () => {
		api('owner', team)
		renderAt('/w1/settings/people')
		await userEvent.type(await screen.findByLabelText('Email address'), 'dee@example.com')
		await userEvent.click(screen.getByRole('button', { name: 'Invite' }))
		expect(await screen.findByLabelText('Email addresses')).toHaveValue('dee@example.com')
	})

	it('finds a person by email or role, and says when no one matches', async () => {
		api('owner', team)
		renderAt('/w1/settings/people')
		const list = await screen.findByRole('list', { name: 'People' })
		const all = within(list).getAllByRole('listitem').length
		const box = screen.getByRole('searchbox', { name: 'Find a person or role' })
		await userEvent.type(box, 'bo@')
		expect(within(list).getAllByRole('listitem')).toHaveLength(1)
		expect(all).toBeGreaterThan(1)
		await userEvent.clear(box)
		await userEvent.type(box, 'zzz')
		expect(screen.getByText(/No one matches/)).toBeInTheDocument()
	})

	it('shows the server message when removing fails', async () => {
		const msg = 'A workspace needs at least one owner. Make someone else owner first.'
		api('owner', team, {
			'DELETE /api/v1/workspaces/w1/members/u2': {
				status: 422,
				body: { error: { code: 'invalid', message: msg } },
			},
		})
		renderAt('/w1/settings/people')
		await userEvent.click(await screen.findByRole('button', { name: /^Remove bo@example.com from/ }))
		const dialog = await screen.findByRole('alertdialog')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Remove' }))
		expect(await within(dialog).findByText(msg)).toBeInTheDocument()
	})
})

describe('people (instance admins)', () => {
	const accounts: Account[] = [
		{
			id: 'u1',
			email: 'ada@example.com',
			totpEnabled: true,
			instanceAdmin: true,
			workspaces: 2,
			lastLoginAt: null,
			createdAt: '',
		},
		{
			id: 'u9',
			email: 'zed@example.com',
			totpEnabled: false,
			instanceAdmin: false,
			workspaces: 0,
			lastLoginAt: null,
			createdAt: '',
		},
	]

	it('shows counts, not workspace names, and hands out a password link', async () => {
		api(
			'owner',
			team,
			{
				'GET /api/v1/admin/users': { body: { users: accounts } },
				'POST /api/v1/admin/users/u9/password-link': {
					body: { link: 'https://ctl.example/reset/abc', expiresAt: '2026-11-06T11:00:00Z' },
				},
			},
			true,
		)
		renderAt('/w1/control/settings?sec=people')
		const row = (await screen.findByText('zed@example.com')).closest('li') as HTMLElement
		expect(within(row).getByText(/^0 workspaces/)).toBeInTheDocument()
		await userEvent.click(within(row).getByRole('button', { name: 'Actions for zed@example.com' }))
		await userEvent.click(await screen.findByRole('menuitem', { name: 'Password link' }))
		expect(await screen.findByText('https://ctl.example/reset/abc')).toBeInTheDocument()
	})

	it("keeps each person's menu beside them on a phone, with Make instance admin in it (#1779)", async () => {
		api('owner', team, { 'GET /api/v1/admin/users': { body: { users: accounts } } }, true)
		renderAt('/w1/control/settings?sec=people')
		const row = (await screen.findByText('zed@example.com')).closest('li') as HTMLElement
		const line = row.querySelector('[data-line]') as HTMLElement
		// A phone wraps a settings line onto two; this one stays on one, the menu at its end.
		expect(line.className).not.toMatch(/(^|\s)(max-page:)?flex-wrap(\s|$)/)
		const menu = within(row).getByRole('button', { name: 'Actions for zed@example.com' })
		expect(menu.parentElement).toHaveClass('shrink-0')
		await userEvent.click(menu)
		expect(await screen.findByRole('menuitem', { name: 'Make instance admin' })).toBeInTheDocument()
	})

	it('is not offered to people who are not instance admins', async () => {
		api('owner', team)
		renderAt('/w1/control/settings?sec=people')
		expect(await screen.findByText('This page is unavailable')).toBeInTheDocument()
		expect(screen.queryByText('People on this installation')).not.toBeInTheDocument()
	})
})

describe('Settings, one group a page, with the groups in the column', () => {
	it("the control server's page holds everyone on the installation and every workspace", async () => {
		api('owner', team, {}, true)
		renderAt('/w1/control/settings?sec=people')
		expect(
			await screen.findByRole('heading', { level: 1, name: 'Control server settings' }),
		).toBeInTheDocument()
		expect(await screen.findByRole('heading', { name: /People on this installation/ })).toBeInTheDocument()
		const groups = await screen.findByRole('list', { name: 'Groups' })
		expect(within(groups).getByRole('link', { name: 'People on this installation' })).toHaveAttribute(
			'aria-current',
			'page',
		)
		expect(within(groups).getByRole('link', { name: 'Workspaces' })).toBeInTheDocument()
	})

	it("the workspace's Settings are the drawing's groups, the shown one current", async () => {
		api('owner', team)
		renderAt('/w1/settings/account')
		const groups = await screen.findByRole('list', { name: 'Groups' })
		expect(within(groups).getByRole('link', { name: /^Your account/ })).toHaveAttribute(
			'aria-current',
			'page',
		)
		for (const name of ['General', 'People', 'GitHub', 'Where alerts go', 'Mail'])
			expect(within(groups).getByRole('link', { name: new RegExp(`^${name}`) })).toBeInTheDocument()
		expect(screen.getByRole('heading', { level: 1, name: 'Workspace settings' })).toBeInTheDocument()
	})

	it('a group in the column opens on its own, in place of the one before', async () => {
		api('owner', team)
		const router = renderAt('/w1/settings')
		expect(await screen.findByRole('region', { name: 'General' })).toBeInTheDocument()
		const groups = await screen.findByRole('list', { name: 'Groups' })
		await userEvent.click(within(groups).getByRole('link', { name: 'GitHub' }))
		expect(await screen.findByRole('region', { name: 'GitHub' })).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'General' })).not.toBeInTheDocument()
		expect(router.state.location.pathname).toBe('/w1/settings/github')
	})

	it('a non-admin is not offered the control server page', async () => {
		api('owner', team)
		renderAt('/w1/settings/people')
		const groups = await screen.findByRole('list', { name: 'Groups' })
		expect(within(groups).getByRole('link', { name: /^People/ })).toBeInTheDocument()
		expect(within(groups).queryByText(/control server/i)).not.toBeInTheDocument()
	})

	it('a search looks through every group, and a group in the column ends it', async () => {
		api('owner', team)
		renderAt('/w1/settings')
		await screen.findByRole('region', { name: 'General' })
		const box = screen.getByRole('searchbox', { name: 'Search all settings' })
		await userEvent.type(box, 'zzzz-nothing')
		expect(await screen.findByText('No setting called that.')).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'General' })).not.toBeInTheDocument()
		// The group that was open ends the search too, though its address does not change.
		const groups = screen.getByRole('list', { name: 'Groups' })
		await userEvent.click(within(groups).getByRole('link', { name: 'General' }))
		expect(await screen.findByRole('region', { name: 'General' })).toBeInTheDocument()
		expect(box).toHaveValue('')
	})

	it('Changed only says when everything is on its default', async () => {
		api('owner', team)
		renderAt('/w1/settings')
		await screen.findByRole('region', { name: 'General' })
		await userEvent.click(screen.getByRole('button', { name: 'Changed only' }))
		expect(
			await screen.findByText('Everything in Harbour & Pine is still on its default.'),
		).toBeInTheDocument()
	})
})
