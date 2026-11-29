// When a server's helper could not reach the control server at its new address
// (#882): one v6 problem row on its Overview. The helper keeps working through
// the old address, so nothing is lost, but the row says what to check before the
// old address goes away. The same row, in other words, when the address that
// worked stops working and the helper is on its last resort (#955).
import type { Server } from '@/api/types'
import { Problem } from '@/components/problem'
import type { Software } from '@/routes/servers/parts'

/** The host and port in an address such as wss://panel.example.com:7443/connect. */
export function hostPort(address: string): string {
	try {
		return new URL(address).host
	} catch {
		return address
	}
}

/** The problem row, or nothing while the helper uses the address it was told. */
export function HelperLinkProblem({ s }: { s: Server & Software }) {
	const l = s.helperLink
	if (!l || s.status !== 'online') return null
	const wanted = hostPort(l.wanted)
	const using = hostPort(l.using)
	if (l.lastResort) {
		return (
			<div className="mt-6">
				<Problem
					tone="warn"
					title={`${s.name} cannot reach the control server at ${wanted}`}
					cause={
						<>
							This server’s helper used to connect through {wanted}, but that stopped working, so it is
							connected through the older address {using}, which it keeps for times like this. Nothing is lost
							and its apps keep running. Check that {wanted} still points to the control server, that a proxy
							such as Cloudflare’s is turned off for it (the helper port does not pass through one), and that
							this server can reach it on that port. The helper tries again every few minutes and this note
							goes away by itself.
							{l.why && <small className="mt-1 block text-note text-ink-3">{l.why}</small>}
						</>
					}
				/>
			</div>
		)
	}
	return (
		<div className="mt-6">
			<Problem
				tone="warn"
				title={`${s.name} could not reach the control server at its new address`}
				cause={
					<>
						The control server moved to {wanted}, but this server’s helper could not connect there, so it is
						connected through the old address {using}. Nothing is lost and its apps keep running. If the old
						address stops working, this server would be cut off until it is fixed. Check that {wanted} points
						to the control server and that this server can reach it on that port. The helper tries again every
						few minutes and this note goes away by itself.
						{l.why && <small className="mt-1 block text-note text-ink-3">{l.why}</small>}
					</>
				}
			/>
		</div>
	)
}
