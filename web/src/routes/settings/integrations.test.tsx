// Settings, Integrations: Cloudflare with its test result, registry logins,
// the app domain, and the note for people who cannot manage them.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { apiError, ME, mockApi, type Reply, renderAt } from '@/test/app'

/** Cloudflare, the app address and registry logins: Settings, General, Registry logins, Manage. */
async function connections() {
	renderAt('/w1/settings/general')
	const open = await screen.findByRole('button', { name: 'Manage: Connections' }).catch(() => null)
	if (open) await userEvent.click(open)
}

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const as = (role: string) => ({ ...ME, workspaces: [{ ...ME.workspaces[0], role }] })
const CF = {
	id: 'i1',
	kind: 'cloudflare',
	name: 'Cloudflare',
	meta: { domains: 'example.com, shop.example', zones: '[]' },
	createdAt: '2026-11-01T10:00:00Z',
	lastCheckAt: '2026-11-01T10:00:00Z',
}
const REG = {
	id: 'i2',
	kind: 'registry',
	name: 'ghcr.io',
	meta: { server: 'ghcr.io', username: 'acme-bot' },
	createdAt: '2026-11-01T10:00:00Z',
	lastCheckAt: '2026-11-01T10:00:00Z',
}

function api(
	role: string,
	list: () => object[],
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role) },
		[`GET ${W}/integrations`]: () => ({ body: { integrations: list() } }),
		...extra,
	})
}

