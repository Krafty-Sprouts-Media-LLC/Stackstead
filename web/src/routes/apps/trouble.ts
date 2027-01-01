// Which parts are in trouble, from real data: a part's status in the database
// only ever says "new" or "running", so trouble comes from what Stackstead
// watches. An open alert on the part (an outage or one that needs action is
// an error, an advisory a warning), or a latest deploy of the part that failed
// at that part's own start, or left it running nothing (#1199).

import type { Alert } from '@/api/alerts'
import type { WorkspaceDeployment } from '@/api/apps'

/**
 * A part in trouble: how bad, and why in a few words. deployFailed is set only
 * when the part's latest deploy failed, so an app that never ran can tell a
 * failed first deploy from a part that merely has an open alert (#1032).
 */
export type Trouble = { tone: 'err' | 'warn'; why: string; deployFailed?: boolean }

/** The alerts about a part's backups. A data-safety warning, not an outage: shown amber, never as the part failing (#1637). */
export const BACKUP_KINDS = ['backup-failing', 'backup-late', 'backup-key-waiting', 'backup-group']

/** The alerts about a part's restore tests: the same class as backups, amber too (#1651). */
export const RESTORE_TEST_KINDS = ['restore-test-failed', 'restore-test-none', 'restore-test-skipped']

/** True for an alert about backups, whatever its severity. */
export const isBackupAlert = (a: Pick<Alert, 'kind'>) =>
	BACKUP_KINDS.includes(a.kind) || RESTORE_TEST_KINDS.includes(a.kind)

/** A part's backup problem: the alert's title, and whether it is only waiting (for the key). */
export type BackupNote = { why: string; waiting: boolean; restoreTest?: boolean; kind?: string }

/** How a grouped strip names its kind, before "for N parts: …" (#1637). */
const GROUP_WORDS: Record<string, string> = {
	'backup-failing': 'Backups failing',
	'backup-late': 'Backups late',
	'restore-test-failed': 'Restore tests failed',
	'restore-test-skipped': 'Restore tests skipped',
	'restore-test-none': 'No restore test passed',
}

/** One problem strip: an alert, or the parts' backup alerts of one kind that share a reason. */
export type Strip = {
	key: string
	title: string
	cause: string
	link: string
	backup: boolean
	alerts: Alert[]
}

/** What a group says when its parts share no sentence: late backups in their own words. */
function together(kind: string, words: string, names: string[]) {
	if (kind !== 'backup-late') return `${words} for ${names.join(', ')}.`
	return names.length === 2
		? 'Neither part has been backed up on time.'
		: `None of these ${names.length} parts has been backed up on time.`
}

/**
 * The strips an app's open alerts make, in their order. Backup alerts of one
 * kind with the same reason are one strip naming the parts, so a single cause
 * (a missing key, a full disk) is said once, not once per part (#1637). Its
 * link is the app's backups, without the first part chosen.
 */
export function groupStrips(alerts: Alert[]): Strip[] {
	const out: Strip[] = []
	const groups = new Map<string, Strip>()
	for (const a of alerts) {
		const backup = isBackupAlert(a)
		const words = GROUP_WORDS[a.kind]
		// The app is in the link (a part's backups: ?app=…&part=…); parts of two apps never fold together.
		const app = a.link.replace(/[?&]part=[^&]*/, '').replace(/&$/, '')
		// The reason: a failure's detail, else the cause's few words (a skipped restore test keeps it there).
		const key = `${a.kind}\u0000${a.detail || a.cause?.short || ''}\u0000${app}`
		const had = words && a.serviceId ? groups.get(key) : undefined
		if (had) {
			had.alerts.push(a)
			const names = had.alerts.map((x) => x.name)
			had.title = `${words} for ${names.length} parts: ${names.join(', ')}`
			const same = had.alerts.every((x) => x.what === a.what)
			had.cause = a.detail || a.cause?.text || (same ? a.what : together(a.kind, words, names))
			had.link = app
			continue
		}
		const s: Strip = { key: a.id, title: a.title, cause: a.what, link: a.link, backup, alerts: [a] }
		if (words && a.serviceId) groups.set(key, s)
		out.push(s)
	}
	return out
}

/** Backup problems per part id, from the open backup alerts. */
export function partBackups(alerts: Alert[]): Map<string, BackupNote> {
	const out = new Map<string, BackupNote>()
	for (const a of alerts) {
		// A grouped alert is about its server: each of its parts is failing (#1951).
		if (a.state === 'open' && a.kind === 'backup-group')
			for (const m of a.members ?? [])
				out.set(m.serviceId, { why: a.title, waiting: false, kind: 'backup-failing' })
		if (a.state !== 'open' || !a.serviceId || !isBackupAlert(a)) continue
		const waiting = a.kind === 'backup-key-waiting'
		const had = out.get(a.serviceId)
		const restoreTest = RESTORE_TEST_KINDS.includes(a.kind)
		// Failing backups outrank restore-test notes, which outrank waiting.
		const rank = (b: BackupNote) => (b.waiting ? 0 : b.restoreTest ? 1 : 2)
		const next: BackupNote = { why: a.title, waiting, restoreTest, kind: a.kind }
		if (!had || rank(next) > rank(had)) out.set(a.serviceId, next)
	}
	return out
}

