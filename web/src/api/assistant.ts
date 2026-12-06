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
	/** A change the assistant suggests (propose_change). It has changed nothing; only Apply does. */
	proposal?: Proposal
}

/** A suggested change to a part: more memory (then a deploy), or a restart. Stackstead worked out everything but why. */
export type Proposal = {
	/** The tool call it came from; names it when its state is recorded. */
	callId: string
	/** rollback applies nothing: its card opens the Deployments tab's own Roll back question. */
	kind: 'memory' | 'restart' | 'rollback'
	/** For a roll back: the app, the deploy to go back to, its tag and when it was made. */
	projectId?: string
	deployId?: string
	deployTag?: string
	deployAt?: string
	serviceId: string
	service: string
	project: string
	environment: string
	/** The part's memory limit now (absent: none) and the one proposed. */
	currentMb?: number
	memoryMb?: number
	/** The page the person asked from is another app than the part's. */
	outside?: boolean
	/** Empty while open; applied or declined once the person chose. */
	state?: '' | 'applied' | 'declined'
	/** The assistant's own reason, in its words. */
	why?: string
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

/** Records what became of a proposal on the server, once: from the state it must be in now. A 409 says it already changed. */
export const setProposalState = (
	ws: string,
	conversationId: string,
	callId: string,
	from: '' | 'applied',
	to: '' | 'applied' | 'declined',
) =>
	api(`${base(ws)}/conversations/${conversationId}/proposals/${callId}`, {
		method: 'PUT',
		body: { from, to },
	})

/** An apply that stopped part way: changed says whether the setting was saved before the failure. */
export class ApplyError extends Error {
	changed: boolean
	constructor(message: string, changed: boolean) {
		super(message)
		this.changed = changed
	}
}

/** A failure's own words, without the full stop that would end the sentence it is placed in. */
const why = (e: unknown) => (e instanceof Error ? e.message : 'Something went wrong').replace(/[.\s]+$/, '')

/**
 * Applies a proposal as the person, through the calls the settings pages make.
 * deploy false saves a memory change and leaves the deploy (and what else waits) for later.
 * onWritten runs once the first write (the restart, or the memory setting) has succeeded: the card is
 * recorded as applied only then, so a failed first write leaves it open and an applied one is never reopened.
 */
export async function applyProposal(
	ws: string,
	p: Proposal,
	deploy = true,
	onWritten?: () => Promise<void>,
): Promise<void> {
	const root = `/api/v1/workspaces/${ws}`
	if (p.kind === 'restart') {
		try {
			await api(`${root}/services/${p.serviceId}/restart`, { method: 'POST' })
		} catch (e) {
			throw new ApplyError(`${p.service} was not restarted: ${why(e)}.`, false)
		}
		await onWritten?.()
		return
	}
	try {
		await api(`${root}/services/${p.serviceId}/settings`, {
			method: 'PATCH',
			body: { settings: { memoryBytes: (p.memoryMb ?? 0) * 1024 * 1024 } },
		})
	} catch (e) {
		throw new ApplyError(`The memory was not changed and nothing was deployed: ${why(e)}.`, false)
	}
	await onWritten?.()
	if (!deploy) return
	try {
		await api(`${root}/services/${p.serviceId}/deploy`, { method: 'POST', body: {} })
	} catch (e) {
		throw new ApplyError(
			`The memory setting is saved, but the deploy failed: ${why(e)}. It goes live with the next deploy.`,
			true,
		)
	}
}
