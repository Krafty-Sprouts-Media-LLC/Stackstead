// The importer API (Phase 6): moves from Dokploy. Owners only. A move's page
// polls every 5 seconds while it copies or switches.
import { queryOptions } from '@tanstack/react-query'
import { api } from './client'

export type MoveState = 'connected' | 'planned' | 'copying' | 'done' | 'finished' | 'cancelled'
export type Grade = 'comes' | 'note' | 'step' | 'stays'
export type ItemState = 'planned' | 'copying' | 'copied' | 'switching' | 'switched' | 'stays' | 'failed'

export interface MoveSummary {
	id: string
	dokployUrl: string
	version: string
	projectName: string
	state: MoveState
	createdAt: string
	finishedAt: string | null
}

export interface MoveHost {
	/** Dokploy's server id; "main" for its main server. */
	serverId: string
	name: string
	address: string
	port: number
	fingerprint: string | null
	confirmedAt: string | null
	addLine?: string
	removeLine: string
}

export interface ImportCount {
	item: string
	what: string
	there: number
	here: number
	newestThere?: string
	newestHere?: string
}

export interface RecordState {
	host: string
	type: string
	value: string
	done: boolean
	seen: string[] | null
}

export interface MoveItem {
	id: string
	key: string
	kind: string
	name: string
	grade: Grade
	note: string
	state: ItemState
	becomes: string
	domains: string[] | null
	serviceId: string | null
	sizeBytes: number
	copySeconds: number
	copiedAt: string | null
	detail: string
	counts: ImportCount[] | null
	checkedAt: string | null
	dns: RecordState[] | null
	logs: string[] | null
}

export interface Move {
	id: string
	dokployUrl: string
	version: string
	state: MoveState
	projectName: string | null
	projectId: string | null
	/** The app (made by Add an app) this move fills, if it fills one. */
	intoProjectId?: string | null
	targetServerId: string | null
	targetAddress: string
	createdAt: string
	hosts: MoveHost[]
	items: MoveItem[]
	/** Why the last copy could not start (#2299). */
	error?: string
}

export interface DokployProject {
	id: string
	name: string
	servers: { id: string; name: string; address: string }[]
}

const base = (ws: string) => `/api/v1/workspaces/${ws}/imports`

/** An item whose data is still to come across. A schedule has none: it waits for its app's switch. */
export const toCopy = (i: MoveItem) =>
	!!i.serviceId && (i.state === 'copying' || (i.state === 'planned' && i.becomes !== 'scheduled'))

/** A move is busy while anything copies or switches, and before its first copy begins. */
export const busy = (m?: Move) =>
	!!m &&
	m.items.some(
		(i) => i.state === 'switching' || i.state === 'copying' || (m.state === 'copying' && toCopy(i)),
	)

export const movesQuery = (ws: string) =>
	queryOptions({
		queryKey: ['imports', ws],
		queryFn: () => api<{ moves: MoveSummary[] }>(base(ws)).then((r) => r.moves),
	})

export const moveQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['imports', ws, id],
		queryFn: () => api<Move>(`${base(ws)}/${id}`),
		refetchInterval: (q) => (busy(q.state.data) ? 5000 : false),
	})

export const connect = (ws: string, url: string, apiKey: string) =>
	api<{ id: string; version: string; projects: DokployProject[] }>(base(ws), {
		method: 'POST',
		body: { url, apiKey },
	})

export const choose = (
	ws: string,
	id: string,
	dokployProjectId: string,
	targetServerId: string,
	projectName: string,
	intoProjectId?: string,
) =>
	api<{ hosts: MoveHost[] }>(`${base(ws)}/${id}/choose`, {
		method: 'POST',
		// Into an app, the server is the app's own: none is sent.
		body: intoProjectId
			? { dokployProjectId, projectName, intoProjectId }
			: { dokployProjectId, targetServerId, projectName },
	})

/** A part of the app a move fills (internal/importer AppPart). */
export type AppPart = { serviceId: string; name: string; kind: 'app' | 'database'; engine: string }

/** A Dokploy item and the part it fills; serviceId null: it stays behind. */
export type Pairing = {
	itemKey: string
	itemName: string
	itemKind: string
	serviceId: string | null
	part: string
	/** A schedule's Dokploy app or stack (its item key); absent for one on the Dokploy server itself (#440). */
	of?: string
}

/** One step of a move: plan, build, copy, switch, finish or cancel. */
export const step = (ws: string, id: string, name: string, body?: unknown) =>
	api<Record<string, unknown>>(`${base(ws)}/${id}/${name}`, { method: 'POST', body: body ?? {} })

export const readHostKey = (ws: string, id: string, serverId: string) =>
	api<{ fingerprint: string }>(`${base(ws)}/${id}/hosts/${serverId}/read`, { method: 'POST', body: {} })

export const confirmHost = (ws: string, id: string, serverId: string, fingerprint: string) =>
	api(`${base(ws)}/${id}/hosts/${serverId}/confirm`, { method: 'POST', body: { fingerprint } })

export const startOnDokploy = (ws: string, id: string, itemId: string) =>
	api(`${base(ws)}/${id}/items/${itemId}/start-on-dokploy`, { method: 'POST', body: {} })

export const reportURL = (ws: string, id: string) => `${base(ws)}/${id}/report`

/**
 * How long a switch is expected to take, from the first copies: their time
 * plus 30 seconds a service, in whole minutes (importer.Estimate).
 */
export function estimateMinutes(items: MoveItem[]): number {
	const secs = items.reduce((n, i) => n + i.copySeconds + 30, 0)
	return Math.max(1, Math.ceil(secs / 60))
}
