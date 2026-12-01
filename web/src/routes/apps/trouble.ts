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

/** Trouble per part id. `deps` are newest first, as the API returns them. */
export function partTrouble(alerts: Alert[], deps: WorkspaceDeployment[]): Map<string, Trouble> {
	const out = new Map<string, Trouble>()
	const put = (id: string, t: Trouble) => {
		const had = out.get(id)
		if (!had || (had.tone === 'warn' && t.tone === 'err'))
			out.set(id, { ...t, deployFailed: t.deployFailed || had?.deployFailed })
		else if (t.deployFailed) out.set(id, { ...had, deployFailed: true })
	}
	for (const a of alerts) {
		if (a.state !== 'open' || !a.serviceId) continue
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
	return p.environments.find((e) => e.name.toLowerCase() === 'production') ?? p.environments[0]
}
