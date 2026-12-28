// Backups on a service and the restore page: restore points with keep for
// good, a restore that shows its password once, replacing directly behind
// the typed name, an apply that names the other services a shared volume
// changes, and Home counting a failing backup.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'
const as = (role: string) => ({ ...ME, workspaces: [{ ...ME.workspaces[0], role }] })

const SERVICE = {
	id: 'a1',
	workspaceId: 'w1',
	environmentId: 'e1',
	projectId: 'p1',
	kind: 'app',
	name: 'shop-web',
	image: 'ghcr.io/org/shop',
	tag: 'v1',
	settings: { port: 3000, volumes: [{ name: 'uploads', path: '/up' }] },
	liveSettings: { port: 3000, volumes: [{ name: 'uploads', path: '/up' }] },
	liveImage: 'ghcr.io/org/shop',
	liveTag: 'v1',
	status: 'running',
	createdAt: '2026-11-01T10:00:00Z',
	groupId: null,
}
const COVERAGE = {
	services: [
		{
			serviceId: 'a1',
			name: 'shop-web',
			kind: 'app',
			projectId: 'p1',
			project: 'Shop',
			env: 'production',
			policyId: 'pol1',
			policy: 'Daily',
			state: 'failing',
			reason: 'Access Denied.',
			parts: [
				{ part: 'volumes', lastAt: '2026-11-16T03:04:00Z', held: 0, wanted: 1 },
				{ part: 'settings', lastAt: '2026-11-16T03:04:00Z', held: 1, wanted: 1 },
			],
			lastOk: '2026-11-16T03:04:00Z',
			sqliteHint: true,
		},
	],
}
const RUN = {
	id: 'run1',
	serviceId: 'a1',
	service: 'shop-web',
	storageId: 'st1',
	storage: 'B2 main',
	part: 'volumes',
	status: 'succeeded',
	reason: '',
	snapshotId: 'abcd1234',
	bytes: 2 ** 30,
	kept: false,
	trigger: 'schedule',
	queuedAt: '2026-11-16T03:00:00Z',
	startedAt: '2026-11-16T03:00:00Z',
	finishedAt: '2026-11-16T03:04:00Z',
}
const RESTORE = {
	id: 'r1',
	serviceId: 'a1',
	storageId: 'st1',
	pointAt: '2026-11-16T03:04:00Z',
	parts: ['volumes'],
	state: 'ready',
	copies: { a1: 'c1' },
	checks: [{ name: 'shop-web starts and passes its health check', ok: true, detail: 'Running.' }],
	address: 'shop-web-restore-qwerty.203-0-113-7.sslip.io',
	username: 'restore',
	error: '',
	createdAt: '2026-11-17T09:00:00Z',
	updatedAt: '2026-11-17T09:01:00Z',
	members: ['shop-web'],
	alsoAffected: ['worker'],
	environmentId: 'e1',
	deploys: ['a1'],
}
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
							{
								id: 'a1',
								name: 'shop-web',
								kind: 'app',
								status: 'running',
								image: 'x',
								tag: '1',
								groupId: null,
							},
						],
					},
				],
			},
		],
	},
}

function api(role: string, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role) },
		[`GET ${W}/services/a1`]: { body: SERVICE },
		[`GET ${W}/projects`]: PROJECTS,
		[`GET ${W}/backups/coverage`]: { body: COVERAGE },
		[`GET ${W}/backups/policies`]: {
			body: {
				policies: [
					{
						id: 'pol1',
						name: 'Daily',
						every: 'day',
						at: '03:00',
						keepHourly: 0,
						keepDaily: 7,
						keepWeekly: 4,
						keepMonthly: 6,
						storageIds: ['st1'],
						isDefault: true,
						services: 1,
					},
				],
			},
		},
		[`GET ${W}/backups/runs?service=a1&limit=50`]: { body: { runs: [RUN] } },
		[`GET ${W}/backups/runs?limit=500`]: { body: { runs: [RUN] } },
		[`GET ${W}/backups/storages`]: { body: { storages: [] } },
		[`GET ${W}/backups/restores/r1`]: { body: RESTORE },
		[`GET ${W}/environments/e1/staged`]: { body: { changes: [] } },
		[`GET ${W}/servers`]: { body: { servers: [] } },
		[`GET ${W}/deployments?limit=50`]: { body: { deployments: [] } },
		...extra,
	})
}

