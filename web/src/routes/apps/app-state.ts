// An app's and a part's state in a word and a colour, and a part's name as the lists say it. The
// menu, Home, the Apps page and an app's own page all read it here, so they never disagree.
import type { ServiceSummary } from '@/api/apps'
import type { DotTone } from '@/components/dot'
import { type BackupNote, backupNote, type Trouble } from '@/routes/apps/trouble'

/** A part's dot from its status. */
export function statusTone(status: string): DotTone {
	if (status === 'running') return 'ok'
	if (status === 'new' || status === 'stopped' || status === 'paused') return 'off'
	if (status === 'deploying' || status === 'starting' || status === 'restarting') return 'run'
	if (status === 'failed' || status === 'crashed' || status === 'unhealthy') return 'err'
	return 'warn'
}

/**
 * The part visitors land on (#2008): of the parts on the internet, the one called web, else the first
 * that serves a site, else the first. Its first address is the app's.
 */
export function frontPart<P extends { name: string; kind: string; role?: string; public: boolean }>(
	parts: P[],
): P | undefined {
	const open = parts.filter((p) => p.public)
	const apps = open.filter((p) => p.kind !== 'database')
	return (
		apps.find((p) => p.name.toLowerCase() === 'web') ??
		apps.find((p) => p.role === 'web') ??
		apps[0] ??
		open[0]
	)
}

/** The statuses of a part whose container runs, well or not. */
const RUNS = new Set(['running', 'deploying', 'starting', 'restarting', 'unhealthy', 'crashed'])

/** A part's tone: its trouble when it has any, else its status. */
export function partTone(id: string, status: string, trouble: Map<string, Trouble>): DotTone {
	return trouble.get(id)?.tone ?? statusTone(status)
}

/**
 * An app's state in a word: the worst of its parts (id and status) in one
 * environment. unreachable: its server serves it, but visitors cannot reach
 * that server on ports 80 and 443 (#455).
 */
export function appState(
	parts: { id: string; status: string }[],
	trouble: Map<string, Trouble>,
	unreachable = false,
	backups?: Map<string, BackupNote>,
): { tone: DotTone; word: string; note?: string } {
	// A part outside the server (object storage the variables name) has no
	// status of its own: it never makes the app need you (#1712).
	parts = parts.filter((s) => s.status !== 'outside')
	if (parts.length === 0) return { tone: 'off', word: 'Nothing in it yet' }
	// Stackstead holds a part stopped for an upgrade, a conversion (whose old
	// part it may keep for good), an import or a Dokploy switch. Like a
	// stopped part, one held never takes the state of the others (#1712).
	if (parts.every((s) => s.status === 'paused')) return { tone: 'off', word: 'Held stopped by Stackstead' }
	// Nothing has ever run, so nothing can be "Running" with parts that need you.
	// A first deploy that went wrong is trouble, not "not yet": its parts stay new until one succeeds.
	// Only a failed deploy says so: an open alert alone (an advisory, say) does not (#1032).
	if (parts.every((s) => s.status === 'new')) {
		return parts.some((s) => trouble.get(s.id)?.deployFailed)
			? { tone: 'err', word: 'First deploy failed' }
			: { tone: 'off', word: 'Not deployed yet' }
	}
	// A silent server: what its parts do is not known (#1712).
	if (parts.some((s) => s.status === 'unknown'))
		return { tone: 'warn', word: 'Not known: its server is not reporting', note: backupNote(parts, backups) }
	const tone = (s: { id: string; status: string }) => partTone(s.id, s.status, trouble)
	const bad = parts.filter((s) => tone(s) === 'err' || tone(s) === 'warn').length
	if (bad) {
		// Nothing runs: never "Running", even with parts that need you (#1744).
		const state = parts.some((s) => RUNS.has(s.status))
			? 'Running'
			: parts.some((s) => s.status === 'paused')
				? 'Held stopped by Stackstead'
				: 'Stopped'
		return {
			tone: parts.some((s) => tone(s) === 'err') ? 'err' : 'warn',
			word: bad === 1 ? `${state}, 1 part needs you` : `${state}, ${bad} parts need you`,
			note: backupNote(parts, backups),
		}
	}
	// A backup problem is a warning beside the state, never the state: the parts still run (#1637).
	const note = backupNote(parts, backups)
	if (parts.some((s) => tone(s) === 'run')) return { tone: 'run', word: 'Deploying', note }
	// Nothing runs: never "Running" (#1716). Parts held by Stackstead, or stopped.
	if (!parts.some((s) => s.status === 'running'))
		return parts.some((s) => s.status === 'paused')
			? { tone: 'off', word: 'Held stopped by Stackstead', note }
			: { tone: 'off', word: 'Stopped', note }
	if (unreachable) return { tone: 'warn', word: 'Running, but visitors cannot reach it', note }
	return { tone: 'ok', word: 'Running', note }
}

const ENGINES: [RegExp, string][] = [
	[/postgres/, 'PostgreSQL'],
	[/valkey/, 'Valkey'],
	[/redis/, 'Redis'],
	[/clickhouse/, 'ClickHouse'],
	[/mariadb/, 'MariaDB'],
	[/mysql/, 'MySQL'],
	[/mongo/, 'MongoDB'],
]

/**
 * A part as the Apps list names it (v6): a database by its engine and major
 * version ("PostgreSQL 18"), anything else by its own name.
 */
export function partLabel(s: Pick<ServiceSummary, 'kind' | 'name' | 'image' | 'tag'>): string {
	if (s.kind !== 'database') return s.name
	const engine = ENGINES.find(([re]) => re.test(s.image.toLowerCase()))?.[1]
	if (!engine) return s.name
	const major = /^\d+/.exec(s.tag ?? '')?.[0]
	return major ? `${engine} ${major}` : engine
}
