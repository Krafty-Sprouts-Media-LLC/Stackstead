// Which parts are in trouble, from real data: a part's status in the database
// only ever says "new" or "running", so trouble comes from what Stackstead
// watches. An open alert on the part (an outage or one that needs action is
// an error, an advisory a warning), or a latest deploy of the part that failed
// at that part's own start, or left it running nothing (#1199).

import type { Alert } from '@/api/alerts'
import type { Project, WorkspaceDeployment } from '@/api/apps'

/**
 * A part in trouble: how bad, and why in a few words. deployFailed is set only
 * when the part's latest deploy failed, so an app that never ran can tell a
 * failed first deploy from a part that merely has an open alert (#1032).
 */
export type Trouble = { tone: 'err' | 'warn'; why: string; deployFailed?: boolean }

/** The alerts about a part's backups. A data-safety warning, not an outage: shown amber, never as the part failing (#1637). */
export const BACKUP_KINDS = ['backup-failing', 'backup-late', 'backup-key-waiting']

/** The alerts about a part's restore tests: the same class as backups, amber too (#1651). */
export const RESTORE_TEST_KINDS = ['restore-test-failed', 'restore-test-none', 'restore-test-skipped']

/** True for an alert about backups, whatever its severity. */
export const isBackupAlert = (a: Pick<Alert, 'kind'>) =>
	BACKUP_KINDS.includes(a.kind) || RESTORE_TEST_KINDS.includes(a.kind)

/** A part's backup problem: the alert's title, and whether it is only waiting (for the key). */
export type BackupNote = { why: string; waiting: boolean; restoreTest?: boolean; kind?: string }

/** Backup problems per part id, from the open backup alerts. */
export function partBackups(alerts: Alert[]): Map<string, BackupNote> {
	const out = new Map<string, BackupNote>()
	for (const a of alerts) {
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

/** The environment an app is shown in by default: production, else the first. */
export function mainEnv(p: Project) {
	return p.environments.find((e) => e.production) ?? p.environments[0]
}
