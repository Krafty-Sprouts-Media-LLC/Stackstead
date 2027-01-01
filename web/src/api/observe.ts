// A service's charts and its kept output (Phase 5): the metrics of one
// service, searching its logs, the lines around one, and errors per minute.
// Phase 8 rest: search every part of an app, with buckets and counts.
import { queryOptions } from '@tanstack/react-query'
import { api } from './client'
import type { MetricsRange } from './types'

type Values = (number | null)[]

/**
 * GET .../services/{id}/metrics. Request series are there only for a service with a site.
 * With `compare`, each series also has `before`: the same measure a day (or a week) earlier,
 * on the same points.
 */
export interface ServiceMetrics {
	range: MetricsRange
	stepSeconds: number
	times: string[]
	cpu: { avg: Values; peak: Values; before?: Values }
	mem: { avg: Values; peak: Values; before?: Values }
	memLimitBytes: number
	requests?: { sum: Values; before?: Values }
	r4xx?: { sum: Values; before?: Values }
	r5xx?: { sum: Values; before?: Values }
	p50Ms?: { avg: Values; before?: Values }
	p95Ms?: { avg: Values; peak: Values; before?: Values }
	deaths: { at: string; exitCode: number | null }[]
	/**
	 * A database's own numbers, read from the database (PostgreSQL, Redis, Valkey, MariaDB or MySQL) about once a minute; null while
	 * nothing was read lately (it is starting, or its helper is older). Absent for an app.
	 */
	engine?: DatabaseEngine | null
}

/**
 * A database's latest numbers from its engine. PostgreSQL: connections, max_connections,
 * queries_per_s, size_bytes, cache_hit_pct. Redis: keys, mem_used, mem_max, hit_pct, evicted.
 * A name that was not read is missing, never zero.
 */
export interface DatabaseEngine {
	latest: Partial<Record<string, number>>
	at: string
	growthWeekBytes: number | null
	evictedDay: number | null
}

/** One statement's part of a database's time over the last 24 hours. */
export interface Statement {
	query: string
	sharePct: number
	msPerCall: number
	calls: number
	wholeTable: boolean
}

/** GET .../services/{id}/statements: whether PostgreSQL tracks statements, and the top three. */
export interface Statements {
	on: boolean
	statements: Statement[]
}

export interface KeptLine {
	at: string
	stream: string
	text: string
	container: string
	level?: 'error' | 'warn'
	cursor?: string
	/** Set on multi-part search results so the line names its part. */
	serviceId?: string
}

export interface LogBucket {
	at: string
	matches: number
	errors: number
}

export interface LogCountByPart {
	serviceId: string
	errors: number
	warnings: number
	matches: number
}

export interface MissingServer {
	serverId: string
	name: string
}

export interface LogPage {
	lines: KeptLine[]
	next?: string
	partial?: boolean
	readUntil?: string
	buckets?: LogBucket[]
	counts?: LogCountByPart[]
}

/** GET .../projects/{id}/logs: every part, with buckets and counts. */
export interface ProjectLogPage {
	lines: KeptLine[]
	buckets: LogBucket[]
	counts: LogCountByPart[]
	missing: MissingServer[]
	next?: string
	/** The search stopped at its time limit: nothing before readUntil was searched (#2284). */
	partial?: boolean
	readUntil?: string
}

export interface LogCounts {
	range: MetricsRange
	stepSeconds: number
	times: string[]
	errors: number[]
	warns: number[]
}

export interface LogSearch {
	from: string
	to: string
	q?: string
	level?: '' | 'error' | 'warn'
	cursor?: string
	env?: string
	/** At most this many lines (the control server reads at most 500 a page). */
	limit?: number
}

const svc = (ws: string, id: string) => `/api/v1/workspaces/${ws}/services/${id}`
const project = (ws: string, id: string) => `/api/v1/workspaces/${ws}/projects/${id}`

/** What "against yesterday" compares with: a day earlier, or on a week chart the week before. */
export type MetricsCompare = 'day' | 'week'

