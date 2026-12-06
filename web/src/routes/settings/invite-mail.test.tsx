import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

function api(invite: (b: unknown) => Reply) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }] },
		},
		'GET /api/v1/workspaces/w1/members': {
			body: {
				members: [
					{
						userId: 'u1',
						email: 'ada@example.com',
						role: 'owner',
						totpEnabled: false,
						lastLoginAt: null,
						joinedAt: '2026-11-01T10:00:00Z',
					},
				],
			},
		},
		'GET /api/v1/workspaces/w1/invites': { body: { invites: [] } },
		'POST /api/v1/workspaces/w1/invites': invite,
	})
}

async function inviteBea() {
	renderAt('/w1/settings/people')
	await userEvent.click(await screen.findByRole('button', { name: 'Invite' }))
	await userEvent.type(screen.getByLabelText('Email addresses'), 'bea@example.com')
	await userEvent.click(screen.getByRole('button', { name: 'Create invite link' }))
}

describe('invitations by email', () => {
	it('says it was sent and shows no link: it went to the address only (#11)', async () => {
		api(() => ({ body: { emailed: true } }))
		await inviteBea()
		expect(await screen.findByText('Sent to bea@example.com')).toBeInTheDocument()
		expect(screen.getByRole('heading', { name: 'Invitation sent' })).toBeInTheDocument()
		expect(
			screen.getByText('Each person got their link by email. It works once, for 7 days.'),
		).toBeInTheDocument()
		expect(screen.queryByText(/ctl.example/)).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Copy' })).not.toBeInTheDocument()
	})

	it('without a mail service, the link only, as before', async () => {
		api(() => ({ body: { inviteUrl: 'https://ctl.example/invite/t2', emailed: false } }))
		await inviteBea()
		expect(await screen.findByText('https://ctl.example/invite/t2')).toBeInTheDocument()
		expect(screen.getByRole('heading', { name: 'Send this link' })).toBeInTheDocument()
		expect(screen.queryByText(/Sent to/)).not.toBeInTheDocument()
	})

	it('a failed send still shows the link and says why', async () => {
		api(() => ({
			body: {
				inviteUrl: 'https://ctl.example/invite/t3',
				emailed: false,
				emailError:
					'Could not send the email: the mail server said 550 mailbox unavailable. Pass on the link.',
			},
		}))
		await inviteBea()
		expect(
			await screen.findByText(
				'Could not send the email: the mail server said 550 mailbox unavailable. Pass on the link.',
			),
		).toBeInTheDocument()
		expect(screen.getByText('https://ctl.example/invite/t3')).toBeInTheDocument()
		expect(screen.getByRole('heading', { name: 'Send this link' })).toBeInTheDocument()
	})
})
