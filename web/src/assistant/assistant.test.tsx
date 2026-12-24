// Tests for the assistant dock: an answer streams in with receipts, Stop
// ends it and keeps what came, a shortcut opens the dock about its subject
// and asks with IDs only, the states say what to do (not set up, paused),
// recent conversations reopen, and one question runs at a time.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { StreamEvent } from '@/api/assistant'
import { AssistantProvider, useAssistant } from '@/assistant/useAssistant'
import { apiError, ME, mockApi, type Reply, renderAt } from '@/test/app'

afterEach(() => localStorage.clear())

const W = '/api/v1/workspaces/w1'

/** An answer the test writes as it goes. */
function answer() {
	let ctrl!: ReadableStreamDefaultController<Uint8Array>
	const stream = new ReadableStream<Uint8Array>({
		start(c) {
			ctrl = c
		},
	})
	const enc = new TextEncoder()
	return {
		reply: { stream, headers: { 'Content-Type': 'text/event-stream' } } satisfies Reply,
		send: (e: StreamEvent) => ctrl.enqueue(enc.encode(`data: ${JSON.stringify(e)}\n\n`)),
		end: () => ctrl.close(),
	}
}

const ready = {
	on: true,
	provider: 'anthropic',
	model: 'claude-sonnet-5-5',
	capCents: 2000,
	keySet: true,
	installationOn: true,
	spentMicros: 3_400_000,
	allKnown: true,
	models: {},
	canChange: true,
}

