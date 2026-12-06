// Trigger log, v6 (a part's Deployments tab; first drawn as demo v4 triggers.tsx): every request to
// deploy this service or its deploy group, from the dashboard, CI, registry
// watching, a rollback or a promote, with what Stackstead did and why,
// linking to the deployment when there is one. Requests that changed
// nothing are listed too, with the reason.
import { useQuery } from '@tanstack/react-query'
import type { Service } from '@/api/apps'
import { FormError } from '@/auth/layout'
import type { DotTone } from '@/components/dot'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Table } from '@/components/table'
import { Button } from '@/components/ui/button'
import { when, whenExact } from '@/lib/format'
import { TRIGGER_WORD, triggersQuery } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

const OUTCOME: Record<string, DotTone> = {
	deployed: 'ok',
	'nothing new': 'off',
	ignored: 'off',
	failed: 'err',
	queued: 'run',
}

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/** The trigger log of a service; onOpen opens a deployment it started. */
export function TriggerLog({ s, onOpen }: { s: Service; onOpen?: (deploymentId: string) => void }) {
	const w = useCurrentWorkspace()
	const q = useQuery(triggersQuery(w.id, s.id))
	return (
		<Section
			title="Trigger log"
			hint="Every request to deploy, and what happened to it. Requests that changed nothing are listed too, with the reason. A registry check that finds nothing new keeps one line, with the time of the last check. The last 500 are kept."
		>
			{q.isPending ? (
				<p role="status" className="text-ink-2">
					Looking at the trigger log…
				</p>
			) : q.isError ? (
				<div className="grid justify-items-start gap-2">
					<FormError>{q.error.message}</FormError>
					<Button size="sm" variant="outline" onClick={() => q.refetch()}>
						Try again
					</Button>
				</div>
			) : (
				<Table
					label="Trigger log"
					rows={q.data}
					rowKey={(t) => t.id}
					empty={`Nothing has asked to deploy ${s.name} yet. Deploys from the dashboard, CI, registry watching, rollbacks and promotes are listed here.`}
					cols={[
						{
							id: 'at',
							h: 'At',
							cell: (t) => (
								<span className="whitespace-nowrap" title={whenExact(t.at)}>
									{when(t.at)}
								</span>
							),
						},
						{ id: 'src', h: 'Source', cell: (t) => TRIGGER_WORD[t.source] ?? cap(t.source) },
						{
							id: 'out',
							h: 'Outcome',
							cell: (t) => <StateWord tone={OUTCOME[t.outcome] ?? 'off'}>{cap(t.outcome)}</StateWord>,
						},
						{
							id: 'why',
							h: 'Reason',
							cell: (t) => (
								<span className="block max-w-130 text-ui">
									<Linked text={t.reason} />
									{t.deploymentId && onOpen && (
										<>
											{' '}
											<button
												type="button"
												className="text-note whitespace-nowrap underline decoration-line-strong underline-offset-2 hover:decoration-ink"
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
			)}
		</Section>
	)
}

/**
 * Text with its web addresses as links (#124): a CI deploy's reason ends with
 * the run that asked for it. Only http and https addresses become links.
 */
export function Linked({ text }: { text: string }) {
	const parts = text.split(/(https?:\/\/[^\s)]+)/g)
	return (
		<>
			{parts.map((p, i) =>
				/^https?:\/\//.test(p) ? (
					<a
						// biome-ignore lint/suspicious/noArrayIndexKey: the pieces never move
						key={i}
						href={p}
						target="_blank"
						rel="noreferrer"
						className="underline decoration-line-strong underline-offset-2 hover:decoration-ink"
					>
						{p}
					</a>
				) : (
					p
				),
			)}
		</>
	)
}
