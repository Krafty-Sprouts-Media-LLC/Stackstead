// An app's Settings, second version (ruling 2026-11-29, #1025): the part picker
// with The app first, the app's own groups, each part's own groups, one home per
// setting, no "Coming soon", and search that looks at every part. What each
// line saves is covered where it always was (Source, Behaviour, limits, database).
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Project } from '@/api/apps'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => {
	cleanup()
	localStorage.clear()
	vi.restoreAllMocks()
})

const W = '/api/v1/workspaces/w1'
const web = {
	id: 'v1',
	name: 'Web',
	kind: 'app',
	status: 'running',
	image: 'ghcr.io/acme/web',
	tag: '1.4',
	groupId: null,
}
const db = {
	id: 'v2',
	name: 'PostgreSQL',
	kind: 'database',
	status: 'running',
	image: 'postgres',
	tag: '18',
	groupId: null,
}
const project = (services: Project['environments'][0]['services'], name = 'Telema'): Project => ({
	id: 'p1',
	name,
	slug: 'telema',
	description: 'Tracks shows',
	createdAt: '2026-11-01T10:00:00Z',
	environments: [
		{ id: 'e1', name: 'production', production: true, serverId: 's1', serverName: 'main-01', services },
	],
})

const SETTINGS = {
	port: 3000,
	health: { kind: 'http', path: '/', timeout: '5m0s' },
	replicas: 1,
	stopGrace: '30s',
	memoryBytes: 512 * 1024 ** 2,
	command: ['npm', 'start'],
}
const full = (s: typeof web, settings: object = SETTINGS) => ({
	...s,
	environmentId: 'e1',
	projectId: 'p1',
	settings,
	liveSettings: settings,
	source: { active: 'git', git: { fullName: 'acme/telema' } },
	createdAt: '2026-11-01T10:00:00Z',
})