function api(
	extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
	role = 'owner',
	settings: object = ready,
) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/deployments?status=running`]: { body: { deployments: [] } },
		[`GET ${W}/alerts/count`]: { body: { open: 1, outage: 1 } },
		[`GET ${W}/alerts?state=open`]: {
			body: {
				alerts: [
					{
						id: 'a1',
						kind: 'stopped',
						subjectKind: 'service',
						subjectId: 's1',
						serviceId: 's1',
						name: 'shop-web',
						severity: 'outage',
						state: 'open',
						openedAt: new Date(Date.now() - 12 * 60_000).toISOString(),
						resolvedAt: null,
						snoozedUntil: null,
						snoozedTillResolved: false,
						title: 'Stopped: shop-web',
						what: 'shop-web has had no running copy for 12 minutes.',
						matters: 'Its site is down.',
						todo: 'Open its logs.',
						detail: '',
						link: '',
					},
				],
			},
		},
		[`GET ${W}/assistant/settings`]: { body: settings },
		[`GET ${W}/assistant/conversations`]: { body: { conversations: [] } },
		...extra,
	})
}

async function openDock() {
	fireEvent.click(await screen.findByRole('button', { name: /^Ask AI$/ }))
	return screen.findByRole('complementary', { name: 'Assistant' })
}

async function ask(dock: HTMLElement, q: string) {
	const input = within(dock).getByRole('textbox', { name: 'Your question' })
	await waitFor(() => expect(input).toBeEnabled())
	fireEvent.change(input, { target: { value: q } })
	fireEvent.click(within(dock).getByRole('button', { name: 'Ask' }))
}

describe('The assistant dock', () => {
	it('the dock streams an answer with receipts', async () => {
		const a = answer()
		const calls = api({ [`POST ${W}/assistant/ask`]: a.reply })
		renderAt('/w1/alerts')
		const dock = await openDock()
		expect(
			await within(dock).findByText(/Claude Sonnet 5.5 · this month \$3.40 of \$20.00/),
		).toBeInTheDocument()
		await ask(dock, 'Why did it stop?')
		expect(within(dock).getByText('Why did it stop?')).toBeInTheDocument()
		a.send({ type: 'receipt.start', receipt: { tool: 'service_status', targetKind: 'service', result: '' } })
		a.send({
			type: 'receipt.end',
			receipt: { tool: 'service_status', targetKind: 'service', result: 'answered' },
		})
		a.send({ type: 'text', text: 'It ran out ' })
		a.send({ type: 'text', text: 'of memory.' })
		a.send({ type: 'done', conversationId: 'c1' })
		a.end()
		expect(await within(dock).findByText('It ran out of memory.')).toBeInTheDocument()
		expect(within(dock).getByText('Looked at 1 thing, read only')).toBeInTheDocument()
		expect(within(dock).getByText('Status: answered')).toBeInTheDocument()
		const sent = calls.find((c) => c.method === 'POST')
		expect(sent?.body).toEqual({ question: 'Why did it stop?', context: { kind: 'dock' } })
	})

	it('stop ends the answer and keeps what came', async () => {
		const a = answer()
		api({ [`POST ${W}/assistant/ask`]: a.reply })
		renderAt('/w1/alerts')
		const dock = await openDock()
		await ask(dock, 'Why?')
		a.send({ type: 'text', text: 'Looking at shop-web first.' })
		expect(await within(dock).findByText('Looking at shop-web first.')).toBeInTheDocument()
		fireEvent.click(within(dock).getByRole('button', { name: 'Stop' }))
		expect(
			await within(dock).findByText('You stopped this answer. What came before is kept.'),
		).toBeInTheDocument()
		expect(within(dock).getByText('Looking at shop-web first.')).toBeInTheDocument()
		expect(within(dock).getByRole('button', { name: 'Ask' })).toBeInTheDocument()
	})

	it('a shortcut opens the dock with the subject and asks', async () => {
		const a = answer()
		const calls = api({ [`POST ${W}/assistant/ask`]: a.reply })
		renderAt('/w1/alerts')
		const detail = await screen.findByRole('article', { name: 'Stopped: shop-web' })
		fireEvent.click(await within(detail).findByRole('button', { name: 'Ask why' }))
		const dock = await screen.findByRole('complementary', { name: 'Assistant' })
		expect(within(dock).getByText('Alerts / shop-web')).toBeInTheDocument()
		await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
		const sent = calls.find((c) => c.method === 'POST')?.body as { context: unknown }
		expect(sent.context).toEqual({ kind: 'investigate', alertId: 'a1' })
		a.end()
	})

	it('inside an app the dock knows the app and its environment', async () => {
		const a = answer()
		const calls = api({
			[`GET ${W}/projects`]: {
				body: {
					projects: [
						{
							id: 'p1',
							name: 'Telematest',
							slug: 'telematest',
							createdAt: '2026-11-01T00:00:00Z',
							environments: [{ id: 'e1', name: 'production', services: [] }],
						},
					],
				},
			},
			[`POST ${W}/assistant/ask`]: a.reply,
		})
		renderAt('/w1/apps/telematest')
		const dock = await openDock()
		expect(await within(dock).findByText('Telematest (production)')).toBeInTheDocument()
		expect(within(dock).queryByText(/You are on Apps/)).not.toBeInTheDocument()
		await ask(dock, 'Is anything wrong?')
		await waitFor(() => expect(calls.find((c) => c.method === 'POST')).toBeTruthy())
		const sent = calls.find((c) => c.method === 'POST')?.body as { context: unknown }
		expect(sent.context).toEqual({ kind: 'dock', projectId: 'p1', environmentId: 'e1' })
		a.end()
	})

	it('inside an app with several copies the dock takes production, not the first by name (#2219)', async () => {
		api({
			[`GET ${W}/projects`]: {
				body: {
					projects: [
						{
							id: 'p1',
							name: 'Telematest',
							slug: 'telematest',
							createdAt: '2026-11-01T00:00:00Z',
							environments: [
								{ id: 'e0', name: 'develop', production: false, services: [] },
								{ id: 'e1', name: 'production', production: true, services: [] },
							],
						},
					],
				},
			},
		})
		renderAt('/w1/apps/telematest')
		expect(await within(await openDock()).findByText('Telematest (production)')).toBeInTheDocument()
	})

	it('on a server page, opened by its name, the dock knows the server (#2220)', async () => {
		const a = answer()
		const server = { id: 'srv1', name: 'apps-01', status: 'online', apps: 0 }
		const calls = api({
			[`GET ${W}/servers`]: { body: { servers: [server] } },
			[`GET ${W}/servers/srv1`]: { body: server },
			[`POST ${W}/assistant/ask`]: a.reply,
		})
		renderAt('/w1/servers/apps-01')
		const dock = await openDock()
		await ask(dock, 'Is it full?')
		await waitFor(() => expect(calls.find((c) => c.method === 'POST')).toBeTruthy())
		const sent = calls.find((c) => c.method === 'POST')?.body as { context: unknown }
		expect(sent.context).toEqual({ kind: 'dock', serverId: 'srv1' })
		a.end()
	})

	const PROP = {
		callId: 'call_1',
		kind: 'memory',
		serviceId: 's1',
		service: 'shop-web',
		project: 'Shop',
		environment: 'production',
		currentMb: 512,
		memoryMb: 1024,
		why: 'It ran out of memory.',
	} as const

	/** The dock after a question whose answer carried one proposal. */
	async function proposed(
		proposal: object,
		extra: Record<string, Reply | ((b: unknown) => Reply)> = {},
		changes: unknown[] = [],
	) {
		const a = answer()
		const calls = api({
			[`POST ${W}/assistant/ask`]: a.reply,
			[`GET ${W}/services/s1`]: {
				body: { id: 's1', name: 'shop-web', status: 'running', environmentId: 'e1', projectId: 'p1' },
			},
			[`GET ${W}/environments/e1/staged`]: { body: { changes } },
			[`PUT ${W}/assistant/conversations/c1/proposals/call_1`]: { body: {} },
			...extra,
		})
		renderAt('/w1/alerts')
		const dock = await openDock()
		await ask(dock, 'Why did it stop?')
		a.send({ type: 'started', conversationId: 'c1' })
		a.send({ type: 'receipt.start', receipt: { tool: 'propose_change', targetKind: 'service', result: '' } })
		a.send({
			type: 'receipt.end',
			receipt: { tool: 'propose_change', targetKind: 'service', result: 'proposed', proposal } as never,
		})
		a.send({ type: 'done', conversationId: 'c1' })
		a.end()
		const card = await within(dock).findByRole('group', { name: 'Suggested change' })
		return { calls, dock, card }
	}

	it("a suggested card says what changes and where, and the reason as the assistant's", async () => {
		const { calls, card } = await proposed(PROP)
		expect(
			within(card).getByText("Give shop-web's memory from 512 MB to 1 GB, then deploy it"),
		).toBeInTheDocument()
		expect(within(card).getByText('In Shop, production.')).toBeInTheDocument()
		expect(within(card).getByText(/The assistant.s reason: It ran out of memory/)).toBeInTheDocument()
		expect(within(card).getByText(/Nothing has changed yet/)).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PATCH' || c.method === 'PUT')).toBe(false)
	})

	it('a roll back card applies nothing: it links to the Deployments tab with the question open', async () => {
		const { calls, card } = await proposed({
			callId: 'call_1',
			kind: 'rollback',
			serviceId: 's1',
			service: 'shop-web',
			project: 'Shop',
			projectId: 'p1',
			environment: 'production',
			deployId: 'd-old',
			deployTag: 'v1',
			deployAt: '2026-12-03T10:35:00Z',
			why: 'The last deploy broke sign-in.',
		})
		expect(within(card).getByText(/^Roll Shop back to the deploy of .* \(v1\)$/)).toBeInTheDocument()
		expect(
			within(card).getByText('Nothing has changed. You decide on the Deployments tab.'),
		).toBeInTheDocument()
		expect(within(card).queryByRole('button', { name: 'Apply' })).not.toBeInTheDocument()
		expect(within(card).getByRole('link', { name: 'Review the roll back' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/deployments?env=production&roll=d-old',
		)
		expect(calls.some((c) => c.method === 'POST' && c.path.includes('rollback'))).toBe(false)
	})

	it('a part outside the page says so plainly', async () => {
		const { card } = await proposed({ ...PROP, outside: true, project: 'Blog' })
		expect(
			within(card).getByText('Not the page you are on: this part is in Blog, production.'),
		).toBeInTheDocument()
	})

	it('Apply asks first, claims the card, then makes the settings calls', async () => {
		const { calls, card, dock } = await proposed(PROP, {
			[`PATCH ${W}/services/s1/settings`]: { body: {} },
			[`POST ${W}/services/s1/deploy`]: { body: {} },
		})
		fireEvent.click(within(card).getByRole('button', { name: 'Apply' }))
		const box = await screen.findByRole('alertdialog')
		expect(within(box).getByText(/\(up from 512 MB\), and is deployed/)).toBeInTheDocument()
		expect(within(box).getByText(/It is down for a moment/)).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PATCH' || c.method === 'PUT')).toBe(false)
		fireEvent.click(within(box).getByRole('button', { name: 'Apply and deploy' }))
		expect(await within(dock).findByText(/^Applied: Give shop-web/)).toBeInTheDocument()
		const order = calls
			.filter((c) => c.method !== 'GET' && !c.path.endsWith('/ask'))
			.map((c) => `${c.method} ${c.path}`)
		// Recorded as applied only after the first write succeeded, before the deploy.
		expect(order).toEqual([
			`PATCH ${W}/services/s1/settings`,
			`PUT ${W}/assistant/conversations/c1/proposals/call_1`,
			`POST ${W}/services/s1/deploy`,
		])
		expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ from: '', to: 'applied' })
		expect(calls.find((c) => c.method === 'PATCH')?.body).toEqual({
			settings: { memoryBytes: 1024 * 1024 * 1024 },
		})
	})

	it('lists what already waits and lets the person apply only the memory change', async () => {
		const { calls, card } = await proposed(
			PROP,
			{ [`PATCH ${W}/services/s1/settings`]: { body: {} }, [`POST ${W}/services/s1/deploy`]: { body: {} } },
			[
				{
					id: 'c1',
					kind: 'setting',
					serviceId: 's1',
					serviceName: 'shop-web',
					target: 'port',
					change: 'changed',
				},
			],
		)
		fireEvent.click(within(card).getByRole('button', { name: 'Apply' }))
		const box = await screen.findByRole('alertdialog')
		expect(within(box).getByText(/One other change is already waiting on shop-web/)).toBeInTheDocument()
		expect(within(box).getByText('shop-web: port changed')).toBeInTheDocument()
		expect(within(box).getByRole('radio', { name: 'Deploy everything waiting' })).toBeChecked()
		fireEvent.click(within(box).getByRole('radio', { name: 'Only the memory change' }))
		expect(
			within(box).getByText("Save shop-web's memory as 1 GB; it goes live with the next deploy"),
		).toBeInTheDocument()
		expect(
			within(box).getByText(/It is saved now and goes live with the next deploy; nothing restarts now/),
		).toBeInTheDocument()
		expect(within(box).queryByText(/is deployed|down for a moment/)).not.toBeInTheDocument()
		fireEvent.click(within(box).getByRole('button', { name: 'Save the memory' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'PATCH')).toBe(true))
		expect(calls.some((c) => c.path.endsWith('/deploy'))).toBe(false)
	})

	it('a stored card that was applied or turned down has no Apply', async () => {
		const calls = api({
			[`GET ${W}/assistant/conversations`]: {
				body: { conversations: [{ id: 'c1', title: 'Why did it stop?', lastAt: new Date().toISOString() }] },
			},
			[`GET ${W}/assistant/conversations/c1`]: {
				body: {
					id: 'c1',
					title: 'Why did it stop?',
					lastAt: new Date().toISOString(),
					messages: [
						{ role: 'user', text: 'Why did it stop?' },
						{
							role: 'tool',
							toolResults: [
								{
									callId: 'call_1',
									content: 'x',
									receipt: {
										tool: 'propose_change',
										result: 'proposed',
										proposal: { ...PROP, state: 'applied' },
									},
								},
								{
									callId: 'call_2',
									content: 'x',
									receipt: {
										tool: 'propose_change',
										result: 'proposed',
										proposal: { ...PROP, callId: 'call_2', kind: 'restart', state: 'declined' },
									},
								},
							],
						},
					],
				},
			},
		})
		renderAt('/w1/alerts')
		const dock = await openDock()
		fireEvent.click(within(dock).getByRole('button', { name: 'Recent conversations' }))
		fireEvent.click(await screen.findByRole('button', { name: 'Why did it stop?' }))
		expect(await within(dock).findByText(/^Applied: Give shop-web/)).toBeInTheDocument()
		expect(within(dock).getByText('Not applied: Restart shop-web.')).toBeInTheDocument()
		expect(within(dock).queryByRole('button', { name: 'Apply' })).not.toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PATCH')).toBe(false)
	})

	it('a memory change that fails leaves the card open and records nothing', async () => {
		const { calls, card } = await proposed(PROP, {
			[`PATCH ${W}/services/s1/settings`]: apiError(422, 'invalid', 'More than the server has.'),
		})
		fireEvent.click(within(card).getByRole('button', { name: 'Apply' }))
		const box = await screen.findByRole('alertdialog')
		fireEvent.click(within(box).getByRole('button', { name: 'Apply and deploy' }))
		expect(
			await within(box).findByText(
				'The memory was not changed and nothing was deployed: More than the server has.',
			),
		).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PUT')).toBe(false)
		expect(calls.some((c) => c.path.endsWith('/deploy'))).toBe(false)
	})

	it('a card applied elsewhere in the meantime is said, not applied twice silently', async () => {
		const err = vi.spyOn(toast, 'error')
		const { card, dock } = await proposed(PROP, {
			[`PATCH ${W}/services/s1/settings`]: { body: {} },
			[`POST ${W}/services/s1/deploy`]: { body: {} },
			[`PUT ${W}/assistant/conversations/c1/proposals/call_1`]: apiError(
				409,
				'proposal_changed',
				'This suggestion was already applied or turned down.',
			),
		})
		fireEvent.click(within(card).getByRole('button', { name: 'Apply' }))
		const box = await screen.findByRole('alertdialog')
		fireEvent.click(within(box).getByRole('button', { name: 'Apply and deploy' }))
		await waitFor(() =>
			expect(err).toHaveBeenCalledWith('This suggestion was already applied or turned down.'),
		)
		expect(await within(dock).findByText(/^Applied: Give shop-web/)).toBeInTheDocument()
		err.mockRestore()
	})

	it('asks again when what is waiting changed after the box opened', async () => {
		let reads = 0
		const { calls, card } = await proposed(PROP, {
			[`PATCH ${W}/services/s1/settings`]: { body: {} },
			[`GET ${W}/environments/e1/staged`]: () => {
				reads++
				return {
					body: {
						changes:
							reads === 1
								? []
								: [
										{
											id: 'c9',
											kind: 'setting',
											serviceId: 's1',
											serviceName: 'shop-web',
											target: 'port',
											change: 'changed',
										},
									],
					},
				}
			},
		})
		fireEvent.click(within(card).getByRole('button', { name: 'Apply' }))
		const box = await screen.findByRole('alertdialog')
		fireEvent.click(within(box).getByRole('button', { name: 'Apply and deploy' }))
		expect(
			await within(box).findByText('What is waiting on shop-web changed. Check the list and apply again.'),
		).toBeInTheDocument()
		expect(await within(box).findByText('shop-web: port changed')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'PATCH' || c.method === 'PUT')).toBe(false)
	})

	it('a smaller size is said to be down from, not up', async () => {
		const { card } = await proposed({ ...PROP, currentMb: 2048, memoryMb: 1024 })
		fireEvent.click(within(card).getByRole('button', { name: 'Apply' }))
		const box = await screen.findByRole('alertdialog')
		expect(within(box).getByText(/\(down from 2 GB\)/)).toBeInTheDocument()
	})

	it('a deploy that fails after the setting was saved says it goes live with the next deploy', async () => {
		const err = vi.spyOn(toast, 'error')
		const { card, dock } = await proposed(PROP, {
			[`PATCH ${W}/services/s1/settings`]: { body: {} },
			[`POST ${W}/services/s1/deploy`]: apiError(422, 'invalid', 'The server is busy.'),
		})
		fireEvent.click(within(card).getByRole('button', { name: 'Apply' }))
		const box = await screen.findByRole('alertdialog')
		fireEvent.click(within(box).getByRole('button', { name: 'Apply and deploy' }))
		await waitFor(() =>
			expect(err).toHaveBeenCalledWith(
				'The memory setting is saved, but the deploy failed: The server is busy. It goes live with the next deploy.',
			),
		)
		expect(await within(dock).findByText(/^Applied: Give shop-web/)).toBeInTheDocument()
		err.mockRestore()
	})

	it('Not now records it and leaves the part alone', async () => {
		const { calls, card, dock } = await proposed({ ...PROP, kind: 'restart', memoryMb: undefined })
		fireEvent.click(within(card).getByRole('button', { name: 'Not now' }))
		expect(await within(dock).findByText('Not applied: Restart shop-web.')).toBeInTheDocument()
		expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ from: '', to: 'declined' })
		expect(calls.some((c) => c.path.endsWith('/restart'))).toBe(false)
	})

	it('not set up says ask an admin', async () => {
		api({}, 'developer', { ...ready, keySet: false, on: false, provider: '', canChange: false })
		renderAt('/w1/alerts')
		const dock = await openDock()
		expect(await within(dock).findByText(/Ask an owner or admin to set it up/)).toBeInTheDocument()
		expect(within(dock).getByRole('textbox', { name: 'Your question' })).toBeDisabled()
		// No shortcut before it can answer.
		const detail = await screen.findByRole('article', { name: 'Stopped: shop-web' })
		expect(within(detail).queryByRole('button', { name: 'Ask why' })).not.toBeInTheDocument()
	})

	it('Approvals says nothing waits yet, and a suggested question asks', async () => {
		const a = answer()
		const calls = api({ [`POST ${W}/assistant/ask`]: a.reply })
		renderAt('/w1/alerts')
		const dock = await openDock()
		fireEvent.click(within(dock).getByRole('tab', { name: /^Approvals/ }))
		expect(within(dock).getByText('Nothing is waiting for you.')).toBeInTheDocument()
		fireEvent.click(within(dock).getByRole('tab', { name: 'Conversation' }))
		await waitFor(() => expect(within(dock).getByRole('textbox', { name: 'Your question' })).toBeEnabled())
		expect(within(dock).getByText('What would you like to check?')).toBeInTheDocument()
		fireEvent.click(within(dock).getByRole('button', { name: 'What needs me today?' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
		a.end()
	})

	it('paused at the cap says so', async () => {
		api({
			[`POST ${W}/assistant/ask`]: {
				status: 409,
				body: { error: { code: 'assistant_paused', message: 'The assistant is paused.' } },
			},
		})
		renderAt('/w1/alerts')
		const dock = await openDock()
		await ask(dock, 'Why?')
		expect(await within(dock).findByText(/This month's \$20.00 is used/)).toBeInTheDocument()
		expect(within(dock).queryByText('Why?')).not.toBeInTheDocument()
	})

	it('recent conversations reopen', async () => {
		api({
			[`GET ${W}/assistant/conversations`]: {
				body: {
					conversations: [{ id: 'c9', title: 'Why did it restart?', lastAt: new Date().toISOString() }],
				},
			},
			[`GET ${W}/assistant/conversations/c9`]: {
				body: {
					id: 'c9',
					title: 'Why did it restart?',
					messages: [
						{ role: 'user', text: 'Why did it restart?' },
						{ role: 'assistant', toolCalls: [{ id: 't1', name: 'service_status' }] },
						{
							role: 'user',
							toolResults: [
								{
									callId: 't1',
									receipt: { tool: 'service_status', targetKind: 'service', result: 'answered' },
								},
							],
						},
						{ role: 'assistant', text: 'It ran out of memory.' },
					],
				},
			},
		})
		renderAt('/w1/alerts')
		const dock = await openDock()
		fireEvent.click(within(dock).getByRole('button', { name: 'Recent conversations' }))
		fireEvent.click(await screen.findByRole('button', { name: 'Why did it restart?' }))
		expect(await within(dock).findByText('It ran out of memory.')).toBeInTheDocument()
		expect(within(dock).getByText('Status: answered')).toBeInTheDocument()
	})

	it('one question at a time', async () => {
		const a = answer()
		const calls = api({ [`POST ${W}/assistant/ask`]: a.reply })
		renderAt('/w1/alerts')
		const dock = await openDock()
		await ask(dock, 'First?')
		await within(dock).findByRole('button', { name: 'Stop' })
		const detail = screen.getByRole('article', { name: 'Stopped: shop-web' })
		fireEvent.click(within(detail).getByRole('button', { name: 'Ask why' }))
		expect(await within(dock).findByText(/A question of yours is still running/)).toBeInTheDocument()
		expect(calls.filter((c) => c.method === 'POST')).toHaveLength(1)
		a.end()
	})

	it('stop on a first question keeps the conversation for the next one', async () => {
		const first = answer()
		const second = answer()
		let n = 0
		const calls = api({ [`POST ${W}/assistant/ask`]: () => (n++ === 0 ? first.reply : second.reply) })
		renderAt('/w1/alerts')
		const dock = await openDock()
		await ask(dock, 'Why?')
		first.send({ type: 'started', conversationId: 'c1' })
		first.send({ type: 'text', text: 'Looking.' })
		expect(await within(dock).findByText('Looking.')).toBeInTheDocument()
		fireEvent.click(within(dock).getByRole('button', { name: 'Stop' }))
		await within(dock).findByText('You stopped this answer. What came before is kept.')
		await ask(dock, 'And now?')
		await waitFor(() => expect(calls.filter((c) => c.method === 'POST')).toHaveLength(2))
		const posts = calls.filter((c) => c.method === 'POST')
		expect(posts[1].body).toMatchObject({ question: 'And now?', conversationId: 'c1' })
		second.end()
	})

	it('a dropped connection mid-answer keeps what came', async () => {
		api({})
		const real = globalThis.fetch
		const enc = new TextEncoder()
		vi.stubGlobal('fetch', (input: RequestInfo | URL, init?: RequestInit) => {
			if (init?.method !== 'POST') return real(input, init)
			const body = new ReadableStream<Uint8Array>({
				start(c) {
					c.enqueue(enc.encode(`data: ${JSON.stringify({ type: 'started', conversationId: 'c1' })}\n\n`))
					c.enqueue(enc.encode(`data: ${JSON.stringify({ type: 'text', text: 'Half an answer.' })}\n\n`))
					// An error drops what is still queued, so it comes once the dock has read it.
					setTimeout(() => c.error(new TypeError('network error')), 50)
				},
			})
			return Promise.resolve(new Response(body, { headers: { 'Content-Type': 'text/event-stream' } }))
		})
		renderAt('/w1/alerts')
		const dock = await openDock()
		await ask(dock, 'Why?')
		expect(await within(dock).findByText(/The connection to the control server was lost/)).toBeInTheDocument()
		expect(within(dock).getByText('Half an answer.')).toBeInTheDocument()
		expect(within(dock).getByText('Why?')).toBeInTheDocument()
	})
})

function Probe() {
	const a = useAssistant()
	return (
		<div>
			<button type="button" onClick={() => void a.ask('Why?')}>
				go
			</button>
			<output aria-label="state">{`${a.items.length}|${a.conversationId ?? ''}`}</output>
		</div>
	)
}

describe('The assistant across workspaces', () => {
	const wrap = (ws: string) => (
		<QueryClientProvider client={new QueryClient()}>
			<AssistantProvider ws={ws}>
				<Probe />
			</AssistantProvider>
		</QueryClientProvider>
	)

	it('a switch of workspace starts a new conversation', async () => {
		const a = answer()
		const calls = mockApi({ [`POST ${W}/assistant/ask`]: a.reply, '/x': {} })
		const { rerender } = render(wrap('w1'))
		fireEvent.click(screen.getByRole('button', { name: 'go' }))
		a.send({ type: 'started', conversationId: 'c1' })
		a.send({ type: 'text', text: 'Hello.' })
		a.send({ type: 'done', conversationId: 'c1' })
		a.end()
		await waitFor(() => expect(screen.getByLabelText('state')).toHaveTextContent('2|c1'))
		rerender(wrap('w2'))
		await waitFor(() => expect(screen.getByLabelText('state')).toHaveTextContent('0|'))
		expect(calls.filter((c) => c.method === 'POST')).toHaveLength(1)
	})
})
