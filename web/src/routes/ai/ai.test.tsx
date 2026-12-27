// The AI page (#2452): a request shows what it changes and is approved, declined or undone by a
// person; a secret is typed there; a warning is ticked first; what an AI may ask for is switched;
// a client is connected by steps or a key, changed and cut off; and one that signs in with the
// browser is let in or sent away.
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { AIRequest } from '@/api/ai'
import { guideFor } from '@/routes/ai/Connect'
import { apiError, ME, mockApi, type Reply, renderAt } from '@/test/app'

const W = '/api/v1/workspaces/w1'
const as = (role: string) => ({ ...ME, workspaces: [{ ...ME.workspaces[0], role }] })
const ADDRESS = 'https://panel.example.com/mcp'

const REQ: AIRequest = {
	id: 'r1',
	source: 'mcp',
	client: 'Claude Code',
	person: 'k@example.com',
	projectId: 'p1',
	project: 'Shop',
	title: 'Give Shop’s worker 1 GB of memory',
	why: 'It ran out of memory three times today.',
	rows: [{ label: 'worker memory', from: '512 MB', to: '1 GB' }],
	effects: ['Only worker is deployed again.'],
	careful: [],
	secrets: [],
	undo: ['Set it back to 512 MB'],
	canUndo: true,
	steps: ['Save the new size of worker', 'Deploy worker'],
	state: 'waiting',
	step: 0,
	minRole: 'developer',
	mayDecide: true,
	decidedAt: null,
	undoneAt: null,
	createdAt: '2026-12-26T10:00:00Z',
	finishedAt: null,
}

const KEY = {
	id: 'k1',
	userId: 'u1',
	name: 'My laptop',
	scope: 'mcp',
	targetId: null,
	expiresAt: '2027-03-10T10:00:00Z',
	lastUsedAt: null,
	createdAt: '2026-12-12T10:00:00Z',
	allProjects: false,
	projectIds: ['p1'],
	logs: true,
	mayAsk: false,
}

function api(
	requests: AIRequest[],
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
	role = 'owner',
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: as(role) },
		[`GET ${W}/projects`]: {
			body: { projects: [{ id: 'p1', name: 'Shop', createdAt: '2026-11-01T10:00:00Z', environments: [] }] },
		},
		[`GET ${W}/tokens`]: { body: { tokens: [KEY, { ...KEY, id: 't2', name: 'cli', scope: 'personal' }] } },
		[`GET ${W}/mcp`]: {
			body: { enabled: true, installationEnabled: true, address: ADDRESS, canSwitch: role !== 'developer' },
		},
		[`GET ${W}/mcp/calls`]: { body: { calls: [] } },
		[`GET ${W}/ai/requests`]: { body: { requests } },
		...extra,
	})
}

const card = async (title: string) => within(await screen.findByRole('article', { name: title }))

