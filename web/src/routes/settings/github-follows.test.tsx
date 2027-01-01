// Settings, GitHub: the app follows the control server (#1657). Where
// GitHub sends pushes, Send pushes here, the callback note, using an app
// you already have, and linking that app's installations.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { apiError, ME, mockApi, renderAt } from '@/test/app'
import type { GitHubApp } from './GitHubFollows'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const HERE = 'https://panel.harbourpine.com'

function connected(app: Partial<GitHubApp>, extra: Record<string, unknown> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/github`]: {
			body: {
				connected: true,
				app: {
					slug: 'stackstead-harbourpine',
					owner: 'harbourpine',
					hookChecked: true,
					hookUrl: `${HERE}/hooks/github`,
					hookIsHere: true,
					callbackDone: true,
					callbackUrl: `${HERE}/api/v1/github/installed`,
					appUrl: 'https://github.com/apps/stackstead-harbourpine',
					...app,
				},
				installations: [],
			},
		},
		...extra,
	})
}

async function open() {
	renderAt('/w1/settings/github')
	await userEvent.click(await screen.findByRole('button', { name: 'Manage: GitHub' }, { timeout: 5000 }))
}

describe('the app follows the control server', () => {
	it('shows where GitHub sends pushes and sends them here', async () => {
		const calls = connected(
			{ hookUrl: 'https://old.example/hooks/github', hookIsHere: false },
			{ 'POST /api/v1/admin/github/hook/point': { body: { hookUrl: `${HERE}/hooks/github` } } },
		)
		await open()
		expect(await screen.findByText(/GitHub sends this app's pushes to/)).toBeInTheDocument()
		expect(screen.getByText('https://old.example/hooks/github')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Send pushes here' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Your password'), 'a long password')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Send pushes here' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path === '/api/v1/admin/github/hook/point')?.body).toEqual({
				password: 'a long password',
				code: '',
			}),
		)
	})

	it('asks for the password again after Cancel', async () => {
		connected({ hookUrl: 'https://old.example/hooks/github', hookIsHere: false })
		await open()
		await userEvent.click(await screen.findByRole('button', { name: 'Send pushes here' }))
		let dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Your password'), 'typed then cancelled')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
		await userEvent.click(await screen.findByRole('button', { name: 'Send pushes here' }))
		dialog = await screen.findByRole('dialog')
		expect(within(dialog).getByRole('button', { name: 'Send pushes here' })).toBeDisabled()
	})

	it('shows checking before the first read', async () => {
		connected({ hookChecked: false, hookUrl: undefined, hookIsHere: undefined })
		await open()
		expect(await screen.findByText('Checking where GitHub sends pushes…')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Send pushes here' })).not.toBeInTheDocument()
	})

	it('shows the permanent words', async () => {
		const why =
			"The app stackstead-harbourpine refused Stackstead's key, or was deleted on GitHub. Replace it, or use an app you already have."
		connected({ hookError: why })
		await open()
		expect(await screen.findByText(why)).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Send pushes here' })).not.toBeInTheDocument()
	})

	it('callback note goes on Done', async () => {
		const calls = connected(
			{ callbackDone: false },
			{ 'POST /api/v1/admin/github/callback-done': { body: { ok: true } } },
		)
		await open()
		expect(await screen.findByText(/set its Callback URL on GitHub to/)).toBeInTheDocument()
		expect(screen.getByText(`${HERE}/api/v1/github/installed`)).toBeInTheDocument()
		expect(screen.getByRole('link', { name: 'Open the app on GitHub' })).toHaveAttribute(
			'href',
			'https://github.com/apps/stackstead-harbourpine',
		)
		await userEvent.click(screen.getByRole('button', { name: 'Done' }))
		await waitFor(() => expect(calls.some((c) => c.path === '/api/v1/admin/github/callback-done')).toBe(true))
	})

	it('use an app you already have refuses and then saves', async () => {
		let tries = 0
		const calls = mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/github`]: { body: { connected: false, installations: [] } },
			'POST /api/v1/admin/github/take-over': () =>
				++tries === 1
					? apiError(400, 'invalid', "GitHub says that client secret is not this app's.")
					: { body: { slug: 'stackstead-harbourpine' } },
		})
		await open()
		await userEvent.click(await screen.findByRole('button', { name: 'Use an app you already have' }))
		const dialog = await screen.findByRole('dialog')
		const use = within(dialog).getByRole('button', { name: 'Use this app' })
		expect(use).toBeDisabled()
		await userEvent.type(within(dialog).getByLabelText('App ID'), '9001')
		await userEvent.type(within(dialog).getByLabelText('Client ID'), 'Iv1.abc')
		const privateKey = within(dialog).getByLabelText(/Private key/)
		expect(privateKey).toHaveAttribute('data-1p-ignore', 'true')
		expect(privateKey).toHaveAttribute('data-lpignore', 'true')
		expect(privateKey).toHaveAttribute('data-bwignore', 'true')
		await userEvent.type(privateKey, '-----BEGIN RSA PRIVATE KEY-----')
		await userEvent.type(within(dialog).getByLabelText('Client secret'), 'secret')
		await userEvent.type(within(dialog).getByLabelText('Your password'), 'a long password')
		await userEvent.click(use)
		expect(
			await within(dialog).findByText("GitHub says that client secret is not this app's."),
		).toBeInTheDocument()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Use this app' }))
		await waitFor(() => expect(tries).toBe(2))
		expect(calls.filter((c) => c.path === '/api/v1/admin/github/take-over')[1]?.body).toEqual({
			appId: 9001,
			clientId: 'Iv1.abc',
			privateKey: '-----BEGIN RSA PRIVATE KEY-----',
			clientSecret: 'secret',
			password: 'a long password',
			code: '',
		})
	})

	it('links only linkable installations', async () => {
		const calls = connected(
			{ takenOver: true },
			{
				[`GET ${W}/github/taken-over`]: {
					body: {
						installations: [
							{
								installationId: 42,
								account: 'harbourpine',
								accountType: 'Organization',
								onOwner: true,
								linkedHere: false,
								linkedElsewhere: false,
							},
							{
								installationId: 44,
								account: 'someone-else',
								accountType: 'Organization',
								onOwner: false,
								linkedHere: false,
								linkedElsewhere: false,
							},
							{
								installationId: 45,
								account: 'harbourpine-labs',
								accountType: 'Organization',
								onOwner: true,
								linkedHere: false,
								linkedElsewhere: true,
							},
						],
					},
				},
				[`POST ${W}/github/taken-over/link`]: { body: { account: 'harbourpine', repositories: 3 } },
			},
		)
		await open()
		expect(await screen.findByText('Installed on another account: not linked')).toBeInTheDocument()
		expect(screen.getByText('In another workspace')).toBeInTheDocument()
		const links = screen.getAllByRole('button', { name: 'Link to this workspace' })
		expect(links).toHaveLength(1)
		await userEvent.click(links[0])
		await waitFor(() =>
			expect(calls.find((c) => c.path === `${W}/github/taken-over/link`)?.body).toEqual({
				installationId: 42,
			}),
		)
	})
})
