// One move from Dokploy, v6 (redesign/v3/import-dokploy-2.html). The page
// follows the move: the SSH line and the server's identity for each Dokploy
// server, the report before anything moves, copying and checking, switching
// one service at a time with its DNS records, and letting Dokploy go. It
// polls every 5 seconds while something copies or switches. There is no
// switching back: Dokploy keeps running untouched, and where a domain points
// is the owner's choice. The way back to all moves is the shell's breadcrumb.
import { useQuery } from '@tanstack/react-query'
import { type Move, moveQuery } from '@/api/imports'
import { Finish } from '@/screens/imports/steps/Finish'
import { Hosts } from '@/screens/imports/steps/Hosts'
import { Moving } from '@/screens/imports/steps/Moving'
import { Report } from '@/screens/imports/steps/Report'
import { useWorkspace } from '@/workspace'

/** Whether every service is switched or left behind. */
export const settled = (m: Move) =>
	m.items.some((i) => i.serviceId) &&
	m.items.every((i) => !i.serviceId || i.state === 'switched' || i.state === 'stays')

export function ImportPage({ id }: { id: string }) {
	const w = useWorkspace()
	const ws = w?.id ?? ''
	const q = useQuery({ ...moveQuery(ws, id), enabled: !!ws })
	const m = q.data
	if (q.error)
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="text-title font-semibold tracking-tight">Moving in from Dokploy</h1>
				<p className="mt-1.5 text-ink-2">{q.error.message}</p>
			</div>
		)
	if (!m) return null
	const confirmed = m.hosts.length > 0 && m.hosts.every((h) => h.confirmedAt)
	const title = m.projectName ?? 'A move from Dokploy'
	return (
		<div className="mx-auto grid max-w-270 gap-10 py-3">
			<header className="min-w-0">
				<h1 className="text-title font-semibold tracking-tight break-words">{title}</h1>
				<p className="mt-1.5 text-ink-2 break-words">
					{`From Dokploy ${m.version} at ${m.dokployUrl}${m.targetAddress ? `, to ${m.targetAddress}` : ''}.`}
				</p>
			</header>
			{m.state === 'finished' ? (
				<Finish ws={ws} m={m} />
			) : m.state === 'cancelled' ? (
				<p className="text-ink-2">This move was cancelled; its keys are forgotten.</p>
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
