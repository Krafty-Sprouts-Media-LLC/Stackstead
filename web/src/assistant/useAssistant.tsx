// The assistant's state for the whole signed-in frame: whether the dock is
// open, what it is about, the conversation on screen and the question that
// is running. The dock and the shortcuts (Explain, Investigate with AI,
// Debug with AI) share it. One question runs at a time; Stop aborts the
// request, which stops the run on the control server (design 12.2).
import { useQueryClient } from '@tanstack/react-query'
import {
	createContext,
	type ReactNode,
	useCallback,
	useContext,
	useEffect,
	useMemo,
	useRef,
	useState,
} from 'react'
import { askStream, getConversation, type PageContext, type Receipt, type StreamEvent } from '@/api/assistant'
import { ApiError } from '@/api/client'

/** What the dock is about: a name to show and the IDs to send. */
export type Subject = {
	label: string
	context: PageContext /** The subject is a whole app (and an environment), not a part or a server. */
	app?: boolean
	/** The first questions to offer, when "How is <label> doing?" would read badly. */
	chips?: string[]
}

/** One thing in the conversation on screen. */
export type Item =
	| { kind: 'me'; text: string }
	| { kind: 'receipts'; list: Receipt[] }
	| { kind: 'answer'; text: string; stopped?: boolean; error?: string }

/** A refusal before an answer started (not set up, paused, busy...). */
export type Refusal = { code: string; message: string }

type State = {
	open: boolean
	/** Set by a shortcut; otherwise the dock follows the page. */
	subject: Subject | null
	items: Item[]
	running: boolean
	conversationId?: string
	refusal?: Refusal
}

type Assistant = State & {
	setOpen: (open: boolean) => void
	toggle: () => void
	ask: (question: string, about?: Subject | null) => Promise<void>
	stop: () => void
	newConversation: () => void
	reopen: (id: string) => Promise<void>
	/** A shortcut: opens the dock about subject and asks. */
	shortcut: (subject: Subject, question: string) => void
}

const Ctx = createContext<Assistant | null>(null)

/** The assistant for this frame. */
export function useAssistant(): Assistant {
	const a = useContext(Ctx)
	if (!a) throw new Error('useAssistant outside AssistantProvider')
	return a
}

/** The assistant, or null outside a workspace's frame. */
export function useOptionalAssistant(): Assistant | null {
	return useContext(Ctx)
}

/** Applies one streamed event to the conversation on screen. */
export function applyEvent(items: Item[], e: StreamEvent): Item[] {
	const out = [...items]
	const last = out[out.length - 1]
	switch (e.type) {
		case 'text':
			if (last?.kind === 'answer' && !last.stopped && !last.error)
				out[out.length - 1] = { ...last, text: last.text + (e.text ?? '') }
			else out.push({ kind: 'answer', text: e.text ?? '' })
			break
		case 'receipt.start':
			if (e.receipt) {
				const r = { ...e.receipt, result: '' }
				if (last?.kind === 'receipts') out[out.length - 1] = { kind: 'receipts', list: [...last.list, r] }
				else out.push({ kind: 'receipts', list: [r] })
			}
			break
		case 'receipt.end':
			if (e.receipt && last?.kind === 'receipts') {
				const list = [...last.list]
				const i = list.findIndex((r) => r.result === '' && r.tool === e.receipt?.tool)
				if (i >= 0) list[i] = e.receipt
				else list.push(e.receipt)
				out[out.length - 1] = { kind: 'receipts', list }
			}
			break
		case 'stopped':
			return markEnd(out, { stopped: true })
		case 'error':
			return markEnd(out, { error: e.error })
	}
	return out
}

/** Marks how the answer ended, on the last answer or a new one. */
function markEnd(items: Item[], end: { stopped?: boolean; error?: string }): Item[] {
	const out = [...items]
	const last = out[out.length - 1]
	if (last?.kind === 'answer') out[out.length - 1] = { ...last, ...end }
	else out.push({ kind: 'answer', text: '', ...end })
	return out
}

