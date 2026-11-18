// One move from Dokploy (redesign/v3/import-dokploy-2.html). The page follows
// the move: the SSH line and the server's identity for each Dokploy server,
// the report before anything moves, copying and checking, switching one
// service at a time with its DNS records, and letting Dokploy go. It polls
// every 5 seconds while something copies or switches. There is no switching
// back: Dokploy keeps running untouched, and where a domain points is the
// owner's choice.
import { useQuery } from '@tanstack/react-query'
import { type Move, moveQuery } from '@/api/imports'
import { A, PageHeader } from '@/components/kit'
import { useWorkspace } from '@/workspace'
import { Finish } from './steps/Finish'
import { Hosts } from './steps/Hosts'
import { Moving } from './steps/Moving'
import { Report } from './steps/Report'

/** Whether every service is switched or left behind. */
export const settled = (m: Move) =>
	m.items.some((i) => i.serviceId) &&
	m.items.every((i) => !i.serviceId || i.state === 'switched' || i.state === 'stays')

export function ImportPage({ id }: { id: string }) {
	const w = useWorkspace()
	const ws = w?.id ?? ''
	const q = useQuery({ ...moveQuery(ws, id), enabled: !!ws })
	const m = q.data
	if (q.error) return <PageHeader title="Moving in from Dokploy" desc={q.error.message} />
	if (!m) return null
	const confirmed = m.hosts.length > 0 && m.hosts.every((h) => h.confirmedAt)
	const title = m.projectName ?? 'A move from Dokploy'
	return (
		<div className="mx-auto max-w-5xl space-y-4">
			<PageHeader
				crumb={
					<A to="/w/$ws/imports" params={{ ws }}>
						Moving in from Dokploy
					</A>
				}
				title={title}
				desc={`From Dokploy ${m.version} at ${m.dokployUrl}${m.targetAddress ? `, to ${m.targetAddress}` : ''}.`}
			/>
			{m.state === 'finished' ? (
				<Finish ws={ws} m={m} />
			) : m.state === 'cancelled' ? (
				<p className="text-[13px]">This move was cancelled; its keys are forgotten.</p>
			) : (
				<>
					{(!confirmed || m.state === 'connected') && <Hosts ws={ws} m={m} />}
					{confirmed && m.state === 'planned' && <Report ws={ws} m={m} />}
					{m.state === 'copying' && <Moving ws={ws} m={m} />}
					{m.state === 'copying' && settled(m) && <Finish ws={ws} m={m} />}
				</>
			)}
		</div>
	)
}
