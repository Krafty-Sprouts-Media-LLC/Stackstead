// The AI page (#2452): what AIs ask to change, for a person to approve,
// decline or undo; what an AI may ask for; and signing an AI client in with
// the browser. Shapes follow internal/airequests and internal/api
// ai_handlers.go and oauth_handlers.go.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'

/** One thing a request changes: from is absent for something new. */
export type Row = { label: string; from?: string; to: string }

/** A request of an AI. Stackstead worked out everything but why. */
export type AIRequest = {
	id: string
	source: 'assistant' | 'mcp'
	client: string
	/** Whose AI it is. */
	person: string
	projectId: string | null
	project?: string
	title: string
	why: string
	rows: Row[]
	effects: string[]
	/** Warnings to tick before approving. */
	careful: string[]
	/** Values the person types; the AI never sees them. */
	secrets: string[]
	undo: string[]
	canUndo: boolean
	steps: string[]
	state: 'waiting' | 'running' | 'done' | 'failed' | 'declined' | 'withdrawn' | 'expired'
	/** How many steps are done. */
	step: number
	reason?: string
	minRole: 'developer' | 'admin' | 'owner'
	mayDecide: boolean
	decidedBy?: string
	decidedAt: string | null
	undoneAt: string | null
	createdAt: string
	finishedAt: string | null
}

/** A kind of change, and whether an AI may ask for it here. */
export type Change = { name: string; group: string; label: string; hint?: string; allowed: boolean }

const base = (ws: string) => `/api/v1/workspaces/${ws}/ai`

/** The requests that wait or run, and those that ended in the last day; quick while one runs. */
export const aiRequestsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['ai', ws, 'requests'],
		queryFn: () => api<{ requests: AIRequest[] }>(`${base(ws)}/requests`).then((r) => r.requests),
		refetchInterval: (q) => (q.state.data?.some((r) => r.state === 'running') ? 1500 : 15_000),
	})

/** Every request, newest first. */
export const aiHistoryQuery = (ws: string) =>
	queryOptions({
		queryKey: ['ai', ws, 'history'],
		queryFn: () => api<{ requests: AIRequest[] }>(`${base(ws)}/requests?history=1`).then((r) => r.requests),
	})

export const aiChangesQuery = (ws: string) =>
	queryOptions({
		queryKey: ['ai', ws, 'changes'],
		queryFn: () => api<{ changes: Change[]; canChange: boolean }>(`${base(ws)}/changes`),
	})

export const approveRequest = (ws: string, id: string, secrets: Record<string, string>, careful: boolean) =>
	api(`${base(ws)}/requests/${id}/approve`, { method: 'POST', body: { secrets, careful } })

export const declineRequest = (ws: string, id: string, reason: string) =>
	api(`${base(ws)}/requests/${id}/decline`, { method: 'POST', body: { reason } })

export const undoRequest = (ws: string, id: string) =>
	api(`${base(ws)}/requests/${id}/undo`, { method: 'POST', body: {} })

export const allowChange = (ws: string, change: string, allowed: boolean) =>
	api(`${base(ws)}/changes`, { method: 'PUT', body: { change, allowed } })

/** What an AI client may see and do. */
export type Access = { allProjects: boolean; projectIds: string[]; logs: boolean; mayAsk: boolean }

export const setAccess = (ws: string, token: string, a: Access) =>
	api(`/api/v1/workspaces/${ws}/tokens/${token}/access`, { method: 'PUT', body: a })

/** What a client asked for in the address it sent the person to (OAuth 2.1). */
export type ConnectAsk = {
	clientId: string
	redirectUri: string
	responseType: string
	challenge: string
	method: string
	state: string
	resource: string
}

/** Who asks to connect, where the browser goes back to, and in which workspaces AI clients are on. */
export const connectQuery = (search: string) =>
	queryOptions({
		queryKey: ['connect-ai', search],
		queryFn: () =>
			api<{ client: string; returnsTo: string; on: Record<string, boolean> }>(`/api/v1/connect-ai${search}`),
		retry: false,
	})

export const allowConnect = (ws: string, ask: ConnectAsk, a: Access) =>
	api<{ to: string }>(`/api/v1/workspaces/${ws}/connect-ai`, { method: 'POST', body: { ask, ...a } })