/** A stored conversation as the dock shows it. */
export function fromStored(messages: Awaited<ReturnType<typeof getConversation>>['messages']): Item[] {
	const out: Item[] = []
	for (const m of messages) {
		if (m.toolResults?.length) {
			const list = m.toolResults.flatMap((r) => (r.receipt ? [r.receipt] : []))
			const last = out[out.length - 1]
			if (last?.kind === 'receipts') out[out.length - 1] = { kind: 'receipts', list: [...last.list, ...list] }
			else if (list.length) out.push({ kind: 'receipts', list })
		} else if (m.role === 'user') {
			out.push({ kind: 'me', text: m.text ?? '' })
		} else if (m.text || m.stopped || m.error) {
			out.push({ kind: 'answer', text: m.text ?? '', stopped: m.stopped, error: m.error })
		}
	}
	return out
}

/** Holds the assistant for the frame of workspace ws. */
export function AssistantProvider({ ws, children }: { ws: string; children: ReactNode }) {
	const [state, setState] = useState<State>({ open: false, subject: null, items: [], running: false })
	const abort = useRef<AbortController | null>(null)
	const running = useRef(false)
	const conv = useRef<string | undefined>(undefined)
	const qc = useQueryClient()

	// Another workspace is another set of conversations: its id would be
	// refused (404) and the thread on screen is not this workspace's. The
	// provider stays mounted across a switch, so it starts over here.
	const lastWs = useRef(ws)
	useEffect(() => {
		if (lastWs.current === ws) return
		lastWs.current = ws
		abort.current?.abort()
		conv.current = undefined
		setState((s) => ({ ...s, items: [], conversationId: undefined, refusal: undefined, subject: null }))
	}, [ws])

	const ask = useCallback(
		async (question: string, about?: Subject | null) => {
			const q = question.trim()
			if (!q) return
			if (running.current) {
				setState((s) => ({
					...s,
					refusal: {
						code: 'assistant_busy',
						message: 'A question of yours is still running. Wait for it, or stop it, before asking another.',
					},
				}))
				return
			}
			running.current = true
			const ctrl = new AbortController()
			abort.current = ctrl
			setState((s) => ({
				...s,
				open: true,
				running: true,
				refusal: undefined,
				items: [...s.items, { kind: 'me', text: q }],
			}))
			const context: PageContext = about?.context ?? { kind: 'dock' }
			let heard = false // an event came: the question started
			try {
				await askStream(
					ws,
					{ question: q, conversationId: conv.current, context },
					(e) => {
						heard = true
						if (e.conversationId) conv.current = e.conversationId
						setState((s) => ({ ...s, conversationId: conv.current, items: applyEvent(s.items, e) }))
					},
					ctrl.signal,
				)
				if (ctrl.signal.aborted) setState((s) => ({ ...s, items: markEnd(s.items, { stopped: true }) }))
			} catch (e) {
				if (heard) {
					// The question started, so what came is kept (design
					// 12.2): the answer ends here, with the reason.
					const message = 'The connection to the control server was lost. What came before is kept.'
					setState((s) => ({ ...s, items: markEnd(s.items, { error: message }) }))
				} else {
					const refusal =
						e instanceof ApiError
							? { code: e.code, message: e.message }
							: {
									code: 'network',
									message: 'Could not reach the control server. Check your connection, then try again.',
								}
					// The question never started: take it back off the screen.
					setState((s) => ({ ...s, refusal, items: s.items.slice(0, -1) }))
				}
			} finally {
				running.current = false
				abort.current = null
				setState((s) => ({ ...s, running: false }))
				void qc.invalidateQueries({ queryKey: ['assistant', ws] })
				// It may have asked for a change.
				void qc.invalidateQueries({ queryKey: ['ai', ws] })
			}
		},
		[ws, qc],
	)

	const value = useMemo<Assistant>(
		() => ({
			...state,
			setOpen: (open) => setState((s) => ({ ...s, open })),
			toggle: () => setState((s) => ({ ...s, open: !s.open })),
			ask,
			stop: () => abort.current?.abort(),
			newConversation: () => {
				abort.current?.abort()
				conv.current = undefined
				setState((s) => ({ ...s, items: [], conversationId: undefined, refusal: undefined, subject: null }))
			},
			reopen: async (id) => {
				if (running.current) return
				const c = await getConversation(ws, id)
				conv.current = c.id
				setState((s) => ({
					...s,
					open: true,
					conversationId: c.id,
					items: fromStored(c.messages),
					refusal: undefined,
				}))
			},
			shortcut: (subject, question) => {
				if (!running.current) conv.current = undefined
				setState((s) => ({
					...s,
					open: true,
					subject,
					...(running.current ? {} : { items: [], conversationId: undefined }),
				}))
				void ask(question, subject)
			},
		}),
		[state, ask, ws],
	)
	return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}
