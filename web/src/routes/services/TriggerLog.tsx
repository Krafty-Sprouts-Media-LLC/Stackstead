// Trigger log (Deployments tab, demo v4 triggers.tsx): every request to
// deploy this service or its deploy group, from the dashboard, CI, registry
// watching, a rollback or a promote, with what Stackstead did and why,
// linking to the deployment when there is one. Requests that changed
// nothing are listed too, with the reason.
import { useQuery } from '@tanstack/react-query'
import type { Service } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { Panel, SimpleTable, Status, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { when } from '@/lib/format'
import { useCurrentWorkspace } from '@/workspace'
import { TRIGGER_WORD, triggersQuery } from './queries'

const OUTCOME: Record<string, Tone> = {
	deployed: 'ok',
	'nothing new': 'idle',
	ignored: 'idle',
	failed: 'err',
	queued: 'run',
}

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/** The trigger log of a service; onOpen opens a deployment it started. */
export function TriggerLog({ s, onOpen }: { s: Service; onOpen?: (deploymentId: string) => void }) {
	const w = useCurrentWorkspace()
	const q = useQuery(triggersQuery(w.id, s.id))
	return (
		<Panel
			className="mt-5"
			title="Trigger log"
			hint="Every request to deploy, and what happened to it. Requests that changed nothing are listed too, with the reason. The last 500 are kept."
			pad={false}
		>
			{q.isPending ? (
				<Skeleton className="m-4 h-16" role="status" aria-label="Loading the trigger log" />
			) : q.isError ? (
				<div className="space-y-2 p-4">
					<FormError>{q.error.message}</FormError>
					<Button size="sm" variant="outline" onClick={() => q.refetch()}>
						Try again
					</Button>
				</div>
			) : (
				<div className="overflow-x-auto">
					<SimpleTable
						rows={q.data}
						rowKey={(t) => t.id}
						empty={`Nothing has asked to deploy ${s.name} yet. Deploys from the dashboard, CI, registry watching, rollbacks and promotes are listed here.`}
						cols={[
							{ id: 'at', h: 'At', cell: (t) => <span className="whitespace-nowrap">{when(t.at)}</span> },
							{ id: 'src', h: 'Source', cell: (t) => TRIGGER_WORD[t.source] ?? cap(t.source) },
							{
								id: 'out',
								h: 'Outcome',
								cell: (t) => <Status tone={OUTCOME[t.outcome] ?? 'idle'}>{cap(t.outcome)}</Status>,
							},
							{
								id: 'why',
								h: 'Reason',
								cell: (t) => (
									<span className="block max-w-[520px] text-[13px]">
										{t.reason}
										{t.deploymentId && onOpen && (
											<>
												{' '}
												<button
													type="button"
													className="text-[12px] whitespace-nowrap underline decoration-border underline-offset-2 hover:decoration-foreground"
													onClick={() => t.deploymentId && onOpen(t.deploymentId)}
												>
													See the deployment
												</button>
											</>
										)}
									</span>
								),
							},
						]}
					/>
				</div>
			)}
		</Panel>
	)
}
