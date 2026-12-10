import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { safeRedirect } from '@/auth/session'
import { apiError, ME, mockApi, renderAt } from '@/test/app'

const SETUP_DONE = { 'GET /api/v1/setup/status': { body: { needed: false } } }
const SIGNED_OUT = { 'GET /api/v1/me': apiError(401, 'unauthenticated', 'Please sign in.') }

afterEach(() => localStorage.clear())

describe('route guard', () => {
	it('sends a signed-out person to sign in, remembering where they were going', async () => {
		mockApi({ ...SETUP_DONE, ...SIGNED_OUT })
		const router = renderAt('/')
		expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeInTheDocument()
		expect(router.state.location.pathname).toBe('/signin')
		expect(router.state.location.search).toEqual({ redirect: '/' })
	})

	// #33: a reload between the password and the code goes back to the code
	// step, not the password.
	it('sends a session that still owes its code to the code step', async () => {
		mockApi({
			...SETUP_DONE,
			'GET /api/v1/me': apiError(
				401,
				'mfa_pending',
				'Enter the 6-digit code from your authenticator app to finish signing in.',
			),
		})
		const router = renderAt('/w1/apps')
		expect(await screen.findByRole('heading', { name: 'Two-step sign-in' })).toBeInTheDocument()
		expect(router.state.location.pathname).toBe('/signin/code')
		expect(router.state.location.search).toEqual({ redirect: '/w1/apps' })
	})

	it('sends everyone to setup while first-time setup is needed', async () => {
		mockApi({ 'GET /api/v1/setup/status': { body: { needed: true } }, ...SIGNED_OUT })
		renderAt('/')
		expect(await screen.findByText('Open the full setup link')).toBeInTheDocument()
	})
})