describe('Waiting for you', () => {
	it('shows what a request changes, and approves it', async () => {
		const calls = api([REQ], { [`POST ${W}/ai/requests/r1/approve`]: { body: { ok: true } } })
		renderAt('/w1/ai')
		const c = await card(REQ.title)
		expect(c.getByText('Claude Code')).toBeVisible()
		expect(c.getByText('512 MB', { selector: 'del' })).toBeVisible()
		expect(c.getByText('1 GB', { selector: 'ins' })).toBeVisible()
		expect(c.getByText('To undo: Set it back to 512 MB.')).toBeVisible()
		await userEvent.click(c.getByRole('button', { name: 'Approve' }))
		await waitFor(() =>
			expect(calls.find((x) => x.path.endsWith('/approve'))?.body).toEqual({ secrets: {}, careful: false }),
		)
	})

	it('needs the secret typed and the warning ticked before Approve', async () => {
		const calls = api([{ ...REQ, secrets: ['SMTP_PASSWORD'], careful: ['Newer data is replaced.'] }], {
			[`POST ${W}/ai/requests/r1/approve`]: { body: { ok: true } },
		})
		renderAt('/w1/ai')
		const c = await card(REQ.title)
		const yes = c.getByRole('button', { name: 'Approve' })
		expect(yes).toBeDisabled()
		await userEvent.type(c.getByLabelText(/SMTP_PASSWORD/), 'hunter2')
		expect(yes).toBeDisabled()
		await userEvent.click(c.getByRole('checkbox', { name: /I read this/ }))
		await userEvent.click(yes)
		await waitFor(() =>
			expect(calls.find((x) => x.path.endsWith('/approve'))?.body).toEqual({
				secrets: { SMTP_PASSWORD: 'hunter2' },
				careful: true,
			}),
		)
	})

	it('declines with a reason, and says when it was worked out again', async () => {
		const calls = api([REQ], {
			[`POST ${W}/ai/requests/r1/approve`]: apiError(409, 'request_changed', 'Look at it once more.'),
			[`POST ${W}/ai/requests/r1/decline`]: { body: { ok: true } },
		})
		renderAt('/w1/ai')
		const c = await card(REQ.title)
		await userEvent.click(c.getByRole('button', { name: 'Approve' }))
		expect(await c.findByText('Look at it once more.')).toBeVisible()
		await userEvent.click(c.getByRole('button', { name: 'Decline' }))
		await userEvent.type(c.getByLabelText(/Tell the AI why/), 'Wait until Monday')
		await userEvent.click(c.getByRole('button', { name: 'Decline' }))
		await waitFor(() =>
			expect(calls.find((x) => x.path.endsWith('/decline'))?.body).toEqual({ reason: 'Wait until Monday' }),
		)
	})

	it('has no buttons for someone who may not decide it', async () => {
		api([{ ...REQ, minRole: 'admin', mayDecide: false }], {}, 'developer')
		renderAt('/w1/ai')
		const c = await card(REQ.title)
		expect(c.getByText('An admin or owner decides this one.')).toBeVisible()
		expect(c.queryByRole('button', { name: 'Approve' })).toBeNull()
	})

	it('shows how one runs, fails and ended, and undoes one that is done', async () => {
		const calls = api(
			[
				{ ...REQ, id: 'a', title: 'Running', state: 'running', step: 1 },
				{ ...REQ, id: 'b', title: 'Failed', state: 'failed', step: 1, reason: 'It was put back.' },
				{ ...REQ, id: 'c', title: 'Done', state: 'done', step: 2, decidedBy: 'k@example.com' },
			],
			{ [`POST ${W}/ai/requests/c/undo`]: { body: { ok: true } } },
		)
		renderAt('/w1/ai')
		expect((await card('Running')).getByText('Deploy worker').closest('li')).toHaveAttribute(
			'aria-current',
			'step',
		)
		expect((await card('Failed')).getByText(/It was put back/)).toBeVisible()
		const c = await card('Done')
		expect(c.getByText(/Approved by/)).toBeVisible()
		await userEvent.click(c.getByRole('button', { name: 'Undo' }))
		await waitFor(() => expect(calls.some((x) => x.path.endsWith('/c/undo'))).toBe(true))
	})

	it('counts what waits in the menu, and says when nothing does', async () => {
		api([REQ])
		renderAt('/w1/ai')
		expect(await screen.findByRole('link', { name: /^AI ?1$/ })).toBeVisible()
		cleanup()
		api([])
		renderAt('/w1/ai')
		expect(await screen.findByText('Nothing is waiting for you')).toBeVisible()
	})
})

