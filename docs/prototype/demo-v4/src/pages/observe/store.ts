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

/* ---------- Phase 2: API tokens, Cloudflare, registry logins, apps on the control server ---------- */

export type TokenKind = 'personal' | 'deploy'

/** What the backend knows about a token beyond the sample row: its kind, owner, deploy target and fingerprint. */
export interface TokenInfo {
	kind: TokenKind
	owner: string
	/** Deploy tokens only: [target id, label], e.g. ['booking', 'booking (deploy group)']. */
	target?: [string, string]
	fingerprint: string
}

/** Token details per workspace, keyed by token name. Tokens not listed here count as the signed-in person's personal tokens. */
export const useTokenInfo = createStore<Record<string, Record<string, TokenInfo>>>({
	hp: {
		'GitHub Actions deploy': { kind: 'deploy', owner: ME, target: ['booking', 'booking (deploy group)'], fingerprint: 'sha256:7c1e…a94f' },
		'Claude Code (MCP)': { kind: 'personal', owner: 'adaeze@harbourpine.example', fingerprint: 'sha256:2b80…13de' },
		'Cursor (MCP)': { kind: 'personal', owner: 'tomasz@harbourpine.example', fingerprint: 'sha256:e45a…77c0' },
	},
	ok: {},
})

/** Deploy groups per workspace: a set of services that deploy together. */
export const DEPLOY_GROUPS: Record<string, { id: string; services: string[] }[]> = {
	hp: [
		{ id: 'booking', services: ['booking-api', 'orders-db'] },
		{ id: 'portal', services: ['portal-web'] },
		{ id: 'bakery', services: ['bakery-shop', 'bakery-cache'] },
	],
	ok: [{ id: 'okafor-web', services: ['ok-site'] }],
}

export interface CloudflareState {
	connected: boolean
	/** Last four characters of the token, for recognising it. */
	tokenEnd: string
	zones: string[]
	connectedAt: string
}

/** Cloudflare connection per workspace. */
export const useCloudflare = createStore<Record<string, CloudflareState>>({
	hp: { connected: false, tokenEnd: '', zones: [], connectedAt: '' },
	ok: { connected: false, tokenEnd: '', zones: [], connectedAt: '' },
})

export interface RegistryLogin {
	registry: string
	username: string
	added: string
	checked: string
	/** 'ok' when the last check signed in, 'fail' when it did not. */
	result: 'ok' | 'fail' | 'none'
}

/** Registry logins for private images, per workspace. */
export const useRegistryLogins = createStore<Record<string, RegistryLogin[]>>({
	hp: [
		{ registry: 'ghcr.io', username: 'harbourpine-ci', added: '2 months ago', checked: 'Today 06:00, signed in', result: 'ok' },
		{ registry: 'docker.io', username: 'harbourpine', added: '5 months ago', checked: 'Today 06:00, signed in', result: 'ok' },
	],
	ok: [],
})

/** Whether apps may run on the control server (installation-wide). */
export const useAppsOnControl = createStore<{ on: boolean }>({ on: false })
