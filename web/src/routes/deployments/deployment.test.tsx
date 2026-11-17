// The pipeline screen (demo/pipeline-v2.html): the step that failed is
// chosen with its log, waiting is drawn apart from running, the banners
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
		renderAt('/w/w1/deployments/d1')
		const log = await screen.findByRole('region', { name: 'Step log' })
		expect(await within(log).findByText(/column "reminder_sent_at" already exists/)).toBeInTheDocument()
		expect(within(log).getByRole('heading', { name: 'Release step' })).toBeInTheDocument()
		expect(screen.getByRole('button', { name: /^Release step/, pressed: true })).toBeInTheDocument()
		expect(screen.getByText(/the current version keeps running/i)).toBeInTheDocument()
	})

	it('waiting is drawn apart from running', async () => {
		api(
			'developer',
			() => deployment({ status: 'running', failedStep: '', reason: '', finishedAt: null }),
			() => [step('build:s1', 'running', 2, 20, null), step('build:s2', 'waiting', 2, null, null)],
		)
		renderAt('/w/w1/deployments/d1')
		const first = await screen.findByRole('button', { name: /^booking-api/ })
		const second = screen.getByRole('button', { name: /^booking-web/ })
		expect(first.querySelector('[data-bar="wait"]')).not.toBeNull()
		expect(first.querySelector('[data-bar="run"]')).not.toBeNull()
		expect(second.querySelector('[data-bar="wait"]')).not.toBeNull()
		expect(second.querySelector('[data-bar="run"]')).toBeNull()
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
		renderAt('/w/w1/deployments/d1')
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
		const first = renderAt('/w/w1/deployments/d1')
		expect(await screen.findByText(/waiting for GitHub checks/i)).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: 'Go live without waiting' })).not.toBeInTheDocument()
		first.history.destroy()
		cleanup()

		const calls = api('admin', running, steps, {
			[`POST ${W}/deployments/d1/skip-checks`]: { body: { deploymentId: 'd1' } },
		})
		renderAt('/w/w1/deployments/d1')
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
		renderAt('/w/w1/deployments/d1')
		expect(await screen.findByText(/A newer push \(ccccccc\) replaced this deploy/)).toBeInTheDocument()
	})

	it('the tab title follows the state', async () => {
		api(
			'developer',
			() => deployment(),
			() => FAILED_STEPS,
		)
		renderAt('/w/w1/deployments/d1')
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
		renderAt('/w/w1/deployments/d1')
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
		renderAt('/w/w1/deployments/d1')
		expect(
			await screen.findByRole('heading', { level: 1, name: 'Add SMS booking reminders' }),
		).toBeInTheDocument()
	})

	it('every deployment lists running first, with its message and project', async () => {
		const row = (id: string, status: string, msg: string, createdAt: string) => ({
			id,
			serviceIds: ['s1'],
			serviceNames: ['booking-api'],
			projectId: 'p1',
			projectName: 'Customer Portal',
			environmentId: 'e1',
			environmentName: 'production',
			trigger: 'git',
			tag: 'v1',
			status,
			startedBy: 'ada',
			createdAt,
			source: 'git',
			commit: `${id}0000000`,
			commitMessage: msg,
			label: '',
		})
		mockApi({
			'GET /api/v1/setup/status': { body: { needed: false } },
			'GET /api/v1/me': { body: ME },
			[`GET ${W}/deployments?status=running`]: {
				body: { deployments: [row('d9', 'running', 'Building now', at(5))] },
			},
			[`GET ${W}/deployments?limit=50`]: {
				body: {
					deployments: [
						row('d8', 'succeeded', 'Newest finished', at(9)),
						row('d9', 'running', 'Building now', at(5)),
					],
				},
			},
		})
		renderAt('/w/w1/deployments')
		const running = await screen.findByRole('region', { name: 'Running now' })
		expect(within(running).getByText('Building now')).toBeInTheDocument()
		const all = screen.getByRole('region', { name: 'Every deployment' })
		expect(within(all).getByText('Newest finished')).toBeInTheDocument()
		expect(within(all).getAllByText('Customer Portal · production').length).toBeGreaterThan(0)
	})
})
