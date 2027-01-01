// The rules an admin turned off for one thing each, with the way to turn each back on (#2325): a rule
// turned off on an alert was shown nowhere afterwards. Shared by the workspace's Alerts and an app's;
// nothing is drawn while none is off.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type Mute, mutesQuery, unmuteRule } from '@/api/alerts'
import { FormError } from '@/auth/layout'
import { Panel } from '@/components/panel'
import { Button } from '@/components/ui/button'
import { kindName } from '@/routes/alerts/ended'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** The rules turned off; `project` and `env` keep those of one app's copy. */
export function MutedRules({ project, env }: { project?: string; env?: string }) {
	const w = useCurrentWorkspace()
	const q = useQuery(mutesQuery(w.id))
	const qc = useQueryClient()
	const on = useMutation({
		mutationFn: (m: Mute) => unmuteRule(w.id, m.kind, m.subjectId),
		onSuccess: () => qc.invalidateQueries({ queryKey: ['alerts', w.id] }),
	})
	const list = (q.data ?? []).filter(
		(m) => !project || (m.projectId === project && (!env || m.environmentId === env)),
	)
	if (list.length === 0) return null
	return (
		<Panel title="Rules turned off" count={list.length} match="muted">
			<ul className="m-0 list-none p-0">
				{list.map((m) => (
					<li
						key={`${m.kind} ${m.subjectId}`}
						className="flex items-center gap-3 border-t border-line px-5.5 py-3 @max-dash-m/page:px-4"
					>
						<span className="grid min-w-0 flex-1">
							<b className="text-ui font-name">{kindName(m.kind)}</b>
							<small className="text-note wrap-anywhere text-ink-3">{m.name}</small>
						</span>
						{atLeast(w.role, 'admin') && (
							<Button
								size="sm"
								variant="outline"
								disabled={on.isPending}
								aria-label={`Turn on ${kindName(m.kind)} for ${m.name}`}
								onClick={() => on.mutate(m)}
							>
								Turn on
							</Button>
						)}
					</li>
				))}
			</ul>
			{on.error && (
				<div className="px-5.5 pb-3 @max-dash-m/page:px-4">
					<FormError>{on.error.message}</FormError>
				</div>
			)}
		</Panel>
	)
}
