// Tests for the assistant dock: an answer streams in with receipts, Stop
// ends it and keeps what came, a shortcut opens the dock about its subject
// and asks with IDs only, the states say what to do (not set up, paused),
// recent conversations reopen, and one question runs at a time.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { StreamEvent } from '@/api/assistant'
import { AssistantProvider, useAssistant } from '@/assistant/useAssistant'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'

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
		[`GET ${W}/ai/requests`]: { body: { requests: [] } },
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

	it('a change it asks for is a card under its answer, decided there (#2452)', async () => {
		const a = answer()
		const request = {
			id: 'r1',
			source: 'assistant',
			client: 'Stackstead assistant',
			person: 'k@example.com',
			projectId: 'p1',
			project: 'Shop',
			title: 'Restart Shop’s web',
			why: 'It stopped answering.',
			rows: [{ label: 'web', to: 'Restarted' }],
			effects: [],
			careful: [],
			secrets: [],
			undo: [],
			canUndo: false,
			steps: ['Restart web'],
			state: 'waiting',
			step: 0,
			minRole: 'developer',
			mayDecide: true,
			decidedAt: null,
			undoneAt: null,
			createdAt: '2026-12-26T10:00:00Z',
			finishedAt: null,
		}
		const calls = api({
			[`POST ${W}/assistant/ask`]: a.reply,
			[`GET ${W}/ai/requests`]: { body: { requests: [request] } },
			[`POST ${W}/ai/requests/r1/approve`]: { body: { ok: true } },
		})
		renderAt('/w1/alerts')
		const dock = await openDock()
		await ask(dock, 'Restart it')
		a.send({ type: 'started', conversationId: 'c1' })
		a.send({ type: 'receipt.start', receipt: { tool: 'request_changes', result: '' } })
		a.send({ type: 'receipt.end', receipt: { tool: 'request_changes', result: 'answered', requestId: 'r1' } })
		a.send({ type: 'done', conversationId: 'c1' })
		a.end()
		const card = await within(dock).findByRole('article', { name: 'Restart Shop’s web' })
		expect(within(dock).getByText(/nothing changes until you approve it/)).toBeInTheDocument()
		expect(within(card).getByText('There is no Undo button for this one.')).toBeInTheDocument()
		fireEvent.click(within(card).getByRole('button', { name: 'Approve' }))
		await waitFor(() => expect(calls.some((c) => c.path.endsWith('/r1/approve'))).toBe(true))
		// The other tab lists it too, with its count.
		fireEvent.click(within(dock).getByRole('tab', { name: /^Waiting for you ?1$/ }))
		expect(within(dock).getByRole('article', { name: 'Restart Shop’s web' })).toBeInTheDocument()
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

	it('Waiting for you says when nothing does, and a suggested question asks', async () => {
		const a = answer()
		const calls = api({ [`POST ${W}/assistant/ask`]: a.reply })
		renderAt('/w1/alerts')
		const dock = await openDock()
		fireEvent.click(within(dock).getByRole('tab', { name: /^Waiting for you/ }))
		expect(await within(dock).findByText('Nothing is waiting for you.')).toBeInTheDocument()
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
