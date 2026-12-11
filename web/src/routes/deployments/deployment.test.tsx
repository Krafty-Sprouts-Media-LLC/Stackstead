// The pipeline screen (demo/pipeline-v2.html): the step that failed is
// chosen with its log, what a part waited for is said in words, the banners
// offer what the state allows, and the tab title follows the state.
import { act, cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Role } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => {
	localStorage.clear()
	vi.useRealTimers()
})

/** The technical log is hidden until it is asked for (#1794). */
async function openLog() {
	// A failed deploy opens its log by itself.
	const show = await screen.findByRole('button', { name: /^(Show|Hide) the log$/ })
	if (show.textContent === 'Show the log') await userEvent.click(show)
	return screen.findByRole('region', { name: 'Step log' })
}

const W = '/api/v1/workspaces/w1'
const SHA = `4f1c2a9${'0'.repeat(33)}`
const at = (s: number) => new Date(Date.UTC(2026, 10, 10, 14, 2, s)).toISOString()

const deployment = (over: object = {}) => ({
	id: 'd1',
	groupId: 'g1',
	serviceId: null,
	serviceIds: ['s1', 's2'],
	trigger: 'git',
	tag: '4f1c2a9',
	status: 'failed',
	failedStep: 'release',
	reason: 'the command exited with code 1',
	log: '',
	startedBy: 'kofi',
	createdAt: at(0),
	startedAt: at(1),
	finishedAt: at(150),
	source: 'git',
	commit: SHA,
	label: '',
	environmentId: 'e1',
	environmentName: 'production',
	projectId: 'p1',
	serverName: 'edge-01',
	groupName: 'booking',
	services: [
		{ id: 's1', name: 'booking-api' },
		{ id: 's2', name: 'booking-web' },
	],
	images: { s1: { image: 'stackstead/a:b', digest: 'sha256:1', commit: SHA, repo: 'harbourpine/booking' } },
	...over,
})

const step = (
	key: string,
	state: string,
	start: number,
	run: number | null,
	end: number | null,
	message = '',
) => ({
	key,
	state,
	startedAt: at(start),
	runAt: run == null ? null : at(run),
	finishedAt: end == null ? null : at(end),
	message,
})

const FAILED_STEPS = [
	step('build:s1', 'succeeded', 2, 2, 60),
	step('build:s2', 'succeeded', 2, 40, 90),
	step('checks', 'succeeded', 90, 90, 95),
	step('release', 'failed', 100, 100, 110, 'the command exited with code 1'),
]

function api(
	role: Role,
	dep: () => object,
	steps: () => object[],
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, workspaces: [{ ...ME.workspaces[0], role }] } },
		[`GET ${W}/deployments/d1`]: () => ({ body: dep() }),
		[`GET ${W}/deployments/d1/steps`]: () => ({ body: { steps: steps() } }),
		[`GET ${W}/deployments/d1/steps/release/log`]: {
			text: 'Running the release step: php artisan migrate\nERROR: column "reminder_sent_at" already exists\n',
		},
		[`GET ${W}/deployments/d1/steps/checks/log`]: { text: 'Waiting for the checks of 4f1c2a9 on GitHub.\n' },
		[`GET ${W}/deployments/d1/steps/build:s1/log`]: { text: '#1 load build definition\n' },
		...extra,
	})
}

