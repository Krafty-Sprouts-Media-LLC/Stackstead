// Settings, API tokens: shown once, revoke with a confirmation, rotate only
// your own, and the empty state.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

/** Your tokens live under Settings, Your account, in a side panel. */
async function openPanel() {
	renderAt('/w1/settings/account')
	await userEvent.click(await screen.findByRole('button', { name: 'Manage: Your tokens' }))
}

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const as = (role: string) => ({ ...ME, workspaces: [{ ...ME.workspaces[0], role }] })
const MINE = {
	id: 't1',
	userId: 'u1',
	name: 'laptop',
	scope: 'personal',
	targetId: null,
	expiresAt: null,
	lastUsedAt: null,
	createdAt: '2026-11-01T10:00:00Z',
}
const THEIRS = { ...MINE, id: 't2', userId: 'u2', name: 'github-actions', scope: 'deploy', targetId: 'a1' }
const PROJECTS = {
	body: {
		projects: [
			{
				id: 'p1',
				name: 'Shop',
				createdAt: '2026-11-01T10:00:00Z',
				environments: [
					{
						id: 'e1',
						name: 'production',
						serverId: 's1',
						serverName: 'web-01',
						services: [
							{ id: 'a1', name: 'web', kind: 'app', status: 'running', image: 'x', tag: '1', groupId: null },
						],
					},
				],
			},
		],
	},
}

function api(
	role: string,
	tokens: () => object[],
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role) },
		[`GET ${W}/tokens`]: () => ({ body: { tokens: tokens() } }),
		[`GET ${W}/projects`]: PROJECTS,
		...extra,
	})
}

const ON_GITHUB = {
	body: {
		projects: [
			{
				...PROJECTS.body.projects[0],
				buildWhere: 'github',
				environments: [{ ...PROJECTS.body.projects[0].environments[0], production: true }],
			},
		],
	},
}