describe('Backups on a service', () => {
	it('service backups lists points and keeps one for good', async () => {
		const kept: unknown[] = []
		api('admin', {
			[`POST ${W}/backups/runs/run1/keep`]: (b) => {
				kept.push(b)
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/backups?app=p1')
		expect(await screen.findByText(/What a backup of shop-web holds/)).toBeInTheDocument()
		expect(await screen.findByText(/SQLite/)).toBeInTheDocument()
		// #1098: the policy sits with its schedule, before what a backup holds, away from restoring.
		const when = (await screen.findByText('When it is backed up')).closest('section') as HTMLElement
		expect(await within(when).findByText(/Every day at 03:00 UTC/)).toBeInTheDocument()
		expect(within(when).getByRole('combobox', { name: 'Policy' })).toBeInTheDocument()
		await userEvent.click(await screen.findByRole('button', { name: 'Keep for good' }))
		await waitFor(() => expect(kept).toEqual([{ keep: true }]))
	})

	it('restore shows the password once', async () => {
		const calls = api('developer', {
			[`POST ${W}/backups/restores`]: {
				body: { id: 'r1', username: 'restore', password: 'pw-shown-once-123456' },
			},
		})
		const router = renderAt('/w1/backups?app=p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Restore' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.click(within(dialog).getByRole('button', { name: /Restore into a test copy/ }))
		expect(await screen.findByText('pw-shown-once-123456')).toBeInTheDocument()
		expect(calls.find((c) => c.method === 'POST')?.body).toMatchObject({
			serviceId: 'a1',
			storageId: 'st1',
			parts: ['volumes'],
		})
		await router.navigate({ href: '/w1/backups?app=p1' })
		await router.navigate({ href: '/w1/backups/restores/r1' })
		expect(await screen.findByText(/shop-web-restore-qwerty/)).toBeInTheDocument()
		expect(screen.queryByText('pw-shown-once-123456')).not.toBeInTheDocument()
	})

	it('restore asks in v6 words, and names an old point by its day', async () => {
		api('developer')
		renderAt('/w1/backups?app=p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Restore' }))
		const dialog = await screen.findByRole('dialog')
		expect(within(dialog).getByText(/^Restore shop-web from .+\?$/)).toBeInTheDocument()
		expect(within(dialog).getByText(/The backup from /)).toBeInTheDocument()
		expect(within(dialog).getByRole('button', { name: /Restore into a test copy/ })).toBeInTheDocument()
	})

	it('replace directly needs the typed name', async () => {
		const replaced: unknown[] = []
		api('admin', {
			[`POST ${W}/backups/replace`]: (b) => {
				replaced.push(b)
				return { body: { id: 'r1' } }
			},
		})
		renderAt('/w1/backups?app=p1')
		await userEvent.click(await screen.findByRole('button', { name: 'Restore' }))
		const dialog = await screen.findByRole('dialog')
		await userEvent.click(within(dialog).getByRole('button', { name: /Replace the live data directly/ }))
		const confirm = await screen.findByRole('alertdialog')
		const go = within(confirm).getByRole('button', { name: /Replace/ })
		expect(go).toBeDisabled()
		await userEvent.type(within(confirm).getByRole('textbox'), 'shop-web')
		await userEvent.click(go)
		await waitFor(() => expect(replaced[0]).toMatchObject({ serviceId: 'a1', confirmName: 'shop-web' }))
	})

	it('says what its settings are, and each one the backup would change (#1098)', async () => {
		const settings = [
			{ kind: 'settings', target: 'memoryBytes', change: 'changed', before: '536870912', after: '402653184' },
		]
		api('admin', {
			[`GET ${W}/backups/restores/r1`]: { body: { ...RESTORE, parts: ['volumes', 'settings'], settings } },
		})
		renderAt('/w1/backups/restores/r1')
		const back = await screen.findByRole('region', { name: 'What to put back' })
		expect(await within(back).findByText(/differ from today’s in one place/)).toBeInTheDocument()
		expect(within(back).getByRole('list', { name: 'Settings that change' })).toHaveTextContent(
			'Memory 512 MB → 384 MB',
		)
		const apply = screen.getByRole('region', { name: 'What Apply changes' })
		expect(within(apply).getByText('Its code, variables and addresses')).toBeInTheDocument()
	})

	it('names what its settings are while they are not known', async () => {
		api('admin', {
			[`GET ${W}/backups/restores/r1`]: { body: { ...RESTORE, parts: ['settings'], settings: null } },
		})
		renderAt('/w1/backups/restores/r1')
		expect(await screen.findByText(/Memory, copies, start command, health check/)).toBeInTheDocument()
	})

	it('says when the backup’s settings are today’s', async () => {
		api('admin', {
			[`GET ${W}/backups/restores/r1`]: { body: { ...RESTORE, parts: ['settings'], settings: [] } },
		})
		renderAt('/w1/backups/restores/r1')
		expect(await screen.findByText(/same as today’s, so nothing changes/)).toBeInTheDocument()
	})

	it('apply lists the other services a shared volume affects', async () => {
		api('admin', { [`POST ${W}/backups/restores/r1/apply`]: { body: { ok: true } } })
		renderAt('/w1/backups/restores/r1')
		await userEvent.click(await screen.findByRole('button', { name: 'Apply' }))
		const confirm = await screen.findByRole('alertdialog')
		expect(within(confirm).getByText(/worker/)).toBeInTheDocument()
	})
})

describe('Apply with changes waiting (#1099)', () => {
	const PORT = {
		id: 'settings:a1:port',
		kind: 'settings',
		serviceId: 'a1',
		serviceName: 'shop-web',
		target: 'port',
		change: 'changed',
		before: '3000',
		after: '4000',
	}
	const ELSEWHERE = { ...PORT, id: 'settings:b9:port', serviceId: 'b9', serviceName: 'other' }

	it('lists the waiting changes on the parts it deploys, with Review and Discard, and waits for them', async () => {
		let staged: unknown[] = [PORT, ELSEWHERE]
		const discarded: unknown[] = []
		api('admin', {
			[`GET ${W}/environments/e1/staged`]: () => ({ body: { changes: staged } }),
			[`POST ${W}/environments/e1/staged/discard`]: (b) => {
				discarded.push(b)
				staged = [ELSEWHERE]
				return { body: { ok: true } }
			},
		})
		renderAt('/w1/backups/restores/r1')
		await userEvent.click(await screen.findByRole('button', { name: 'Apply' }))
		const confirm = await screen.findByRole('alertdialog')
		expect(await within(confirm).findByText(/shop-web has 1 change waiting to deploy/)).toBeInTheDocument()
		const list = within(confirm).getByRole('list', { name: 'Changes waiting' })
		expect(within(list).getByText(/3000/)).toBeInTheDocument()
		expect(within(list).queryByText(/other/)).not.toBeInTheDocument()
		expect(within(confirm).getByRole('link', { name: /Review/ })).toHaveAttribute('href', '/w1/apps/p1')
		expect(within(confirm).getByRole('button', { name: 'Apply' })).toBeDisabled()
		await userEvent.click(within(list).getByRole('button', { name: /Discard/ }))
		await waitFor(() => expect(discarded).toEqual([{ ids: ['settings:a1:port'] }]))
		await waitFor(() => expect(within(confirm).getByRole('button', { name: 'Apply' })).toBeEnabled())
		expect(within(confirm).queryByRole('list', { name: 'Changes waiting' })).not.toBeInTheDocument()
	})

	it('lists a waiting shared variable too: it would go live with the restore (#1141)', async () => {
		const SHARED = {
			id: 'v-shared',
			kind: 'variable',
			serviceId: null,
			target: 'API_KEY',
			change: 'changed',
			before: 'old',
			after: 'new',
		}
		api('admin', { [`GET ${W}/environments/e1/staged`]: () => ({ body: { changes: [SHARED] } }) })
		renderAt('/w1/backups/restores/r1')
		await userEvent.click(await screen.findByRole('button', { name: 'Apply' }))
		const confirm = await screen.findByRole('alertdialog')
		expect(
			await within(confirm).findByText(/Shared variables have 1 change waiting to deploy/),
		).toBeInTheDocument()
		const list = within(confirm).getByRole('list', { name: 'Changes waiting' })
		expect(within(list).getByText(/API_KEY/)).toBeInTheDocument()
		expect(within(confirm).getByRole('button', { name: 'Apply' })).toBeDisabled()
	})
})

describe('Home', () => {
	it('home counts a failing backup as needing attention', async () => {
		// An app that has deployed, so Home is the main one, not the first-run guide (#1801).
		api('owner', {
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						{
							id: 'd0',
							projectId: 'p1',
							environmentId: 'e1',
							serviceIds: [],
							serviceNames: [],
							status: 'succeeded',
							trigger: 'manual',
							createdAt: '2026-11-10T22:00:00Z',
						},
					],
				},
			},
		})
		renderAt('/w1')
		expect(await screen.findByRole('article', { name: /shop-web's backups: failing/ })).toBeInTheDocument()
	})
})

it('counts one and several in the apply question (#2418)', async () => {
	const bad = { name: 'x', ok: false, detail: 'No.' }
	api('admin', {
		[`GET ${W}/backups/restores/r1`]: { body: { ...RESTORE, checks: [bad, { ...bad, name: 'y' }] } },
	})
	renderAt('/w1/backups/restores/r1')
	await userEvent.click(await screen.findByRole('button', { name: 'Apply' }))
	const confirm = await screen.findByRole('alertdialog')
	expect(confirm).toHaveTextContent('2 checks did not pass.')
	expect(confirm).toHaveTextContent('shop-web switches to the restored data')
	expect(confirm).toHaveTextContent('This service shares a volume with it and switches too: worker.')
})