describe('the pipeline screen', () => {
	it('the failed step is chosen and its log shown', async () => {
		api(
			'developer',
			() => deployment(),
			() => FAILED_STEPS,
		)
		renderAt('/w1/deployments/d1')
		const log = await openLog()
		expect(await within(log).findByText(/column "reminder_sent_at" already exists/)).toBeInTheDocument()
		expect(within(log).getByRole('heading', { name: /^Release step/ })).toBeInTheDocument()
		expect(screen.getByRole('button', { name: /^Release step/, pressed: true })).toBeInTheDocument()
		expect(
			screen.getByText(/It stopped at release step\. The version before is still live\./),
		).toBeInTheDocument()
	})

	// With the previous log kept while the next loaded, a click showed the old step's lines
	// under the new step's title, and "Reading the log..." never showed (#1145).
	it('a clicked step never shows the previous step’s lines while its own load', async () => {
		api(
			'developer',
			() => deployment(),
			() => FAILED_STEPS,
			{
				[`GET ${W}/deployments/d1/steps/checks/log`]: {
					stream: new ReadableStream<Uint8Array>({ start() {} }),
				},
			},
		)
		renderAt('/w1/deployments/d1')
		const log = await openLog()
		await within(log).findByText(/column "reminder_sent_at" already exists/)
		await userEvent.click(screen.getByRole('button', { name: /^GitHub checks/ }))
		expect(await within(log).findByText('Reading the log…')).toBeInTheDocument()
		expect(within(log).queryByText(/reminder_sent_at/)).not.toBeInTheDocument()
	})

	// A cut-off step name can be read by hovering it (#1107).
	it('a step name that may be cut short has its full name as a title', async () => {
		api(
			'developer',
			() => deployment(),
			() => FAILED_STEPS,
		)
		renderAt('/w1/deployments/d1')
		await openLog()
		for (const b of screen.getAllByRole('button', { name: /^(GitHub checks|Release step)/ })) {
			const label = b.querySelector('span.truncate') as HTMLElement
			expect(label.getAttribute('title')).toBe(label.textContent)
		}
	})

	it('what a part waited for is said in words, apart from how long it ran (#811)', async () => {
		api(
			'developer',
			() => deployment({ status: 'running', failedStep: '', reason: '', finishedAt: null }),
			() => [step('build:s1', 'succeeded', 2, 20, 50), step('build:s2', 'waiting', 2, null, null)],
		)
		renderAt('/w1/deployments/d1')
		await openLog()
		const first = await screen.findByRole('button', { name: /^booking-api/ })
		const second = screen.getByRole('button', { name: /^booking-web/ })
		expect(first).toHaveTextContent('waited 18 s for a build slot')
		expect(first).toHaveTextContent('30 s')
		expect(second).not.toHaveTextContent('waited')
	})

	it('Show every step shows the whole deployment log (#811)', async () => {
		api(
			'developer',
			() => deployment({ log: 'whole log line one\nwhole log line two' }),
			() => FAILED_STEPS,
		)
		renderAt('/w1/deployments/d1')
		const log = await openLog()
		await userEvent.click(await within(log).findByRole('button', { name: 'Show every step' }))
		expect(within(log).getByRole('heading', { name: 'Every step' })).toBeInTheDocument()
		expect(within(log).getByText('whole log line two')).toBeInTheDocument()
		await userEvent.type(within(log).getByRole('textbox', { name: 'Find in this log' }), 'two')
		expect(within(log).getByText('1 found')).toBeInTheDocument()
	})

	it('retry from the failed step calls deploy.retry', async () => {
		const calls = api(
			'developer',
			() => deployment(),
			() => FAILED_STEPS,
			{
				[`POST ${W}/deployments/d1/retry`]: { body: { deploymentId: 'd1' } },
			},
		)
		renderAt('/w1/deployments/d1')
		await userEvent.click((await screen.findAllByRole('button', { name: 'Retry from the release step' }))[0])
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/deployments/d1/retry`)).toBe(true),
		)
	})

	it('waiting for checks offers go live without waiting to admins only', async () => {
		const running = () => deployment({ status: 'running', failedStep: '', reason: '', finishedAt: null })
		const steps = () => [
			step('build:s1', 'succeeded', 2, 2, 60),
			step('checks', 'running', 60, 60, null),
			step('checks:tests', 'running', 60, 60, null),
		]
		api('developer', running, steps)
		const first = renderAt('/w1/deployments/d1')
		expect(await screen.findByText(/waiting for GitHub's checks/i)).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Go live without waiting' })).not.toBeInTheDocument()
		first.history.destroy()
		cleanup()

		const calls = api('admin', running, steps, {
			[`POST ${W}/deployments/d1/skip-checks`]: { body: { deploymentId: 'd1' } },
		})
		renderAt('/w1/deployments/d1')
		await userEvent.click(await screen.findByRole('button', { name: 'Go live without waiting' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/deployments/d1/skip-checks`)).toBe(
				true,
			),
		)
	})

	it('a newer push shows the replacement notice', async () => {
		api(
			'developer',
			() => deployment({ status: 'cancelled', failedStep: '', reason: 'replaced by a newer push (ccccccc)' }),
			() => [step('build:s1', 'succeeded', 2, 2, 60), step('checks', 'cancelled', 60, 60, 70)],
		)
		renderAt('/w1/deployments/d1')
		expect(await screen.findByText(/A newer push \(ccccccc\) replaced this deploy/)).toBeInTheDocument()
	})

	it('the tab title follows the state', async () => {
		api(
			'developer',
			() => deployment(),
			() => FAILED_STEPS,
		)
		renderAt('/w1/deployments/d1')
		await waitFor(() => expect(document.title).toMatch(/^✕ Failed · booking · Stackstead$/))
	})

	it('restoring the snapshot offers the app rollback, off unless chosen', async () => {
		const steps = () => [
			...FAILED_STEPS.slice(0, 3),
			step('snapshot:db1', 'succeeded', 96, 96, 99),
			FAILED_STEPS[3],
		]
		const calls = api('admin', () => deployment(), steps, {
			[`GET ${W}/services/db1`]: { body: { id: 'db1', name: 'orders-db' } },
			[`GET ${W}/databases/db1/snapshots`]: {
				body: { snapshots: [{ id: 'sn1', deploymentId: 'd1', takenAt: at(98) }] },
			},
			[`GET ${W}/deployments/d1/steps/snapshot:db1/log`]: { text: 'Snapshot done' },
			[`POST ${W}/snapshots/sn1/restore`]: { status: 202, body: { snapshotId: 'sn1' } },
		})
		renderAt('/w1/deployments/d1')
		await userEvent.click(await screen.findByRole('button', { name: /^Restore the snapshot of orders-db/ }))
		const dialog = await screen.findByRole('alertdialog')
		expect(within(dialog).getByRole('checkbox', { name: /Also roll the app back/ })).not.toBeChecked()
		await userEvent.type(within(dialog).getByRole('textbox'), 'orders-db')
		await userEvent.click(within(dialog).getByRole('button', { name: 'Restore' }))
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'POST' && c.path.endsWith('/restore'))?.body).toEqual({
				confirm: 'orders-db',
				rollbackApp: false,
			}),
		)
	})
})

