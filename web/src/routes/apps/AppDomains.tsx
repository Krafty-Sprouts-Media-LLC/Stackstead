// An app's domains in one list, v6 (redesign/v6 apps.js tabDomains): every
// address of the app's parts in the environment, with the part it reaches,
// what DNS says and the certificate's state. Adding a domain still happens in
// the part's own section below until the part picker is removed.
import { useQueries } from '@tanstack/react-query'
import { Empty } from '@/components/empty'
import { Section } from '@/components/section'
import { CertStatus, DnsStatus } from '@/routes/apps/part/settings/words'
import { type Address, addressesQuery } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

/** The app's parts, for the list: a part's id and name. */
export function AppDomains({ parts }: { parts: { id: string; name: string }[] }) {
	const w = useCurrentWorkspace()
	const results = useQueries({ queries: parts.map((p) => addressesQuery(w.id, p.id)) })
	if (parts.length === 0) return <Empty title="No parts yet." />
	if (results.some((r) => r.isPending)) return <p className="text-ink-2">Reading the addresses…</p>
	const rows = parts.flatMap((p, i) =>
		(results[i].data ?? []).map((a: Address) => ({ part: p.name, address: a })),
	)
	if (rows.length === 0) return <Empty title="No addresses yet." />
	return (
		<Section
			title="Its addresses"
			count={rows.length}
			hint="Each address reaches one part. Its certificate renews by itself."
		>
			<ul className="divide-y divide-line">
				{rows.map(({ part, address: a }) => (
					<li
						key={a.kind === 'own' ? a.id : a.host}
						className="grid gap-1 py-2.5 sm:flex sm:items-baseline sm:justify-between sm:gap-4"
					>
						<span className="min-w-0 break-all font-medium">{a.host}</span>
						<span className="text-note text-ink-3">{part}</span>
						{a.kind === 'own' ? (
							<span className="flex flex-wrap items-baseline gap-3 text-ui">
								<DnsStatus dns={a.dns} />
								<CertStatus cert={a.cert} dns={a.dns} />
							</span>
						) : (
							<span className="text-note text-ink-3">{a.note}</span>
						)}
					</li>
				))}
			</ul>
		</Section>
	)
}