/** The words beside "Running" when parts have backup problems: "backups failing", or "backups waiting" when all only wait. */
export function backupNote(parts: { id: string }[], backups?: Map<string, BackupNote>): string | undefined {
	const mine = parts.map((x) => backups?.get(x.id)).filter((b): b is BackupNote => !!b)
	if (mine.length === 0) return undefined
	if (mine.every((b) => b.waiting)) return 'backups waiting'
	if (mine.every((b) => b.restoreTest)) {
		// Say what happened: a failed test, none passing lately, or one skipped.
		if (mine.some((b) => b.kind === 'restore-test-failed')) return 'restore test failing'
		if (mine.some((b) => b.kind === 'restore-test-none')) return 'no recent restore test'
		return 'restore test skipped'
	}
	return 'backups failing'
}

/** Trouble per part id (backup problems are not trouble: see partBackups). `deps` are newest first, as the API returns them. */
export function partTrouble(alerts: Alert[], deps: WorkspaceDeployment[]): Map<string, Trouble> {
	const out = new Map<string, Trouble>()
	const put = (id: string, t: Trouble) => {
		const had = out.get(id)
		if (!had || (had.tone === 'warn' && t.tone === 'err'))
			out.set(id, { ...t, deployFailed: t.deployFailed || had?.deployFailed })
		else if (t.deployFailed) out.set(id, { ...had, deployFailed: true })
	}
	for (const a of alerts) {
		if (a.state !== 'open' || !a.serviceId || isBackupAlert(a)) continue
		put(a.serviceId, { tone: a.severity === 'advisory' ? 'warn' : 'err', why: a.title })
	}
	const seen = new Set<string>()
	for (const d of deps) {
		for (const id of d.serviceIds) {
			if (seen.has(id)) continue
			seen.add(id)
			if (d.status !== 'failed') continue
			// Only a part whose own start failed, or that runs nothing because
			// of this deploy, is in trouble: one that started, or kept its
			// version, is not (#1199). A list without part states marks them all.
			const how = d.partStates ? d.partStates[id] : 'notStarted'
			if (how === 'failed') put(id, { tone: 'err', why: 'Its last start failed', deployFailed: true })
			else if (how === 'notStarted')
				put(id, { tone: 'err', why: 'Its last deploy failed', deployFailed: true })
		}
	}
	return out
}

/**
 * The servers visitors cannot reach on ports 80 and 443 while they serve an
 * app (an open "unreachable" outage, #455). Their apps say "Running, but
 * visitors cannot reach it".
 */
export function unreachableServers(alerts: Alert[]): Set<string> {
	return new Set(
		alerts
			.filter((a) => a.state === 'open' && a.kind === 'unreachable' && a.severity === 'outage')
			.map((a) => a.subjectId),
	)
}

export { mainEnv } from '@/api/apps'

/** Names in a sentence: "web", "web and api", "web, api and worker". */
const names = (xs: string[]) =>
	xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs.at(-1)}`

const NOT_RUNNING: Record<string, string> = {
	stopped: 'stopped',
	new: 'not deployed yet',
	paused: 'held stopped by Stackstead',
}

/**
 * The healthy line in words that are so (#1712): which parts run, which of
 * those answer a health check (stays-up is no check), and which do not run.
 */
export function healthLine(
	parts: { name: string; status: string; healthKind?: string; kind: string }[],
): string {
	const own = parts.filter((p) => p.kind !== 'outside' && p.status !== 'outside')
	const up = own.filter((p) => p.status === 'running')
	const checked = up.filter((p) => p.healthKind && p.healthKind !== 'stays-up').map((p) => p.name)
	const all = up.length === own.length
	let line = all
		? 'Every part runs'
		: `${up.length} of ${own.length} parts ${up.length === 1 ? 'runs' : 'run'}`
	if (checked.length > 0 && checked.length === up.length)
		line += all || up.length === 1 ? ' and answers its health check' : ' and answer their health checks'
	else if (checked.length === 1) line += `; ${checked[0]} answers its health check`
	else if (checked.length > 1) line += `; ${names(checked)} answer their health checks`
	const down = own
		.filter((p) => p.status !== 'running')
		.map((p) => `${p.name} is ${NOT_RUNNING[p.status] ?? p.status}`)
	if (down.length > 0) line += `; ${names(down)}`
	return line
}

/** The disk forecast of a server: its own alert, weeks away unless it is an outage (#1798). */
export const isDiskForecast = (a: Pick<Alert, 'kind'>) => a.kind === 'disk-filling'

/**
 * How an alert reads as a strip on an app page: its tone, its title and its words (#1798). A disk
 * forecast that is not yet an outage is amber, since red means visitors are affected, and it is the
 * server's: "main-01's disk is filling". Its cause's action, when it has one (Clear the build cache),
 * is offered beside Open it; the page sends it, no words are matched.
 */
export function alertStrip(a: Alert): {
	tone: 'err' | 'warn'
	title: string
	cause: string
	action: { label: string; link: string } | null
} {
	if (isDiskForecast(a))
		return {
			tone: a.severity === 'outage' ? 'err' : 'warn',
			title: `${a.name}'s disk is filling`,
			cause: a.what,
			action: a.cause?.action ?? null,
		}
	return {
		tone: a.severity === 'advisory' || isBackupAlert(a) ? 'warn' : 'err',
		title: a.title,
		cause: a.what,
		action: null,
	}
}

