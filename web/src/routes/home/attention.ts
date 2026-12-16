// What Home's "For you" lists: open alerts first (Phase 5), then
// what Phases 1 to 4 work out from their data that no alert covers yet: a
// server that is not reporting or nearly full, a service whose latest
// deployment failed, changes waiting to deploy, and backups in one place
// only; and an outage that would reach nobody. Approvals (Phase 7) join it
// later.
import { type Alert, type AlertCount, pausedSentence, SEVERITY } from '@/api/alerts'
import type { WorkspaceDeployment } from '@/api/apps'
import type { PageContext } from '@/api/assistant'
import type { ServiceCoverage } from '@/api/backups'
import type { Server } from '@/api/types'
import { groupStrips } from '@/routes/apps/trouble'
/** A state's tone (the same five the dashboard uses everywhere). */
export type Tone = 'ok' | 'warn' | 'err' | 'idle' | 'run'

/** One thing that needs attention, with where to go about it (a path inside the workspace). */
export interface AttentionItem {
	key: string
	tone: Tone
	icon: string
	title: string
	body: string
	href: string
	/** A link used as it is, workspace included: an alert's, stored already named (#1941). */
	to?: string
	action: string
	/** What "Ask why" gives the assistant: ids only, never screen text. */
	about?: PageContext
	/** The open alert behind it, when it is one: its fix is drawn in place (#850). */
	alert?: Alert
}

/** An environment with changes saved but not live. */
export interface Waiting {
	envId: string
	/** "Customer Portal · production". */
	where: string
	count: number
	/** The project, to open its services. */
	projectId?: string
}

/** A disk at or above this share is nearly full. */
export const DISK_FULL_PCT = 85

const ALERT_ICON: Record<Alert['subjectKind'], string> = {
	service: 'box',
	server: 'server',
	check: 'globe',
	checkin: 'clock',
	'backup-storage': 'shield-check',
	installation: 'shield-check',
}

/**
 * What needs attention, most urgent first: open alerts (outages first), then
 * servers not reporting, disks nearly full, failed latest deployments (newest
 * first), backups in one place only, then changes waiting, each left out when
 * an open alert already says it. deployments must be newest first, as the API
 * lists them.
 */
