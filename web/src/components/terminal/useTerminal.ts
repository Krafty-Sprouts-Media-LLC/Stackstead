// The terminal's WebSocket (Phase 9): the browser's side of
// internal/api/terminal_handlers.go. It sends input, resize, end, and the
// answer to a stopped line (runAnyway, leave); it gets opened, output,
// stopped, refused (Run it anyway not allowed after all) and, last, closed with the sentence to show.
//
// A terminal does not survive a reload: the page remembers (for this tab
// only) that one was open, and after a reload says so instead of opening a
// new one by itself.
import { useCallback, useEffect, useRef, useState } from 'react'

/** What the helper started. */
export type Opened = { copy?: number; of?: number; as?: string; closesAfter?: number }

/** A line the danger list stopped, waiting for an answer. */
export type Stopped = { words: string; canRun: boolean; why?: string }

/** A terminal's size in characters. */
export type Size = { cols: number; rows: number }

/** Where a terminal is. */
export type TermState =
	| { phase: 'connecting' }
	| { phase: 'open'; opened: Opened }
	| { phase: 'closed'; reason: string; words: string; wasOpen: boolean }

/** The sentence after a reload (design section 4). */
export const PAGE_WORDS = 'The session ended when the page closed. Open a new one.'
const DROP_WORDS = 'The connection to Stackstead dropped, so the session ended. Open a new one.'

type Incoming = {
	type: 'opened' | 'output' | 'stopped' | 'refused' | 'closed'
	data?: string
	copy?: number
	of?: number
	as?: string
	closesAfter?: number
	reason?: string
	words?: string
	canRun?: boolean
	why?: string
}

const remembered = (key: string) => {
	try {
		return sessionStorage.getItem(key) === '1'
	} catch {
		return false
	}
}
const remember = (key: string, on: boolean) => {
	try {
		if (on) sessionStorage.setItem(key, '1')
		else sessionStorage.removeItem(key)
	} catch {
		// storage blocked: a reload just opens a new one
	}
}

/** The address of a terminal's WebSocket. */
export function terminalURL(ws: string, query: string) {
	const proto = window.location.protocol === 'https:' ? 'wss' : 'ws'
	return `${proto}://${window.location.host}/api/v1/workspaces/${encodeURIComponent(ws)}/terminals?${query}`
}

/**
 * Opens a terminal for query (app=&env=&part= or server=) once its size is known, and keeps it until it
 * ends. The shell starts at that size (#2492): one that starts at another prints its prompt for the wrong
 * width, and the cursor ends up in the middle of it.
 */
export function useTerminal(
	ws: string,
	query: string,
	/** What the box holds; null while it is still being measured. */
	size: Size | null,
	onOutput: (data: string) => void,
	/** Called as the shell starts, before its first output. */
	onOpened?: (o: Opened) => void,
) {
	const key = `stackstead.terminal.${ws}.${query}`
	const [state, setState] = useState<TermState>(() =>
		remembered(key)
			? { phase: 'closed', reason: 'page', words: PAGE_WORDS, wasOpen: false }
			: { phase: 'connecting' },
	)
	const [stopped, setStopped] = useState<Stopped | null>(null)
	const last = useRef<Stopped | null>(null)
	const [round, setRound] = useState(0)
	const sock = useRef<WebSocket | null>(null)
	const out = useRef(onOutput)
	out.current = onOutput
	const started = useRef(onOpened)
	started.current = onOpened
	const now = useRef(size)
	now.current = size
	const measured = size !== null

	useEffect(() => {
		if (round === 0 && remembered(key)) {
			remember(key, false)
			return
		}
		setState({ phase: 'connecting' })
		setStopped(null)
		// The box is drawn and measured first; this runs again once it is.
		if (!measured || !now.current) return
		let done = false
		let wasOpen = false
		const asked = now.current
		const s = new WebSocket(terminalURL(ws, `${query}&cols=${asked.cols}&rows=${asked.rows}`))
		sock.current = s
		s.onmessage = (ev) => {
			let m: Incoming
			try {
				m = JSON.parse(String(ev.data))
			} catch {
				return
			}
			switch (m.type) {
				case 'opened': {
					wasOpen = true
					remember(key, true)
					const o = { copy: m.copy, of: m.of, as: m.as, closesAfter: m.closesAfter }
					started.current?.(o)
					setState({ phase: 'open', opened: o })
					// The box changed while the shell was starting.
					if (now.current && (now.current.cols !== asked.cols || now.current.rows !== asked.rows))
						s.send(JSON.stringify({ type: 'resize', ...now.current }))
					break
				}
				case 'output':
					if (m.data) out.current(m.data)
					break
				case 'stopped':
					setStopped({ words: m.words ?? '', canRun: m.canRun === true, why: m.why })
					break
				case 'refused':
					// Run it anyway was refused (the person's role changed): the
					// line is still held, so the box comes back with Leave it.
					setStopped({ words: last.current?.words ?? '', canRun: false, why: m.words })
					break
				case 'closed':
					done = true
					remember(key, false)
					setStopped(null)
					setState({ phase: 'closed', reason: m.reason ?? '', words: m.words ?? DROP_WORDS, wasOpen })
					break
			}
		}
		s.onclose = () => {
			remember(key, false)
			if (!done) {
				setStopped(null)
				setState({ phase: 'closed', reason: 'server', words: DROP_WORDS, wasOpen })
			}
		}
		return () => {
			done = true
			sock.current = null
			s.onmessage = null
			s.onclose = null
			remember(key, false)
			if (s.readyState === WebSocket.OPEN || s.readyState === WebSocket.CONNECTING) s.close()
		}
	}, [ws, query, key, round, measured])

	const send = useCallback((m: Record<string, unknown>) => {
		const s = sock.current
		if (s && s.readyState === WebSocket.OPEN) s.send(JSON.stringify(m))
	}, [])

	return {
		state,
		stopped,
		input: useCallback((data: string) => send({ type: 'input', data }), [send]),
		resize: useCallback((cols: number, rows: number) => send({ type: 'resize', cols, rows }), [send]),
		end: useCallback(() => send({ type: 'end' }), [send]),
		runAnyway: useCallback(() => {
			setStopped((st) => {
				last.current = st
				return null
			})
			send({ type: 'runAnyway' })
		}, [send]),
		leave: useCallback(() => {
			setStopped(null)
			send({ type: 'leave' })
		}, [send]),
		/** Opens a new session after one ended. */
		reopen: useCallback(() => setRound((r) => r + 1), []),
	}
}
