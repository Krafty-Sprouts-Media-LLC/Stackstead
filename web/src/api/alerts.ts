// The alerts API (Phase 5): open and ended alerts, the bell's count, snooze
// and turning a rule off for one service or server.
import { queryOptions } from '@tanstack/react-query'
import { api } from './client'

export type Severity = 'outage' | 'action' | 'advisory'

export interface Alert {
	id: string
	kind: string
	subjectKind: 'service' | 'server' | 'check' | 'checkin' | 'backup-storage' | 'installation'
	subjectId: string
	serviceId: string | null
	/** The app it is about, and its copy; null for a server's or a storage's. */
	projectId?: string | null
	environmentId?: string | null
	/** How often this trouble of this subject came in the 30 days up to it, this one counted (#2530). */
	times?: number
	name: string
	severity: Severity
	/** How loud it went out, from its route (data at risk wakes, a quiet app waits); falls back to the severity's. */
	level?: 'wake' | 'today' | 'keep'
	state: 'open' | 'resolved'
	openedAt: string
	resolvedAt: string | null
	snoozedUntil: string | null
	snoozedTillResolved: boolean
	title: string
	what: string
	matters: string
	todo: string
	detail: string
	/** A dashboard path ("/<workspace>/..."). */
	link: string
	/** Why it happened, as far as Stackstead can tell; absent for kinds that take none. */
	cause?: AlertCause | null
	/** An open Disk filling alert: days until the disk is full at its pace, worked out when the list is read (#1798). */
	fullInDays?: number
	/** The one-click cure an open alert offers (#850), worked out when the list is read. */
	fix?: AlertFix | null
	/** The server a grouped backup alert is about (#1951). */
	serverId?: string
	/** The parts an open grouped backup alert is about, worked out when the list is read (#1951). */
	members?: AlertMember[]
}

/** A part in a grouped backup alert: one server, one reason, many parts (#1951). */
export interface AlertMember {
	serviceId: string
	name: string
	appId: string
	app: string
}

/** An open alert's fix: a part's memory, or a server's build memory. */
export interface AlertFix {
	kind: 'memory' | 'build-memory'
	serviceId: string
	service: string
	serverId: string
	server: string
	/** The part's memory limit, or the server's build memory, now (MB). */
	currentMb: number
	/** Memory: the current size, then the ones above it that fit. */
	sizes?: { mb: number; current?: boolean; suggested?: boolean }[]
	/** Build memory: what the fix sets (MB). */
	toMb?: number
	/** True when the part is a managed database (resized via PUT /databases/{id}/size). */
	database?: boolean
}

/** An alert's cause (redesign/v3/alert-cause.html). */
export interface AlertCause {
	strength: 'known' | 'likely' | 'none'
	text: string
	/** A few words, for the list. */
	short: string
	facts: { at?: string; text: string }[]
	action?: { label: string; link: string }
	/** The open alert that explains this one. */
	causedBy?: string
	/** Not sent on its own while the alert that explains it is open. */
	held: boolean
}

export interface AlertCount {
	open: number
	outage: number
	/** Site down, Not reporting, Stopped and Crashing wait: sites, apps and servers are unknown. */
	paused?: boolean
	/** Because the control server cannot reach the internet. */
	cutOff?: boolean
}

/** What a paused state means, in one sentence. */
export function pausedSentence(c: AlertCount): string {
	return c.cutOff
		? 'Checks are paused: Stackstead’s control server cannot reach the internet, so sites, apps and servers are unknown until it can. Nothing is called down meanwhile.'
		: 'Checks are paused: most of this workspace’s servers stopped reporting at the same moment, which usually means a network problem between them and the control server. They are unknown for up to 10 minutes.'
}

/** How often the bell asks again. */
export const BELL_EVERY = 30_000

const base = (ws: string) => `/api/v1/workspaces/${ws}/alerts`

export const alertsQuery = (ws: string, state: 'open' | 'resolved' = 'open') =>
	queryOptions({
		queryKey: ['alerts', ws, state],
		queryFn: () => api<{ alerts: Alert[] }>(`${base(ws)}?state=${state}`).then((r) => r.alerts),
		refetchInterval: state === 'open' ? BELL_EVERY : false,
	})