export const serviceMetricsQuery = (ws: string, id: string, range: MetricsRange, compare?: MetricsCompare) =>
	queryOptions({
		queryKey: ['services', ws, id, 'metrics', range, compare ?? null],
		queryFn: () =>
			api<ServiceMetrics>(`${svc(ws, id)}/metrics?range=${range}${compare ? `&compare=${compare}` : ''}`),
		refetchInterval: 60_000,
	})

export const statementsQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'statements'],
		queryFn: () => api<Statements>(`${svc(ws, id)}/statements`),
		refetchInterval: 5 * 60_000,
	})

/** Turns on where a database's time goes: one restart (database.statements.on). */
export const turnOnStatements = (ws: string, id: string) =>
	api<{ deploymentId: string }>(`/api/v1/workspaces/${ws}/databases/${id}/statements`, { method: 'POST' })

export const logCountsQuery = (ws: string, id: string, range: MetricsRange) =>
	queryOptions({
		queryKey: ['services', ws, id, 'log-counts', range],
		queryFn: () => api<LogCounts>(`${svc(ws, id)}/logs/counts?range=${range}`),
	})

/** Searches the output a service's server keeps. */
export function searchLogs(ws: string, id: string, s: LogSearch): Promise<LogPage> {
	const p = new URLSearchParams({ from: s.from, to: s.to })
	if (s.q) p.set('q', s.q)
	if (s.level) p.set('level', s.level)
	if (s.cursor) p.set('cursor', s.cursor)
	return api<LogPage>(`${svc(ws, id)}/logs?${p}`).then((r) => ({ ...r, lines: r.lines ?? [] }))
}

/** Searches every part of an app on one environment. */
export function searchProjectLogs(ws: string, projectId: string, s: LogSearch): Promise<ProjectLogPage> {
	const p = new URLSearchParams({ from: s.from, to: s.to })
	if (s.env) p.set('env', s.env)
	if (s.q) p.set('q', s.q)
	if (s.level) p.set('level', s.level)
	if (s.cursor) p.set('cursor', s.cursor)
	// A list with nothing in it can arrive as null (Go's empty slice); the page reads each as a list.
	return api<Partial<Record<keyof ProjectLogPage, unknown>>>(`${project(ws, projectId)}/logs?${p}`).then(
		(r) => ({
			lines: (r.lines as KeptLine[] | null) ?? [],
			buckets: (r.buckets as LogBucket[] | null) ?? [],
			counts: (r.counts as LogCountByPart[] | null) ?? [],
			missing: (r.missing as MissingServer[] | null) ?? [],
			...(r.next ? { next: r.next as string } : {}),
			...(r.partial ? { partial: true, readUntil: r.readUntil as string } : {}),
		}),
	)
}

/** One app and part with matches from Find anything's workspace log search. */
export interface WorkspaceLogHit {
	appId: string
	appSlug: string
	app: string
	partName: string
	part: string
	matches: number
	newestAt: string
}

/** GET .../workspaces/{ws}/logs?q= — every app, last 24 hours. */
export function searchWorkspaceLogs(
	ws: string,
	q: string,
	signal?: AbortSignal,
): Promise<{ hits: WorkspaceLogHit[]; missing: MissingServer[] }> {
	return api(`/api/v1/workspaces/${ws}/logs?q=${encodeURIComponent(q)}`, { signal })
}

/** The lines kept just before and after one line. */
export const logsAround = (ws: string, id: string, cursor: string) =>
	api<LogPage>(`${svc(ws, id)}/logs/around?cursor=${encodeURIComponent(cursor)}`)

/**
 * A copy of a part that stopped or was replaced, with the last lines it wrote,
 * kept 7 days so a crash can be read after the copy is gone (#960).
 */
export interface StoppedCopy {
	serviceId: string
	part: string
	/** The copy's name on its server; the same text a kept line carries as `container`. */
	container: string
	/** Which copy of the part it was, from 1. */
	copy?: number
	stoppedAt: string
	/** How it ended; null when Stackstead stopped it to replace it. */
	exitCode: number | null
	replaced: boolean
	/** Its highest memory on its last run and its limit, in bytes, when they were kept (#1795). */
	peakBytes?: number
	limitBytes?: number
	lines: KeptLine[]
}

