// Tiny session stores for demo state that is not in the sample data (pending
// invites, the dashboard address, the signed-in person's two-step sign-in).
// They live outside React so they survive switching tabs and pages.
import { useSyncExternalStore } from 'react'

export function createStore<T>(initial: T) {
	let value = initial
	const subs = new Set<() => void>()
	const set = (fn: (v: T) => T) => {
		value = fn(value)
		subs.forEach((f) => f())
	}
	const subscribe = (cb: () => void) => {
		subs.add(cb)
		return () => {
			subs.delete(cb)
		}
	}
	return function useStore(): [T, (fn: (v: T) => T) => void] {
		return [useSyncExternalStore(subscribe, () => value), set]
	}
}

export interface Invite {
	email: string
	role: string
	scope: string
	by: string
	sent: string
	expires: string
}

/** Pending invites per workspace. */
export const useInvites = createStore<Record<string, Invite[]>>({
	hp: [{ email: 'lena@cornerbakery.example', role: 'Viewer', scope: 'Corner Bakery (read only)', by: 'Kingsley', sent: '2 days ago', expires: 'In 5 days' }],
	ok: [],
})

export const SSLIP = 'https://49-12-188-31.sslip.io'
export const CONTROL_IP = '49.12.188.31'

/** The dashboard address (the installation's, not a workspace's). */
export const useControl = createStore<{ address: string; https: 'public' | 'private'; previous: string | null }>({ address: SSLIP, https: 'public', previous: null })

/** Instance-level account flags (People). */
export const usePeople = createStore<{ admins: string[]; resetTwofa: string[] }>({ admins: ['owner@harbourpine.example'], resetTwofa: [] })

/** The signed-in person's two-step sign-in. */
export const useTwoStep = createStore<{ app: boolean; passkeys: string[]; codesLeft: number }>({ app: true, passkeys: ['This laptop (added 3 months ago)'], codesLeft: 8 })

export const ME = 'owner@harbourpine.example'
