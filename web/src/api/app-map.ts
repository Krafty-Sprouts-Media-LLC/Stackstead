// An app's map (v6): its parts in one environment with their state, port,
// addresses, memory and CPU now, and which part reaches which. Shapes follow
// internal/api/app_map_handlers.go.
import { keepPreviousData, queryOptions } from '@tanstack/react-query'
import { api } from './client'

/** One part of an app. `cpuPct` is null with no sample in the last five minutes. */
export interface MapPart {
	id: string
	name: string
	/** `outside`: a part off the server (`outside` is true), found from its reachers' variables. */
	kind: 'app' | 'database' | 'outside'
	/**
	 * What the part does: a web part, a worker, a job (scheduled), a database, a cache, a search
	 * engine, file storage, or a proxy in front of the app (partRole in app_map_handlers.go).
	 */
	role: 'web' | 'worker' | 'job' | 'database' | 'cache' | 'search' | 'files' | 'proxy'
	/** A database Stackstead runs: its engine (postgres, mariadb, mysql, redis, valkey). */
	engine?: string
	/** How many copies it runs. */
	replicas: number
	/** How many copies its memory and CPU add up in its newest sample: more while a deploy starts new ones. */
	copies?: number
	/** A scheduled job's newest run: when it started, and its exit code. */
	lastRun?: { at: string; exitCode: number | null; outcome?: 'succeeded' | 'failed' | 'timed out' }
	/** When a scheduled job runs next. */
	nextRun?: string
	/** The newest run skipped since lastRun: the one before was still going, or the app was moving. */
	lastSkip?: string
	status: string
	port: number
	public: boolean
	domains: string[]
	memBytes: number
	limitBytes: number
	/**
	 * The highest one copy of it reached in a minute of the last five, and that minute (#1795):
	 * a climb between two samples shows here. One copy, not the sum. Absent with no figures then.
	 */
	peakBytes?: number
	peakAt?: string
	/** When its newest sample was taken on the server (#1795); absent with none in the last 5 minutes. */
	sampledAt?: string
	cpuPct: number | null
	/**
	 * Its last ten minutes for its small graph, one point every 15 seconds, oldest first (#2155):
	 * null where nothing was measured, absent with no readings at all then.
	 */
	cpuLine?: (number | null)[]
	memLine?: (number | null)[]
	reaches: string[]
	/** How its new copies show they are ready; `stays-up` is no check: only running is known. */
	healthKind?: string
	/** The app's exception about this part, for the map's flag; absent when it runs the Stackstead way. */
	exception?: string
	/** A part off the server; `where` says what it is, for example "Cloudflare R2, off the server". */
	outside?: boolean
	where?: string
}

/** Roles that keep data: the map's data layer. */
export const DATA_ROLES: readonly MapPart['role'][] = ['database', 'cache', 'search', 'files']

/** GET /api/v1/workspaces/{ws}/projects/{id}/map. `environment` is null for an app with none. */
export interface AppMap {
	environment: { id: string; name: string; serverId: string; serverName: string } | null
	environments: { id: string; name: string }[]
	parts: MapPart[]
	/** The server's own time when it answered (#1795), to count a sample's age without the browser's clock. */
	now?: string
}

/** The map of one app, in the given environment or its default (production first). */
export const appMapQuery = (ws: string, id: string, env?: string) =>
	queryOptions({
		queryKey: ['projects', ws, id, 'map', env ?? ''],
		queryFn: () => api<AppMap>(`/api/v1/workspaces/${ws}/projects/${id}/map${env ? `?env=${env}` : ''}`),
		// Every 5 s while the page is visible (#1795): the helper samples every 15 s, but a
		// climb and a crash inside half a minute must not wait for a reload. A hidden tab
		// does not read (react-query pauses its interval then) and catches up when shown.
		refetchInterval: 5_000,
		refetchIntervalInBackground: false,
		// Switching environment keeps the last map on screen until the next one comes.
		placeholderData: keepPreviousData,
	})
