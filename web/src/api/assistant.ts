// The assistant (Phase 7, second part; design 2026-11-20-phase-7-assistant):
// a question is POSTed and its answer read as a stream from the same request
// (design 12.2), so stopping it, or closing the tab, stops the run and its
// spending. Shapes follow internal/assistant (StreamEvent, Receipt, Message)
// and internal/api/assistant_handlers.go. The page context is IDs only.
import { queryOptions } from '@tanstack/react-query'
import { ApiError, api } from '@/api/client'

/** What one tool call looked at and how it ended. */
export type Receipt = {
	tool: string
	targetKind?: string
	target?: string
	result: string
	reason?: string
	/** The request for a change this call made, for the person to approve or decline (#2452). */
	requestId?: string
}

/** Part of an answer as it streams. */
export type StreamEvent = {
	type: 'started' | 'text' | 'receipt.start' | 'receipt.end' | 'done' | 'stopped' | 'error'
	text?: string
	receipt?: Receipt
	error?: string
	conversationId?: string
}

/** What the page is about: IDs, a metric and a range, never screen text. */
export type PageContext = {
	kind: 'dock' | 'explain' | 'investigate' | 'debug'
	projectId?: string
	environmentId?: string
	serviceId?: string
	serverId?: string
	alertId?: string
	deploymentId?: string
	metric?: string
	from?: string
	to?: string
	logCursor?: string
}

/** A stored message, as GET .../conversations/{id} returns it. */
export type StoredMessage = {
	role: 'user' | 'assistant'
	text?: string
	toolResults?: { callId: string; receipt?: Receipt }[]
	stopped?: boolean
	error?: string
}

export type Conversation = { id: string; title: string; lastAt: string }

/** GET .../assistant/settings. The key is never sent back. */
export type AssistantSettings = {
	on: boolean
	provider: '' | 'anthropic' | 'openrouter'
	model: string
	capCents: number
	keySet: boolean
	installationOn: boolean
	spentMicros: number
	allKnown: boolean
	models: Record<string, string[]>
	canChange: boolean
}

const base = (ws: string) => `/api/v1/workspaces/${ws}/assistant`

export const assistantSettingsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['assistant', ws, 'settings'],
		queryFn: () => api<AssistantSettings>(`${base(ws)}/settings`),
	})

export const conversationsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['assistant', ws, 'conversations'],
		queryFn: () =>
			api<{ conversations: Conversation[] }>(`${base(ws)}/conversations`).then((r) => r.conversations),
	})

export const getConversation = (ws: string, id: string) =>
	api<{ id: string; title: string; messages: StoredMessage[] }>(`${base(ws)}/conversations/${id}`)

/** The models' names as people read them. */
export const MODEL_NAMES: Record<string, string> = {
	'claude-sonnet-5-5': 'Claude Sonnet 5.5',
	'claude-haiku-5-5': 'Claude Haiku 5.5',
	'claude-opus-5-5': 'Claude Opus 5.5',
	'anthropic/claude-sonnet-5.5': 'Claude Sonnet 5.5',
	'anthropic/claude-haiku-5.5': 'Claude Haiku 5.5',
	'anthropic/claude-opus-5.5': 'Claude Opus 5.5',
}

export const PROVIDER_NAMES: Record<string, string> = { anthropic: 'Anthropic', openrouter: 'OpenRouter' }

/** Dollars from millionths of a dollar, as "$3.40". */
export const dollars = (micros: number) => `$${(micros / 1_000_000).toFixed(2)}`

/**
 * Asks a question and calls onEvent for each part of the answer as it comes.
 * A refusal before the answer starts throws ApiError; aborting the signal
 * stops the question.
 */
export async function askStream(
	ws: string,
	body: { question: string; conversationId?: string; context: PageContext },
	onEvent: (e: StreamEvent) => void,
	signal: AbortSignal,
): Promise<void> {
	let res: Response
	try {
		res = await fetch(`${base(ws)}/ask`, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
			credentials: 'include',
			body: JSON.stringify(body),
			signal,
		})
	} catch (e) {
		if (signal.aborted) return
		throw e instanceof ApiError
			? e
			: new ApiError(
					0,
					'network',
					'Could not reach the control server. Check your connection, then try again.',
				)
	}
	if (!res.headers.get('Content-Type')?.startsWith('text/event-stream') || !res.body) {
		let data: { error?: { code?: string; message?: string } } = {}
		try {
			data = JSON.parse(await res.text())
		} catch {
			// not JSON: the generic sentence below
		}
		throw new ApiError(
			res.status,
			data.error?.code ?? 'unexpected_response',
			data.error?.message ?? 'Something went wrong on the control server.',
		)
	}
	const reader = res.body.getReader()
	const decoder = new TextDecoder()
	let buf = ''
	try {
		for (;;) {
			const { value, done } = await reader.read()
			if (done) break
			buf += decoder.decode(value, { stream: true })
			for (let i = buf.indexOf('\n\n'); i >= 0; i = buf.indexOf('\n\n')) {
				const chunk = buf.slice(0, i)
				buf = buf.slice(i + 2)
				const data = chunk
					.split('\n')
					.filter((l) => l.startsWith('data: '))
					.map((l) => l.slice(6))
					.join('\n')
				if (data) onEvent(JSON.parse(data) as StreamEvent)
			}
		}
	} catch (e) {
		if (!signal.aborted) throw e
	}
}