describe('deployments in the redesign', () => {
	it('a deployment page shows its commit message as its title', async () => {
		api(
			'owner',
			() => deployment({ commitMessage: 'Add SMS booking reminders' }),
			() => FAILED_STEPS,
		)
		renderAt('/w1/deployments/d1')
		expect(
			await screen.findByRole('heading', { level: 1, name: /^Add SMS booking reminders/ }),
		).toBeInTheDocument()
	})

	it('a deployment built on GitHub says so and links to its run (#1800)', async () => {
		api(
			'owner',
			() => deployment({ builtOn: 'github', ciRun: 'https://github.com/acme/telema/actions/runs/1234' }),
			() => FAILED_STEPS,
		)
		renderAt('/w1/deployments/d1')
		expect(await screen.findByRole('link', { name: 'Built on GitHub, run 1234' })).toHaveAttribute(
			'href',
			'https://github.com/acme/telema/actions/runs/1234',
		)
	})

	it('a deployment built on the server says nothing of GitHub builds (#1800)', async () => {
		api(
			'owner',
			() => deployment(),
			() => FAILED_STEPS,
		)
		renderAt('/w1/deployments/d1')
		await screen.findByRole('region', { name: 'Step log' })
		expect(screen.queryByText(/Built on GitHub/)).not.toBeInTheDocument()
	})

	it('an image deploy with a stale commit is titled by its version, never the commit or the raw digest (#1014)', async () => {
		api(
			'owner',
			() =>
				deployment({
					source: 'registry',
					commit: 'a41c9e2000',
					commitMessage: '',
					tag: '8@sha256:56a1737794e36c3ebe8a4544a8ab421af3ab1a6488fb2238aec228c404933fed',
				}),
			() => FAILED_STEPS,
		)
		renderAt('/w1/deployments/d1')
		expect(await screen.findByRole('heading', { level: 1, name: /^8 · 56a1737/ })).toBeInTheDocument()
		expect(screen.queryByText(/56a1737794e36c3e/)).toBeNull()
	})
})

