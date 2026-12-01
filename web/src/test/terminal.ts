// Test stand-ins for the terminal: a WebSocket the test answers for the
// control server, and a screen in place of xterm.js (which needs a real
// browser to draw).
import { act } from '@testing-library/react'
import { vi } from 'vitest'
import type { Screen } from '@/components/terminal/xterm'

/** A fake WebSocket: every one made is in FakeSocket.all. */
export class FakeSocket {
	static CONNECTING = 0
	static OPEN = 1
	static CLOSING = 2
	static CLOSED = 3
	static all: FakeSocket[] = []
	readyState = FakeSocket.OPEN
	sent: Record<string, unknown>[] = []
	onmessage: ((e: { data: string }) => void) | null = null
	onclose: (() => void) | null = null
	url: string
	constructor(url: string) {
		this.url = url
		FakeSocket.all.push(this)
	}
	send(s: string) {
		this.sent.push(JSON.parse(s))
	}
	close() {
		this.readyState = FakeSocket.CLOSED
	}
	/** The control server says m. */
	emit(m: Record<string, unknown>) {
		act(() => this.onmessage?.({ data: JSON.stringify(m) }))
	}
	/** The connection drops. */
	drop() {
		this.readyState = FakeSocket.CLOSED
		act(() => this.onclose?.())
	}
	static last() {
		const s = FakeSocket.all.at(-1)
		if (!s) throw new Error('no terminal was opened')
		return s
	}
}

/** What the fake screen was given. */
export const screenLog = {
	written: '' as string,
	pasted: [] as string[],
	cleared: 0,
	onData: null as null | ((d: string) => void),
}

/** A stand-in for xterm.js. */
export function fakeScreen(): Screen {
	return {
		write: (d) => {
			screenLog.written += d
		},
		onData: (cb) => {
			screenLog.onData = cb
		},
		onKey: () => {},
		fit: () => ({ cols: 100, rows: 30 }),
		focus: () => {},
		hasSelection: () => false,
		getSelection: () => '',
		selectAll: () => {},
		paste: (t) => {
			screenLog.pasted.push(t)
		},
		find: () => true,
		clear: () => {
			screenLog.cleared += 1
		},
		dispose: () => {},
	}
}

/** Puts the fake socket in place and clears what earlier tests left. */
export function useFakeTerminal() {
	FakeSocket.all = []
	screenLog.written = ''
	screenLog.pasted = []
	screenLog.cleared = 0
	screenLog.onData = null
	sessionStorage.clear()
	vi.stubGlobal('WebSocket', FakeSocket)
}