describe('integrations', () => {
	it('developers see no connection controls', async () => {
		api('developer', () => [])
		renderAt('/w1/settings/general')
		expect(await screen.findByText('Address for new apps')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Manage: Connections' })).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /^Connect/ })).not.toBeInTheDocument()
	})

	it('shows empty states and Cloudflare refusing a token', async () => {
		const msg = 'Cloudflare does not accept this token. Check that it was copied whole and has not expired.'
		api('admin', () => [], { [`POST ${W}/integrations/cloudflare`]: apiError(422, 'invalid', msg) })
		await connections()
		expect(await screen.findByText('No registry logins')).toBeInTheDocument()
		const panel = screen.getByRole('dialog')
		expect(within(panel).getByText('Not connected')).toBeInTheDocument()
		await userEvent.click(within(panel).getByRole('button', { name: 'Connect Cloudflare' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('API token'), 'bad-token')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Test and connect' }))
		expect(await within(dialog).findByText(msg)).toBeInTheDocument()
	})

	it('connects Cloudflare and lists the domains it covers', async () => {
		let list: object[] = []
		const calls = api('admin', () => list, {
			[`POST ${W}/integrations/cloudflare`]: () => {
				list = [CF]
				return { body: { id: 'i1', domains: ['example.com', 'shop.example'] } }
			},
		})
		await connections()
		await userEvent.click(await screen.findByRole('button', { name: 'Connect Cloudflare' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('API token'), 'cf-token-value')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Test and connect' }))
		expect(await screen.findByText('shop.example')).toBeInTheDocument()
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ token: 'cf-token-value' })
		expect(screen.queryByText('cf-token-value')).not.toBeInTheDocument()
	})

	it('a registry login can take every build, into one repository', async () => {
		const calls = api('owner', () => [], { [`POST ${W}/integrations/registries`]: { body: { id: 'i3' } } })
		await connections()
		await userEvent.click(await screen.findByRole('button', { name: 'Add registry login' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Registry'), 'ghcr.io')
		await userEvent.type(within(dialog).getByLabelText('Username'), 'acme-bot')
		await userEvent.type(within(dialog).getByLabelText('Token or password'), 'ghp_x')
		await userEvent.type(
			within(dialog).getByLabelText('Push every build to (optional)'),
			'ghcr.io/acme/stackstead',
		)
		await userEvent.click(within(dialog).getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/registries'))?.body).toMatchObject({
				pushBuilds: true,
				repository: 'ghcr.io/acme/stackstead',
			}),
		)
	})

	it('the Registry example reads as an example, not a typed value (#1802)', async () => {
		api('owner', () => [])
		await connections()
		await userEvent.click(await screen.findByRole('button', { name: 'Add registry login' }))
		const dialog = await screen.findByRole('dialog')
		const box = within(dialog).getByLabelText('Registry')
		expect(box).toHaveAttribute('placeholder', 'e.g. ghcr.io')
	})

	it('Save says what is missing until the login is complete (#1802)', async () => {
		api('owner', () => [])
		await connections()
		await userEvent.click(await screen.findByRole('button', { name: 'Add registry login' }))
		const dialog = await screen.findByRole('dialog')
		const save = within(dialog).getByRole('button', { name: 'Save' })
		expect(save).toBeDisabled()
		expect(
			within(dialog).getByText('To save, add the registry, the username and the token.'),
		).toBeInTheDocument()
		await userEvent.type(within(dialog).getByLabelText('Registry'), 'ghcr.io')
		await userEvent.type(within(dialog).getByLabelText('Username'), 'acme-bot')
		expect(within(dialog).getByText('To save, add the token.')).toBeInTheDocument()
		await userEvent.type(within(dialog).getByLabelText('Token or password'), 'ghp_x')
		expect(within(dialog).queryByText(/^To save, add/)).not.toBeInTheDocument()
		expect(save).toBeEnabled()
	})

	it('asks for a classic GitHub token with read:packages under the token, for ghcr.io only (#1802)', async () => {
		api('owner', () => [])
		await connections()
		await userEvent.click(await screen.findByRole('button', { name: 'Add registry login' }))
		const dialog = await screen.findByRole('dialog')
		const hint = 'A GitHub token (classic) with read:packages'
		expect(within(dialog).queryByText(hint, { exact: false })).not.toBeInTheDocument()
		await userEvent.type(within(dialog).getByLabelText('Registry'), 'ghcr.io')
		expect(within(dialog).getByText(hint, { exact: false })).toBeInTheDocument()
	})

	it('knows ghcr.io however it is typed, and asks for write:packages when pushing (#1802)', async () => {
		api('owner', () => [])
		await connections()
		await userEvent.click(await screen.findByRole('button', { name: 'Add registry login' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Registry'), ' https://GHCR.io/ ')
		expect(
			within(dialog).getByText('A GitHub token (classic) with read:packages.', { exact: false }),
		).toBeInTheDocument()
		expect(
			within(dialog).queryByText('read:packages and write:packages', { exact: false }),
		).not.toBeInTheDocument()
		await userEvent.type(within(dialog).getByLabelText('Push every build to (optional)'), 'ghcr.io/acme/s')
		expect(
			within(dialog).getByText('A GitHub token (classic) with read:packages and write:packages.', {
				exact: false,
			}),
		).toBeInTheDocument()
	})

	it('the missing-fields note is announced and describes Save (#1802)', async () => {
		api('owner', () => [])
		await connections()
		await userEvent.click(await screen.findByRole('button', { name: 'Add registry login' }))
		const dialog = await screen.findByRole('dialog')
		const save = within(dialog).getByRole('button', { name: 'Save' })
		expect(save).toHaveAccessibleDescription('To save, add the registry, the username and the token.')
		expect(within(dialog).getByText(/^To save, add/)).toHaveAttribute('aria-live', 'polite')
		await userEvent.type(within(dialog).getByLabelText('Registry'), 'ghcr.io')
		await userEvent.type(within(dialog).getByLabelText('Username'), 'u')
		await userEvent.type(within(dialog).getByLabelText('Token or password'), 't')
		expect(save).not.toHaveAccessibleDescription()
	})

	it('says Push every build to is not how you build on GitHub (#1802)', async () => {
		api('owner', () => [])
		await connections()
		await userEvent.click(await screen.findByRole('button', { name: 'Add registry login' }))
		const dialog = await screen.findByRole('dialog')
		expect(
			within(dialog).getByText(
				'This keeps a copy of builds made on your server. It is not how you build on GitHub.',
				{
					exact: false,
				},
			),
		).toBeInTheDocument()
	})

	it('adds a registry login with a test image, and removes one', async () => {
		let list: object[] = [REG]
		const calls = api('owner', () => list, {
			[`POST ${W}/integrations/registries`]: { body: { id: 'i3' } },
			[`DELETE ${W}/integrations/i2`]: () => {
				list = []
				return { body: { ok: true } }
			},
		})
		await connections()
		const row = (await screen.findByText('acme-bot')).closest('li') as HTMLElement
		await userEvent.click(screen.getByRole('button', { name: 'Add registry login' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.type(within(dialog).getByLabelText('Registry'), 'registry.gitlab.com')
		await userEvent.type(within(dialog).getByLabelText('Username'), 'deployer')
		await userEvent.type(within(dialog).getByLabelText('Token or password'), 'glpat-x')
		await userEvent.type(
			within(dialog).getByLabelText('Test image (optional)'),
			'registry.gitlab.com/acme/app:1',
		)
		await userEvent.click(within(dialog).getByRole('button', { name: 'Test and save' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/registries'))?.body).toEqual({
				server: 'registry.gitlab.com',
				username: 'deployer',
				token: 'glpat-x',
				testImage: 'registry.gitlab.com/acme/app:1',
			}),
		)
		await userEvent.click(within(row).getByRole('button', { name: 'Remove the login for ghcr.io' }))
		await userEvent.click(
			within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Remove login' }),
		)
		expect(await screen.findByText('No registry logins')).toBeInTheDocument()
	})

	it('the app domain needs Cloudflare', async () => {
		api('admin', () => [])
		await connections()
		expect(await screen.findByText(/Connect Cloudflare first/)).toBeInTheDocument()
		expect(screen.queryByLabelText('App domain')).not.toBeInTheDocument()
	})

	it('sets the app domain', async () => {
		const calls = api('admin', () => [CF], { [`PUT ${W}/app-domain`]: { body: { ok: true } } })
		await connections()
		await userEvent.type(await screen.findByLabelText('App domain'), 'apps.example.com')
		await userEvent.click(screen.getByRole('button', { name: 'Use this domain' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ domain: 'apps.example.com' }),
		)
	})

	// #115: the panel reads the domain in use, so it can say it.
	it('says the app domain in use, and offers temporary addresses only then', async () => {
		api('admin', () => [CF], {
			[`GET ${W}/settings`]: { body: { name: 'Harbour', appDomain: 'apps.harbour.example' } },
		})
		await connections()
		expect(await screen.findByText(/^Apps get addresses under/)).toHaveTextContent(
			'Apps get addresses under apps.harbour.example.',
		)
		expect(screen.getByRole('button', { name: 'Use temporary addresses' })).toBeInTheDocument()
	})

	it('says apps get temporary addresses without one', async () => {
		api('admin', () => [CF], { [`GET ${W}/settings`]: { body: { name: 'Harbour', appDomain: '' } } })
		await connections()
		expect(await screen.findByText('Apps get temporary sslip.io addresses.')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Use temporary addresses' })).not.toBeInTheDocument()
	})
})
