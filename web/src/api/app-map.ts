// An app's map (v6): its parts in one environment with their state, port,
// addresses, memory and CPU now, and which part reaches which. Shapes follow
// internal/api/app_map_handlers.go.
import { keepPreviousData, queryOptions } from '@tanstack/react-query'
import { api } from './client'

/** One part of an app. `cpuPct` is null with no sample in the last five minutes. */
export interface MapPart {
	id: string
	name: string
	kind: 'app' | 'database'
	/** What the part does: a web part, a worker, a job (scheduled) or a database. */
	role: 'web' | 'worker' | 'job' | 'database'
	/** How many copies it is set to run. */
	replicas: number
	status: string
	port: number
	public: boolean
	domains: string[]
	memBytes: number
	limitBytes: number
	cpuPct: number | null
	reaches: string[]
}

/** GET /api/v1/workspaces/{ws}/projects/{id}/map. `environment` is null for an app with none. */
export interface AppMap {
	environment: { id: string; name: string; serverId: string; serverName: string } | null
	environments: { id: string; name: string }[]
	parts: MapPart[]
}

/** The map of one app, in the given environment or its default (production first). */
export const appMapQuery = (ws: string, id: string, env?: string) =>
	queryOptions({
		queryKey: ['projects', ws, id, 'map', env ?? ''],
		queryFn: () => api<AppMap>(`/api/v1/workspaces/${ws}/projects/${id}/map${env ? `?env=${env}` : ''}`),
		refetchInterval: 15_000,
		// Switching environment keeps the last map on screen until the next one comes.
		placeholderData: keepPreviousData,
	})