const settingsEntry = {
	id: 'dep-1',
	deploymentIds: ['d1'],
	state: 'succeeded',
	trigger: 'dashboard',
	startedBy: 'Ada',
	startedByUserId: ME.user.id,
	createdAt: at(0),
	startedAt: at(1),
	finishedAt: at(9),
	tag: 'latest',
	source: 'registry',
	commit: '',
	commitMessage: '',
	label: '',
	rollbackOf: null,
	live: false,
	versionLive: true,
	failedStep: '',
	reason: '',
	parts: [
		{
			serviceId: 's1',
			name: 'booking-api',
			kind: 'database',
			deploymentId: 'd1',
			state: 'live',
			version: { image: 'postgres', tag: '18-trixie', memoryBytes: 512 << 20, cpu: 1 },
			before: {
				deployId: 'x',
				deploymentId: 'x',
				at: at(-100),
				version: { image: 'postgres', tag: '18-trixie', memoryBytes: 384 << 20, cpu: 0.5 },
			},
		},
	],
}
const DONE_STEPS = [
	step('pull', 'succeeded', 0, 0, 1),
	step('start', 'succeeded', 1, 1, 5),
	step('switch', 'succeeded', 5, 5, 7),
	step('stop', 'succeeded', 7, 7, 9),
]
const settingsDeployment = () =>
	deployment({
		status: 'succeeded',
		failedStep: '',
		reason: '',
		trigger: 'dashboard',
		source: 'registry',
		commit: '',
		finishedAt: at(9),
		serviceIds: ['s1'],
		services: [{ id: 's1', name: 'booking-api' }],
		images: {},
		entry: settingsEntry,
	})