/** One app's alerts, of the copy env: open now, or ended in the last 90 days (#2530). */
export const appAlertsQuery = (ws: string, project: string, env: string, state: 'open' | 'resolved') =>
	queryOptions({
		queryKey: ['alerts', ws, 'app', project, env, state],
		queryFn: () =>
			api<{ alerts: Alert[] }>(
				`${base(ws)}?state=${state}&project=${project}${env && `&env=${env}`}&limit=500`,
			).then((r) => r.alerts),
		refetchInterval: BELL_EVERY,
	})

/** One moment of an alert's story: when it began, who was told, how it ended. */
export interface AlertStep {
	at: string
	step: 'began' | 'told' | 'ended'
	text: string
}

/** One alert, open or ended, with its story. */
export const alertQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['alerts', ws, 'one', id],
		queryFn: () => api<{ alert: Alert; story: AlertStep[] }>(`${base(ws)}/${id}`),
	})

export const alertCountQuery = (ws: string) =>
	queryOptions({
		queryKey: ['alerts', ws, 'count'],
		queryFn: () => api<AlertCount>(`${base(ws)}/count`),
		refetchInterval: BELL_EVERY,
	})

export type SnoozeFor = '1h' | '1d' | 'resolved'

export const snoozeAlert = (ws: string, id: string, until: SnoozeFor) =>
	api(`${base(ws)}/${id}/snooze`, { method: 'POST', body: { until } })

export const muteRule = (ws: string, kind: string, subjectId: string) =>
	api(`${base(ws)}/mute`, { method: 'POST', body: { kind, subjectId } })

/** A rule turned off for one app, server or address (#2325). */
export interface Mute {
	kind: string
	subjectId: string
	name: string
	projectId?: string
	environmentId?: string
}

/** The rules turned off, each for one thing. */
export const mutesQuery = (ws: string) =>
	queryOptions({
		queryKey: ['alerts', ws, 'mutes'],
		queryFn: () => api<{ mutes: Mute[] }>(`${base(ws)}/mutes`).then((r) => r.mutes),
	})

export const unmuteRule = (ws: string, kind: string, subjectId: string) =>
	api(`${base(ws)}/mute`, { method: 'DELETE', body: { kind, subjectId } })

/** The words for each severity, as the alerts page groups them. */
export const SEVERITY: Record<Severity, { label: string; note: string; tone: 'err' | 'warn' | 'idle' }> = {
	outage: { label: 'Outage', note: 'visitors are affected now', tone: 'err' },
	action: { label: 'Action needed', note: 'it will become a problem', tone: 'warn' },
	advisory: { label: 'Advisory', note: 'worth knowing', tone: 'idle' },
}

/** What the usual is, under the rules that use it (Phase 8). */
export const USUAL_NOTE =
	'“Usual” is learned from the app’s last 4 weeks, hour by hour of the week, in your time zone. Until it has two weeks of an hour, these use fixed numbers (3 seconds, 5% failing).'