export function attention(
	servers: Server[],
	deployments: WorkspaceDeployment[],
	waiting: Waiting[],
	coverage: ServiceCoverage[] = [],
	alerts: Alert[] = [],
	count?: AlertCount,
	/** Where an outage goes now, when it would reach nobody (alert routing, issue 426). */
	nobody?: string,
): AttentionItem[] {
	const out: AttentionItem[] = []
	// While checks are paused nothing is known to be down: say so once,
	// instead of calling every server not reporting.
	const paused = !!count?.paused
	if (paused && count)
		out.push({
			key: 'paused',
			tone: 'idle',
			icon: 'pause',
			title: 'Checks are paused',
			body: pausedSentence(count),
			href: '/alerts',
			action: 'Open alerts',
		})
	if (nobody)
		out.push({
			key: 'reach-nobody',
			tone: 'warn',
			icon: 'bell-off',
			title: 'An outage would reach nobody',
			body: nobody,
			href: '/settings/alerts',
			action: 'Choose where alerts go',
		})
	const rank = { outage: 0, action: 1, advisory: 2 }
	const told = new Set<string>()
	// One item per cause: an app's parts whose backups fail for one reason share it (#1637).
	for (const g of groupStrips([...alerts].sort((x, y) => rank[x.severity] - rank[y.severity]))) {
		const a = g.alerts[0]
		for (const x of g.alerts) told.add(`${x.kind}:${x.subjectId}`)
		// A grouped backup alert says its parts' backups: no card of their own (#1951).
		for (const m of a.members ?? []) {
			told.add(`backup-failing:${m.serviceId}`)
			told.add(`backup-late:${m.serviceId}`)
		}
		const one = g.alerts.length === 1
		out.push({
			key: `alert-${a.id}`,
			tone: SEVERITY[a.severity].tone,
			icon: ALERT_ICON[a.subjectKind] ?? 'triangle-alert',
			title: g.title,
			body: g.cause,
			href: g.link.replace(/^\/w\/[^/]+/, '') || '/',
			// Named links (/<workspace>/…) are not workspace-free: Home must not prefix them again.
			...(!g.link.startsWith('/w/') && g.link.startsWith('/') && { to: g.link }),
			action: 'Open it',
			about: { kind: 'explain', alertId: a.id },
			...(one && { alert: a }),
		})
	}
	const alerted = (kind: string, id: string) => told.has(`${kind}:${id}`)
	for (const s of servers)
		if (s.status === 'offline' && !paused && !alerted('server-silent', s.id))
			out.push({
				key: `silent-${s.id}`,
				tone: 'err',
				icon: 'server',
				title: `${s.name} is not reporting`,
				body: s.statusSentence || 'Its helper has not checked in. What runs on it may still be fine.',
				href: `/servers/${s.name}`,
				action: 'Open the server',
				about: { kind: 'explain', serverId: s.id },
			})
	for (const s of servers) {
		const used = s.latest?.diskUsedBytes
		if (s.status === 'offline' || !used || !s.diskTotalBytes) continue
		if (alerted('disk-filling', s.id) || alerted('disk-full', s.id)) continue
		const pct = Math.round((used / s.diskTotalBytes) * 100)
		if (pct >= DISK_FULL_PCT)
			out.push({
				key: `disk-${s.id}`,
				tone: 'warn',
				icon: 'hard-drive',
				title: `${s.name}'s disk is ${pct}% full`,
				body: 'A full disk stops deploys and can stop databases. Clearing the build cache and unused images is safe.',
				href: `/servers/${s.name}`,
				action: 'See the disk',
				about: { kind: 'explain', serverId: s.id, metric: 'disk' },
			})
	}
	const seen = new Set<string>()
	for (const d of deployments) {
		const fresh = d.serviceIds.filter((id) => !seen.has(id))
		for (const id of d.serviceIds) seen.add(id)
		if (fresh.length === 0 || d.status !== 'failed' || alerted('deploy-failed', fresh[0])) continue
		const name = d.serviceNames[d.serviceIds.indexOf(fresh[0])] ?? d.serviceNames[0]
		out.push({
			key: `failed-${d.id}`,
			tone: 'err',
			icon: 'rocket',
			title: `${name}'s last deploy failed`,
			body: d.reason || `In ${d.projectName} · ${d.environmentName}. The version before it is still live.`,
			href: `/deployments/${d.id}`,
			action: 'See what failed',
			about: { kind: 'explain', deploymentId: d.id },
		})
	}
	for (const w of waiting)
		if (w.count > 0)
			out.push({
				key: `staged-${w.envId}`,
				tone: 'idle',
				icon: 'layers',
				title: `${w.count} ${w.count === 1 ? 'change waits' : 'changes wait'} to deploy in ${w.where}`,
				body: 'Saved, not live. Review them and deploy when ready.',
				href: w.projectId ? `/apps/${w.projectId}` : '/apps',
				action: 'Review',
			})
	const BACKUP: Partial<Record<ServiceCoverage['state'], [Tone, string]>> = {
		failing: ['err', 'failing'],
		late: ['err', 'late'],
		'one-place': ['warn', 'in one place only'],
	}
	for (const c of coverage) {
		const b = BACKUP[c.state]
		if (!b || c.kind === 'platform') continue
		if (alerted('backup-failing', c.serviceId) || alerted('backup-late', c.serviceId)) continue
		out.push({
			key: `backup-${c.serviceId}`,
			tone: b[0],
			icon: 'shield-check',
			title: `${c.name}'s backups: ${b[1]}`,
			body: c.reason,
			// The app's line on the Backups page, with this part chosen.
			href: `/backups?app=${c.projectId}&part=${encodeURIComponent(c.name)}`,
			action: 'Open its backups',
		})
	}
	return out
}
