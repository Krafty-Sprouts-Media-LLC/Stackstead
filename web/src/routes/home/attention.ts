// What Home's "Needs attention" lists, worked out from data Phases 1 to 3
// have: a server that is not reporting or nearly full, a service whose latest
// deployment failed, and changes waiting to deploy. Alerts (Phase 5) and
// approvals (Phase 7) join it later.
import type { WorkspaceDeployment } from '@/api/apps'
import type { Server } from '@/api/types'
import type { Tone } from '@/components/kit'

/** One thing that needs attention, with where to go about it (a path inside the workspace). */
export interface AttentionItem {
	key: string
	tone: Tone
	icon: string
	title: string
	body: string
	href: string
	action: string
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

/**
 * What needs attention, most urgent first: servers not reporting, disks nearly
 * full, failed latest deployments (newest first), then changes waiting.
 * deployments must be newest first, as the API lists them.
 */
export function attention(
	servers: Server[],
	deployments: WorkspaceDeployment[],
	waiting: Waiting[],
): AttentionItem[] {
	const out: AttentionItem[] = []
	for (const s of servers)
		if (s.status === 'offline')
			out.push({
				key: `silent-${s.id}`,
				tone: 'err',
				icon: 'server',
				title: `${s.name} is not reporting`,
				body: s.statusSentence || 'Its helper has not checked in. What runs on it may still be fine.',
				href: `/servers/${s.id}`,
				action: 'Open the server',
			})
	for (const s of servers) {
		const used = s.latest?.diskUsedBytes
		if (s.status === 'offline' || !used || !s.diskTotalBytes) continue
		const pct = Math.round((used / s.diskTotalBytes) * 100)
		if (pct >= DISK_FULL_PCT)
			out.push({
				key: `disk-${s.id}`,
				tone: 'warn',
				icon: 'hard-drive',
				title: `${s.name}'s disk is ${pct}% full`,
				body: 'A full disk stops deploys and can stop databases. Clearing the build cache and unused images is safe.',
				href: `/servers/${s.id}/builds`,
				action: 'See the disk',
			})
	}
	const seen = new Set<string>()
	for (const d of deployments) {
		const fresh = d.serviceIds.filter((id) => !seen.has(id))
		for (const id of d.serviceIds) seen.add(id)
		if (fresh.length === 0 || d.status !== 'failed') continue
		const name = d.serviceNames[d.serviceIds.indexOf(fresh[0])] ?? d.serviceNames[0]
		out.push({
			key: `failed-${d.id}`,
			tone: 'err',
			icon: 'rocket',
			title: `${name}'s last deploy failed`,
			body: d.reason || `In ${d.projectName} · ${d.environmentName}. The version before it is still live.`,
			href: `/deployments/${d.id}`,
			action: 'See what failed',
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
				href: w.projectId ? `/projects/${w.projectId}` : '/projects',
				action: 'Review',
			})
	return out
}
