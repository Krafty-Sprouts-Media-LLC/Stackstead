// The app standard on an app's page (docs/superpowers/specs/2026-11-22-app-
// standard-design.md, section 6): what only the app can change to run the
// Stackstead way (its To do, ticked off as it is reshaped), and what it keeps
// that is not the Stackstead way (its exceptions). Shows nothing when there
// is neither.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/api/client'
import { Panel } from '@/components/kit'
import { Checkbox } from '@/components/ui/checkbox'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'

type Note = { id: string; kind: 'todo' | 'exception'; text: string; doneAt: string | null }

export function ProjectStandard({
	ws,
	projectId,
	canTick,
}: {
	ws: string
	projectId: string
	canTick: boolean
}) {
	const key = ['projects', ws, projectId, 'notes']
	const qc = useQueryClient()
	const q = useQuery({
		queryKey: key,
		queryFn: () =>
			api<{ notes: Note[] }>(`/api/v1/workspaces/${ws}/projects/${projectId}/notes`).then((r) => r.notes),
	})
	const tick = useMutation({
		mutationFn: ({ id, done }: { id: string; done: boolean }) =>
			api(`/api/v1/workspaces/${ws}/notes/${id}`, { method: 'PUT', body: { done } }),
		onSuccess: () => qc.invalidateQueries({ queryKey: key }),
	})
	const notes = q.data ?? []
	const todo = notes.filter((n) => n.kind === 'todo')
	const exceptions = notes.filter((n) => n.kind === 'exception')
	if (notes.length === 0) return null
	const left = todo.filter((n) => !n.doneAt).length
	return (
		<Panel
			title="The Stackstead way"
			note={todo.length ? `${left} of ${todo.length} to do` : undefined}
			hint="What only the app can change to run the Stackstead way. Stackstead never changes the app's code."
		>
			<div className="grid gap-3 text-[13.5px]">
				{exceptions.map((n) => (
					<p key={n.id} className="flex items-start gap-2 text-warn-ink">
						<Icon name="triangle-alert" className="mt-0.5 size-4 shrink-0" />
						<span>{n.text}</span>
					</p>
				))}
				{todo.length > 0 && (
					<ul className="grid gap-2" aria-label="To do">
						{todo.map((n) => (
							<li key={n.id} className="flex items-start gap-2.5">
								<Checkbox
									id={`note-${n.id}`}
									checked={!!n.doneAt}
									disabled={!canTick || tick.isPending}
									onCheckedChange={(on) => tick.mutate({ id: n.id, done: !!on })}
									className="mt-0.5"
								/>
								<label htmlFor={`note-${n.id}`} className={cn(n.doneAt && 'text-ink-3 line-through')}>
									{n.text}
								</label>
							</li>
						))}
					</ul>
				)}
			</div>
		</Panel>
	)
}