/** The rule that raised each kind of alert, in plain words. */
export const RULES: Record<string, string> = {
	'site-down':
		'Site down. An address fails two checks in a row, 30 seconds apart. It ends at the first good check.',
	errors:
		'Many more requests fail than usual. 3 times its usual for this hour and at least 2%, for 5 minutes, with at least 20 requests. Over 5% is an outage, whatever the usual. It ends under 1.5 times its usual, or under 2%.',
	slow: 'An app answers much slower than usual. 3 times its usual for this hour and at least half a second, for 10 minutes, with at least 20 requests. It ends under 1.5 times its usual.',
	'visitors-stopped':
		'Visitors stop coming. Under a third of its usual for this hour, for 15 minutes, when that hour usually has 60 requests or more. It waits while another alert already explains it, and ends at half its usual.',
	crashing: 'Crashing. Copies of an app stop 3 times in 15 minutes. It ends after 15 minutes without one.',
	stopped:
		'Stopped. An app that should run has no running copy for 3 minutes, outside a deploy. It ends when it runs.',
	'server-silent': 'Not reporting. A server sends nothing for 5 minutes. It ends when it reports again.',
	'docker-down':
		"Docker not answering. A server's Docker says it is not running for 2 minutes, while Stackstead's helper is heard. It ends when Docker answers again.",
	'disk-filling':
		'A disk will be full soon. Within 14 days at its pace over the last 7 days, once the server has 4 full days of history. The biggest daily jumps (a build, a new app) and the build cache, which Stackstead gives back, are left out of the pace. At once within 3 days. It ends when that is more than 21 days away and the disk is under 90%.',
	'disk-outside':
		'Writing outside its volumes. A part has written 5 GB or more in its container, outside its volumes, by the daily measure of its server’s disk. It fills the disk, and the next deploy throws it away. It ends under 4 GB, or when a deploy replaces the container.',
	'disk-full': 'Disk nearly full. A disk is over 95% full. It ends under 90%.',
	'deploy-failed': 'Deploy failed. A deploy does not finish. It ends when the next one succeeds.',
	'run-failed':
		'Scheduled run failed. A scheduled run ends with an error. It ends when the next run succeeds.',
	'run-missed': 'Scheduled run missed. A scheduled run has not happened 10 minutes after it was due.',
	'checkin-missed':
		'Check-in missed or failed. A job did not check in within its rhythm and grace, or reported a failure.',
	'assistant-cap':
		'Assistant paused. This month’s AI spending reaches the monthly cap. It ends when the cap is raised or the month turns, checked when someone asks, when the cap is saved and every hour.',
	'ai-request':
		'An AI is waiting for you. An AI asked to change something and nobody has answered. It ends when someone approves or declines, or the request runs out.',
	'cert-expiring': 'Certificate ending. An address’s certificate ends in under 14 days.',
	'backup-failing': 'Backup failing. A backup of an app fails. It ends when one succeeds.',
	'backup-group':
		'Backups failing on a server. Many parts of one server fail or are skipped for one reason: one alert for the server, naming the apps. It ends when they back up again.',
	'backup-late': 'Backups late. Nothing was backed up in time. It ends when a backup succeeds.',
	'backup-key-waiting':
		'Waiting for the backup key. A server has not been given the backup key for 10 minutes, so nothing on it is backed up. It ends when it is given the key.',
	'storage-full': 'Storage nearly full. A backup storage holds 95% of its limit. It ends under 90%.',
	limit:
		'Over your limit. A measure you chose (requests, response time, errors, CPU or memory) stays past your limit for the minutes you chose. It ends after 5 minutes back under.',
	'wrong-port':
		'Wrong port. An app part listens, but on none of the port visitors are sent to, for a minute after its deploy. It ends when it listens there.',
	'database-signin':
		'Cannot sign in to its database. An app cannot sign in to its database as its own user from its private network, checked every hour and 5 minutes after a failure. It ends when it signs in.',
	unreachable:
		'A server does not answer from outside: ports 80 and 443 fail from the control server twice, 30 seconds apart, checked every 5 minutes. It ends when both answer.',
	'sites-down':
		'Every site on a server down. Every address checked on one server, at least 2, fails at the same time, each failure having begun in the last 15 minutes. Each site’s own alert waits under it. It ends when one of them has answered for 5 minutes; sites still down then alert on their own.',
	'part-errors':
		'Running, but writing errors. An app part with no health check writes errors in at least 10 of the last 15 minutes. It ends when 2 minutes or fewer have errors.',
	'mail-stopped':
		'Mail stopped. A part with the workspace’s mail switched on was deployed without it, because it now sets a mail variable of its own. It ends at the next deploy that fills it; turning the switch off or Keep closes it.',
	'move-choose':
		'Keep the copy on the new server. After a move switched, the quiet time on the server it left ended (by hand, it holds none, or a Redis pause lapsed), so both servers may have writes. The app runs on neither until an owner keeps the copy on the new server; the old server’s copy is kept, not deleted. The old server’s database was read-only during the move, so the new copy has its data. Writes made on the copy not kept will be missing from the app. It ends when the copy is kept.',
	'deploy-waiting':
		'A deploy is waiting for you. A deploy has waited over an hour for a choice; until a person chooses, the app’s deploys and the automatic update wait. It ends when the deploy goes on or ends.',
	'security-notice':
		'Security notice not delivered. An email telling an owner about a change to the security of an account, such as two-step sign-in turned off, could not be sent after 8 tries. Recorded once, already over.',
	'oom-kill':
		'Out of memory. An app part loses at least one process to the out-of-memory killer in 5 minutes, at its own memory limit or when its server ran out. It waits during a deploy and while Crashing is open, and ends after 30 minutes without one.',
	'server-oom':
		'Server out of memory. The kernel kills a process because a whole server ran out of memory, in 5 minutes; a kill at any memory limit does not count. It ends after 30 minutes without one.',
	'server-memory-short':
		'Server memory nearly full. A server uses more than 90% of its memory for 10 minutes. It names the three parts using the most, and ends when use falls back to 85% or under.',
	'memory-growing':
		'Memory keeps growing. One copy of an app part rises steadily for 6 hours, past its first hour, without levelling off and without repeating an earlier day, a week or a month before, and at that pace reaches its memory limit (or, with none, its server runs out) within 48 hours; checked every 10 minutes, twice an hour apart. It waits during a deploy and while Crashing or Out of memory is open, and ends when the copy restarts, or after a day without a pass once the last 3 hours stop growing.',
	'wal-stopped':
		'Changes not sent. A database that keeps every change has changes waiting over 5 minutes, or its last send failed. It ends when a send succeeds and nothing waits.',
}

