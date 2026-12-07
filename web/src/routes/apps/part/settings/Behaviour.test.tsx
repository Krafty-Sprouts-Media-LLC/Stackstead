// The deploy group panel (#891): the group's name, image repository and parts
// are shown; registry watching shows the watch it has; Leave the group asks
// first and its toast has an Undo that puts the part back.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => {
	localStorage.clear()
	vi.restoreAllMocks()
})

const W = '/api/v1/workspaces/w1'
const settings = {
	port: 8080,
	health: { kind: 'http', path: '/health', port: 8080, timeout: '5m0s' },
	replicas: 1,
	source: 'image',
}
const group = {
	id: 'g1',
	name: 'sisetest',
	imageRepo: 'ghcr.io/krafty-sprouts-media-llc/sise-app',
	releaseCommand: null,
	beforeRelease: null,
	afterDeploy: null,
	watchPattern: 'latest',
	watchEvery: '1m0s',
}
const service = (inGroup: boolean) => ({
	id: 's1',
	name: 'sise',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/krafty-sprouts-media-llc/sise-app',
	tag: 'latest',
	groupId: inGroup ? 'g1' : null,
	group: inGroup ? group : undefined,
	environmentId: 'e1',
	projectId: 'p1',
	settings,
	liveSettings: settings,
	createdAt: '2026-11-01T10:00:00Z',
	source: { active: 'registry', git: {} },
	sourceAccessLost: false,
})
const members = (inGroup: boolean) => [
	{
		id: 's1',
		name: 'sise',
		kind: 'app',
		status: 'running',
		image: 'ghcr.io/krafty-sprouts-media-llc/sise-app',
		tag: 'latest',
		groupId: inGroup ? 'g1' : null,
	},
	{
		id: 's2',
		name: 'sise-worker',
		kind: 'app',
		status: 'running',
		image: 'ghcr.io/krafty-sprouts-media-llc/sise-app',
		tag: 'latest',
		groupId: inGroup ? 'g1' : null,
	},
]
const projects = (inGroup: boolean) => [
	{
		id: 'p1',
		name: 'sise',
		createdAt: '2026-11-01T10:00:00Z',
		environments: [
			{
				id: 'e1',
				name: 'production',
				serverId: 'sv1',
				serverName: 'edge-01',
				gitBranch: 'main',
				services: members(inGroup),
				groups: inGroup ? [{ id: 'g1', name: 'sise' }] : [],
			},
		],
	},
]