/**
 * Its server's own open alerts (not reporting, out of memory, disk full): they
 * name no part, but every part on that server is in them (#1712).
 */
export function serverAlerts(alerts: Alert[], serverId?: string): Alert[] {
	if (!serverId) return []
	return alerts.filter((a) => a.state === 'open' && a.subjectKind === 'server' && a.subjectId === serverId)
}

/**
 * The open grouped backup alerts of a server (#1951): shown on its page, and on an app's page when
 * the group holds one of the app's parts.
 */
export function backupGroups(alerts: Alert[], serverId?: string, partIds?: string[]): Alert[] {
	return alerts.filter(
		(a) =>
			a.state === 'open' &&
			a.kind === 'backup-group' &&
			(!serverId || a.serverId === serverId) &&
			(!partIds || (a.members ?? []).some((m) => partIds.includes(m.serviceId))),
	)
}

/**
 * What is open for one copy of an app (#2530): its server's alerts, a grouped backup alert it is in,
 * and those of its parts, its addresses, its check-ins and its limits.
 */
export function copyAlerts(
	alerts: Alert[],
	copy?: { id: string; serverId: string; services: { id: string }[] },
): Alert[] {
	if (!copy) return []
	const parts = copy.services.map((s) => s.id)
	return [
		...serverAlerts(alerts, copy.serverId),
		...backupGroups(alerts, copy.serverId, parts),
		...alerts.filter(
			(a) =>
				a.state === 'open' && (a.environmentId === copy.id || (!!a.serviceId && parts.includes(a.serviceId))),
		),
	]
}

/** The servers that have stopped reporting: an open "server-silent" alert (#1712). */
export function silentServers(alerts: Alert[]): Set<string> {
	return new Set(
		alerts
			.filter((a) => a.state === 'open' && a.subjectKind === 'server' && a.kind === 'server-silent')
			.map((a) => a.subjectId),
	)
}

/** Its server has stopped reporting, so what its parts do is not known (#1712). */
export const serverSilent = (alerts: Alert[], serverId?: string) =>
	!!serverId && silentServers(alerts).has(serverId)

/**
 * The statuses a server reports. Never deployed, stopped from its Settings and
 * held by Stackstead are the control server's own, known however silent the
 * server is (#1716).
 */
const REPORTED = new Set([
	'running',
	'deploying',
	'restarting',
	'starting',
	'failed',
	'crashed',
	'unhealthy',
	'warning',
])

/**
 * Parts as the pages show them: on a silent server, what each reports is not
 * known, so none reads running, in the header, the cards, the count, the Apps
 * list or the sidebar (#1712 review, #1716).
 */
export function onSilent<T extends { status: string }>(
	parts: T[],
	silent: boolean,
): (T & { why?: string })[] {
	if (!silent) return parts
	return parts.map((x) =>
		REPORTED.has(x.status)
			? {
					...x,
					status: 'unknown',
					why: 'Its server is not reporting',
					...('cpuPct' in x ? { cpuPct: null } : {}),
				}
			: x,
	)
}

/** The map's parts on their server, as onSilent shows them. */
export function partsOnServer<T extends { status: string }>(
	parts: T[],
	alerts: Alert[],
	serverId?: string,
): (T & { why?: string })[] {
	return onSilent(parts, serverSilent(alerts, serverId))
}

/**
 * The map's parts with why each is in trouble, for the Overview and the app's own menu (#2159):
 * on a silent server not known (#1712); else an alert's title, or how its deploy failed (#1199),
 * and a backup problem as a warning under the part, never its state: it still runs (#1637).
 */
export function shownParts<T extends { id: string; status: string }>(
	parts: T[],
	alerts: Alert[],
	deps: WorkspaceDeployment[],
	serverId?: string,
): (T & { why?: string; backup?: string })[] {
	const trouble = partTrouble(alerts, deps)
	const backups = partBackups(alerts)
	return partsOnServer(parts, alerts, serverId).map((x) => {
		if (x.status === 'unknown') return x
		const t = trouble.get(x.id)
		const backup = backups.get(x.id)?.why
		return t
			? { ...x, status: t.tone === 'err' ? 'failed' : 'warning', why: t.why, backup }
			: { ...x, backup }
	})
}