describe('one deployment, in plain words (#1794)', () => {
	it('says what happened and what changed, with the facts', async () => {
		api('developer', settingsDeployment, () => DONE_STEPS)
		renderAt('/w1/deployments/d1')
		expect(
			await screen.findByRole('heading', { level: 1, name: /^New memory and CPU for booking-api/ }),
		).toBeInTheDocument()
		expect(screen.getByText('Done · running now')).toBeInTheDocument()
		expect(
			screen.getByText(/^You gave booking-api more memory and CPU \(memory 384 MB → 512 MB, CPU 0.5 → 1\)\./),
		).toBeInTheDocument()
		const facts = screen.getByText('Started').closest('dl') as HTMLElement
		expect(within(facts).getByText('memory 384 MB → 512 MB, CPU 0.5 → 1')).toBeInTheDocument()
		expect(within(facts).getByText('booking-api runs')).toBeInTheDocument()
		expect(within(facts).getByText('PostgreSQL 18, from the image', { exact: false })).toBeInTheDocument()
		expect(within(facts).getByText('postgres:18-trixie')).toBeInTheDocument()
		expect(within(facts).getByText('production, on edge-01')).toBeInTheDocument()
	})

	it('tells the steps as sentences with their times', async () => {
		api('developer', settingsDeployment, () => DONE_STEPS)
		renderAt('/w1/deployments/d1')
		const happened = await screen.findByRole('region', { name: 'What happened' })
		expect(within(happened).getByText('Got the image')).toBeInTheDocument()
		expect(within(happened).getByText('postgres:18-trixie was made ready on the server.')).toBeInTheDocument()
		expect(within(happened).getByText('Started a new copy with the new size')).toBeInTheDocument()
		expect(within(happened).getByText('Stopped the old copies')).toBeInTheDocument()
		expect(within(happened).getAllByText(/^\d{2}:\d{2}:\d{2}$/)).toHaveLength(4)
	})

	it('hides the technical log until Show the log, and downloads it', async () => {
		api('developer', settingsDeployment, () => DONE_STEPS)
		renderAt('/w1/deployments/d1')
		const show = await screen.findByRole('button', { name: 'Show the log' })
		expect(screen.queryByRole('region', { name: 'Step log' })).toBeNull()
		expect(screen.getByRole('button', { name: 'Download' })).toBeInTheDocument()
		await userEvent.click(show)
		expect(await screen.findByRole('region', { name: 'Step log' })).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Hide the log' }))
		expect(screen.queryByRole('region', { name: 'Step log' })).toBeNull()
	})

	const webPart = (over: object = {}) => ({
		serviceId: 's1',
		name: 'booking-api',
		kind: 'app',
		deploymentId: 'd1',
		state: 'live',
		version: { image: 'ghcr.io/hp/api', tag: 'v2' },
		before: {
			deployId: 'x',
			deploymentId: 'x',
			at: at(-100),
			version: { image: 'ghcr.io/hp/api', tag: 'v1' },
		},
		...over,
	})
	const dbPart = webPart({ serviceId: 's2', name: 'booking-db', kind: 'database' })
	const liveDeployment =
		(entry: object = {}, over: object = {}) =>
		() =>
			deployment({
				status: 'succeeded',
				failedStep: '',
				reason: '',
				trigger: 'dashboard',
				source: 'registry',
				commit: '',
				serviceIds: ['s1', 's2'],
				images: {},
				entry: {
					...settingsEntry,
					label: '',
					versionLive: true,
					parts: [webPart(), dbPart],
					...entry,
				},
				...over,
			})

	it('offers Deploy now… to a developer, asks what it does, and sends only the app parts', async () => {
		const calls = api('developer', liveDeployment(), () => DONE_STEPS, {
			[`POST ${W}/environments/e1/deploy`]: { body: { deployId: 'n1' } },
		})
		renderAt('/w1/deployments/d1')
		expect(await screen.findByRole('link', { name: /deployments$/ })).toHaveAttribute(
			'href',
			'/w1/apps/p1/deployments?env=production',
		)
		expect(screen.queryByRole('button', { name: 'Deploy this again' })).toBeNull()
		await userEvent.click(await screen.findByRole('button', { name: 'Deploy now…' }))
		const ask = screen.getByRole('region', { name: 'Deploy now' })
		expect(
			within(ask).getByText('Deploys booking-api as they are set now, with any changes waiting to deploy.'),
		).toBeInTheDocument()
		// Asking posts nothing; the answer does.
		expect(calls.some((c) => c.method === 'POST')).toBe(false)
		await userEvent.click(within(ask).getByRole('button', { name: 'Deploy now' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/environments/e1/deploy`)).toBe(true),
		)
		const post = calls.find((c) => c.method === 'POST' && c.path === `${W}/environments/e1/deploy`)
		expect(post?.body).toEqual({ serviceIds: ['s1'] })
	})

	it('says the same with changes waiting to deploy, and for a part built from Git', async () => {
		api(
			'developer',
			liveDeployment({ source: 'git', commit: SHA, commitMessage: 'feat: x' }),
			() => DONE_STEPS,
			{
				[`GET ${W}/environments/e1/staged`]: {
					body: { changes: [{ id: 'c1', serviceId: 's1', kind: 'setting', summary: 'Memory' }] },
				},
			},
		)
		renderAt('/w1/deployments/d1')
		await userEvent.click(await screen.findByRole('button', { name: 'Deploy now…' }))
		expect(screen.getByText(/as they are set now, with any changes waiting to deploy\./)).toBeInTheDocument()
	})

	it('never offers to restart a database: no app part, no action', async () => {
		api('developer', liveDeployment({ parts: [dbPart] }), () => DONE_STEPS)
		renderAt('/w1/deployments/d1')
		await screen.findByRole('button', { name: 'Show the log' })
		expect(screen.queryByRole('button', { name: /Deploy now/ })).toBeNull()
	})

	it('offers a viewer no Deploy now…', async () => {
		api('viewer', liveDeployment(), () => DONE_STEPS)
		renderAt('/w1/deployments/d1')
		await screen.findByRole('button', { name: 'Show the log' })
		expect(screen.queryByRole('button', { name: 'Deploy now…' })).toBeNull()
	})

	it('retries a failed deploy when it is deployed again', async () => {
		const calls = api(
			'developer',
			() => deployment(),
			() => FAILED_STEPS,
			{
				[`POST ${W}/deployments/d1/retry`]: { body: { deploymentId: 'd2' } },
			},
		)
		renderAt('/w1/deployments/d1')
		await userEvent.click(await screen.findByRole('button', { name: 'Try this deploy again' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'POST' && c.path === `${W}/deployments/d1/retry`)).toBe(true),
		)
		expect(screen.queryByRole('button', { name: 'Deploy this again' })).toBeNull()
	})

	const older =
		(over: object = {}) =>
		() =>
			deployment({
				status: 'succeeded',
				failedStep: '',
				reason: '',
				trigger: 'dashboard',
				source: 'registry',
				commit: '',
				serviceIds: ['s1'],
				services: [{ id: 's1', name: 'booking-api' }],
				images: {},
				entry: { ...settingsEntry, versionLive: false, live: false, ...over },
			})

	it('an older deploy that can be rolled back to says so, and opens the tab’s question rather than posting', async () => {
		const calls = api('developer', older(), () => DONE_STEPS)
		renderAt('/w1/deployments/d1')
		const link = await screen.findByRole('link', { name: 'Roll back to this…' })
		expect(link).toHaveAttribute('href', '/w1/apps/p1/deployments?env=production&roll=dep-1')
		expect(screen.queryByRole('button', { name: 'Deploy this again' })).toBeNull()
		expect(calls.filter((c) => c.method === 'POST')).toHaveLength(0)
	})

	it('an older Git deploy that cannot be rolled back has no button to deploy it again', async () => {
		api('developer', older({ source: 'git' }), () => DONE_STEPS)
		renderAt('/w1/deployments/d1')
		await screen.findByRole('button', { name: 'Show the log' })
		expect(screen.queryByRole('link', { name: 'Roll back to this…' })).toBeNull()
		expect(screen.queryByRole('button', { name: /this (deploy )?again/ })).toBeNull()
	})

	it('names the environment and server, and keeps the state tag out of the title', async () => {
		api('developer', settingsDeployment, () => DONE_STEPS)
		renderAt('/w1/deployments/d1')
		const h1 = await screen.findByRole('heading', { level: 1 })
		expect(h1.textContent).not.toMatch(/Done/)
		expect(screen.getByText('Done · running now')).toBeInTheDocument()
		expect(screen.getByText('production, on edge-01')).toBeInTheDocument()
	})

	it('opens the log on a failed deploy, and Show the log says what it controls', async () => {
		api(
			'developer',
			() => deployment(),
			() => FAILED_STEPS,
		)
		renderAt('/w1/deployments/d1')
		const hide = await screen.findByRole('button', { name: 'Hide the log' })
		expect(hide).toHaveAttribute('aria-controls', 'deployment-log')
		expect(document.getElementById('deployment-log')).not.toBeNull()
		expect(await screen.findByRole('region', { name: 'Step log' })).toBeInTheDocument()
	})

	it('uses the whole deploy’s parts when none is this deployment’s, and its title', async () => {
		api(
			'developer',
			() => ({
				...settingsDeployment(),
				entry: {
					...settingsEntry,
					parts: [{ ...settingsEntry.parts[0], deploymentId: 'someone-else' }],
				},
			}),
			() => DONE_STEPS,
		)
		renderAt('/w1/deployments/d1')
		expect(await screen.findByText(/booking-api more memory and CPU/)).toBeInTheDocument()
		expect(await screen.findByRole('heading', { level: 1 })).toHaveTextContent(
			'New memory and CPU for booking-api',
		)
	})

	it('downloads the log as a file with the time-zone note', async () => {
		api('developer', settingsDeployment, () => DONE_STEPS)
		let blob: Blob | undefined
		const create = vi.fn((b: Blob) => {
			blob = b
			return 'blob:log'
		})
		const revoke = vi.fn()
		vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: create, revokeObjectURL: revoke }))
		let name = ''
		const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
			this: HTMLAnchorElement,
		) {
			name = this.download
		})
		renderAt('/w1/deployments/d1')
		await userEvent.click(await screen.findByRole('button', { name: 'Download' }))
		expect(name).toBe('deployment-d1.log')
		expect(blob?.type).toBe('text/plain')
		const text = await new Promise<string>((ok) => {
			const r = new FileReader()
			r.onload = () => ok(String(r.result))
			r.readAsText(blob as Blob)
		})
		expect(text).toMatch(/^# Times are in your local time \(/)
		expect(revoke).toHaveBeenCalledWith('blob:log')
		click.mockRestore()
		vi.unstubAllGlobals()
	})

	const failedEntry = (over: object = {}) => ({
		...settingsEntry,
		state: 'failed',
		live: false,
		versionLive: false,
		parts: [webPart({ state: 'failed' })],
		...over,
	})
	const failedDeployment =
		(entry: object | undefined, over: object = {}) =>
		() =>
			deployment({ serviceIds: ['s1'], services: [{ id: 's1', name: 'booking-api' }], entry, ...over })
	const newer = {
		...settingsEntry,
		id: 'dep-9',
		state: 'succeeded',
		createdAt: at(500),
		parts: [webPart({ deploymentId: 'd9' })],
	}

	it('offers Try this deploy again to the newest failed deploy only', async () => {
		api('developer', failedDeployment(failedEntry()), () => FAILED_STEPS, {
			[`GET ${W}/environments/e1/deploys`]: { body: [failedEntry()] },
		})
		renderAt('/w1/deployments/d1')
		expect(await screen.findByRole('button', { name: 'Try this deploy again' })).toBeInTheDocument()
	})

	it('hides Try this deploy again once a newer deploy has gone live: seen first, then gone', async () => {
		vi.useFakeTimers({ shouldAdvanceTime: true })
		let list: object[] = [failedEntry()]
		api('developer', failedDeployment(failedEntry()), () => FAILED_STEPS, {
			[`GET ${W}/environments/e1/deploys`]: () => ({ body: list }),
		})
		renderAt('/w1/deployments/d1')
		expect(await screen.findByRole('button', { name: 'Try this deploy again' })).toBeInTheDocument()
		list = [newer, failedEntry()]
		// The list is read again every 30 seconds.
		await act(async () => {
			vi.advanceTimersByTime(31_000)
		})
		await waitFor(() => expect(screen.queryByRole('button', { name: 'Try this deploy again' })).toBeNull())
		vi.useRealTimers()
	})

	it('a newer deploy that only went live for a part that was not in this deployment does not hide it', async () => {
		const sibling = {
			...newer,
			parts: [webPart({ serviceId: 's2', name: 'booking-web', deploymentId: 'd9' })],
		}
		api('developer', failedDeployment(failedEntry()), () => FAILED_STEPS, {
			[`GET ${W}/environments/e1/deploys`]: { body: [sibling, failedEntry()] },
		})
		renderAt('/w1/deployments/d1')
		expect(await screen.findByRole('button', { name: 'Try this deploy again' })).toBeInTheDocument()
	})

	it('in a mixed batch, only the overlapping part’s state counts, not the entry’s', async () => {
		// The newer deploy is "partial": its part that overlaps failed, another one went live.
		const mixed = {
			...newer,
			state: 'partial',
			parts: [
				webPart({ deploymentId: 'd9', state: 'failed' }),
				webPart({ serviceId: 's2', name: 'booking-web', deploymentId: 'd9b' }),
			],
		}
		api('developer', failedDeployment(failedEntry()), () => FAILED_STEPS, {
			[`GET ${W}/environments/e1/deploys`]: { body: [mixed, failedEntry()] },
		})
		renderAt('/w1/deployments/d1')
		expect(await screen.findByRole('button', { name: 'Try this deploy again' })).toBeInTheDocument()
	})

	it('leaves the server to decide when the list of deploys could not be read', async () => {
		api('developer', failedDeployment(failedEntry()), () => FAILED_STEPS, {
			[`GET ${W}/environments/e1/deploys`]: { status: 500, body: { error: 'down' } },
		})
		renderAt('/w1/deployments/d1')
		expect(await screen.findByRole('button', { name: 'Try this deploy again' })).toBeInTheDocument()
	})

	it('hides Try this deploy again for a pull request preview', async () => {
		api('developer', failedDeployment(undefined, { trigger: 'preview' }), () => FAILED_STEPS)
		renderAt('/w1/deployments/d1')
		await screen.findByRole('button', { name: 'Hide the log' })
		expect(screen.queryByRole('button', { name: 'Try this deploy again' })).toBeNull()
	})

	it('hides Try this deploy again for a failed Turn on of pgvector', async () => {
		api(
			'developer',
			failedDeployment(failedEntry({ label: 'Turned on pgvector' }), { label: 'Turned on pgvector' }),
			() => FAILED_STEPS,
			{
				[`GET ${W}/environments/e1/deploys`]: { body: [failedEntry({ label: 'Turned on pgvector' })] },
			},
		)
		renderAt('/w1/deployments/d1')
		await screen.findByRole('button', { name: 'Hide the log' })
		expect(screen.queryByRole('button', { name: 'Try this deploy again' })).toBeNull()
	})

	it('offers Roll back to this… for a partial deploy in which this deployment went live', async () => {
		api(
			'developer',
			liveDeployment({
				state: 'partial',
				versionLive: false,
				live: false,
				parts: [
					webPart(),
					webPart({ serviceId: 's2', name: 'booking-web', deploymentId: 'd2', state: 'failed' }),
				],
			}),
			() => DONE_STEPS,
		)
		renderAt('/w1/deployments/d1')
		expect(await screen.findByRole('link', { name: 'Roll back to this…' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/deployments?env=production&roll=dep-1',
		)
	})
})
