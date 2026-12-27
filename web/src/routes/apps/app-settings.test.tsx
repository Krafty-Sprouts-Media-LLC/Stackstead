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

/** A part GitHub builds: the registry image is the active source, its Git source is kept (#1800). */
const onGitHubPart = {
	[`GET ${W}/services/v1`]: {
		body: { ...full(web), source: { active: 'registry', git: { fullName: 'acme/telema' } } },
	},
}

describe("an app's Settings on one page", () => {
	/** The names of the groups on the page, in order. */
	const groups = async () => {
		await screen.findByRole('heading', { level: 1, name: 'Settings' })
		return [...document.querySelectorAll('[data-match="group"] > header')].map((h) => h.textContent)
	}
	/** Opens every group's settings for experts, and gives the names of all the settings shown. */
	const settings = async () => {
		await groups()
		for (const b of screen.queryAllByRole('button', { name: /for experts$/ }))
			if (b.getAttribute('aria-expanded') === 'false') await userEvent.click(b)
		return [...document.querySelectorAll('[id^="set-"]')].map(
			(l) => l.querySelector('span > span')?.textContent ?? '',
		)
	}

	it('opens on all of the app: what the parts share, and nothing of one part', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings')
		expect(await groups()).toEqual([
			'About this app',
			'New versions',
			'Backups',
			'Tell me when',
			'Delete Telema',
		])
		expect(document.body.textContent).not.toContain('Coming soon')
	})

	// #2463, the owner: "is all of an app and each separate part not also repeating?"
	it('no setting of the app is also a setting of a part, and no setting shows twice', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings')
		const app = await settings()
		expect(app).toEqual(expect.arrayContaining(['Icon', 'Name', 'Where the code comes from', 'Plan']))
		for (const part of ['Web', 'PostgreSQL']) {
			cleanup()
			api([web, db])
			renderAt(`/w1/apps/telema/settings?part=${part}`)
			const own = await settings()
			expect(own).toContain('Memory')
			expect(new Set(own).size).toBe(own.length)
			expect(own.filter((x) => app.includes(x) && x !== 'Back up now')).toEqual([])
		}
	})

	it('the part is chosen at the top, and its settings are right under it', async () => {
		api([web, db])
		const router = renderAt('/w1/apps/telema/settings')
		const bar = within(await screen.findByRole('navigation', { name: 'Which part' }))
		expect(bar.getAllByRole('link').map((a) => a.querySelector('b')?.textContent)).toEqual([
			'All of Telema',
			'Web',
			'PostgreSQL',
		])
		expect(bar.getByRole('link', { name: /^All of Telema/ })).toHaveAttribute('aria-current', 'true')
		await userEvent.click(bar.getByRole('link', { name: /^PostgreSQL/ }))
		expect(router.state.location.search).toMatchObject({ part: 'PostgreSQL' })
		expect(await screen.findByRole('region', { name: 'Who can use it' })).toBeInTheDocument()
		// The app's own menu stays as it is.
		expect(screen.getByRole('navigation', { name: 'App sections' })).toHaveTextContent('Overview')
	})

	it('an app with one part has nothing to choose: its settings are all on one page', async () => {
		api([web])
		renderAt('/w1/apps/telema/settings')
		expect(await groups()).toEqual([
			'About this app',
			'New versions',
			'Size',
			'Checking that it works',
			'How it runs',
			'Backups',
			'Tell me when',
			'Delete Telema',
		])
		expect(screen.queryByRole('navigation', { name: 'Which part' })).not.toBeInTheDocument()
	})

	it('a part that runs code, and a database, each have their own groups', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?part=Web')
		expect(await groups()).toEqual(['Size', 'Checking that it works', 'How it runs', 'Delete Web'])
		cleanup()
		api([web, db])
		renderAt('/w1/apps/telema/settings?part=PostgreSQL')
		expect(await groups()).toEqual(['Size', 'What runs', 'Who can use it', 'Its backups', 'Keeping it safe'])
		expect(await screen.findByText(/In Telema’s plan\. Nightly/)).toBeInTheDocument()
	})

	// #2466: the drawing has no such part, so the page's own place for it is held here.
	it('an app part that runs a MariaDB image can become a managed database, under What runs', async () => {
		const shopdb = { ...web, id: 'v3', name: 'shopdb', image: 'mariadb', tag: '11.8' }
		const failed = {
			id: 'r1',
			state: 'failed',
			step: 4,
			stepName: 'the copy and the checks',
			reason: 'a table has 3 rows, the old one 4',
			newName: 'shopdb-managed',
			startedAt: '2026-12-08T10:00:00Z',
			endedAt: '2026-12-08T10:05:00Z',
			keptUntil: null,
		}
		const open = async (run: object | null) => {
			cleanup()
			api([web, shopdb], {
				[`GET ${W}/services/v3`]: { body: full(shopdb) },
				[`GET ${W}/services/v3/convert`]: { body: { run } },
			})
			renderAt('/w1/apps/telema/settings?part=shopdb')
			return within(await screen.findByRole('region', { name: 'What runs' }))
		}
		const never = await open(null)
		expect(never.getByText('Make it a managed database')).toBeInTheDocument()
		// The last try, why it was undone, and the helper let go of it.
		const undone = await open(failed)
		expect(await undone.findByRole('button', { name: 'Try again…' })).toBeEnabled()
		expect(undone.getByText(/a table has 3 rows, the old one 4/)).toBeInTheDocument()
		expect(undone.getByRole('button', { name: 'Let the helper start it…' })).toBeEnabled()
		const stuck = await open({ ...failed, writableLeft: true })
		expect(await stuck.findByRole('button', { name: 'It is writable again…' })).toBeEnabled()
	})

	// #2473: an app with an Update button of its own; nobody makes or pastes a token.
	it('an app may update itself with one of its parts, one at a time', async () => {
		const own = (s: typeof web, settings = {}) => ({
			...full(s, { ...SETTINGS, ...settings }),
			source: { active: 'registry', git: {} },
		})
		const site = { ...web, image: 'ghcr.io/temecms/teme' }
		const updater = { ...site, id: 'v3', name: 'updater' }
		const reply = { body: { ok: true } }
		const calls = api([site, updater, db], {
			[`GET ${W}/services/v1`]: { body: own(site) },
			[`GET ${W}/services/v3`]: { body: own(updater) },
			[`PATCH ${W}/services/v3/settings`]: reply,
		})
		renderAt('/w1/apps/telema/settings')
		// Teme is known by its image, and its updater by name: one switch, not a list of parts (#2490).
		const pick = await screen.findByRole('switch', { name: 'This app may update itself' })
		expect(screen.getByText('With its part updater, which does the updating.')).toBeInTheDocument()
		expect(screen.queryByRole('combobox', { name: 'This app may update itself' })).not.toBeInTheDocument()
		await userEvent.click(pick)
		const sent = (c: typeof calls) =>
			c.filter((x) => x.method === 'PATCH').map((x) => [x.path.split('/').at(-2), x.body])
		await waitFor(() =>
			expect(sent(calls)).toEqual([
				['v3', { settings: { selfUpdate: { variable: 'TEME_STACKSTEAD_TOKEN' } } }],
			]),
		)
		cleanup()
		// Moved to another part, the one before stops, and the name is kept.
		const again = api([site, updater, db], {
			[`GET ${W}/services/v1`]: { body: own(site) },
			[`GET ${W}/services/v3`]: { body: own(updater, { selfUpdate: { variable: 'MY_TOKEN' } }) },
			[`PATCH ${W}/services/v1/settings`]: reply,
			[`PATCH ${W}/services/v3/settings`]: reply,
		})
		renderAt('/w1/apps/telema/settings')
		await waitFor(() =>
			expect(screen.getByRole('switch', { name: 'This app may update itself' })).toBeChecked(),
		)
		// Found by the part's name, too.
		await userEvent.type(screen.getByRole('searchbox', { name: 'What do you want to change?' }), 'updater')
		const now = within(await screen.findByRole('radiogroup', { name: 'Which part updates it' }))
		expect(now.getByRole('radio', { name: 'updater' })).toBeChecked()
		await userEvent.click(now.getByRole('radio', { name: 'Web' }))
		await waitFor(() =>
			expect(sent(again)).toEqual([
				['v3', { settings: { selfUpdate: null } }],
				['v1', { settings: { selfUpdate: { variable: 'MY_TOKEN' } } }],
			]),
		)
	})

	it('an app Stackstead does not know keeps the list of parts', async () => {
		const own = (s: typeof web) => ({ ...full(s), source: { active: 'registry', git: {} } })
		const helper = { ...web, id: 'v3', name: 'updater' }
		api([web, helper], {
			[`GET ${W}/services/v1`]: { body: own(web) },
			[`GET ${W}/services/v3`]: { body: own(helper) },
		})
		renderAt('/w1/apps/telema/settings')
		const pick = await screen.findByRole('combobox', { name: 'This app may update itself' })
		expect(
			within(pick)
				.getAllByRole('option')
				.map((o) => o.textContent),
		).toEqual(['No', 'Yes, with Web', 'Yes, with updater'])
	})

	// #2490: a token put in by hand is used before the key Stackstead gives, also an empty one.
	it.each([
		['its own', { serviceId: 'v3', secret: true }, 'Remove it'],
		['its own, empty', { serviceId: 'v3', secret: false, value: '', empty: true }, 'Remove it'],
		['one for every part', { serviceId: null, secret: true }, 'Open Variables'],
	])('says when a token set by hand (%s) is used instead', async (_, v, press) => {
		const site = { ...web, image: 'ghcr.io/temecms/teme' }
		const updater = { ...site, id: 'v3', name: 'updater' }
		const own = (s: typeof web, more = {}) => ({
			...full(s, { ...SETTINGS, ...more }),
			source: { active: 'registry', git: {} },
		})
		const entry = { id: 'x1', name: 'TEME_STACKSTEAD_TOKEN', set: true, version: 1, ...v }
		const other = {
			id: 'x2',
			name: 'TEME_STACKSTEAD_TOKEN',
			set: true,
			version: 1,
			serviceId: 'v1',
			secret: true,
		}
		const calls = api([site, updater], {
			[`GET ${W}/services/v1`]: { body: own(site) },
			[`GET ${W}/services/v3`]: { body: own(updater, { selfUpdate: { variable: 'TEME_STACKSTEAD_TOKEN' } }) },
			[`GET ${W}/environments/e1/variables`]: { body: { variables: [entry, other] } },
			[`DELETE ${W}/variables/x1`]: { body: { ok: true } },
		})
		renderAt('/w1/apps/telema/settings')
		expect(await screen.findByText('A TEME_STACKSTEAD_TOKEN you set is used instead')).toBeInTheDocument()
		const button = screen.getByRole('button', { name: press })
		if (press !== 'Remove it') return
		await userEvent.click(button)
		await waitFor(() =>
			expect(calls.filter((c) => c.method === 'DELETE').map((c) => c.path)).toEqual([`${W}/variables/x1`]),
		)
	})

	it('what people come to do is first: some of it opens the page that has it', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings')
		const tasks = within(await screen.findByRole('region', { name: 'What do you want to do?' }))
		expect(tasks.getByRole('link', { name: /^Add an address/ })).toHaveAttribute(
			'href',
			'/w1/apps/telema/domains',
		)
		expect(tasks.getByRole('link', { name: /^Change a password or key/ })).toHaveAttribute(
			'href',
			'/w1/apps/telema/variables',
		)
		for (const name of [/^Restart the whole app/, /^Stop the whole app/, /^Add a part/])
			expect(tasks.getByRole('button', { name })).toBeEnabled()
		cleanup()
		api([web, db])
		renderAt('/w1/apps/telema/settings?part=PostgreSQL')
		const own = within(await screen.findByRole('region', { name: 'What do you want to do?' }))
		expect(own.getByRole('button', { name: /^Give PostgreSQL more memory/ })).toBeInTheDocument()
		expect(own.getByRole('button', { name: /^Stop PostgreSQL/ })).toBeInTheDocument()
		expect(own.queryByRole('link', { name: /^Add an address/ })).not.toBeInTheDocument()
	})

	it('gives a part more memory: which part, a size that suits it, and the setting is saved', async () => {
		const map = (id: string, name: string, kind: string, mem: number, limit: number) => ({
			id,
			name,
			kind,
			role: kind === 'database' ? 'database' : 'web',
			status: 'running',
			memBytes: mem * 1024 ** 2,
			limitBytes: limit * 1024 ** 2,
			domains: [],
			reaches: [],
		})
		const calls = api([web, db], {
			[`GET ${W}/projects/p1/map?env=e1`]: {
				body: {
					environment: { id: 'e1', name: 'production', serverId: 's1', serverName: 'main-01' },
					parts: [map('v1', 'Web', 'app', 490, 512), map('v2', 'PostgreSQL', 'database', 100, 512)],
				},
			},
			[`PATCH ${W}/services/v1/settings`]: { body: { ok: true } },
		})
		renderAt('/w1/apps/telema/settings')
		expect(await screen.findByRole('link', { name: /^Web.*Low on memory/ })).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: /^Give it more memory/ }))
		const panel = within(await screen.findByRole('dialog'))
		// The fullest part first, and the first size it fills by less than 60%.
		expect(panel.getByRole('radio', { name: /^Web/ })).toBeChecked()
		expect(panel.getByText('Suggested')).toBeInTheDocument()
		expect(panel.getByRole('button', { name: 'Set it to 1 GB' })).toBeEnabled()
		await userEvent.click(panel.getByRole('button', { name: 'More' }))
		expect(panel.getByRole('button', { name: 'Set it to 1.5 GB' })).toBeInTheDocument()
		await userEvent.click(panel.getByRole('button', { name: 'Use the suggested 1 GB' }))
		await userEvent.click(panel.getByRole('button', { name: 'Set it to 1 GB' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'PATCH')?.body).toMatchObject({
				settings: { memoryBytes: 1024 ** 3 },
			}),
		)
	})

	it('the search looks at the app and every part, by the plain name and the technical one', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings')
		const box = await screen.findByRole('searchbox', { name: 'What do you want to change?' })
		await userEvent.type(box, 'ram')
		expect(await screen.findByRole('region', { name: 'Web · Size' })).toBeInTheDocument()
		expect(screen.getByRole('region', { name: 'PostgreSQL · Size' })).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'About this app' })).not.toBeInTheDocument()
		await userEvent.clear(box)
		await userEvent.type(box, 'health check')
		expect(await screen.findByRole('region', { name: 'Web · Checking that it works' })).toBeInTheDocument()
		await userEvent.clear(box)
		await userEvent.type(box, 'zzz')
		expect(await screen.findByText(/^Nothing found/)).toBeInTheDocument()
	})

	// #1028 review: deleting a database alone would delete its backup records and
	// plan too, so its backups could no longer be listed or restored.
	it('a database is protected, can be stopped, and is deleted only with its app (#1034)', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?part=PostgreSQL&sec=danger')
		const own = await screen.findByRole('region', { name: 'Keeping it safe' })
		expect(own.textContent).toContain('Protect it from deletion')
		expect(screen.getByRole('button', { name: /^Stop PostgreSQL/ })).toBeInTheDocument()
		// Delete is hidden while it is protected, as drawn.
		expect(own.textContent).not.toContain('Only with the app')
		expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument()
	})

	it('Code & build is one build for every part; the branch is a link to Environments', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?sec=code')
		const code = await screen.findByRole('region', { name: 'New versions' })
		expect(within(code).getByText('acme/telema')).toBeInTheDocument()
		expect(within(code).getByText('Branch it follows')).toBeInTheDocument()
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
		const code = await screen.findByRole('region', { name: 'New versions' })
		expect(within(code).getByText('Where it is built')).toBeInTheDocument()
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
		const code = await screen.findByRole('region', { name: 'New versions' })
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
		const code = await screen.findByRole('region', { name: 'New versions' })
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
		const code = await screen.findByRole('region', { name: 'New versions' })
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
		const code = await screen.findByRole('region', { name: 'New versions' })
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
		const code = await screen.findByRole('region', { name: 'New versions' })
		expect(await within(code).findByText('Branch it follows')).toBeInTheDocument()
		expect(within(code).queryByText('Where it is built')).not.toBeInTheDocument()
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
		const code = await screen.findByRole('region', { name: 'New versions' })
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
		const code = await screen.findByRole('region', { name: 'New versions' })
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
		const code = await screen.findByRole('region', { name: 'New versions' })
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

	it('a part’s change that waits for a deploy is named for its part', async () => {
		const ok = vi.spyOn(toast, 'success')
		api([web, db], { [`PATCH ${W}/services/v1/settings`]: { body: { ok: true } } })
		renderAt('/w1/apps/telema/settings?part=Web&sec=run')
		await userEvent.click(await screen.findByRole('button', { name: 'Change Command that starts it' }))
		const box = await screen.findByRole('textbox', { name: 'Command that starts it' })
		await userEvent.clear(box)
		await userEvent.type(box, 'node server.js')
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(ok).toHaveBeenCalledWith(
				'Web · Command that starts it: node server.js',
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
		renderAt('/w1/apps/telema/settings?part=Web&sec=health')
		await userEvent.click(await screen.findByRole('button', { name: 'Change Start it after' }))
		const box = await screen.findByRole('textbox', { name: 'Start it after' })
		await userEvent.type(box, 'installer, migrate')
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() => expect(sent).toMatchObject({ settings: { waitFor: ['installer', 'migrate'] } }))
	})

	it('an old address that names a part’s code opens the app’s Code & build', async () => {
		api([web, db])
		renderAt('/w1/apps/telema/settings?part=v1&sec=code')
		expect(await screen.findByRole('region', { name: 'New versions' })).toBeInTheDocument()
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
		const own = await screen.findByRole('region', { name: 'Keeping it safe' })
		expect(await within(own).findByText('Only with the app')).toBeInTheDocument()
		expect(within(own).queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument()
	})

	it('a part with a volume is deleted only with its app too', async () => {
		const files = { ...web, id: 'v4', name: 'Files' }
		const vol = { ...SETTINGS, volumes: [{ name: 'data', path: '/data' }] }
		api([web, files, db], { [`GET ${W}/services/v4`]: { body: full(files, vol) } })
		renderAt('/w1/apps/telema/settings?part=Files&sec=danger')
		const own = await screen.findByRole('region', { name: 'Keeping it safe' })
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
		await userEvent.click(await screen.findByRole('button', { name: 'Change Name' }))
		const box = await screen.findByRole('textbox', { name: 'Name' })
		await userEvent.clear(box)
		await userEvent.type(box, 'Harbour Tables')
		await userEvent.click(screen.getByRole('button', { name: /^Save/ }))
		await waitFor(() => expect(router.state.location.pathname).toBe('/w1/apps/harbour-tables/settings'))
		expect(router.state.location.search).toMatchObject({ sec: 'general' })
		expect(await screen.findByRole('button', { name: 'Change Name' })).toHaveTextContent('Harbour Tables')
		expect(screen.queryByText('App not found')).not.toBeInTheDocument()
	})

	// #1843: a pattern makes tags deploy instead of pushes; an app on GitHub is told its workflow must follow.
	it('sets the tags that deploy, and says when the workflow must be written again', async () => {
		const warn = vi.spyOn(toast, 'warning')
		const calls = api([web], {
			[`PUT ${W}/environments/e1/deploy-tags`]: { body: { ok: true, tags: 'v*', setUpAgain: true } },
		})
		renderAt('/w1/apps/telema/settings?sec=code')
		await userEvent.click(await screen.findByRole('button', { name: 'Change Only marked versions' }))
		await userEvent.type(await screen.findByRole('textbox', { name: 'Only marked versions' }), 'v*')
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
		await userEvent.click(await screen.findByRole('button', { name: 'Change Its name' }))
		const box = await screen.findByRole('textbox', { name: 'Its name' })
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
		const code = await screen.findByRole('region', { name: 'New versions' })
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
		const code = await screen.findByRole('region', { name: 'New versions' })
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
		expect(await groups()).not.toContain('New versions')
	})

	it('an old address for such a part’s code opens that part, not the app’s build', async () => {
		api([web, worker, db], own)
		renderAt('/w1/apps/telema/settings?part=Worker&sec=code')
		const code = await screen.findByRole('region', { name: 'New versions' })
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

// #1306: the preview rules are on Environments, under Change (their one home, #2463); off, only
// the switch shows.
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
		renderAt('/w1/apps/telema/environments')
		const previews = await screen.findByRole('region', { name: 'Previews' })
		await userEvent.click(await within(previews).findByRole('button', { name: 'Change' }))
		const sec = await screen.findByRole('region', { name: 'How previews work' })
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
		renderAt('/w1/apps/telema/environments')
		const previews = await screen.findByRole('region', { name: 'Previews' })
		await userEvent.click(await within(previews).findByRole('button', { name: 'Change' }))
		const sec = await screen.findByRole('region', { name: 'How previews work' })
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
