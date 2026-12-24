// The uptime API (Phase 5): every public address's check with its 90 days,
// a check's results and incidents, and check-ins for jobs inside apps.
import { queryOptions } from '@tanstack/react-query'
import { api } from './client'

export type CheckState = 'up' | 'down' | 'failing' | 'unknown' | 'stopped'

export interface UptimeDay {
	day: string
	upShare: number | null
	slowestMs: number | null
}

export interface UptimeCheck {
	id: string
	address: string
	path: string
	word: string
	serviceId: string
	serviceName: string
	certExpiresAt: string | null
	/** The server's web proxy has no certificate that works for it; absent from older servers. */
	certMissing?: boolean
	state: CheckState
	lastAt: string | null
	lastStatus: number | null
	lastMs: number | null
	lastError: string | null
	days: UptimeDay[]
}

export interface CheckResult {
	at: string
	up: boolean | null
	status: number | null
	ms: number | null
	error: string
}

export interface Incident {
	startedAt: string
	endedAt: string | null
	cause: string
}

export interface CheckDetail {
	id: string
	address: string
	path: string
	word: string
	serviceId: string
	serviceName: string
	certExpiresAt: string | null
	/** The server's web proxy has no certificate that works for it; absent from older servers. */
	certMissing?: boolean
	results: CheckResult[]
	incidents: Incident[]
}

export type CheckinState = 'ok' | 'missed' | 'failed' | 'waiting'

export interface Checkin {
	id: string
	serviceId: string | null
	name: string
	everyMinutes: number
	dailyAt: string
	/** A 5-field cron in timeZone, such as 0 6 1 * * (#737); "" for the other rhythms. */
	schedule?: string
	timeZone: string
	graceMinutes: number
	graceUsedMinutes: number
	lastOkAt: string | null
	lastFailAt: string | null
	state: CheckinState
	/** For admins only: the address the job calls. */
	url?: string
}

export interface CheckinInput {
	name: string
	everyMinutes?: number
	dailyAt?: string
	schedule?: string
	timeZone?: string
	graceMinutes?: number
}

const base = (ws: string) => `/api/v1/workspaces/${ws}`

export const uptimeQuery = (ws: string) =>
	queryOptions({
		queryKey: ['uptime', ws],
		queryFn: () => api<{ checks: UptimeCheck[] }>(`${base(ws)}/uptime`).then((r) => r.checks),
		refetchInterval: 60_000,
	})

export const checkQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['uptime', ws, id],
		queryFn: () => api<CheckDetail>(`${base(ws)}/uptime/${id}`),
		refetchInterval: 60_000,
	})

export const checkinsQuery = (ws: string) =>
	queryOptions({
		queryKey: ['checkins', ws],
		queryFn: () => api<{ checkins: Checkin[] }>(`${base(ws)}/checkins`).then((r) => r.checkins),
	})

export const setCheck = (ws: string, id: string, path: string, word: string) =>
	api(`${base(ws)}/uptime/${id}`, { method: 'PUT', body: { path, word } })

export const saveCheckin = (ws: string, input: CheckinInput) =>
	api<{ id: string; url: string }>(`${base(ws)}/checkins`, { method: 'POST', body: input })

export const renewCheckin = (ws: string, id: string) =>
	api<{ id: string; url: string }>(`${base(ws)}/checkins/${id}/renew`, { method: 'POST' })

export const deleteCheckin = (ws: string, id: string) =>
	api(`${base(ws)}/checkins/${id}`, { method: 'DELETE' })

/** A check-in's rhythm in words: "Every 15 minutes", "Every day at 02:00 (Europe/London)". */
export function rhythm(c: Pick<Checkin, 'everyMinutes' | 'dailyAt' | 'timeZone' | 'schedule'>): string {
	if (c.schedule)
		return `On the schedule ${c.schedule}${c.timeZone && c.timeZone !== 'UTC' ? ` (${c.timeZone})` : ' UTC'}`
	if (c.everyMinutes) {
		if (c.everyMinutes % 1440 === 0)
			return c.everyMinutes === 1440 ? 'Every day' : `Every ${c.everyMinutes / 1440} days`
		if (c.everyMinutes % 60 === 0)
			return c.everyMinutes === 60 ? 'Every hour' : `Every ${c.everyMinutes / 60} hours`
		return c.everyMinutes === 1 ? 'Every minute' : `Every ${c.everyMinutes} minutes`
	}
	return `Every day at ${c.dailyAt}${c.timeZone && c.timeZone !== 'UTC' ? ` (${c.timeZone})` : ' UTC'}`
}