describe('API tokens', () => {
	it('a deploy token of a part of an app that builds on GitHub says its workflow deploys it (#1800)', async () => {
		api('owner', () => [THEIRS], { [`GET ${W}/projects`]: ON_GITHUB })
		await openPanel()
		expect(
			await screen.findByText(/This app builds on GitHub; its workflow deploys it\./),
		).toBeInTheDocument()
	})

	it('the picker leaves out the production parts of an app that builds on GitHub (#1800)', async () => {
		api('owner', () => [], { [`GET ${W}/projects`]: ON_GITHUB })
		await openPanel()
		await userEvent.click((await screen.findAllByRole('button', { name: 'New token' }))[0])
		const dialog = await screen.findByRole('dialog', { name: 'New token' })
		await userEvent.click(within(dialog).getByRole('button', { name: 'Deploy' }))
		expect(within(dialog).queryByRole('button', { name: /Shop/ })).not.toBeInTheDocument()
		expect(within(dialog).getByText('Nothing here for a token to deploy yet.')).toBeInTheDocument()
	})

	it('a deploy token of an app built on its server has no such note, and the picker never offers the app as a whole (#1800)', async () => {
		api('owner', () => [THEIRS])
		await openPanel()
		await screen.findByText('github-actions')
		expect(screen.queryByText(/builds on GitHub/)).not.toBeInTheDocument()
		await userEvent.click((await screen.findAllByRole('button', { name: 'New token' }))[0])
		const dialog = await screen.findByRole('dialog', { name: 'New token' })
		await userEvent.click(within(dialog).getByRole('button', { name: 'Deploy' }))
		await userEvent.click(within(dialog).getByRole('button', { name: /^Shop/ }))
		const list = within(dialog).getByRole('list', { name: 'What it may deploy' })
		// The app opens to its one part; the app itself is only the way in.
		expect(within(list).getByRole('button', { name: 'web, part of Shop' })).toBeInTheDocument()
		expect(within(list).getAllByRole('button')).toHaveLength(2)
	})

	it('token shown once', async () => {
		let list: object[] = []
		const calls = api('developer', () => list, {
			[`POST ${W}/tokens`]: () => {
				list = [MINE]
				return {
					body: { id: 't1', name: 'laptop', scope: 'personal', token: 'ss_p_onceonlyvalue', expiresAt: null },
				}
			},
		})
		await openPanel()
		expect(await screen.findByText('No tokens yet')).toBeInTheDocument()
		await userEvent.click(screen.getAllByRole('button', { name: 'New token' })[0])
		const dialog = await screen.findByRole('dialog', { name: 'New token' })
		await userEvent.type(within(dialog).getByLabelText('Name'), 'laptop')
		await userEvent.click(within(dialog).getByRole('radio', { name: /Never/ }))
		await userEvent.click(within(dialog).getByRole('button', { name: 'Create token' }))
		expect(await screen.findByText('ss_p_onceonlyvalue')).toBeInTheDocument()
		expect(screen.getByText('Copy it now: it is not shown again.')).toBeInTheDocument()
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			name: 'laptop',
			scope: 'personal',
			expiresInDays: 0,
		})
		await userEvent.click(screen.getByRole('button', { name: 'Done' }))
		await waitFor(() => expect(screen.queryByText('ss_p_onceonlyvalue')).not.toBeInTheDocument())
		expect(await screen.findByText('laptop')).toBeInTheDocument()
	})

	it('a deploy token needs a target', async () => {
		const calls = api('developer', () => [], {
			[`POST ${W}/tokens`]: {
				body: { id: 't3', name: 'ci', scope: 'deploy', token: 'ss_d_x', expiresAt: null },
			},
		})
		await openPanel()
		await userEvent.click((await screen.findAllByRole('button', { name: 'New token' }))[0])
		const dialog = await screen.findByRole('dialog', { name: 'New token' })
		await userEvent.click(within(dialog).getByRole('button', { name: 'Deploy' }))
		await userEvent.type(within(dialog).getByLabelText('Name'), 'ci')
		expect(within(dialog).getByRole('button', { name: 'Create token' })).toBeDisabled()
		// Found by typing, without opening the app first.
		await userEvent.type(within(dialog).getByRole('searchbox', { name: 'Find an app or a part' }), 'shop we')
		await userEvent.click(within(dialog).getByRole('button', { name: 'web, part of Shop' }))
		// The list folds to the one chosen, with the keyboard on Change.
		expect(within(dialog).queryByRole('searchbox')).not.toBeInTheDocument()
		expect(within(dialog).getByRole('button', { name: 'Change' })).toHaveFocus()
		await userEvent.click(within(dialog).getByRole('button', { name: 'Create token' }))
		await screen.findByText('ss_d_x')
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			name: 'ci',
			scope: 'deploy',
			targetId: 'a1',
			expiresInDays: 90,
		})
	})

	it("rotate is offered only for the person's own tokens; revoke asks first", async () => {
		let list = [MINE, THEIRS]
		const calls = api('owner', () => list, {
			[`DELETE ${W}/tokens/t2`]: () => {
				list = [MINE]
				return { body: { ok: true } }
			},
		})
		await openPanel()
		const mine = (await screen.findByText('laptop')).closest('li') as HTMLElement
		const theirs = screen.getByText('github-actions').closest('li') as HTMLElement
		expect(within(mine).getByRole('button', { name: 'Rotate laptop' })).toBeInTheDocument()
		expect(within(theirs).queryByRole('button', { name: /Rotate/ })).not.toBeInTheDocument()
		expect(within(theirs).getByText('Can only deploy web')).toBeInTheDocument()
		await userEvent.click(within(theirs).getByRole('button', { name: 'Revoke github-actions' }))
		const confirm = await screen.findByRole('alertdialog')
		await userEvent.click(within(confirm).getByRole('button', { name: 'Revoke token' }))
		await waitFor(() => expect(screen.queryByText('github-actions')).not.toBeInTheDocument())
		expect(calls.some((c) => c.method === 'DELETE' && c.path === `${W}/tokens/t2`)).toBe(true)
	})

	// #115: an owner reads whose token it is, and a group by its own name.
	it("names a token's owner and a deploy group by name", async () => {
		const GROUP = {
			...THEIRS,
			id: 't4',
			name: 'release-ci',
			targetId: 'g1',
			ownerEmail: 'ada@harbour.example',
		}
		const projects = structuredClone(PROJECTS)
		Object.assign(projects.body.projects[0].environments[0], { groups: [{ id: 'g1', name: 'storefront' }] })
		Object.assign(projects.body.projects[0].environments[0].services[0], { groupId: 'g1' })
		api('owner', () => [{ ...MINE, ownerEmail: 'k@example.com' }, GROUP], { [`GET ${W}/projects`]: projects })
		await openPanel()
		const row = (await screen.findByText('release-ci')).closest('li') as HTMLElement
		expect(within(row).getByText('ada@harbour.example')).toBeInTheDocument()
		expect(within(row).getByText('Can only deploy the deploy group storefront')).toBeInTheDocument()
		const mine = screen.getByText('laptop').closest('li') as HTMLElement
		expect(within(mine).getByText('You')).toBeInTheDocument()
		await userEvent.click(screen.getAllByRole('button', { name: 'New token' })[0])
		const dialog = await screen.findByRole('dialog', { name: 'New token' })
		await userEvent.click(within(dialog).getByRole('button', { name: 'Deploy' }))
		await userEvent.click(within(dialog).getByRole('button', { name: /^Shop/ }))
		expect(
			within(dialog).getByRole('button', { name: 'storefront, deploy group of Shop' }),
		).toBeInTheDocument()
		// Its part deploys with it: a token for the part alone would be refused.
		expect(within(dialog).getByRole('button', { name: 'web, part of Shop' })).toBeDisabled()
		expect(
			within(dialog).getByText('Deploys with its group, storefront: choose the group'),
		).toBeInTheDocument()
	})

	it('a deploy token in a webhook address says so, and its webhook secret is shown once with the steps (#111)', async () => {
		const CI = {
			...MINE,
			id: 't4',
			name: 'gh-webhook',
			scope: 'deploy',
			targetId: 'a1',
			addressUsedAt: new Date().toISOString(),
		}
		let list: object[] = [CI]
		const calls = api('developer', () => list, {
			[`POST ${W}/tokens/t4/webhook-secret`]: () => {
				list = [{ ...CI, hasWebhookSecret: true }]
				return { body: { id: 't4', secret: 'whsec_onceonly' } }
			},
		})
		await openPanel()
		const row = (await screen.findByText('gh-webhook')).closest('li') as HTMLElement
		expect(within(row).getByText('In a webhook address')).toBeInTheDocument()
		expect(within(row).getByText(/Make a webhook secret and switch the webhook to it/)).toBeInTheDocument()
		await userEvent.click(within(row).getByRole('button', { name: 'Webhook secret for gh-webhook' }))
		const confirm = await screen.findByRole('alertdialog')
		await userEvent.click(within(confirm).getByRole('button', { name: 'Make the secret' }))
		expect(await screen.findByText('whsec_onceonly')).toBeInTheDocument()
		expect(screen.getByText(/\/hooks\/deploy\/a1$/)).toBeInTheDocument()
		expect(screen.getByText(/Then rotate this token/)).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/tokens/t4/webhook-secret`)).toBe(true)
		await userEvent.click(screen.getByRole('button', { name: 'Done' }))
		await waitFor(() => expect(screen.queryByText('whsec_onceonly')).not.toBeInTheDocument())
	})

	it('rotating shows the new token once', async () => {
		api('developer', () => [MINE], {
			[`POST ${W}/tokens/t1/rotate`]: { body: { id: 't1', token: 'ss_p_rotatedvalue' } },
		})
		await openPanel()
		await userEvent.click(await screen.findByRole('button', { name: 'Rotate laptop' }))
		await userEvent.click(
			within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Rotate token' }),
		)
		expect(await screen.findByText('ss_p_rotatedvalue')).toBeInTheDocument()
	})
})
