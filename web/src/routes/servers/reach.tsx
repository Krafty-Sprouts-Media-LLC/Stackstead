// When visitors cannot reach a server on ports 80 and 443 (#455): one v6
// problem row on its Overview, with the likely cause first and what to do for
// each of the three causes in order, without a terminal. When Stackstead's web
// proxy is not running, Restart it is the fix, as an action in Activity.
import { RotateCwIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import type { Server } from '@/api/types'
import { ProblemStrip } from '@/components/problem-strip'
import { Button } from '@/components/ui/button'
import { closedPorts, type Reach, type Software } from '@/routes/servers/parts'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** The likely cause in one sentence, as the alert says it. */
export function reachCause(name: string, r: Reach, s: Software): string {
	if (r.cause === 'proxy')
		return `Cause: Stackstead’s web proxy is not running on ${name}, so nothing answers visitors.`
	if (r.cause === 'server-firewall')
		return `Likely cause: ${name}’s own firewall${s.firewall?.kind ? ` (${s.firewall.kind})` : ''} closes them. Stackstead opens only ufw by itself.`
	return `Likely cause: a firewall at your provider. Nothing came back on ${closedPorts(r)}, and the server’s own firewall looks open.`
}

/** The problem row, or nothing while visitors get through. */
export function ReachProblem({ s }: { s: Server & Software }) {
	const w = useCurrentWorkspace()
	const [busy, setBusy] = useState(false)
	const r = s.reach
	if (!r || r.reached || s.status !== 'online') return null
	const restart = async () => {
		setBusy(true)
		try {
			await api(`/api/v1/workspaces/${w.id}/servers/${s.id}/proxy/restart`, { method: 'POST' })
			toast.success(`Restarting the web proxy on ${s.name}. Activity says when it is back.`)
		} catch (e) {
			toast.error(e instanceof Error ? e.message : 'The web proxy could not be restarted.')
		} finally {
			setBusy(false)
		}
	}
	return (
		<div className="grid gap-2.5">
			<ProblemStrip
				tone={r.serves ? 'err' : 'warn'}
				title={`${s.name} does not answer from outside on ${closedPorts(r)}`}
				cause={
					<>
						{r.serves
							? 'Its apps keep running, but nobody can open their addresses. '
							: 'No app on it has an address yet, but the first one will not be reachable. '}
						{reachCause(s.name, r, s)}
					</>
				}
			>
				{r.cause === 'proxy' && atLeast(w.role, 'developer') && (
					<Button size="sm" onClick={restart} disabled={busy}>
						<RotateCwIcon data-icon="inline-start" />
						Restart it
					</Button>
				)}
			</ProblemStrip>
			<ol className="list-decimal space-y-1 pl-9 text-ink-2">
				<li>
					<b className="font-medium text-ink">Your provider’s firewall.</b> In your provider’s control panel,
					allow incoming TCP 80 and 443 (and UDP 443) to {s.name}.
				</li>
				<li>
					<b className="font-medium text-ink">The server’s own firewall.</b> Stackstead opens ufw by itself
					when its helper starts. Another firewall (firewalld, nftables) needs 80 and 443 allowed there.
				</li>
				<li>
					<b className="font-medium text-ink">Stackstead’s web proxy.</b> If it is not running, this page
					offers Restart it.
				</li>
			</ol>
		</div>
	)
}
