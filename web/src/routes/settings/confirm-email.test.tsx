import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

function api(user: Record<string, unknown>) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: { ...ME.user, ...user }, workspaces: ME.workspaces } },
		'POST /api/v1/me/email/code': { body: { ok: true } },
		'POST /api/v1/me/email/confirm': { body: { ok: true } },
	})
}

describe('confirming your email address (#11)', () => {
	it('a confirmed account has no Email line', async () => {
		api({ emailConfirmed: true })
		renderAt('/w1/settings/account')
		expect(await screen.findByText('Two-step sign-in')).toBeInTheDocument()
		expect(screen.queryByText('Not confirmed')).not.toBeInTheDocument()
	})

	it('sends a code, then confirms with it', async () => {
		const calls = api({ emailConfirmed: false, canConfirmEmail: true })
		renderAt('/w1/settings/account')
		expect(await screen.findByText('Not confirmed')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Send code' }))
		const field = await screen.findByLabelText('Code from the email')
		const confirm = screen.getByRole('button', { name: 'Confirm' })
		expect(confirm).toBeDisabled()
		await userEvent.type(field, '12a3456')
		expect(field).toHaveValue('123456')
		await userEvent.click(confirm)
		await waitFor(() =>
			expect(calls.find((c) => c.path === '/api/v1/me/email/confirm')?.body).toEqual({ code: '123456' }),
		)
	})

	it('without a mail service there is nothing to send with', async () => {
		api({ emailConfirmed: false, canConfirmEmail: false })
		renderAt('/w1/settings/account')
		expect(await screen.findByText('Not confirmed')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Send code' })).not.toBeInTheDocument()
	})
})
