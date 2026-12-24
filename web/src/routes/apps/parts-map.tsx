// v6's parts map (the v6 drawing, views/map2.js; #906). An app's parts in lanes, the
// internet, in front of the app, what runs its code, what keeps its data, laid
// out by the page in their flow, so boxes never overlap. A wire for each real
// link (visitors to a part with an address, a part to a database it uses), drawn
// after the boxes are placed and again whenever the map's size changes. The map's
// own width decides: below 620 px, or with more than ten parts, the same parts
// are a list in two groups. A Map / List switch is remembered per app.
// Clicking a part opens it in place and dims what it does not touch.
import {
	ClockIcon,
	CogIcon,
	DatabaseIcon,
	FolderIcon,
	GlobeIcon,
	NetworkIcon,
	SearchIcon,
	ZapIcon,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import type { MapPart } from '@/api/app-map'
import type { DotTone } from '@/components/dot'
import { ago, asOf, whenIn } from '@/lib/format'
import { cn } from '@/lib/utils'

const MB = 1024 ** 2
/** Memory as the map says it: "146 MB", "1.5 GB". */
export const fmt = (b: number) =>
	b >= 1024 * MB ? `${+(b / (1024 * MB)).toFixed(1)} GB` : `${Math.round(b / MB)} MB`

/** The words with their first letter small, to follow "but": an alert's own names keep their case. */
const lowerFirst = (s: string) => s.charAt(0).toLowerCase() + s.slice(1)

/**
 * A part as the map shows it: why is the reason it is in trouble, worked out
 * by the page from its open alerts and deploys (an alert's title, or "Its last
 * start failed"), so the card says the real reason (#1199).
 */
export type ShownPart = MapPart & { why?: string; backup?: string }

/**
 * What a failing part is doing: the reason the page found, else said by its
 * own status. Only a crashed part "keeps stopping" (#1093: a part with 0
 * restarts that failed its check or its start was called that too, which sent
 * people looking in the wrong place).
 */
export function failNote(status: string, why?: string): string {
	if (why) return why
	switch (status) {
		case 'crashed':
			return 'Keeps stopping'
		case 'unhealthy':
			return 'Fails its health check'
		default:
			return 'Its last start failed'
	}
}

/** What an alert or a failed deploy turns a part's status into (shownParts). */
const MARKED = ['failed', 'warning']

/**
 * A scheduled job whose container is up only for a run: between runs it waits (#1712). One whose last
 * run failed is no part that keeps failing, whatever its alert says (#2003).
 */
const waits = (p: MapPart) =>
	p.role === 'job' &&
	(p.status === 'running' || (MARKED.includes(p.status) && !!p.lastRun && !ranOk(p.lastRun)))

/** A run went well: by how it ended, else by its exit code (#1716). */
export const ranOk = (r: NonNullable<MapPart['lastRun']>) =>
	r.outcome ? r.outcome === 'succeeded' : r.exitCode === 0

/**
 * A job's runs in words: "Last run OK 40 min ago; next Thu 03:00 UTC", with a
 * skipped run first ("Run skipped 2 min ago; last run OK 3 h ago; …"): the one
 * before was still going, or the app was moving (#1716).
 */
export function runLine(p: MapPart): string {
	const r = p.lastRun
	const last = !r
		? 'Not run yet'
		: r.outcome === 'timed out'
			? `Last run timed out ${ago(r.at)}`
			: ranOk(r)
				? `Last run OK ${ago(r.at)}`
				: // -1: it could not start, so it has no exit code of its own.
					`Last run failed${r.exitCode == null || r.exitCode < 0 ? '' : ` (exit ${r.exitCode})`} ${ago(r.at)}`
	const runs = p.lastSkip ? `Run skipped ${ago(p.lastSkip)}${r ? `; ${lowerFirst(last)}` : ''}` : last
	if (!p.nextRun) return runs
	// Schedules run in UTC, so the next run says so.
	const next = new Date(p.nextRun).toLocaleString([], {
		weekday: 'short',
		hour: '2-digit',
		minute: '2-digit',
		timeZone: 'UTC',
	})
	return `${runs}; next ${next} UTC`
}

/** A part's state in a word, and its tone. */
export function partState(p: MapPart): { word: string; tone: DotTone } {
	// A failed last run is amber, even with its alert snoozed (#1716).
	if (waits(p))
		return p.lastRun && !ranOk(p.lastRun)
			? { word: p.lastRun.outcome === 'timed out' ? 'Last run timed out' : 'Last run failed', tone: 'warn' }
			: { word: 'Waits', tone: 'ok' }
	switch (p.status) {
		case 'running':
			return { word: 'Running', tone: 'ok' }
		case 'new':
			return { word: 'Not deployed yet', tone: 'off' }
		case 'deploying':
		case 'restarting':
		case 'starting':
			return { word: 'Deploying', tone: 'run' }
		case 'stopped':
			return { word: 'Stopped', tone: 'off' }
		case 'paused':
			return { word: 'Paused', tone: 'off' }
		case 'unknown':
			return { word: 'Not known', tone: 'warn' }
		case 'failed':
		case 'crashed':
		case 'unhealthy':
			return { word: 'Failing', tone: 'err' }
		case 'warning':
			return { word: 'Needs a look', tone: 'warn' }
		case 'outside':
			return { word: 'Outside the server', tone: 'off' }
		default:
			return { word: p.status.charAt(0).toUpperCase() + p.status.slice(1), tone: 'warn' }
	}
}

/** What a part uses now, in a few words. */
export function partUse(p: MapPart): string {
	if (p.outside) return p.where ?? 'Off the server'
	if (p.status === 'new') return 'Not deployed yet'
	// An upgrade, a conversion (which may keep it so for good), an import or a Dokploy switch (#1712).
	if (p.status === 'paused') return 'Held stopped by Stackstead'
	if (waits(p)) return runLine(p)
	if (p.cpuPct == null) return 'No numbers in the last 5 minutes'
	// Memory adds up every copy, so say how many (#1712).
	const copies = (p.copies ?? 0) > 1 ? ` across ${p.copies} copies` : ''
	return `${fmt(p.memBytes)}${p.limitBytes ? ` of ${fmt(p.limitBytes)}` : ''}${copies}, ${Math.round(p.cpuPct)}% CPU`
}

/**
 * "peaked 690 MB at 05:31": the highest one copy reached in a minute of the last five, at the
 * viewer's clock (#1795). It is a copy's, so it is compared with a copy's share of what they use
 * now. Nothing when it is no higher (the figure beside it already says it), or none was sent.
 */
export function peakLine(p: MapPart): string {
	if (p.outside || !p.peakBytes || !p.peakAt) return ''
	const share = p.memBytes / Math.max(p.copies ?? 1, 1)
	if (p.peakBytes <= share || fmt(p.peakBytes) === fmt(share)) return ''
	const at = whenIn(p.peakAt)
	return `${(p.copies ?? 1) > 1 ? 'one copy ' : ''}peaked ${fmt(p.peakBytes)}${at ? ` at ${at}` : ''}`
}

/**
 * How old the map's figures are: "as of 12 s ago" (#1795). `readAt` is when, on this browser's
 * clock, the newest sample was as old as it was when the map was read (see AppPage's
 * sampleReadAt), so the age is the sample's own and not the fetch's. It counts on its own
 * clock between reads, and not while the page is hidden.
 */
export function FigureAge({ readAt, className }: { readAt: number; className?: string }) {
	const [now, setNow] = useState(() => Date.now())
	useEffect(() => {
		const t = setInterval(() => {
			if (document.visibilityState !== 'hidden') setNow(Date.now())
		}, 1000)
		return () => clearInterval(t)
	}, [])
	const text = asOf(readAt, Math.max(now, readAt))
	return text ? <span className={className}>{text}</span> : null
}

/** The icon for what a part does (v6 partIcon): one per role. */
export function PartIcon({ role, className }: { role: MapPart['role']; className?: string }) {
	const cls = cn('size-4 text-ink-3', className)
	const Icon =
		role === 'database'
			? DatabaseIcon
			: role === 'cache'
				? ZapIcon
				: role === 'search'
					? SearchIcon
					: role === 'files'
						? FolderIcon
						: role === 'proxy'
							? NetworkIcon
							: role === 'job'
								? ClockIcon
								: role === 'worker'
									? CogIcon
									: GlobeIcon
	return <Icon className={cls} aria-hidden="true" />
}