describe('setup', () => {
	it('setup submits token from query string', async () => {
		let done = false
		const calls = mockApi({
			'GET /api/v1/setup/status': () => ({ body: { needed: !done } }),
			'GET /api/v1/me': () => (done ? { body: ME } : apiError(401, 'unauthenticated', 'Please sign in.')),
			'POST /api/v1/setup': () => {
				done = true
				return { status: 201, body: {} }
			},
		})
		const router = renderAt('/setup?token=tok-123')
		await userEvent.type(await screen.findByLabelText('Workspace name'), 'Harbour & Pine')
		await userEvent.type(screen.getByLabelText('Your email'), 'ada@example.com')
		await userEvent.type(screen.getByLabelText('Password'), 'a long enough password')
		await userEvent.click(screen.getByRole('button', { name: 'Create and sign in' }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1'))
		expect(calls.find((c) => c.path === '/api/v1/setup')?.body).toEqual({
			token: 'tok-123',
			email: 'ada@example.com',
			password: 'a long enough password',
			workspaceName: 'Harbour & Pine',
		})
	})

	it('says setup is done when it already is', async () => {
		mockApi({ ...SETUP_DONE, ...SIGNED_OUT })
		renderAt('/setup?token=old')
		expect(await screen.findByText('This setup link was already used')).toBeInTheDocument()
	})
})

describe('sign in', () => {
	it('login shows server message on 401', async () => {
		const msg =
			"That email and password don't match. Check for typos, or ask your workspace owner to reset access."
		mockApi({
			...SETUP_DONE,
			...SIGNED_OUT,
			'POST /api/v1/auth/login': apiError(401, 'unauthenticated', msg),
		})
		renderAt('/signin')
		await userEvent.type(await screen.findByLabelText('Email'), 'ada@example.com')
		await userEvent.type(screen.getByLabelText('Password'), 'wrong password')
		await userEvent.click(screen.getByRole('button', { name: 'Sign in' }))
		expect(await screen.findByText(msg)).toBeInTheDocument()
		expect(screen.getByLabelText('Password')).toHaveAttribute('aria-invalid', 'true')
	})

	it('login with mfaRequired navigates to 2FA', async () => {
		mockApi({ ...SETUP_DONE, ...SIGNED_OUT, 'POST /api/v1/auth/login': { body: { mfaRequired: true } } })
		const router = renderAt('/signin?redirect=%2F')
		await userEvent.type(await screen.findByLabelText('Email'), 'ada@example.com')
		await userEvent.type(screen.getByLabelText('Password'), 'a long enough password')
		await userEvent.click(screen.getByRole('button', { name: 'Sign in' }))
		expect(
			await screen.findByText(/^Enter the 6-digit code from your authenticator app./),
		).toBeInTheDocument()
		expect(router.state.location.pathname).toBe('/signin/code')
	})

	it('shows the rate limit as a form message', async () => {
		const msg = 'Too many attempts. Wait 15 minutes, then try again.'
		mockApi({ ...SETUP_DONE, ...SIGNED_OUT, 'POST /api/v1/auth/login': apiError(429, 'rate_limited', msg) })
		renderAt('/signin')
		await userEvent.type(await screen.findByLabelText('Email'), 'ada@example.com')
		await userEvent.type(screen.getByLabelText('Password'), 'x')
		await userEvent.click(screen.getByRole('button', { name: 'Sign in' }))
		expect(await screen.findByRole('alert')).toHaveTextContent(msg)
	})
})

describe('two-step code', () => {
	it('submits the six digits and shows a wrong code', async () => {
		const msg = "That code didn't match. Check the time on your phone and try the newest code."
		const calls = mockApi({ 'POST /api/v1/auth/2fa': apiError(422, 'invalid', msg) })
		renderAt('/signin/code')
		await userEvent.type(await screen.findByLabelText('Six-digit code'), '123456')
		expect(await screen.findByRole('alert')).toHaveTextContent(msg)
		expect(calls.find((c) => c.path === '/api/v1/auth/2fa')?.body).toEqual({ code: '123456' })
	})
})

describe('invite', () => {
	const info = {
		workspace: 'Okafor Bakeries',
		role: 'developer',
		email: 'chidi@example.com',
		hasAccount: false,
	}

	it('invite shows workspace and role', async () => {
		mockApi({ 'GET /api/v1/invites/tok': { body: info }, ...SIGNED_OUT })
		renderAt('/invite/tok')
		expect(await screen.findByText('Okafor Bakeries')).toBeInTheDocument()
		expect(screen.getByText('Developer')).toBeInTheDocument()
		expect(screen.getByText(/Deploy and change apps/)).toBeInTheDocument()
		expect(screen.getByLabelText('Choose a password')).toBeInTheDocument()
	})

	it('asks someone signed in as another person to sign out first', async () => {
		mockApi({
			'GET /api/v1/invites/tok': { body: { ...info, hasAccount: true } },
			'GET /api/v1/me': { body: ME },
		})
		renderAt('/invite/tok')
		expect(
			await screen.findByRole('button', { name: 'Sign out and continue as chidi@example.com' }),
		).toBeInTheDocument()
	})

	it('lets the invited person join with one click when signed in', async () => {
		const me = { ...ME, user: { ...ME.user, email: 'Chidi@example.com' } }
		mockApi({
			'GET /api/v1/invites/tok': { body: { ...info, hasAccount: true } },
			'GET /api/v1/me': { body: me },
		})
		renderAt('/invite/tok')
		expect(await screen.findByRole('button', { name: 'Join Okafor Bakeries' })).toBeInTheDocument()
	})

	// #1721: the dashboard addresses a workspace by its short name, so after
	// joining, the page goes there, not to the workspace's id.
	const UUID = '0193c1a2-0000-7000-8000-0000000000aa'
	const joined = { id: UUID, slug: 'okafor-bakeries', name: 'Okafor Bakeries', role: 'developer' }
	const accepted = (signedIn: boolean) => ({
		body: { signedIn, workspace: { id: UUID, name: 'Okafor Bakeries', slug: 'okafor-bakeries' } },
	})

	it('a new account lands on the workspace it joined, by its short name', async () => {
		let signedIn = false
		const chidi = {
			user: { ...ME.user, email: 'chidi@example.com', instanceAdmin: false },
			workspaces: [joined],
		}
		mockApi({
			...SETUP_DONE,
			'GET /api/v1/invites/tok': { body: info },
			'GET /api/v1/me': () => (signedIn ? { body: chidi } : SIGNED_OUT['GET /api/v1/me']),
			'POST /api/v1/invites/accept': () => {
				signedIn = true
				return accepted(true)
			},
		})
		const router = renderAt('/invite/tok')
		await userEvent.type(await screen.findByLabelText('Choose a password'), 'chidi long password')
		await userEvent.click(screen.getByRole('button', { name: 'Join Okafor Bakeries' }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/okafor-bakeries'))
		expect(screen.queryByText(/Nothing lives at this address/)).not.toBeInTheDocument()
	})

	it('someone already signed in lands on the workspace they joined, by its short name', async () => {
		let joinedIt = false
		const me = { ...ME, user: { ...ME.user, email: 'chidi@example.com' } }
		mockApi({
			...SETUP_DONE,
			'GET /api/v1/invites/tok': { body: { ...info, hasAccount: true } },
			'GET /api/v1/me': () => ({ body: joinedIt ? { ...me, workspaces: [...me.workspaces, joined] } : me }),
			'POST /api/v1/invites/accept': () => {
				joinedIt = true
				return accepted(false)
			},
		})
		const router = renderAt('/invite/tok')
		await userEvent.click(await screen.findByRole('button', { name: 'Join Okafor Bakeries' }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/okafor-bakeries'))
		expect(screen.queryByText(/Nothing lives at this address/)).not.toBeInTheDocument()
	})

	it('explains a used or expired link', async () => {
		mockApi({
			'GET /api/v1/invites/tok': apiError(
				422,
				'invalid',
				'This invite link was already used or has expired.',
			),
			...SIGNED_OUT,
		})
		renderAt('/invite/tok')
		expect(await screen.findByText('This invite link was already used or has expired')).toBeInTheDocument()
	})
})

describe('password link', () => {
	it('shows the expired state when the link is used up', async () => {
		mockApi({
			'POST /api/v1/auth/reset': apiError(
				422,
				'invalid',
				'This password link was already used or has expired.',
			),
		})
		renderAt('/reset/tok')
		await userEvent.type(await screen.findByLabelText('New password'), 'a long enough password')
		await userEvent.type(screen.getByLabelText('Type it again'), 'a long enough password')
		await userEvent.click(screen.getByRole('button', { name: 'Set password' }))
		expect(await screen.findByText('This password link was already used or has expired')).toBeInTheDocument()
	})

	it('will not send two different passwords', async () => {
		mockApi({})
		renderAt('/reset/tok')
		await userEvent.type(await screen.findByLabelText('New password'), 'a long enough password')
		await userEvent.type(screen.getByLabelText('Type it again'), 'a different password!')
		expect(screen.getByText('The two passwords are different.')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Set password' })).toBeDisabled()
	})
})

describe('safeRedirect', () => {
	it('keeps same-site paths and drops anything else', () => {
		expect(safeRedirect('/invite/abc')).toBe('/invite/abc')
		expect(safeRedirect('//evil.example')).toBe('/')
		expect(safeRedirect('/\\evil.example')).toBe('/')
		expect(safeRedirect('https://evil.example')).toBe('/')
		expect(safeRedirect(undefined)).toBe('/')
	})
})

describe('local development sign-in', () => {
	it('is offered only when the control server says so, and signs in', async () => {
		let signedIn = false
		const calls = mockApi({
			'GET /api/v1/setup/status': { body: { needed: false, devSignIn: 'ada@example.com' } },
			'GET /api/v1/me': () => (signedIn ? { body: ME } : apiError(401, 'unauthenticated', 'Please sign in.')),
			'POST /api/v1/auth/dev-signin': () => {
				signedIn = true
				return { body: { email: 'ada@example.com' } }
			},
			'GET /api/v1/workspaces/w1/servers': { body: { servers: [] } },
			'GET /api/v1/workspaces/w1/projects': { body: { projects: [] } },
		})
		renderAt('/signin')
		await userEvent.click(
			await screen.findByRole('button', { name: 'Sign in as ada@example.com (local development)' }),
		)
		await waitFor(() => expect(calls.some((c) => c.path === '/api/v1/auth/dev-signin')).toBe(true))
	})

	it('is not offered on a normal control server', async () => {
		mockApi({ ...SETUP_DONE, ...SIGNED_OUT })
		renderAt('/signin')
		expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /local development/ })).not.toBeInTheDocument()
	})
})

describe('sign-in page, the browser walk', () => {
	it('without a mail service, points a forgotten password at an instance admin', async () => {
		mockApi({ ...SETUP_DONE, ...SIGNED_OUT })
		renderAt('/signin')
		expect(
			await screen.findByText('Forgot your password? Ask an instance admin to set a new password.'),
		).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: 'Forgot your password?' })).not.toBeInTheDocument()
	})
})

describe('forgot your password', () => {
	it('is offered with a mail service and gives the same answer', async () => {
		const calls = mockApi({
			'GET /api/v1/setup/status': { body: { needed: false, forgot: true } },
			...SIGNED_OUT,
			'POST /api/v1/auth/forgot': {
				body: { message: 'If that address has an account, a link is on its way.' },
			},
		})
		renderAt('/signin')
		await userEvent.type(await screen.findByLabelText('Email'), 'bea@example.com')
		await userEvent.click(await screen.findByRole('link', { name: 'Forgot your password?' }))
		expect(await screen.findByRole('heading', { name: 'Forgot your password?' })).toBeInTheDocument()
		expect(screen.getByLabelText('Email')).toHaveValue('bea@example.com')
		await userEvent.click(screen.getByRole('button', { name: 'Email me a link' }))
		expect(
			await screen.findByText('If that address has an account, a link is on its way.'),
		).toBeInTheDocument()
		expect(screen.getByText(/It works once, for 30 minutes/)).toBeInTheDocument()
		expect(calls.find((c) => c.path === '/api/v1/auth/forgot')?.body).toEqual({ email: 'bea@example.com' })
	})

	it('a used or expired link says how long links last', async () => {
		mockApi({
			'POST /api/v1/auth/reset': apiError(
				422,
				'invalid',
				'This password link was already used or has expired.',
			),
		})
		renderAt('/reset/tok')
		await userEvent.type(await screen.findByLabelText('New password'), 'a long enough password')
		await userEvent.type(screen.getByLabelText('Type it again'), 'a long enough password')
		await userEvent.click(screen.getByRole('button', { name: 'Set password' }))
		expect(await screen.findByText(/30 minutes when you asked for one by email/)).toBeInTheDocument()
	})
})