it('switches what an AI may ask for; Never has no switch', async () => {
	const changes = [
		{ name: 'deploy', group: 'Apps', label: 'Deploy', allowed: true },
		{
			name: 'query_database',
			group: 'Databases',
			label: 'Read data in a database',
			hint: 'Sent to the AI.',
			allowed: false,
		},
	]
	const calls = api([], {
		[`GET ${W}/ai/changes`]: { body: { changes, canChange: true } },
		[`PUT ${W}/ai/changes`]: { body: { ok: true } },
	})
	renderAt('/w1/ai/may')
	expect(await screen.findByText('1 of 2')).toBeVisible()
	await userEvent.click(screen.getByRole('switch', { name: 'Read data in a database' }))
	await waitFor(() =>
		expect(calls.find((x) => x.method === 'PUT')?.body).toEqual({ change: 'query_database', allowed: true }),
	)
	const never = within(screen.getByRole('region', { name: 'Never' }))
	expect(never.getByText('See a secret value')).toBeVisible()
	expect(never.queryByRole('switch')).toBeNull()
})

it('lists what was asked and how it ended, and what was looked at', async () => {
	api([], {
		[`GET ${W}/ai/requests?history=1`]: {
			body: { requests: [{ ...REQ, state: 'declined', decidedBy: 'k@example.com', reason: 'Not now' }, REQ] },
		},
		[`GET ${W}/mcp/calls`]: {
			body: {
				calls: ['service_status', 'request_changes'].map((tool) => ({
					id: tool,
					at: '2026-12-26T09:00:00Z',
					person: 'k@example.com',
					key: 'x',
					client: 'Claude Code',
					tool,
					targetKind: 'service',
					target: 'worker',
					result: 'answered',
					reason: '',
					durationMs: 1,
				})),
			},
		},
	})
	renderAt('/w1/ai/did')
	const list = within(await screen.findByRole('region', { name: 'What it did' }))
	expect(await list.findByText('Not now')).toBeVisible()
	expect(list.getAllByRole('listitem')).toHaveLength(1)
	await userEvent.click(list.getByRole('radio', { name: /Everything/ }))
	expect(await list.findByText("worker's status")).toBeVisible()
	expect(list.getAllByRole('listitem')).toHaveLength(2)
})

it('keeps the tabs from scrolling up and down, with no scrollbar beside them', async () => {
	api([])
	renderAt('/w1/ai')
	const row = (await screen.findByRole('navigation', { name: 'AI' })) as HTMLElement
	expect(row).toHaveClass('overflow-x-auto', 'overflow-y-hidden', '[scrollbar-width:none]')
})

