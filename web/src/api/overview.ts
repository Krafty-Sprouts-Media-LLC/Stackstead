// The workspace overview for Home (v6): traffic summed across every site the
// person sees, its last complete minute, and each part's memory by server and
// app. Shapes follow internal/api/overview_handlers.go.
import { keepPreviousData, queryOptions } from '@tanstack/react-query'
import { api } from './client'

type Values = (number | null)[]

/** One part on one server, with its newest memory and CPU sample (0 when none). */
export interface OverviewPart {
	serviceId: string
	name: string
	kind: 'app' | 'database'
	status: string
	memBytes: number
	limitBytes: number
	/** What its copies book of the server's memory (#1619); an older control server sends none. */
	bookedBytes?: number
	/** Its newest CPU sample, as a share of the whole server (#2040); an older control server sends none. */
	cpuPct?: number
	/** Running, without a day of its own samples yet: it counts its estimate in full (#2045). */
	learning?: boolean
}

/** GET /api/v1/workspaces/{ws}/overview. */
export interface Overview {
	range: '1h' | '24h' | '7d'
	stepSeconds: number
	times: string[]
	traffic: { requests: Values; r5xx: Values; p50Ms: Values }
	/** The same traffic a day (a week on the 7 day range) earlier, point for point; only with `compare`. */
	before?: { requests: Values; r5xx: Values; p50Ms: Values }
	lastMinute: { requests: number; failedPct: number; p50Ms: number | null }
	/** Each app's requests in the newest complete minute, by project id; an app with none reported is left out. */
	appRequests?: Record<string, number>
	/** The proxies' certificates for the addresses the person sees (Home's Certificates). Absent from an older server. */
	certificates?: { count: number; notValid: number; nextRenewAt: string | null }
	servers: { id: string; apps: { projectId: string; name: string; parts: OverviewPart[] }[] }[]
}

/** The overview over a range; asked again every 30 seconds. With `compare`, it also carries the same hours a day (or a week) earlier. */
export const overviewQuery = (ws: string, range: Overview['range'], compare?: 'day' | 'week') =>
	queryOptions({
		queryKey: ['overview', ws, range, compare ?? null],
		queryFn: () =>
			api<Overview>(
				`/api/v1/workspaces/${ws}/overview?range=${range}${compare ? `&compare=${compare}` : ''}`,
			),
		refetchInterval: 30_000,
		// Switching range keeps the last answer on screen until the new one comes.
		placeholderData: keepPreviousData,
	})
