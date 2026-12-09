// Whether this control server could be rebuilt if its server were lost
// (#782): servers find a rebuilt control server only through a domain you
// own (an address made from this server's IP points nowhere once the IP is
// gone), and a rebuild needs a recent backup of Stackstead itself. The rules
// are a plain function, so each is tested on its own.
import { useQuery } from '@tanstack/react-query'
import type { CoverageState } from '@/api/backups'
import { api } from '@/api/client'
import { Problem } from '@/components/problem'

/** What the warning reads: the dashboard's main host, and Stackstead's own backup. */
export type RebuildFacts = {
	host: string
	// null: not set; undefined: could not be read, so nothing is said about it.
	backup: { state: CoverageState; storage: boolean } | null | undefined
}

/** True for a host made from an IP address: sslip.io, nip.io and the like, or a bare IP. */
export function ipBased(host: string): boolean {
	const h = host.toLowerCase()
	if (h.startsWith('[') || (h.includes(':') && /^[0-9a-f:]+$/.test(h))) return true // IPv6
	const name = h.replace(/:\d+$/, '')
	return /^\d{1,3}(\.\d{1,3}){3}$/.test(name) || /\.(sslip\.io|nip\.io|traefik\.me)$/.test(name)
}

/** What stands in the way of a rebuild, in plain words; empty when nothing does. */
export function rebuildRisks(f: RebuildFacts): string[] {
	const out: string[] = []
	if (ipBased(f.host)) {
		out.push(
			`The dashboard and your servers use ${f.host}, an address made from this server's IP. If this server is lost, a rebuilt one gets a new IP, your servers can't find it, and each must be joined again. Move to your own domain below: then a rebuild only needs its DNS record moved.`,
		)
	}
	if (f.backup === undefined) {
		// Unknown: never a warning that may be false.
	} else if (!f.backup?.storage) {
		out.push(
			"Stackstead's own backup is not set. If this server is lost, there is nothing to rebuild it from. Choose a storage under Its own backup. Once State says Covered, save the recovery kit somewhere other than this server.",
		)
	} else if (f.backup.state === 'none') {
		out.push(
			'Stackstead does not have a complete backup. See Its own backup for its state. Get the recovery kit once State says Covered.',
		)
	} else if (f.backup.state === 'late' || f.backup.state === 'failing') {
		out.push(
			`Stackstead's own backup is ${f.backup.state === 'late' ? 'late' : 'failing'}: a rebuild would come from an older point. See Stackstead's own backup.`,
		)
	}
	return out
}

/** The warning, at the top of the control server's settings; nothing when a rebuild would work. */
export function RebuildReadiness({ host }: { host: string }) {
	const backup = useQuery({
		queryKey: ['platform-backup'],
		queryFn: () =>
			api<{ coverage: { state: CoverageState }; storage: unknown | null }>('/api/v1/instance/backup'),
	})
	if (backup.isPending) return null
	const facts: RebuildFacts = {
		host,
		backup: backup.data
			? { state: backup.data.coverage.state, storage: backup.data.storage != null }
			: undefined,
	}
	const risks = rebuildRisks(facts)
	if (risks.length === 0) return null
	return (
		<div className="mb-6">
			<Problem
				tone="warn"
				title="If this server were lost, it couldn't be rebuilt as it is"
				cause={
					<ul className="grid gap-1.5">
						{risks.map((r) => (
							<li key={r}>{r}</li>
						))}
					</ul>
				}
			/>
		</div>
	)
}