/**
 * A copy that stopped on its own (#1785), from what its server reported when it died: a
 * copy Docker restarts in place leaves no stopped copy, and one killed for memory
 * usually writes nothing, so this is the only sign of it.
 */
export interface CopyDeath {
	serviceId: string
	part: string
	container: string
	copy?: number
	at: string
	/** How it ended; null when the server did not see it. */
	exitCode: number | null
	/** Killed for using all of its memory. */
	oomKilled: boolean
	/** Its highest memory on its last run and its limit, in bytes, when they were kept (#1795). */
	peakBytes?: number
	limitBytes?: number
}

/**
 * What to show of the stopped answer while the next is read: the last answer, but only for the
 * same app and environment (#1786), never another's stops (#1861). Matches the query key above.
 */
export const stoppedPlaceholder =
	(projectId: string, env: string) =>
	<T>(prev: T | undefined, prevQuery: { queryKey: readonly unknown[] } | undefined): T | undefined =>
		prevQuery?.queryKey[2] === projectId && prevQuery?.queryKey[4] === env ? prev : undefined

/** GET .../projects/{id}/logs/stopped: the stopped copies of one environment, newest first. */
export const stoppedCopiesQuery = (
	ws: string,
	projectId: string,
	env: string,
	/** The deaths are asked for by this time (#1786); no `to` follows Live on. */
	range?: { from?: string; to?: string },
) =>
	queryOptions({
		queryKey: ['projects', ws, projectId, 'stopped-copies', env, range?.from ?? '', range?.to ?? ''],
		queryFn: () =>
			api<{ copies: StoppedCopy[] | null; deaths?: CopyDeath[] | null }>(
				`${project(ws, projectId)}/logs/stopped?env=${encodeURIComponent(env)}${range?.from ? `&from=${encodeURIComponent(range.from)}` : ''}${range?.to ? `&to=${encodeURIComponent(range.to)}` : ''}`,
			).then((r) => ({ copies: r.copies ?? [], deaths: r.deaths ?? [] })),
		staleTime: 30_000,
	})

/**
 * Where Stackstead's own log is read (#880): the control server's (instance
 * admins) or one server's helper (the workspace's admins).
 */
export type OwnLogOf = { kind: 'control' } | { kind: 'helper'; ws: string; server: string }

const ownLogBase = (of: OwnLogOf) =>
	of.kind === 'control'
		? '/api/v1/admin/control/logs'
		: `/api/v1/workspaces/${of.ws}/servers/${of.server}/logs`

/** Searches Stackstead's own kept log, masked; the first page carries the chart's counts. */
export function searchOwnLog(of: OwnLogOf, s: LogSearch): Promise<LogPage> {
	const p = new URLSearchParams({ from: s.from, to: s.to })
	if (s.q) p.set('q', s.q)
	if (s.level) p.set('level', s.level)
	if (s.cursor) p.set('cursor', s.cursor)
	if (s.limit) p.set('limit', String(s.limit))
	return api<LogPage>(`${ownLogBase(of)}?${p}`).then((r) => ({
		...r,
		lines: r.lines ?? [],
		buckets: r.buckets ?? [],
	}))
}

/**
 * Tells the control server that lines of Stackstead's own log were saved from
 * the page, so Activity says who downloaded them and when (#880). The file is
 * made in the browser; the download goes ahead even if this is not recorded.
 */
export const ownLogDownloaded = (of: OwnLogOf, format: 'log' | 'csv', lines: number) =>
	api(`${ownLogBase(of)}/downloaded`, { method: 'POST', body: { format, lines } })

/** The lines just before and after one line of Stackstead's own log. */
export const ownLogAround = (of: OwnLogOf, cursor: string) =>
	api<LogPage>(`${ownLogBase(of)}/around?cursor=${encodeURIComponent(cursor)}`)