const MB = 1024 * 1024

/** A fix that stopped part way: what was set is said as it is, and nothing is hidden. */
export class FixError extends Error {
	/** True when the change was made and only the deploy failed. */
	changed: boolean
	constructor(message: string, changed: boolean) {
		super(message)
		this.changed = changed
	}
}

/** A failure's own words, without the full stop that would end the sentence it is placed in. */
const why = (e: unknown) => (e instanceof Error ? e.message : 'Something went wrong').replace(/[.\s]+$/, '')

/**
 * Applies an alert's fix through the same calls the settings pages make, so
 * their role checks and Activity records are the ones that run: a part's memory
 * is staged, or a server's build memory set, and then (deploy) the part is
 * deployed, which also takes live everything else waiting on it. mb is the size
 * picked (memory only). A database's memory is one call, which restarts it
 * by itself. A failure says what did and did not happen (FixError).
 */
export async function applyFix(ws: string, fix: AlertFix, mb: number, deploy = true): Promise<void> {
	const root = `/api/v1/workspaces/${ws}`
	const memory = fix.kind === 'memory'
	const size = mb * MB
	if (memory && fix.database) {
		try {
			await api(`${root}/databases/${fix.serviceId}/size`, {
				method: 'PUT',
				body: { memoryBytes: size },
			})
		} catch (e) {
			throw new FixError(`The memory was not changed: ${why(e)}.`, false)
		}
		return
	}
	try {
		if (memory) {
			await api(`${root}/services/${fix.serviceId}/settings`, {
				method: 'PATCH',
				body: { settings: { memoryBytes: size } },
			})
		} else {
			await api(`${root}/servers/${fix.serverId}/build-limits`, {
				method: 'PUT',
				body: { memoryBytes: (fix.toMb ?? mb) * MB },
			})
		}
	} catch (e) {
		throw new FixError(
			`${memory ? 'The memory was not changed' : 'The build memory was not changed'} and nothing was deployed: ${why(e)}.`,
			false,
		)
	}
	if (!deploy) return
	try {
		await api(`${root}/services/${fix.serviceId}/deploy`, { method: 'POST', body: {} })
	} catch (e) {
		throw new FixError(
			memory
				? `The memory was set, but the deploy failed: ${why(e)}. It goes live with the next deploy.`
				: `Builds on ${fix.server} now have more memory, but the deploy failed: ${why(e)}. Deploy ${fix.service} again to use it.`,
			true,
		)
	}
}
