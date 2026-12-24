// The Stackstead way's offer of the workspace's mail (Phase 10, mail): one
// card per part that sets its own SMTP mail settings, when the workspace has
// a key for apps. Keep records an exception; Use the workspace's mail lists
// the variables it removes, removes only those at the next deploy, and turns
// the switch on.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { Confirm, useLast } from '@/components/confirm'
import { Panel } from '@/components/panel'
import { Button } from '@/components/ui/button'

/** GET …/projects/{id}/mail-offers. */
export type MailOffer = { serviceId: string; part: string; words: string; remove: string[] }

export function MailOffers({
	ws,
	projectId,
	canChange,
}: {
	ws: string
	projectId: string
	canChange: boolean
}) {
	const qc = useQueryClient()
	const key = ['mail-offers', ws, projectId]
	const q = useQuery({
		queryKey: key,
		queryFn: () =>
			api<{ offers: MailOffer[] }>(`/api/v1/workspaces/${ws}/projects/${projectId}/mail-offers`).then(
				(r) => r.offers,
			),
	})
	const [using, setUsing] = useState<MailOffer | null>(null)
	const shown = useLast(using)
	const refresh = () => {
		qc.invalidateQueries({ queryKey: key })
		qc.invalidateQueries({ queryKey: ['projects', ws] })
	}
	const keep = async (o: MailOffer) => {
		try {
			await api(`/api/v1/workspaces/${ws}/services/${o.serviceId}/mail/keep`, { method: 'POST' })
			toast.success('Kept as an exception')
			refresh()
		} catch (e) {
			toast.error('Not kept', { description: e instanceof Error ? e.message : String(e) })
		}
	}
	const offers = q.data ?? []
	if (offers.length === 0) return null
	return (
		<Panel label="Mail" title="Mail" match="way-block">
			<div className="px-5.5 pb-5.5 max-page:px-4">
				<p className="mb-3 text-more text-ink-3">
					Mail set up once for the workspace, instead of in each app.
				</p>
				<ul className="grid gap-3" aria-label="Mail">
					{offers.map((o) => (
						<li key={o.serviceId} className="rounded-lg border px-4 py-3">
							<p>{o.words}</p>
							{canChange && (
								<div className="mt-2.5 flex flex-wrap gap-2">
									<Button size="sm" onClick={() => setUsing(o)}>
										Use the workspace’s mail
									</Button>
									<Button size="sm" variant="outline" onClick={() => void keep(o)}>
										Keep
									</Button>
								</div>
							)}
						</li>
					))}
					<Confirm
						open={using !== null}
						onOpenChange={(o) => !o && setUsing(null)}
						destructive={false}
						title="Use the workspace’s mail"
						desc={
							<>
								At its next deploy this removes {shown?.remove.join(', ')} from {shown?.part} and fills the
								workspace’s mail settings instead. Nothing else changes.
							</>
						}
						action="Use the workspace’s mail"
						onConfirm={async () => {
							if (!using) return
							await api(`/api/v1/workspaces/${ws}/services/${using.serviceId}/mail/use`, { method: 'POST' })
							toast.success('The workspace’s mail is on', { description: 'Takes effect at its next deploy.' })
							setUsing(null)
							refresh()
						}}
					/>
				</ul>
			</div>
		</Panel>
	)
}
