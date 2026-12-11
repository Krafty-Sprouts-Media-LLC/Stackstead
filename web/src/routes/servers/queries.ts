// Server data for one workspace, shared by Home, the list and the server page.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'
import type { MetricsRange, Server, ServerMetrics } from '@/api/types'
import { localUtcClocks } from '@/lib/format'

/** A server with the times in its sentence in the viewer's own time (#1806). */
const inMyTime = (s: Server): Server => ({
	...s,
	statusSentence: localUtcClocks(s.statusSentence ?? '', s.lastSeenAt),
})

/** GET /workspaces/{ws}/servers, refreshed often so status stays live. */
export const serversQuery = (ws: string) =>
	queryOptions({
		queryKey: ['servers', ws],
		queryFn: () =>
			api<{ servers: Server[] }>(`/api/v1/workspaces/${ws}/servers`).then((r) => r.servers.map(inMyTime)),
		refetchInterval: 15_000,
	})

/** GET /workspaces/{ws}/servers/{id}. */
export const serverQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['servers', ws, id],
		queryFn: () => api<Server>(`/api/v1/workspaces/${ws}/servers/${id}`).then(inMyTime),
		refetchInterval: 15_000,
	})

/** GET /workspaces/{ws}/servers/{id}/metrics?range=. */
export const metricsQuery = (ws: string, id: string, range: MetricsRange) =>
	queryOptions({
		queryKey: ['servers', ws, id, 'metrics', range],
		queryFn: () => api<ServerMetrics>(`/api/v1/workspaces/${ws}/servers/${id}/metrics?range=${range}`),
		refetchInterval: 60_000,
	})

/** What fills a server's disk, by group, in bytes (#845). The list Clear would remove comes to admins and owners only. */
export type ServerDisk = {
	at: string
	appsData: number
	kept: number
	logs: number
	unused: number
	other: number
	otherName?: string
	/** Of other: images with neither a name nor a digest, never cleared (#845). */
	nameless?: number
	buildCache: number
	backups: number
	partial?: string
	canClear: boolean
	clearable?: { id: string; name: string; bytes: number }[]
}

/** GET /workspaces/{ws}/servers/{id}/disk. The helper measures at most once a minute. */
export const diskQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['servers', ws, id, 'disk'],
		queryFn: () => api<ServerDisk>(`/api/v1/workspaces/${ws}/servers/${id}/disk`),
		staleTime: 60_000,
		refetchInterval: 5 * 60_000,
		retry: false,
	})
