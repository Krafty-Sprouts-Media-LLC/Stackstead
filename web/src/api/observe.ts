// A service's charts and its kept output (Phase 5): the metrics of one
// service, searching its logs, the lines around one, and errors per minute.
import { queryOptions } from '@tanstack/react-query'
import { api } from './client'
import type { MetricsRange } from './types'

type Values = (number | null)[]

/** GET .../services/{id}/metrics. Request series are there only for a service with a site. */
export interface ServiceMetrics {
	range: MetricsRange
	stepSeconds: number
	times: string[]
	cpu: { avg: Values; peak: Values }
	mem: { avg: Values; peak: Values }
	memLimitBytes: number
	requests?: { sum: Values }
	r4xx?: { sum: Values }
	r5xx?: { sum: Values }
	p50Ms?: { avg: Values }
	p95Ms?: { avg: Values; peak: Values }
	deaths: { at: string; exitCode: number | null }[]
}

export interface KeptLine {
	at: string
	stream: string
	text: string
	container: string
	level?: 'error' | 'warn'
	cursor?: string
}

export interface LogPage {
	lines: KeptLine[]
	next?: string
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
}

const svc = (ws: string, id: string) => `/api/v1/workspaces/${ws}/services/${id}`

export const serviceMetricsQuery = (ws: string, id: string, range: MetricsRange) =>
	queryOptions({
		queryKey: ['services', ws, id, 'metrics', range],
		queryFn: () => api<ServiceMetrics>(`${svc(ws, id)}/metrics?range=${range}`),
		refetchInterval: 60_000,
	})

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
	return api<LogPage>(`${svc(ws, id)}/logs?${p}`)
}

/** The lines kept just before and after one line. */
export const logsAround = (ws: string, id: string, cursor: string) =>
	api<LogPage>(`${svc(ws, id)}/logs/around?cursor=${encodeURIComponent(cursor)}`)
