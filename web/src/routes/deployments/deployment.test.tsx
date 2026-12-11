// The pipeline screen (demo/pipeline-v2.html): the step that failed is
// chosen with its log, what a part waited for is said in words, the banners
// offer what the state allows, and the tab title follows the state.
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { Role } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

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
		const log = await screen.findByRole('region', { name: 'Step log' })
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
		const log = await screen.findByRole('region', { name: 'Step log' })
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
		await screen.findByRole('region', { name: 'Step log' })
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
		const log = await screen.findByRole('region', { name: 'Step log' })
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
