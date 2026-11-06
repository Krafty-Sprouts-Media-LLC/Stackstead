// Server data for one workspace, shared by Home, the list and the server page.
import { queryOptions } from '@tanstack/react-query'
import { api } from '@/api/client'
import type { MetricsRange, Server, ServerMetrics } from '@/api/types'

/** GET /workspaces/{ws}/servers, refreshed often so status stays live. */
export const serversQuery = (ws: string) =>
	queryOptions({
		queryKey: ['servers', ws],
		queryFn: () => api<{ servers: Server[] }>(`/api/v1/workspaces/${ws}/servers`).then((r) => r.servers),
		refetchInterval: 15_000,
	})

/** GET /workspaces/{ws}/servers/{id}. */
export const serverQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['servers', ws, id],
		queryFn: () => api<Server>(`/api/v1/workspaces/${ws}/servers/${id}`),
		refetchInterval: 15_000,
	})

/** GET /workspaces/{ws}/servers/{id}/metrics?range=. */
export const metricsQuery = (ws: string, id: string, range: MetricsRange) =>
	queryOptions({
		queryKey: ['servers', ws, id, 'metrics', range],
		queryFn: () => api<ServerMetrics>(`/api/v1/workspaces/${ws}/servers/${id}/metrics?range=${range}`),
		refetchInterval: 60_000,
	})
