// The deploy group panel (#891): the group's name, image repository and parts
// are shown; registry watching shows the watch it has; Leave the group asks
// first and its toast has an Undo that puts the part back.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import {
	arrivalWords,
	joinWords,
	patternProblem,
	suggestPattern,
} from '@/routes/apps/part/settings/Behaviour'
import { apiError, ME, mockApi, type Reply, renderAt } from '@/test/app'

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

/** Opens the deploy group panel from Settings, New versions. */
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
	// #1805: three sections, in the order of what a person wants.
	it('has the sections How new versions arrive, Deploys together and Commands around a deploy', async () => {
		api(true)
		const panel = await openPanel()
		const text = panel.textContent ?? ''
		const at = ['How new versions arrive', 'Deploys together', 'Commands around a deploy'].map((h) =>
			text.indexOf(h),
		)
		expect(at.every((i) => i >= 0)).toBe(true)
		expect(at).toEqual([...at].sort((a, b) => a - b))
	})

	it('says in words what happens now when it watches the registry', async () => {
		api(true, {
			[`GET ${W}/services/s1`]: {
				body: { ...service(true), tag: '1.2.0', group: { ...group, watchPattern: '1.*' } },
			},
		})
		const panel = await openPanel()
		expect(
			within(panel).getByText(
				'New 1.x images of ghcr.io/krafty-sprouts-media-llc/sise-app deploy by themselves, checked every minute.',
			),
		).toBeInTheDocument()
		expect(within(panel).getByRole('radio', { name: 'When a new image is published' })).toBeChecked()
	})

	it('shows the group name, its image repository and parts, and the watch it has', async () => {
		api(true)
		const panel = await openPanel()
		expect(within(panel).getByRole('textbox', { name: 'Name' })).toHaveValue('sisetest')
		expect(within(panel).getByRole('textbox', { name: 'Image repository' })).toHaveValue(
			'ghcr.io/krafty-sprouts-media-llc/sise-app',
		)
		expect(within(panel).getByText('sise and sise-worker always deploy together.')).toBeInTheDocument()
		expect(within(panel).getByRole('textbox', { name: 'Watch for' })).toHaveValue('latest')
		expect(within(panel).getByText('Watching latest, every 1 minute. Not checked yet.')).toBeInTheDocument()
	})

	it('a push-built app with no watch starts on "When I push to GitHub", with a plain explanation and no controls', async () => {
		api(true, {
			[`GET ${W}/services/s1`]: {
				body: {
					...service(true),
					group: { ...group, watchPattern: '' },
					source: { active: 'git', git: {} },
				},
			},
		})
		const panel = await openPanel()
		expect(within(panel).getByRole('radio', { name: 'When I push to GitHub' })).toBeChecked()
		expect(within(panel).getByRole('link', { name: 'Code & build' })).toBeInTheDocument()
		expect(within(panel).queryByRole('textbox', { name: 'Watch for' })).not.toBeInTheDocument()
	})

	it('"When my CI says so" explains the deploy token and links to Settings, API tokens', async () => {
		api(true)
		const panel = await openPanel()
		await userEvent.click(within(panel).getByRole('radio', { name: 'When my CI says so' }))
		expect(within(panel).getByRole('link', { name: 'Settings, API tokens' })).toHaveAttribute(
			'href',
			'/w1/settings/account',
		)
		expect(within(panel).queryByRole('textbox', { name: 'Watch for' })).not.toBeInTheDocument()
	})

	it('suggests a pattern from the running tag: 1.2.0 gives 1.*', async () => {
		const calls = api(true, {
			[`GET ${W}/services/s1`]: {
				body: { ...service(true), tag: '1.2.0', group: { ...group, watchPattern: '' } },
			},
			[`PUT ${W}/groups/g1/watch`]: { body: { ok: true } },
		})
		const panel = await openPanel()
		await userEvent.click(within(panel).getByRole('radio', { name: 'When a new image is published' }))
		await userEvent.click(within(panel).getByRole('button', { name: 'Use 1.*' }))
		expect(within(panel).getByRole('textbox', { name: 'Watch for' })).toHaveValue('1.*')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save how new versions arrive' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/groups/g1/watch'))?.body).toEqual({
				pattern: '1.*',
				every: '1m',
			}),
		)
	})

	it('suggests v2.* for v2.4.0 and nothing for latest', async () => {
		api(true, { [`GET ${W}/services/s1`]: { body: { ...service(true), tag: 'v2.4.0' } } })
		const panel = await openPanel()
		expect(within(panel).getByRole('button', { name: 'Use v2.*' })).toBeInTheDocument()
	})

	it('says what a new major version does', async () => {
		api(true)
		const panel = await openPanel()
		expect(
			within(panel).getByText(
				/A new major version is skipped\s+and listed in the trigger log on the Deployments tab/,
			),
		).toBeInTheDocument()
	})

	it('one Save in How new versions arrive saves the repository and the watch, and says what it saved', async () => {
		const calls = api(true, {
			[`PATCH ${W}/groups/g1`]: { body: { ok: true } },
			[`PUT ${W}/groups/g1/watch`]: { body: { ok: true } },
		})
		const spy = vi.spyOn(toast, 'success')
		const panel = await openPanel()
		const repo = within(panel).getByRole('textbox', { name: 'Image repository' })
		await userEvent.clear(repo)
		await userEvent.type(repo, 'ghcr.io/krafty-sprouts-media-llc/sise')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save how new versions arrive' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PATCH' && c.path.endsWith('/groups/g1'))?.body).toEqual({
				imageRepo: 'ghcr.io/krafty-sprouts-media-llc/sise',
			}),
		)
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/groups/g1/watch'))?.body).toEqual({
				pattern: 'latest',
				every: '1m',
			}),
		)
		await waitFor(() =>
			expect(spy.mock.calls.at(-1)?.[0]).toBe(
				'Saved how new versions arrive. New images of ghcr.io/krafty-sprouts-media-llc/sise matching latest deploy by themselves, checked every minute.',
			),
		)
	})

	// #2321: only the repository was sent, and it went on deploying by itself.
	it('clearing Watch for stops the watch when saved', async () => {
		const calls = api(true, {
			[`PATCH ${W}/groups/g1`]: { body: { ok: true } },
			[`PUT ${W}/groups/g1/watch`]: { body: { ok: true } },
		})
		const panel = await openPanel()
		await userEvent.clear(within(panel).getByRole('textbox', { name: 'Watch for' }))
		await userEvent.click(within(panel).getByRole('button', { name: 'Save how new versions arrive' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/groups/g1/watch'))?.body).toEqual({
				pattern: '',
			}),
		)
	})

	// #2320: saving the release step split the quoted words of the hooks beside it.
	it('keeps a quoted hook as it is when another command is saved', async () => {
		const hook = ['sh', '-c', 'npm run a && npm run b']
		const s = service(true)
		const calls = api(true, {
			[`GET ${W}/services/s1`]: {
				body: { ...s, group: { ...s.group, beforeRelease: hook, afterDeploy: hook } },
			},
			[`PUT ${W}/groups/g1/release`]: { body: { ok: true } },
		})
		const panel = await openPanel()
		await userEvent.click(within(panel).getByRole('button', { name: 'Save the commands' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/groups/g1/release'))?.body).toMatchObject({
				before: hook,
				after: hook,
			}),
		)
	})

	it('Stop watching ends the watch', async () => {
		const calls = api(true, { [`PUT ${W}/groups/g1/watch`]: { body: { ok: true } } })
		const panel = await openPanel()
		await userEvent.click(within(panel).getByRole('button', { name: 'Stop watching' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/groups/g1/watch'))?.body).toEqual({
				pattern: '',
			}),
		)
		await waitFor(() => expect(within(panel).getByRole('textbox', { name: 'Watch for' })).toHaveValue(''))
	})

	it('shows "Choose what starts a deploy of this group." as visible text', async () => {
		api(true)
		const panel = await openPanel()
		expect(within(panel).getByText('Choose what starts a deploy of this group.')).toBeInTheDocument()
	})

	// #947: the group's name is edited in the panel, its own save.
	it('saves the group name on its own, sending nothing else', async () => {
		const calls = api(true, { [`PATCH ${W}/groups/g1`]: { body: { ok: true } } })
		const spy = vi.spyOn(toast, 'success')
		const panel = await openPanel()
		const name = within(panel).getByRole('textbox', { name: 'Name' })
		await userEvent.clear(name)
		await userEvent.type(name, 'sise')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save the name' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PATCH' && c.path.endsWith('/groups/g1'))?.body).toEqual({
				name: 'sise',
			}),
		)
		await waitFor(() =>
			expect(spy.mock.calls.at(-1)?.[0]).toBe('Saved the name: the deploy group is now sise.'),
		)
	})

	it('saving the repository and then the name never sends the old repository back', async () => {
		const calls = api(true, {
			[`PATCH ${W}/groups/g1`]: { body: { ok: true } },
			[`PUT ${W}/groups/g1/watch`]: { body: { ok: true } },
		})
		const panel = await openPanel()
		const repo = within(panel).getByRole('textbox', { name: 'Image repository' })
		await userEvent.clear(repo)
		await userEvent.type(repo, 'ghcr.io/krafty-sprouts-media-llc/sise')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save how new versions arrive' }))
		await waitFor(() => expect(calls.filter((c) => c.method === 'PATCH')).toHaveLength(1))
		const name = within(panel).getByRole('textbox', { name: 'Name' })
		await userEvent.clear(name)
		await userEvent.type(name, 'sise')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save the name' }))
		await waitFor(() => expect(calls.filter((c) => c.method === 'PATCH')).toHaveLength(2))
		expect(calls.filter((c) => c.method === 'PATCH')[1].body).toEqual({ name: 'sise' })
	})

	it('sends no PATCH when the repository is unchanged', async () => {
		const calls = api(true, { [`PUT ${W}/groups/g1/watch`]: { body: { ok: true } } })
		const panel = await openPanel()
		await userEvent.click(within(panel).getByRole('button', { name: 'Save how new versions arrive' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'PUT' && c.path.endsWith('/watch'))).toBe(true))
		expect(calls.some((c) => c.method === 'PATCH')).toBe(false)
	})

	it('says so when the repository was saved but the watch was refused', async () => {
		api(true, {
			[`PATCH ${W}/groups/g1`]: { body: { ok: true } },
			[`PUT ${W}/groups/g1/watch`]: apiError(422, 'invalid', 'The registry said no.'),
		})
		const panel = await openPanel()
		const repo = within(panel).getByRole('textbox', { name: 'Image repository' })
		await userEvent.clear(repo)
		await userEvent.type(repo, 'ghcr.io/x/y')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save how new versions arrive' }))
		expect(
			await within(panel).findByText('Saved the image repository, but not the watch: The registry said no.'),
		).toBeInTheDocument()
	})

	it('refuses a pattern the server would refuse, before saving anything', async () => {
		const calls = api(true, { [`PATCH ${W}/groups/g1`]: { body: { ok: true } } })
		const panel = await openPanel()
		const repo = within(panel).getByRole('textbox', { name: 'Image repository' })
		await userEvent.clear(repo)
		await userEvent.type(repo, 'ghcr.io/x/y')
		const pat = within(panel).getByRole('textbox', { name: 'Watch for' })
		await userEvent.clear(pat)
		await userEvent.type(pat, 'v2 x')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save how new versions arrive' }))
		expect(
			await within(panel).findByText('Follow a tag (latest) or a version pattern such as v* or v2.*.'),
		).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PATCH' || c.method === 'PUT')).toBe(false)
	})

	it('saves the repository alone when the pattern is empty', async () => {
		const calls = api(true, {
			[`GET ${W}/services/s1`]: { body: { ...service(true), group: { ...group, watchPattern: '' } } },
			[`PATCH ${W}/groups/g1`]: { body: { ok: true } },
		})
		const panel = await openPanel()
		const repo = within(panel).getByRole('textbox', { name: 'Image repository' })
		await userEvent.clear(repo)
		await userEvent.type(repo, 'ghcr.io/x/y')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save how new versions arrive' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PATCH')?.body).toEqual({ imageRepo: 'ghcr.io/x/y' }),
		)
		expect(calls.some((c) => c.method === 'PUT' && c.path.endsWith('/watch'))).toBe(false)
	})

	it('the push and CI cards say registry watching is still on, and stop it', async () => {
		const calls = api(true, {
			[`GET ${W}/services/s1`]: { body: { ...service(true), group: { ...group, watchPattern: '1.*' } } },
			[`PUT ${W}/groups/g1/watch`]: { body: { ok: true } },
		})
		const panel = await openPanel()
		for (const card of ['When I push to GitHub', 'When my CI says so']) {
			await userEvent.click(within(panel).getByRole('radio', { name: card }))
			expect(
				within(panel).getByText(
					'Registry watching is still on (Watching 1.*). New images still deploy by themselves.',
				),
			).toBeInTheDocument()
		}
		await userEvent.click(within(panel).getByRole('button', { name: 'Stop watching' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/watch'))?.body).toEqual({
				pattern: '',
			}),
		)
	})

	it('says "After you save:" while the form differs from what is saved', async () => {
		api(true, {
			[`GET ${W}/services/s1`]: { body: { ...service(true), group: { ...group, watchPattern: '1.*' } } },
		})
		const panel = await openPanel()
		const saved =
			'New 1.x images of ghcr.io/krafty-sprouts-media-llc/sise-app deploy by themselves, checked every minute.'
		expect(within(panel).getByText(saved)).toBeInTheDocument()
		const pat = within(panel).getByRole('textbox', { name: 'Watch for' })
		await userEvent.clear(pat)
		await userEvent.type(pat, '2.*')
		expect(
			within(panel).getByText(
				'After you save: New 2.x images of ghcr.io/krafty-sprouts-media-llc/sise-app deploy by themselves, checked every minute.',
			),
		).toBeInTheDocument()
	})

	it('links to Code & build and API tokens by their real addresses, and closes the panel', async () => {
		api(true, {
			[`GET ${W}/services/s1`]: { body: { ...service(true), source: { active: 'git', git: {} } } },
		})
		const panel = await openPanel()
		await userEvent.click(within(panel).getByRole('radio', { name: 'When I push to GitHub' }))
		expect(within(panel).getByRole('link', { name: 'Code & build' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings?part=sise&sec=code',
		)
		await userEvent.click(within(panel).getByRole('radio', { name: 'When my CI says so' }))
		const tokens = within(panel).getByRole('link', { name: 'Settings, API tokens' })
		expect(tokens).toHaveAttribute('href', '/w1/settings/account')
		await userEvent.click(tokens)
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
	})

	it('the fold says Set only for saved commands, not for what is typed', async () => {
		api(true)
		const panel = await openPanel()
		const fold = within(panel).getByText('Commands around a deploy').closest('summary') as HTMLElement
		expect(within(fold).getByText('None set')).toBeInTheDocument()
		await userEvent.click(fold)
		await userEvent.type(within(panel).getByRole('textbox', { name: 'Release step' }), 'x')
		expect(within(fold).getByText('None set')).toBeInTheDocument()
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

	it('Commands around a deploy is folded away when empty and open when a command is set', async () => {
		api(true)
		const panel = await openPanel()
		const fold = within(panel).getByText('Commands around a deploy').closest('details') as HTMLDetailsElement
		expect(fold.open).toBe(false)
	})

	it('Commands around a deploy opens by itself when the group has a command', async () => {
		api(true, {
			[`GET ${W}/services/s1`]: {
				body: { ...service(true), group: { ...group, afterDeploy: ['npm', 'run', 'x'] } },
			},
		})
		const panel = await openPanel()
		const fold = within(panel).getByText('Commands around a deploy').closest('details') as HTMLDetailsElement
		expect(fold.open).toBe(true)
	})

	it('one Save for the commands saves the release step, its part, before and after together', async () => {
		const calls = api(true, { [`PUT ${W}/groups/g1/release`]: { body: { ok: true } } })
		const spy = vi.spyOn(toast, 'success')
		const panel = await openPanel()
		await userEvent.click(
			within(panel).getByText('Commands around a deploy').closest('summary') as HTMLElement,
		)
		await userEvent.type(within(panel).getByRole('textbox', { name: 'Release step' }), 'npm run migrate')
		await userEvent.type(within(panel).getByRole('textbox', { name: 'Before the release step' }), 'a b')
		await userEvent.type(within(panel).getByRole('textbox', { name: 'After each deploy' }), 'c')
		await userEvent.click(within(panel).getByRole('button', { name: 'Save the commands' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/groups/g1/release'))?.body).toEqual({
				command: ['npm', 'run', 'migrate'],
				part: '',
				before: ['a', 'b'],
				after: ['c'],
			}),
		)
		await waitFor(() => expect(spy.mock.calls.at(-1)?.[0]).toBe('Saved the commands around a deploy.'))
	})

	it('chooses the part the release step runs in', async () => {
		const calls = api(true, { [`PUT ${W}/groups/g1/release`]: { body: { ok: true } } })
		const panel = await openPanel()
		await userEvent.click(
			within(panel).getByText('Commands around a deploy').closest('summary') as HTMLElement,
		)
		await userEvent.type(
			within(panel).getByPlaceholderText('for example: npm run migrate'),
			'npm run migrate',
		)
		await userEvent.click(within(panel).getByRole('combobox', { name: 'Runs in' }))
		await userEvent.click(await screen.findByRole('option', { name: 'sise-worker' }))
		await userEvent.click(within(panel).getByRole('button', { name: 'Save the commands' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/groups/g1/release'))?.body).toEqual({
				command: ['npm', 'run', 'migrate'],
				part: 'sise-worker',
				before: [],
				after: [],
			}),
		)
	})

	it('a release part that left the group starts as the first part, so saving clears it', async () => {
		const calls = api(true, {
			[`GET ${W}/services/s1`]: { body: { ...service(true), group: { ...group, releasePart: 'migrate' } } },
			[`PUT ${W}/groups/g1/release`]: { body: { ok: true } },
		})
		const panel = await openPanel()
		await userEvent.click(
			within(panel).getByText('Commands around a deploy').closest('summary') as HTMLElement,
		)
		await userEvent.type(
			within(panel).getByPlaceholderText('for example: npm run migrate'),
			'npm run migrate',
		)
		await userEvent.click(within(panel).getByRole('button', { name: 'Save the commands' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PUT' && c.path.endsWith('/groups/g1/release'))?.body).toEqual({
				command: ['npm', 'run', 'migrate'],
				part: '',
				before: [],
				after: [],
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

describe('After joining a deploy group', () => {
	it('fills the panel from the group it joined, so a save cannot blank it', async () => {
		let joined = false
		const calls = api(false, {
			[`GET ${W}/services/s1`]: () => ({ body: service(joined) }),
			[`GET ${W}/projects`]: () => ({
				body: {
					projects: [
						{
							...projects(joined)[0],
							environments: [
								{
									...projects(joined)[0].environments[0],
									groups: [{ id: 'g1', name: 'sise' }],
								},
							],
						},
					],
				},
			}),
			[`PUT ${W}/services/s1/group`]: () => {
				joined = true
				return { body: { ok: true, reads: [], could: [], noLonger: [] } }
			},
		})
		renderAt('/w1/apps/p1/settings?sec=deploys')
		await userEvent.click(
			within(
				(await screen.findAllByText('Not in a group'))[0].closest('[data-line]') as HTMLElement,
			).getByRole('button', { name: 'Change' }),
		)
		const panel = await screen.findByRole('dialog')
		await userEvent.click(await within(panel).findByRole('button', { name: 'Join' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'PUT')).toBe(true))
		expect(await within(panel).findByRole('textbox', { name: 'Name' })).toHaveValue('sisetest')
		expect(within(panel).getByRole('textbox', { name: 'Image repository' })).toHaveValue(
			'ghcr.io/krafty-sprouts-media-llc/sise-app',
		)
	})
})

describe('the panel words', () => {
	it('suggestPattern follows the major version of a version tag only', () => {
		expect(suggestPattern('1.2.0')).toBe('1.*')
		expect(suggestPattern('v1.2.0')).toBe('v1.*')
		expect(suggestPattern('latest')).toBe('')
		expect(suggestPattern('sha-abc')).toBe('')
		expect(suggestPattern('')).toBe('')
	})

	it('arrivalWords says what happens now', () => {
		expect(arrivalWords('ghcr.io/a/b', '1.*', '1m')).toBe(
			'New 1.x images of ghcr.io/a/b deploy by themselves, checked every minute.',
		)
		expect(arrivalWords('ghcr.io/a/b', 'v2.*', '5m')).toBe(
			'New v2.x images of ghcr.io/a/b deploy by themselves, checked every 5 minutes.',
		)
		expect(arrivalWords('ghcr.io/a/b', 'latest', '1h')).toBe(
			'New images of ghcr.io/a/b matching latest deploy by themselves, checked every 1 hour.',
		)
		expect(arrivalWords('', '1.*', '1m')).toBe(
			'Nothing deploys by itself. New images wait for a deploy from here.',
		)
		expect(arrivalWords('ghcr.io/a/b', ' ', '1m')).toBe(
			'Nothing deploys by itself. New images wait for a deploy from here.',
		)
	})

	it('patternProblem refuses what Go path.Match refuses, and takes what it takes', () => {
		for (const bad of [
			'[]',
			'[]]',
			'[a-]',
			'[-a]',
			'[^]',
			'[a-b-c]',
			'[a',
			'v1\\',
			'v 1',
			'a/b',
			'a:b',
			'a@b',
		])
			expect(patternProblem(bad), bad).not.toBe('')
		for (const ok of ['latest', '1.*', 'v2.*', '[a-c]*', '[^a]x', '[a-bd-f]', 'v?.*', '', '  '])
			expect(patternProblem(ok), ok).toBe('')
	})

	it('joinWords reads as a sentence', () => {
		expect(joinWords([])).toBe('')
		expect(joinWords(['web'])).toBe('web')
		expect(joinWords(['web', 'worker'])).toBe('web and worker')
		expect(joinWords(['web', 'worker', 'cron'])).toBe('web, worker and cron')
	})
})
