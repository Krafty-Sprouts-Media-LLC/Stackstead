// Settings, Your account, Two-step sign-in: Turn off asks for the password
// and a current code, and sends both (#36).
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { apiError, ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

function api(disable: (b: unknown) => Reply) {
	let on = true
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': () => ({ body: { ...ME, user: { ...ME.user, totpEnabled: on } } }),
		'POST /api/v1/me/2fa/disable': (b) => {
			const r = disable(b)
			if (!r.status) on = false
			return r
		},
	})
}

async function openDialog() {
	renderAt('/w1/settings/account')
	await userEvent.click(await screen.findByRole('button', { name: /Manage: Two-step sign-in/ }))
	await userEvent.click(await screen.findByRole('button', { name: 'Turn off' }))
	return screen.findByRole('dialog', { name: 'Turn off two-step sign-in?' })
}

describe('turning off two-step sign-in', () => {
	it('needs the password and a code, and sends both', async () => {
		const calls = api(() => ({ body: { ok: true, tokensEnded: 0 } }))
		const dialog = await openDialog()
		expect(
			within(dialog).getByText(
				'Signing in will need only your password. Your other sessions are signed out, and your personal and AI keys stop working.',
			),
		).toBeInTheDocument()
		const submit = within(dialog).getByRole('button', { name: 'Turn off' })
		expect(submit).toBeDisabled()
		await userEvent.type(within(dialog).getByLabelText('Password'), 'a long password')
		expect(submit).toBeDisabled()
		await userEvent.type(within(dialog).getByRole('textbox', { name: 'Code from your app' }), '123456')
		await userEvent.click(submit)
		await waitFor(() =>
			expect(calls.find((c) => c.path === '/api/v1/me/2fa/disable')?.body).toEqual({
				password: 'a long password',
				code: '123456',
			}),
		)
		await waitFor(() =>
			expect(screen.queryByRole('dialog', { name: 'Turn off two-step sign-in?' })).toBeNull(),
		)
	})

	it('says why it was refused and keeps the dialog open', async () => {
		api(() => apiError(422, 'invalid', 'That password is not right.'))
		const dialog = await openDialog()
		await userEvent.type(within(dialog).getByLabelText('Password'), 'wrong')
		await userEvent.type(within(dialog).getByRole('textbox', { name: 'Code from your app' }), '123456')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Turn off' }))
		expect(await within(dialog).findByText('That password is not right.')).toBeInTheDocument()
	})
})
