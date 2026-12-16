// Going back to any second (Phase 9 point-in-time, task 6): a PostgreSQL
// database's window, measured from what its server confirmed sent, its
// named moments, and the words the screens say about them (design 4).
import { queryOptions } from '@tanstack/react-query'
import { clock, dayLabel, when } from '@/lib/format'
import { api } from './client'

/** One stretch of a database's changes in one place. */
export interface PITRGeneration {
	id: string
	startReason: string
	endReason?: string
	startedAt: string
	endedAt: string | null
	from: string | null
	to: string | null
}

/** How far a database can go back, and how its sending goes. */
export interface PITRWindow {
	on: boolean
	from: string | null
	to: string | null
	sending: boolean
	lastSentAt: string | null
	stoppedAt: string | null
	reason?: string
	waitingFiles: number
	waitingBytes: number
	copying: boolean
	pgWalBytes: number
	droppedAt: string | null
	/** Why there is no window yet, when something is known (#1949). */
	whyNone?: string
	/** True when that is a problem, not the wait for the night's base backup. */
	noneLate?: boolean
	generations: PITRGeneration[]
}

/** A named moment. */
export interface Moment {
	id: string
	name: string
	at: string
	by: string
	automatic: boolean
	reachableUntil: string
	reachable: boolean
}

export const pitrQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['pitr', ws, id],
		queryFn: () => api<PITRWindow>(`/api/v1/workspaces/${ws}/services/${id}/pitr`),
		refetchInterval: 30_000,
		retry: false,
	})

export const momentsQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['pitr', ws, id, 'moments'],
		queryFn: () =>
			api<{ moments: Moment[] }>(`/api/v1/workspaces/${ws}/services/${id}/moments`).then((r) => r.moments),
		retry: false,
	})

/** The time of a restore point, as every event time is written. */
export const dayTime = when

/** "Tue 1 Dec", in the viewer's zone: a day label, not an event. */
export const dayOf = dayLabel

/** "14:20", in the viewer's zone. */
export const clockOf = clock

/** "40 seconds ago", "12 minutes ago", "3 hours ago". */
export function agoWords(iso: string, now = Date.now()): string {
	const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000))
	if (s < 60) return s === 1 ? '1 second ago' : `${s} seconds ago`
	const m = Math.round(s / 60)
	if (m < 120) return m === 1 ? '1 minute ago' : `${m} minutes ago`
	const h = Math.round(m / 60)
	if (h < 48) return `${h} hours ago`
	return `${Math.round(h / 24)} days ago`
}

/** The window line's tone: green while sending, amber when it stopped. */
export type WindowTone = 'ok' | 'warn' | 'none'

/**
 * The Backups line and the Going back block's first line (design 4):
 * "PostgreSQL: any second since Thu 19 Nov 02:00 · last sent 40 seconds
 * ago", amber once sending stopped, and what it says before the first base
 * backup or with no policy. Null when it does not keep every change.
 */
export function windowLine(
	w: PITRWindow,
	now = Date.now(),
	label = 'PostgreSQL: ',
): { tone: WindowTone; text: string } | null {
	if (!w.on) return null
	if (w.generations.length === 0) {
		return { tone: 'none', text: 'No backup policy covers it, so it cannot go back to any second.' }
	}
	if (!w.from || !w.to) {
		if (w.stoppedAt) {
			return {
				tone: 'warn',
				text: `${label}sending stopped ${agoWords(w.stoppedAt, now)}, before its first base backup.`,
			}
		}
		if (w.whyNone) {
			// Said in a warning tone when it is a problem (a base backup that
			// failed or hangs), not repeated as "after tonight's backup".
			return {
				tone: w.noneLate ? 'warn' : 'none',
				text: `${label}${label ? 'g' : 'G'}oing back to any second is not open yet: ${w.whyNone}`,
			}
		}
		return { tone: 'none', text: "Going back to any second starts after tonight's backup." }
	}
	if (w.droppedAt) {
		return {
			tone: 'warn',
			text: `${label}any second from ${dayTime(w.from)} to ${clockOf(w.to)} · changes not kept since ${clockOf(w.droppedAt)}`,
		}
	}
	if (w.stoppedAt) {
		return {
			tone: 'warn',
			text: `${label}any second from ${dayTime(w.from)} to ${clockOf(w.to)} · sending stopped ${agoWords(w.stoppedAt, now)}`,
		}
	}
	const sent = w.lastSentAt ? ` · last sent ${agoWords(w.lastSentAt, now)}` : ''
	return { tone: 'ok', text: `${label}any second since ${dayTime(w.from)}${sent}` }
}

/** The viewer's offset from UTC, as "UTC+1" or "UTC". */
export function zoneName(at = new Date()): string {
	const off = -at.getTimezoneOffset()
	if (off === 0) return 'UTC'
	const h = Math.floor(Math.abs(off) / 60)
	const m = Math.abs(off) % 60
	return `UTC${off > 0 ? '+' : '-'}${h}${m ? `:${String(m).padStart(2, '0')}` : ''}`
}

/** "Any second from Thu 19 Nov 02:00 to 40 seconds ago, in your time zone (UTC+1)." */
export function windowSentence(w: PITRWindow, now = Date.now()): string {
	if (!w.from || !w.to) return ''
	return `Any second from ${dayTime(w.from)} to ${agoWords(w.to, now)}, in your time zone (${zoneName()}).`
}

/**
 * Whether a second can be gone back to, with the design's words when not
 * (the control server checks again before anything starts).
 */
export function refuseSecond(w: PITRWindow, at: Date): string {
	if (!w.from || !w.to) {
		return w.whyNone
			? `It cannot go back to any second yet: ${w.whyNone}`
			: "It cannot go back to any second until tonight's backup."
	}
	if (at.getTime() < Date.parse(w.from))
		return `That is before the oldest second you can reach (${dayTime(w.from)}).`
	if (at.getTime() > Date.parse(w.to)) return `That is after the newest second sent (${clockOf(w.to)}).`
	return ''
}

/** "That is 13:31:58 UTC. The copy holds the data as of then, not what was written after it." */
export function utcEcho(at: Date): string {
	const t = at.toISOString().slice(11, 19)
	return `That is ${t} UTC. The copy holds the data as of then, not what was written after it.`
}