describe('Connect', () => {
	it('always shows the address, and the steps of each client', async () => {
		api([])
		renderAt('/w1/ai/connect')
		expect(await screen.findByText(ADDRESS)).toBeVisible()
		expect(screen.getByText(`claude mcp add --transport http stackstead ${ADDRESS}`)).toBeVisible()
		await userEvent.click(screen.getByRole('radio', { name: /^Claude ?Web/ }))
		expect(screen.getByText(/Add custom connector/)).toBeVisible()
		// It only signs in: a key is not offered.
		expect(screen.queryByRole('radio', { name: 'Use a key' })).toBeNull()
		for (const k of ['claude-code', 'cursor', 'vscode'] as const) {
			expect(guideFor(k, 'key', ADDRESS, 'KEY').code).toContain('Bearer KEY')
			expect(guideFor(k, 'signin', ADDRESS).code).not.toContain('Bearer')
		}
	})

	it('makes a key that may ask, shown once with the command', async () => {
		const calls = api([], {
			[`POST ${W}/tokens`]: { body: { id: 'k2', token: 'ss_m_new', claudeCode: '', address: ADDRESS } },
		})
		renderAt('/w1/ai/connect')
		await userEvent.click(await screen.findByRole('radio', { name: 'Use a key' }))
		await userEvent.click(screen.getByRole('button', { name: 'Make a key' }))
		await userEvent.type(await screen.findByLabelText('Name'), 'Work laptop')
		await userEvent.click(screen.getByRole('button', { name: 'Make the key' }))
		expect(await screen.findByText('ss_m_new')).toBeVisible()
		expect(screen.getByText(/Authorization: Bearer ss_m_new/)).toBeVisible()
		expect(calls.find((x) => x.method === 'POST')?.body).toEqual({
			name: 'Work laptop',
			scope: 'mcp',
			allProjects: true,
			projectIds: [],
			logs: false,
			mayAsk: true,
			expiresInDays: 90,
		})
		await userEvent.click(screen.getByRole('button', { name: 'Done' }))
		await waitFor(() => expect(screen.queryByText('ss_m_new')).toBeNull())
	})

	it('changes what a client may do, and disconnects it', async () => {
		const calls = api([], {
			[`PUT ${W}/tokens/k1/access`]: { body: { ok: true } },
			[`DELETE ${W}/tokens/k1`]: { body: { ok: true } },
		})
		renderAt('/w1/ai/connect')
		expect(await screen.findByText('Looks only')).toBeVisible()
		expect(screen.queryByText('cli')).toBeNull()
		await userEvent.click(screen.getByRole('button', { name: 'Change My laptop' }))
		await userEvent.click(await screen.findByRole('radio', { name: /Look, and ask/ }))
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		await waitFor(() =>
			expect(calls.find((x) => x.method === 'PUT')?.body).toEqual({
				allProjects: false,
				projectIds: ['p1'],
				logs: true,
				mayAsk: true,
			}),
		)
		await userEvent.click(await screen.findByRole('button', { name: 'Disconnect My laptop' }))
		await userEvent.click(
			within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Disconnect' }),
		)
		await waitFor(() => expect(calls.some((x) => x.method === 'DELETE')).toBe(true))
	})

	it('says who turns it on when it is off', async () => {
		api(
			[],
			{
				[`GET ${W}/mcp`]: {
					body: { enabled: false, installationEnabled: true, address: ADDRESS, canSwitch: false },
				},
			},
			'developer',
		)
		renderAt('/w1/ai/connect')
		expect(await screen.findByText('Ask an owner or admin to turn them on.')).toBeVisible()
		expect(screen.queryByText('Connect a client')).toBeNull()
		// What is connected can still be cut off.
		expect(await screen.findByRole('button', { name: 'Disconnect My laptop' })).toBeVisible()
	})
})

describe('Signing in with the browser', () => {
	const query =
		'client_id=c1&redirect_uri=https%3A%2F%2Fclaude.ai%2Fcb&response_type=code&code_challenge=x&code_challenge_method=S256&state=12345678901234567890'
	const go = vi.fn()
	const at = (route: Reply, extra: Record<string, Reply> = {}) => {
		vi.stubGlobal('location', { ...window.location, assign: go })
		const calls = api([], { [`GET /api/v1/connect-ai?${query}`]: route, ...extra })
		renderAt(`/connect-ai?ask=q${btoa(query).replaceAll('=', '').replaceAll('+', '-').replaceAll('/', '_')}`)
		return calls
	}
	afterEach(() => vi.unstubAllGlobals())

	it('says who asks and goes back with the answer', async () => {
		const calls = at(
			{ body: { client: 'Claude', returnsTo: 'claude.ai', on: { w1: true } } },
			{
				[`POST ${W}/connect-ai`]: { body: { to: 'https://claude.ai/cb?code=z' } },
			},
		)
		expect(await screen.findByRole('heading', { name: 'Claude wants to connect' })).toBeVisible()
		expect(screen.getByText(/You go back to claude.ai/)).toBeVisible()
		await userEvent.click(screen.getByRole('button', { name: 'Connect' }))
		await waitFor(() => expect(go).toHaveBeenCalledWith('https://claude.ai/cb?code=z'))
		expect(calls.find((x) => x.method === 'POST')?.body).toMatchObject({
			ask: {
				clientId: 'c1',
				redirectUri: 'https://claude.ai/cb',
				method: 'S256',
				state: '12345678901234567890',
			},
			mayAsk: true,
			allProjects: true,
			logs: false,
		})
	})

	it('refuses a client it does not know', async () => {
		at(apiError(422, 'invalid', 'Stackstead does not know this AI client.'))
		expect(await screen.findByText('Stackstead does not know this AI client.')).toBeVisible()
		expect(screen.queryByRole('button', { name: 'Connect' })).toBeNull()
	})
})