function api(inGroup: boolean, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: ME },
		[`GET ${W}/projects`]: { body: { projects: projects(inGroup) } },
		[`GET ${W}/services/s1`]: { body: service(inGroup) },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/services/s1/addresses`]: { body: { addresses: [] } },
		[`GET ${W}/services/s1/variables`]: { body: { variables: [] } },
		[`GET ${W}/environments/e1/variables`]: { body: { variables: [] } },
		[`GET ${W}/github/repositories`]: { body: { repositories: [] } },
		[`PUT ${W}/services/s1/group`]: { body: {} },
		...extra,
	})
}

/** Opens the deploy group panel from Settings, Deploy behaviour. */
async function openPanel() {
	renderAt('/w1/apps/p1/settings?sec=deploys')
	await userEvent.click(
		within((await screen.findAllByText('In sisetest'))[0].closest('[data-line]') as HTMLElement).getByRole(
			'button',
			{ name: 'Change' },
		),
	)
	return screen.findByRole('dialog')
}

describe('Deploy group panel', () => {
	it('shows the group name, its image repository and parts, and the watch it has', async () => {
		api(true)
		const panel = await openPanel()
		expect(within(panel).getByRole('textbox', { name: 'Name' })).toHaveValue('sisetest')
		expect(within(panel).getByRole('textbox', { name: 'Image repository' })).toHaveValue(
			'ghcr.io/krafty-sprouts-media-llc/sise-app',
		)
		expect(within(panel).getByText('sise-worker')).toBeInTheDocument()
		expect(within(panel).getByRole('textbox', { name: 'Watch for' })).toHaveValue('latest')
		expect(within(panel).getByText('Watching latest, every 1 minute. Not checked yet.')).toBeInTheDocument()
	})

	// #947: the group's name and image repository are edited in the panel.
	it('saves the group name and image repository', async () => {
		const calls = api(true, { [`PATCH ${W}/groups/g1`]: { body: { ok: true } } })
		const panel = await openPanel()
		const name = within(panel).getByRole('textbox', { name: 'Name' })
		await userEvent.clear(name)
		await userEvent.type(name, 'sise')
		const repo = within(panel).getByRole('textbox', { name: 'Image repository' })
		await userEvent.clear(repo)
		await userEvent.type(repo, 'ghcr.io/krafty-sprouts-media-llc/sise')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save name and repository' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PATCH' && c.path.endsWith('/groups/g1'))?.body).toEqual({
				name: 'sise',
				imageRepo: 'ghcr.io/krafty-sprouts-media-llc/sise',
			}),
		)
	})

	// #1337 for later: importing the Compose file again matches groups by name.
	it('says a renamed group is not the one an import matches', async () => {
		api(true)
		const panel = await openPanel()
		expect(
			within(panel).getByText(/Importing its Compose file again matches groups by name/),
		).toBeInTheDocument()
	})

	it('says when registry watching last checked, as a clock time', async () => {
		const at = new Date()
		at.setHours(21, 24, 0, 0)
		const checked = at.toISOString()
		api(true, {
			[`GET ${W}/services/s1`]: { body: { ...service(true), group: { ...group, watchChecked: checked } } },
		})
		const panel = await openPanel()
		expect(
			within(panel).getByText('Watching latest, every 1 minute. Last checked 9:24 PM.'),
		).toBeInTheDocument()
	})

	it('says when registry watching has not checked yet', async () => {
		api(true)
		const panel = await openPanel()
		expect(within(panel).getByText('Watching latest, every 1 minute. Not checked yet.')).toBeInTheDocument()
	})

	it('chooses the part the release step runs in', async () => {
		const calls = api(true, { [`PUT ${W}/groups/g1/release`]: { body: { ok: true } } })
		const panel = await openPanel()
		await userEvent.type(
			within(panel).getByPlaceholderText('for example: npm run migrate'),
			'npm run migrate',
		)
		await userEvent.click(within(panel).getByRole('combobox', { name: 'Runs in' }))
		await userEvent.click(await screen.findByRole('option', { name: 'sise-worker' }))
		await userEvent.click(within(panel).getByRole('button', { name: 'Set release step' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/groups/g1/release'))?.body).toEqual({
				command: ['npm', 'run', 'migrate'],
				part: 'sise-worker',
			}),
		)
	})

	it('a release part that left the group starts as the first part, so saving clears it', async () => {
		const calls = api(true, {
			[`GET ${W}/services/s1`]: { body: { ...service(true), group: { ...group, releasePart: 'migrate' } } },
			[`PUT ${W}/groups/g1/release`]: { body: { ok: true } },
		})
		const panel = await openPanel()
		await userEvent.type(
			within(panel).getByPlaceholderText('for example: npm run migrate'),
			'npm run migrate',
		)
		await userEvent.click(within(panel).getByRole('button', { name: 'Set release step' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/groups/g1/release'))?.body).toEqual({
				command: ['npm', 'run', 'migrate'],
				part: '',
			}),
		)
	})

	it('no example from another framework is offered as a placeholder', async () => {
		api(true)
		const panel = await openPanel()
		expect(within(panel).queryByPlaceholderText(/php artisan/)).not.toBeInTheDocument()
	})

	it('Leave the group asks first, and its toast offers Undo that puts the part back', async () => {
		const calls = api(true)
		const spy = vi.spyOn(toast, 'success')
		const panel = await openPanel()
		await userEvent.click(within(panel).getByRole('button', { name: 'Leave the group' }))
		const dialog = await screen.findByRole('alertdialog')
		expect(within(dialog).getByText('Leave the group sisetest?')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PUT' && c.path.endsWith('/services/s1/group'))).toBe(false)
		await userEvent.click(within(dialog).getByRole('button', { name: 'Leave the group' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/services/s1/group'))?.body).toEqual({
				groupId: null,
			}),
		)
		const undo = spy.mock.calls.at(-1)?.[1] as { action?: { label: string; onClick: () => void } } | undefined
		expect(undo?.action?.label).toBe('Undo')
		undo?.action?.onClick()
		await waitFor(() =>
			expect(
				calls.filter((c) => c.method === 'PUT' && c.path.endsWith('/services/s1/group')).at(-1)?.body,
			).toEqual({
				groupId: 'g1',
			}),
		)
	})
})

// #1242: a part that joins a group reads the shared values limited to the
// group's parts (an app's values from Add an app); the toast names them.
describe('Joining a deploy group', () => {
	it('names the shared values the part now reads', async () => {
		const others = [
			...members(false),
			{
				id: 's3',
				name: 'web',
				kind: 'app',
				status: 'running',
				image: 'ghcr.io/acme/web',
				tag: '1',
				groupId: 'g2',
			},
		]
		const calls = api(false, {
			[`GET ${W}/projects`]: {
				body: {
					projects: [
						{
							...projects(false)[0],
							environments: [
								{
									...projects(false)[0].environments[0],
									services: others,
									// Named by its own name, not its parts' (#115).
									groups: [{ id: 'g2', name: 'web-group' }],
								},
							],
						},
					],
				},
			},
			[`PUT ${W}/services/s1/group`]: {
				body: { ok: true, reads: ['APP_KEY', 'BETTER_AUTH_URL'], could: ['STRIPE_KEY'], noLonger: [] },
			},
			[`POST ${W}/services/s1/shared-variables`]: { body: { given: ['STRIPE_KEY'] } },
		})
		const spy = vi.spyOn(toast, 'success')
		const asked = vi.spyOn(toast, 'message')
		renderAt('/w1/apps/p1/settings?sec=deploys')
		await userEvent.click(
			within(
				(await screen.findAllByText('Not in a group'))[0].closest('[data-line]') as HTMLElement,
			).getByRole('button', { name: 'Change' }),
		)
		const panel = await screen.findByRole('dialog')
		expect(within(panel).getByText('or join a group')).toBeInTheDocument()
		expect(within(panel).getByRole('combobox', { name: 'Group to join' })).toHaveTextContent('web-group')
		await userEvent.click(within(panel).getByRole('button', { name: 'Join' }))
		await waitFor(() => expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ groupId: 'g2' }))
		await waitFor(() =>
			expect(spy).toHaveBeenCalledWith(
				'sise now deploys with its group. It reads APP_KEY, BETTER_AUTH_URL from its next deploy.',
				undefined,
			),
		)
		// A value limited to other parts by hand is not given without asking (#1244).
		await waitFor(() => expect(asked).toHaveBeenCalled())
		const [text, opts] = asked.mock.calls.at(-1) as [
			string,
			{ action: { label: string; onClick: () => void } },
		]
		expect(text).toBe('sise could also read STRIPE_KEY, limited to other parts by hand.')
		expect(opts.action.label).toBe('Let it read STRIPE_KEY')
		opts.action.onClick()
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/services/s1/shared-variables'))?.body).toEqual({
				names: ['STRIPE_KEY'],
			}),
		)
	})

	it('leaving says which values it still reads as the only part listed (#1249)', async () => {
		api(true, {
			[`PUT ${W}/services/s1/group`]: {
				body: { ok: true, reads: [], could: [], noLonger: [], stillReads: ['MAIL_FROM'] },
			},
		})
		const spy = vi.spyOn(toast, 'success')
		const panel = await openPanel()
		await userEvent.click(within(panel).getByRole('button', { name: 'Leave the group' }))
		const dialog = await screen.findByRole('alertdialog')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Leave the group' }))
		await waitFor(() =>
			expect(spy.mock.calls.at(-1)?.[0]).toBe(
				'sise left sisetest. Its release step no longer runs for it. It still reads MAIL_FROM: it is the only part listed, and taking it off would give it to every part. Change it in Variables.',
			),
		)
	})

	it('leaving names the app’s values the part stops reading', async () => {
		api(true, {
			[`PUT ${W}/services/s1/group`]: { body: { ok: true, reads: [], could: [], noLonger: ['APP_KEY'] } },
		})
		const spy = vi.spyOn(toast, 'success')
		const panel = await openPanel()
		await userEvent.click(within(panel).getByRole('button', { name: 'Leave the group' }))
		const dialog = await screen.findByRole('alertdialog')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Leave the group' }))
		await waitFor(() =>
			expect(spy.mock.calls.at(-1)?.[0]).toBe(
				'sise left sisetest. Its release step no longer runs for it. It stops reading APP_KEY from its next deploy.',
			),
		)
	})
})