function api(
	services: Project['environments'][0]['services'],
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': {
			body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'owner' }] },
		},
		[`GET ${W}/projects`]: { body: { projects: [project(services)] } },
		[`GET ${W}/servers`]: { body: { servers: [{ id: 's1', name: 'main-01', status: 'online' }] } },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/services/v1`]: { body: full(web) },
		[`GET ${W}/services/v2`]: {
			body: {
				...full(db as typeof web, { ...SETTINGS, database: { engine: 'postgres', version: '17' } }),
				kind: 'database',
			},
		},
		[`GET ${W}/backups/coverage`]: {
			body: {
				services: [
					{
						serviceId: 'v2',
						name: 'PostgreSQL',
						kind: 'database',
						engine: 'postgres',
						projectId: 'p1',
						project: 'Telema',
						env: 'production',
						policyId: 'pol1',
						policy: 'Nightly',
						state: 'covered',
						reason: '',
						parts: [],
						lastOk: null,
						sqliteHint: false,
					},
				],
			},
		},
		[`GET ${W}/backups/policies`]: {
			body: {
				policies: [
					{
						id: 'pol1',
						name: 'Nightly',
						every: 'day',
						at: '03:00',
						keepHourly: 0,
						keepDaily: 7,
						keepWeekly: 4,
						keepMonthly: 0,
						storageIds: [],
						isDefault: true,
						services: 1,
					},
				],
			},
		},
		...extra,
	})
}

/** The names in one of the column's lists: the groups, or the app's parts. */
const listed = async (name: 'Groups' | 'Parts') =>
	within(await screen.findByRole('list', { name }))
		.getAllByRole('link')
		.map((a) => a.textContent)

/** A part GitHub builds: the registry image is the active source, its Git source is kept (#1800). */
const onGitHubPart = {
	[`GET ${W}/services/v1`]: {
		body: { ...full(web), source: { active: 'registry', git: { fullName: 'acme/telema' } } },
	},
}

describe("an app's Settings with its groups and parts in the column", () => {
	it('opens on The app: its own groups, and not a part’s', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings')
		expect(await listed('Groups')).toEqual([
			'General',
			'Code & build',
			'Copies & previews',
			'Deploy behaviour',
			'Backups',
			'Notifications',
			'Manage parts',
			'Stop or delete Telema',
		])
		expect(screen.getByRole('link', { name: /^(Stop|Delete)/ })).toBeInTheDocument()
		expect(await listed('Parts')).toEqual(['Web', 'PostgreSQL'])
		// A part's own lines are not the app's.
		expect(screen.queryByText('Start command')).not.toBeInTheDocument()
		expect(screen.queryByText('Health check')).not.toBeInTheDocument()
		expect(document.body.textContent).not.toContain('Coming soon')
	})

	// #2196: the menu says whose settings are open, with the whole app and the other parts apart.
	it('a part’s menu is headed by its name, with the way to the app and to the other parts', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?part=PostgreSQL')
		const box = await screen.findByRole('region', { name: 'PostgreSQL: settings' })
		expect(box).toHaveTextContent('One part of Telema')
		expect(within(box).getByRole('link', { name: 'Stop or protect PostgreSQL' })).toBeInTheDocument()
		expect(await listed('Parts')).toEqual(['Web'])
		expect(screen.getByRole('link', { name: 'All of Telema' })).toHaveAttribute(
			'href',
			'/w1/apps/telema/settings',
		)
	})

	it('lists the parts that run code first, then the ones that keep data, each by name (#1032)', async () => {
		const worker = { ...web, id: 'v3', name: 'Worker' }
		const redis = { ...db, id: 'v4', name: 'Redis' }
		api([redis, worker, db, web])
		renderAt('/w1/apps/telema/settings')
		expect(await listed('Parts')).toEqual(['Web', 'Worker', 'PostgreSQL', 'Redis'])
	})

	it('Code & build is one build for every part; the branch is a link to Environments', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(within(code).getByText('acme/telema')).toBeInTheDocument()
		expect(within(code).getByText('Branch')).toBeInTheDocument()
		expect(within(code).getByRole('button', { name: 'Change Branch' })).toBeInTheDocument()
		// The part's own settings are not repeated here.
		expect(within(code).queryByText('Listens on')).not.toBeInTheDocument()
	})

	it('Code & build says where it builds, and Change goes to GitHub with the file to look at and the pull request (#1800)', async () => {
		const calls = api([web, db], {
			[`PUT ${W}/projects/p1/build-where`]: { body: { where: 'github' } },
			[`GET ${W}/projects/p1/build/workflow`]: {
				body: { path: '.github/workflows/stackstead-telema.yml', content: 'name: Stackstead telema' },
			},
			[`POST ${W}/projects/p1/build/github`]: {
				body: { pullRequestUrl: 'https://github.com/acme/telema/pull/7', pullRequestNumber: 7 },
			},
		})
		renderAt('/w1/apps/telema/settings?sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(within(code).getByText('Where it builds')).toBeInTheDocument()
		expect(within(code).getByText('On this server')).toBeInTheDocument()
		await userEvent.click(within(code).getByRole('button', { name: 'Change Where it builds' }))
		expect(await screen.findByText(/a push no longer builds here/)).toBeInTheDocument()
		expect(screen.getByText(/merged and has run once/)).toBeInTheDocument()
		await userEvent.click(await screen.findByRole('button', { name: 'Build on GitHub' }))
		await waitFor(() =>
			expect(calls).toContainEqual(expect.objectContaining({ method: 'PUT', body: { where: 'github' } })),
		)
	})

	it('on GitHub: shows the file, opens the pull request and links to it (#1800)', async () => {
		api([web, db], {
			...onGitHubPart,
			[`GET ${W}/projects`]: {
				body: { projects: [{ ...project([web, db]), buildWhere: 'github' }] },
			},
			[`GET ${W}/projects/p1/build/workflow`]: {
				body: { path: '.github/workflows/stackstead-telema.yml', content: 'name: Stackstead telema' },
			},
			[`POST ${W}/projects/p1/build/github`]: {
				body: { pullRequestUrl: 'https://github.com/acme/telema/pull/7', pullRequestNumber: 7 },
			},
		})
		renderAt('/w1/apps/telema/settings?sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(await within(code).findByText('On GitHub')).toBeInTheDocument()
		await userEvent.click(within(code).getByRole('button', { name: 'Show the file' }))
		expect(await within(code).findByText('name: Stackstead telema')).toBeInTheDocument()
		await userEvent.click(within(code).getByRole('button', { name: 'Open the pull request' }))
		expect(await within(code).findByRole('link', { name: 'Pull request #7' })).toHaveAttribute(
			'href',
			'https://github.com/acme/telema/pull/7',
		)
	})

	it('on GitHub the part is not shown as a ready-made image: it is built on GitHub (#1800)', async () => {
		api([web, db], {
			...onGitHubPart,
			[`GET ${W}/projects`]: { body: { projects: [{ ...project([web, db]), buildWhere: 'github' }] } },
		})
		renderAt('/w1/apps/telema/settings?sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(await within(code).findByText('Built on GitHub')).toBeInTheDocument()
		expect(within(code).queryByText('A ready-made image')).not.toBeInTheDocument()
		expect(within(code).queryByText('Version (tag)')).not.toBeInTheDocument()
	})

	it('a pull request that is already there says the workflow is on the branch, and a refusal shows its words (#1800)', async () => {
		let n = 0
		api([web, db], {
			...onGitHubPart,
			[`GET ${W}/projects`]: { body: { projects: [{ ...project([web, db]), buildWhere: 'github' }] } },
			[`POST ${W}/projects/p1/build/github`]: () =>
				++n === 1
					? { status: 422, body: { error: { code: 'invalid', message: 'Run the set-up again.' } } }
					: {
							body: {
								unchanged: true,
								baseBranch: 'main',
								repo: 'acme/telema',
								workflowPath: '.github/workflows/stackstead-telema.yml',
							},
						},
		})
		renderAt('/w1/apps/telema/settings?sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		await userEvent.click(await within(code).findByRole('button', { name: 'Open the pull request' }))
		expect(await within(code).findByText('Run the set-up again.')).toBeInTheDocument()
		await userEvent.click(within(code).getByRole('button', { name: 'Open the pull request' }))
		expect(
			await within(code).findByText(
				/The workflow is already on main\. Push to main, or run the Stackstead workflow on GitHub, and the first deploy starts\./,
			),
		).toBeInTheDocument()
		expect(within(code).getByRole('link', { name: 'Open the workflow on GitHub' })).toHaveAttribute(
			'href',
			'https://github.com/acme/telema/actions/workflows/stackstead-telema.yml',
		)
	})

	it('on GitHub the Deploy from CI line says the workflow deploys it, with no token step (#1800)', async () => {
		api([web, db], {
			...onGitHubPart,
			[`GET ${W}/projects`]: { body: { projects: [{ ...project([web, db]), buildWhere: 'github' }] } },
		})
		renderAt('/w1/apps/telema/settings?sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(await within(code).findByText('This app’s GitHub workflow deploys it.')).toBeInTheDocument()
		expect(within(code).queryByRole('button', { name: 'Show the step' })).not.toBeInTheDocument()
	})

	it('only production builds on GitHub: in staging the part has its normal server build lines (#1800)', async () => {
		const staging = {
			...project([web, db]),
			buildWhere: 'github',
			environments: [{ ...project([web, db]).environments[0], name: 'staging', production: false }],
		}
		api([web, db], {
			[`GET ${W}/projects`]: { body: { projects: [staging] } },
		})
		renderAt('/w1/apps/telema/settings?sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(await within(code).findByText('Branch')).toBeInTheDocument()
		expect(within(code).queryByText('Where it builds')).not.toBeInTheDocument()
		expect(within(code).queryByText('Built on GitHub')).not.toBeInTheDocument()
	})

	it('once the workflow is set up the panel says so, shows the file and keeps the pull request as a second action (#1800)', async () => {
		api([web, db], {
			...onGitHubPart,
			[`GET ${W}/projects`]: {
				body: { projects: [{ ...project([web, db]), buildWhere: 'github', buildWorkflowSetUp: true }] },
			},
		})
		renderAt('/w1/apps/telema/settings?sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(await within(code).findByText('The workflow is set up')).toBeInTheDocument()
		expect(within(code).getByRole('button', { name: 'Show the file' })).toBeInTheDocument()
		expect(within(code).getByRole('button', { name: 'Open the pull request again' })).toBeInTheDocument()
	})

	it('going back to the server says what happens and asks first (#1800)', async () => {
		const calls = api([web, db], {
			...onGitHubPart,
			[`GET ${W}/projects`]: {
				body: {
					projects: [
						{
							...project([web, db]),
							buildWhere: 'github',
							buildPullRequestUrl: 'https://github.com/acme/telema/pull/7',
						},
					],
				},
			},
			[`PUT ${W}/projects/p1/build-where`]: { body: { where: 'server' } },
		})
		renderAt('/w1/apps/telema/settings?sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(await within(code).findByRole('link', { name: 'Pull request #7' })).toBeInTheDocument()
		await userEvent.click(within(code).getByRole('button', { name: 'Change Where it builds' }))
		const asked = within(await screen.findByRole('alertdialog'))
		expect(asked.getByText(/earlier image back/)).toBeInTheDocument()
		expect(asked.getByText('Close the pull request on GitHub too.')).toBeInTheDocument()
		expect(asked.queryByText(/revoked|token|key GitHub/i)).not.toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PUT')).toBe(false)
		await userEvent.click(screen.getByRole('button', { name: 'Build on this server' }))
		await waitFor(() =>
			expect(calls).toContainEqual(expect.objectContaining({ method: 'PUT', body: { where: 'server' } })),
		)
	})

	it('the tag line of a ready-made image pinned to a sha shows the sha short, and not the digest (#1800)', async () => {
		const sha = `4f1c2a9${'0'.repeat(33)}`
		const tag = `${sha}@sha256:${'e'.repeat(64)}`
		api([{ ...web, tag }, db], {
			[`GET ${W}/services/v1`]: {
				body: { ...full({ ...web, tag }), tag, source: { active: 'registry', git: { waitForChecks: null } } },
			},
		})
		renderAt('/w1/apps/telema/settings?sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(await within(code).findByText('4f1c2a9')).toBeInTheDocument()
		expect(within(code).queryByText(/eeeeeee/)).not.toBeInTheDocument()
	})

	it('Backups names the plan the app follows and links to change it on Backups', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?sec=backups')
		const bk = await screen.findByRole('region', { name: 'Backups' })
		expect(
			await within(bk).findByText(/Nightly: Every day at 03:00 UTC, keeps 7 daily, 4 weekly/),
		).toBeInTheDocument()
		expect(within(bk).getByText('PostgreSQL')).toBeInTheDocument()
		expect(within(bk).getByRole('button', { name: 'Change on Backups' })).toBeInTheDocument()
	})

	it('Manage parts lists each part, code first, each a link to its own settings', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?sec=parts')
		const parts = await screen.findByRole('region', { name: 'Manage parts' })
		const links = within(parts).getAllByRole('link')
		expect(links.map((a) => a.getAttribute('href'))).toEqual([
			'/w1/apps/telema/settings?part=Web',
			'/w1/apps/telema/settings?part=PostgreSQL',
		])
	})

	it('a part that runs code has How it runs, Health & restarts, Memory, CPU & copies, Visitors and its own Danger zone', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?part=Web')
		expect(await listed('Groups')).toEqual([
			'How it runs',
			'Health & restarts',
			'Memory, CPU & copies',
			'Visitors',
			'Stop or delete Web',
		])
		expect(screen.getByRole('link', { name: /^(Stop|Delete)/ })).toBeInTheDocument()
		expect(screen.getByRole('heading', { level: 1, name: 'Web settings' })).toBeInTheDocument()
		const run = await screen.findByRole('region', { name: 'How it runs' })
		expect(within(run).getByText('Start command')).toBeInTheDocument()
		expect(within(run).getByText('Listens on')).toBeInTheDocument()
		// It listens, so it has visitors, and its addresses are on Domains.
		await userEvent.click(screen.getByRole('link', { name: 'Visitors' }))
		expect(await screen.findByRole('button', { name: 'Open Addresses' })).toBeInTheDocument()
	})

	it('a database has Engine & version, Memory & CPU, Who reaches it, Backups and Danger zone, as drawn (#1034)', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?part=PostgreSQL')
		expect(await listed('Groups')).toEqual([
			'Engine & version',
			'Memory & CPU',
			'Who reaches it',
			'Backups',
			'Stop or protect PostgreSQL',
		])
		expect(screen.getByRole('link', { name: /^(Stop|Delete)/ })).toBeInTheDocument()
		const groups = screen.getByRole('list', { name: 'Groups' })
		await userEvent.click(within(groups).getByRole('link', { name: 'Backups' }))
		const bk = await screen.findByRole('region', { name: 'Backups' })
		expect(await within(bk).findByText(/In Telema’s plan\. Nightly/)).toBeInTheDocument()
	})

	it('a database-only app opens on sensible settings: no Code & build, no Deploy behaviour', async () => {
		api([db])
		renderAt('/w1/apps/telema/settings')
		expect(await listed('Groups')).toEqual([
			'General',
			'Copies & previews',
			'Backups',
			'Notifications',
			'Manage parts',
			'Stop or delete Telema',
		])
	})

	it('the search looks at the app and every part, each hit named for its part', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings')
		await userEvent.type(await screen.findByRole('searchbox', { name: 'Search all settings' }), 'memory')
		expect(await screen.findByRole('region', { name: 'Web · Memory, CPU & copies' })).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'General' })).not.toBeInTheDocument()
	})

	it('a part’s change that waits for a deploy is named for its part', async () => {
		const ok = vi.spyOn(toast, 'success')
		api([web, db], { [`PATCH ${W}/services/v1/settings`]: { body: { ok: true } } })
		renderAt('/w1/apps/telema/settings?part=Web')
		await userEvent.click(await screen.findByRole('button', { name: 'Change Start command' }))
		const box = await screen.findByRole('textbox', { name: 'Start command' })
		await userEvent.clear(box)
		await userEvent.type(box, 'node server.js')
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(ok).toHaveBeenCalledWith(
				'Web · Start command: node server.js',
				expect.objectContaining({ description: 'Waits for the next deploy.' }),
			),
		)
	})

	it('Start after sets the parts this one waits to be healthy for (#881)', async () => {
		let sent: unknown
		api([web, db], {
			[`PATCH ${W}/services/v1/settings`]: (b: unknown) => {
				sent = b
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/apps/telema/settings?part=Web')
		await userEvent.click(await screen.findByRole('link', { name: 'Health & restarts' }))
		await userEvent.click(await screen.findByRole('button', { name: 'Change Start after' }))
		const box = await screen.findByRole('textbox', { name: 'Start after' })
		await userEvent.type(box, 'installer, migrate')
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() => expect(sent).toMatchObject({ settings: { waitFor: ['installer', 'migrate'] } }))
	})

	it('an old address that names a part’s code opens the app’s Code & build', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?part=v1&sec=code')
		expect(await screen.findByRole('region', { name: 'Code & build' })).toBeInTheDocument()
	})

	it('the app keeps one Delete, for itself and all its parts; each part keeps its own', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?sec=danger')
		const danger = await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		expect(within(danger).getAllByRole('button', { name: 'Delete' })).toHaveLength(1)
		expect(danger.textContent).toContain('Delete Telema')
		cleanup()
		renderAt('/w1/apps/telema/settings?part=Web&sec=danger')
		const own = await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		expect(own.textContent).toContain('Delete Web')
		expect(within(own).getAllByRole('button', { name: 'Delete' })).toHaveLength(1)
		expect(own.textContent).not.toContain('Delete Telema')
	})

	// #1028 review: deleting a database alone would delete its backup records and
	// plan too, so its backups could no longer be listed or restored.
	it('a database is protected, can be stopped, and is deleted only with its app (#1034)', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?part=PostgreSQL&sec=danger')
		const own = await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		expect(own.textContent).toContain('Protect from deletion')
		expect(own.textContent).toContain('Stop PostgreSQL')
		// Delete is hidden while it is protected, as drawn.
		expect(own.textContent).not.toContain('Only with the app')
		expect(within(own).queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument()
	})

	// #2196: a part's settings say whose they are, and the way to the app's.
	it('says the settings are for one part only, with the way to the app', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?part=Web')
		const words = await screen.findByText(/These settings are for/)
		expect(words).toHaveTextContent('for Web only')
		expect(within(words).getByRole('link', { name: 'App settings' })).toHaveAttribute(
			'href',
			'/w1/apps/telema/settings',
		)
	})

	it('a database not protected says it goes only with its app', async () => {
		api([web, db], {
			[`GET ${W}/services/v2`]: {
				body: {
					...full(db as typeof web, { ...SETTINGS, database: { engine: 'postgres', version: '17' } }),
					protected: false,
				},
			},
		})
		renderAt('/w1/apps/telema/settings?part=PostgreSQL&sec=danger')
		const own = await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		expect(await within(own).findByText('Only with the app')).toBeInTheDocument()
		expect(within(own).queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument()
	})

	it('a part with a volume is deleted only with its app too', async () => {
		const files = { ...web, id: 'v4', name: 'Files' }
		const vol = { ...SETTINGS, volumes: [{ name: 'data', path: '/data' }] }
		api([web, files, db], { [`GET ${W}/services/v4`]: { body: full(files, vol) } })
		renderAt('/w1/apps/telema/settings?part=Files&sec=danger')
		const own = await screen.findByRole('region', { name: /^(Stop|Delete)/ })
		expect(own.textContent).toContain('Only with the app')
		expect(within(own).queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument()
	})

	// #2184: the address carries the app's short name, so a rename moves the page.
	it('renaming the app moves the page to its new address, on the same section', async () => {
		let app = { name: 'Telema', slug: 'telema' }
		api([web], {
			[`GET ${W}/projects`]: () => ({ body: { projects: [{ ...project([web]), ...app }] } }),
			[`PATCH ${W}/projects/${project([web]).id}`]: (b) => {
				app = { name: (b as { name: string }).name, slug: 'harbour-tables' }
				return { body: { ok: true, slug: app.slug } }
			},
		})
		const router = renderAt('/w1/apps/telema/settings?sec=general')
		const box = await screen.findByRole('textbox', { name: 'App name' })
		await userEvent.clear(box)
		await userEvent.type(box, 'Harbour Tables')
		await userEvent.click(screen.getByRole('button', { name: /^Save/ }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/apps/harbour-tables/settings'))
		expect(router.state.location.search).toMatchObject({ sec: 'general' })
		expect(await screen.findByRole('textbox', { name: 'App name' })).toHaveValue('Harbour Tables')
		expect(screen.queryByText('App not found')).not.toBeInTheDocument()
	})

	// #1843: a pattern makes tags deploy instead of pushes; an app on GitHub is told its workflow must follow.
	it('sets the tags that deploy, and says when the workflow must be written again', async () => {
		const warn = vi.spyOn(toast, 'warning')
		const calls = api([web], {
			[`PUT ${W}/environments/e1/deploy-tags`]: { body: { ok: true, tags: 'v*', setUpAgain: true } },
		})
		renderAt('/w1/apps/telema/settings?sec=code')
		await userEvent.click(await screen.findByRole('button', { name: 'Change Deploy only tagged versions' }))
		await userEvent.type(await screen.findByRole('textbox', { name: 'Deploy only tagged versions' }), 'v*')
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(calls).toContainEqual(
				expect.objectContaining({ path: `${W}/environments/e1/deploy-tags`, body: { tags: 'v*' } }),
			),
		)
		await waitFor(() =>
			expect(warn).toHaveBeenCalledWith('One more step: set Build on GitHub up again', expect.anything()),
		)
	})

	// #1920: the address names the part open, so a rename moves it.
	it('renaming a part keeps the page on that part, under its new name', async () => {
		let name = 'Web'
		const calls = api([web], {
			[`GET ${W}/projects`]: () => ({ body: { projects: [project([{ ...web, name }])] } }),
			[`GET ${W}/services/v1`]: () => ({ body: full({ ...web, name }) }),
			[`PATCH ${W}/services/v1`]: (b) => {
				name = (b as { name: string }).name
				return { body: { ok: true } }
			},
		})
		const router = renderAt('/w1/apps/telema/settings?part=Web&sec=run')
		await userEvent.click(await screen.findByRole('button', { name: 'Change Name' }))
		const box = await screen.findByRole('textbox', { name: 'Name' })
		await userEvent.clear(box)
		await userEvent.type(box, 'site')
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() => expect(router.state.location.search).toMatchObject({ part: 'site', sec: 'run' }))
		expect(calls.some((c) => c.method === 'PATCH')).toBe(true)
	})

	// #1028 review: a part built from another repository keeps its own Code &
	// build, and an old address for its code opens it, never the app's build.
	const worker = { ...web, id: 'v3', name: 'Worker' }
	const own = {
		[`GET ${W}/services/v3`]: {
			body: { ...full(worker), source: { active: 'git', git: { fullName: 'acme/jobs', repoId: 2 } } },
		},
	}
	it('a part built from another repository has its own Code & build', async () => {
		api([web, worker, db], own)
		renderAt('/w1/apps/telema/settings?part=Worker')
		expect(await listed('Groups')).toContain('Code & build')
		await userEvent.click(screen.getByRole('link', { name: 'Code & build' }))
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(within(code).getByText('acme/jobs')).toBeInTheDocument()
		expect(within(code).queryByText('acme/telema')).not.toBeInTheDocument()
	})

	it('a part from the same repository with other build arguments shows its own Code & build', async () => {
		api([web, worker, db], {
			[`GET ${W}/services/v3`]: {
				body: {
					...full(worker),
					source: { active: 'git', git: { fullName: 'acme/telema', buildArgs: { MODE: 'jobs' } } },
				},
			},
		})
		renderAt('/w1/apps/telema/settings?part=Worker&sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(within(code).getByText('acme/telema')).toBeInTheDocument()
		cleanup()
		// The same build (waiting for checks, the default, and another GitHub installation change nothing): the app's Code & build is its only home.
		api([web, worker, db], {
			[`GET ${W}/services/v3`]: {
				body: {
					...full(worker),
					source: { active: 'git', git: { fullName: 'acme/telema', waitForChecks: true, installationId: 9 } },
				},
			},
		})
		renderAt('/w1/apps/telema/settings?part=Worker')
		expect(await listed('Groups')).not.toContain('Code & build')
	})

	it('an old address for such a part’s code opens that part, not the app’s build', async () => {
		api([web, worker, db], own)
		renderAt('/w1/apps/telema/settings?part=Worker&sec=code')
		const code = await screen.findByRole('region', { name: 'Code & build' })
		expect(within(code).getByText('acme/jobs')).toBeInTheDocument()
		expect(within(code).queryByText('acme/telema')).not.toBeInTheDocument()
	})
})

// #1096: an app's backups inside the app, with Back up now and Restore there.
describe('backups inside the app', () => {
	const RUNS = {
		runs: [
			{
				id: 'r1',
				serviceId: 'v2',
				service: 'PostgreSQL',
				storageId: 'st1',
				storage: 'Cloudflare R2',
				part: 'database',
				status: 'succeeded',
				reason: '',
				snapshotId: 'sn1',
				bytes: 120 * 1024 ** 2,
				kept: false,
				trigger: 'manual',
				queuedAt: '2026-12-02T03:00:00Z',
				startedAt: '2026-12-02T03:00:01Z',
				finishedAt: '2026-12-02T03:00:09Z',
			},
			{
				id: 'r2',
				serviceId: 'v2',
				service: 'PostgreSQL',
				storageId: 'st1',
				storage: 'Cloudflare R2',
				part: 'database',
				status: 'failed',
				reason: 'The bucket refused the upload.',
				snapshotId: '',
				bytes: 0,
				kept: false,
				trigger: 'schedule',
				queuedAt: '2026-12-01T03:00:00Z',
				startedAt: null,
				finishedAt: '2026-12-01T03:00:05Z',
			},
		],
	}
	const runs = {
		[`GET ${W}/backups/runs?service=v2&limit=1`]: { body: { runs: RUNS.runs.slice(0, 1) } },
		[`GET ${W}/backups/runs?service=v2&limit=5`]: { body: RUNS },
	}

	const run = (o: Partial<(typeof RUNS.runs)[0]>) => ({ ...RUNS.runs[0], ...o })
	const only = (r: unknown[]) => ({
		[`GET ${W}/backups/runs?service=v2&limit=1`]: { body: { runs: r.slice(0, 1) } },
		[`GET ${W}/backups/runs?service=v2&limit=5`]: { body: { runs: r } },
	})
	const viewer = {
		'GET /api/v1/me': {
			body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role: 'viewer' }] },
		},
	}

	it('a viewer is not offered Restore or Back up now: Settings is for developers and up', async () => {
		api([web, db], { ...runs, ...viewer })
		renderAt('/w1/apps/telema/settings?sec=backups')
		// A viewer's Settings address is not found, so nothing on it can restore or back up.
		expect(await screen.findByText('This page is unavailable', {}, { timeout: 5000 })).toBeInTheDocument()
		expect(screen.queryByRole('link', { name: 'Restore' })).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Restore' })).not.toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Back up now' })).not.toBeInTheDocument()
	})

	it('a part with no backup yet says so, on the app and on the part', async () => {
		api([web, db], only([]))
		renderAt('/w1/apps/telema/settings?sec=backups')
		const bk = await screen.findByRole('region', { name: 'Backups' })
		expect(await within(bk).findByText('No backup yet')).toBeInTheDocument()
		expect(within(bk).queryByRole('link', { name: 'Restore' })).not.toBeInTheDocument()
		cleanup()
		api([web, db], only([]))
		renderAt('/w1/apps/telema/settings?part=PostgreSQL&sec=backups')
		expect(
			await screen.findByText('No backup yet. Back up now makes the first.', {}, { timeout: 5000 }),
		).toBeInTheDocument()
	})

	it('a running or failed last backup is said as it is, with no Restore toward it', async () => {
		for (const [o, word] of [
			[{ status: 'running', snapshotId: '', finishedAt: null }, 'Running'],
			[{ status: 'failed', snapshotId: '', reason: 'The bucket refused the upload.' }, 'Failed'],
		] as const) {
			api([web, db], only([run(o as Partial<(typeof RUNS.runs)[0]>)]))
			renderAt('/w1/apps/telema/settings?sec=backups')
			const bk = await screen.findByRole('region', { name: 'Backups' })
			expect(await within(bk).findByText(word)).toBeInTheDocument()
			expect(within(bk).queryByRole('link', { name: 'Restore' })).not.toBeInTheDocument()
			cleanup()
		}
	})

	it('a point that is gone from its storage is not offered for Restore', async () => {
		// The reconcile moves a missing snapshot aside: the run keeps succeeded with no snapshot.
		const gone = run({ id: 'r3', snapshotId: '' })
		api([web, db], only([gone]))
		renderAt('/w1/apps/telema/settings?sec=backups')
		const bk = await screen.findByRole('region', { name: 'Backups' })
		expect(await within(bk).findByText(/120 MB on Cloudflare R2/)).toBeInTheDocument()
		expect(within(bk).queryByRole('link', { name: 'Restore' })).not.toBeInTheDocument()
		cleanup()
		api([web, db], only([gone]))
		renderAt('/w1/apps/telema/settings?part=PostgreSQL&sec=backups')
		const list = await screen.findByRole('list', { name: 'PostgreSQL’s backups' }, { timeout: 5000 })
		expect(within(list).queryByRole('button', { name: 'Restore' })).not.toBeInTheDocument()
	})

	it('the app says each part’s last backup, with Back up now and Restore at the part', async () => {
		api([web, db], runs)
		renderAt('/w1/apps/telema/settings?sec=backups')
		const bk = await screen.findByRole('region', { name: 'Backups' })
		expect(await within(bk).findByText(/120 MB on Cloudflare R2/)).toBeInTheDocument()
		expect(within(bk).getByRole('button', { name: 'Back up now' })).toBeInTheDocument()
		expect(within(bk).getByRole('link', { name: 'Restore' })).toHaveAttribute(
			'href',
			'/w1/apps/telema/settings?part=PostgreSQL&sec=backups',
		)
	})

	it('a database lists its moments, newest first, each with its state, and Restore on a kept point', async () => {
		api([web, db], runs)
		renderAt('/w1/apps/telema/settings?part=PostgreSQL&sec=backups')
		const list = await screen.findByRole('list', { name: 'PostgreSQL’s backups' }, { timeout: 5000 })
		const items = within(list).getAllByRole('listitem')
		expect(items[0]).toHaveTextContent('120 MB on Cloudflare R2 · by hand')
		expect(items[0]).toHaveTextContent('Done')
		expect(within(items[0]).getByRole('button', { name: 'Restore' })).toBeInTheDocument()
		expect(items[1]).toHaveTextContent('The bucket refused the upload.')
		expect(items[1]).toHaveTextContent('Failed')
		expect(within(items[1]).queryByRole('button', { name: 'Restore' })).not.toBeInTheDocument()
		await userEvent.click(within(items[0]).getByRole('button', { name: 'Restore' }))
		expect(await screen.findByRole('dialog')).toBeInTheDocument()
	})
})

// #1306: the preview rules are lines of Copies & previews (the v7 drawing
// envs7.js previewsInSettings); off, only the switch shows.
describe("an app's preview rules", () => {
	const RULES = {
		projectId: 'p1',
		on: false,
		fromEnvironmentId: 'e1',
		keepDays: 0,
		password: true,
		hasPassword: false,
		maxOpen: 3,
		outside: 'ask',
	}
	it('off shows only the switch; switching on saves and shows the new password once', async () => {
		let rules = { ...RULES }
		const calls = api([web], {
			[`GET ${W}/projects/p1/previews`]: () => ({ body: rules }),
			[`PUT ${W}/projects/p1/previews`]: (b) => {
				rules = { ...rules, ...(b as object), hasPassword: true }
				return { body: { ok: true, username: 'preview', password: 'pw-shown-once-123' } }
			},
		})
		renderAt('/w1/apps/telema/settings?sec=copies')
		const sec = await screen.findByRole('region', { name: 'Copies & previews' })
		const sw = await within(sec).findByRole('switch', { name: 'A preview for each pull request' })
		expect(within(sec).queryByText('Password on every preview')).toBeNull()
		await userEvent.click(sw)
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'PUT' && c.path === `${W}/projects/p1/previews`)).toBe(true),
		)
		expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ on: true })
		expect(await screen.findByText('pw-shown-once-123')).toBeInTheDocument()
		expect(await within(sec).findByText('Password on every preview')).toBeInTheDocument()
		expect(within(sec).getByText('At most at once')).toBeInTheDocument()
		expect(within(sec).getByText('From outside')).toBeInTheDocument()
		// Not built, so not drawn.
		expect(within(sec).queryByText('Which parts')).toBeNull()
		expect(within(sec).queryByText(/Sleep/)).toBeNull()
	})

	// #1423: the revealed password is in the dialog only while it is open.
	it('the revealed password is cleared when its dialog closes', async () => {
		const calls = api([web], {
			[`GET ${W}/projects/p1/previews`]: { body: { ...RULES, on: true, hasPassword: true } },
			[`POST ${W}/projects/p1/previews/password`]: {
				body: { username: 'preview', password: 'pw-revealed-456' },
			},
		})
		renderAt('/w1/apps/telema/settings?sec=copies')
		const sec = await screen.findByRole('region', { name: 'Copies & previews' })
		const line = (await within(sec).findByText('The preview password')).closest('[id]') as HTMLElement
		await userEvent.click(within(line).getByRole('button', { name: 'Show' }))
		expect(await screen.findByText('pw-revealed-456')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/projects/p1/previews/password`)).toBe(
			true,
		)
		await userEvent.click(screen.getByRole('button', { name: 'Done' }))
		await waitFor(() => expect(screen.queryByText('pw-revealed-456')).toBeNull())
	})
})
