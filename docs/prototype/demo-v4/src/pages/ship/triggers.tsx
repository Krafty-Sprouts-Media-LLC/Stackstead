// Trigger log (Deployments tab): every request to deploy this service, from
// the dashboard, CI, registry watching, a rollback or a promote, with what
// Stackstead did about it and why, linking to the deployment when there is one.
import { A, Panel, SimpleTable, Status, type Tone } from '../../components/kit'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { depHref } from './common'
import { type Outcome, triggersOf, useShip } from './store'

const OUT: Record<Outcome, Tone> = { deployed: 'ok', 'nothing new': 'idle', ignored: 'idle', failed: 'err', queued: 'run' }

/** Links a URL inside a reason without changing the words. */
function Reason({ text }: { text: string }) {
	const m = text.match(/https?:\/\/\S+?(?=\)|$|\s)/)
	if (!m) return <>{text}</>
	const i = text.indexOf(m[0])
	return (
		<>
			{text.slice(0, i)}
			<a href={m[0]} target="_blank" rel="noreferrer" className="break-all underline decoration-border underline-offset-2 hover:decoration-foreground" onClick={(e) => e.stopPropagation()}>
				{m[0]}
			</a>
			{text.slice(i + m[0].length)}
		</>
	)
}

export function TriggerLog({ s }: { s: Service }) {
	const { ws, wsId } = useApp()
	const st = useShip()
	const rows = triggersOf(st, wsId, s, ws)
	const known = new Set(ws.deployments.map((d) => d.id))
	return (
		<Panel
			className="mt-5"
			title="Trigger log"
			hint="Every request to deploy, and what happened to it. Requests that changed nothing are listed too, with the reason."
			pad={false}
		>
			<div className="overflow-x-auto">
				<SimpleTable
					rows={rows}
					empty={`Nothing has asked to deploy ${s.name} yet. Deploys from the dashboard, CI, registry watching, rollbacks and promotes are listed here.`}
					cols={[
						{ h: 'At', cell: (t) => <span className="whitespace-nowrap">{t.at}</span> },
						{ h: 'Source', cell: (t) => t.source },
						{ h: 'Outcome', cell: (t) => <Status tone={OUT[t.outcome]}>{t.outcome}</Status> },
						{
							h: 'Reason',
							cell: (t) => (
								<span className="block max-w-[520px] text-[13px]">
									<Reason text={t.reason} />
									{t.dep && known.has(t.dep) && (
										<>
											{' '}
											<A to={depHref({ id: t.dep, svc: s.id })} className="font-mono text-[12px] whitespace-nowrap">
												{t.dep}
											</A>
										</>
									)}
								</span>
							),
						},
					]}
				/>
			</div>
		</Panel>
	)
}
