// A MariaDB or MySQL database held stopped because bringing in its old data failed (#2327), on the app's
// Overview: why, and Import again. The deploy and Add an app both send people here for it.
import { useMutation, useQueries, useQueryClient } from '@tanstack/react-query'
import type { MapPart } from '@/api/app-map'
import { api } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Warning } from '@/components/warning'
import { wsPath } from '@/routes/services/queries'

/** A database's latest import run, as GET .../services/{id}/import answers it. */
type Import = { run: null | { state: 'running' | 'passed' | 'failed'; reason: string } }

/** One warning for each database of the app whose import failed; nothing while there is none. */
export function ImportHeld({ ws, parts, admin }: { ws: string; parts: MapPart[]; admin: boolean }) {
	const held = parts.filter(
		(p) =>
			p.kind === 'database' && (p.engine === 'mariadb' || p.engine === 'mysql') && p.status !== 'running',
	)
	const runs = useQueries({
		queries: held.map((p) => ({
			queryKey: ['import', ws, p.id],
			queryFn: () => api<Import>(`${wsPath(ws)}/services/${p.id}/import`),
			// A run under way is followed to its end.
			refetchInterval: (q: { state: { data?: Import } }) =>
				q.state.data?.run?.state === 'running' ? 2000 : (false as const),
		})),
	})
	return held.map((p, i) => {
		const run = runs[i].data?.run
		return run?.state === 'failed' ? (
			<Held key={p.id} ws={ws} id={p.id} name={p.name} reason={run.reason} admin={admin} />
		) : null
	})
}

function Held({
	ws,
	id,
	name,
	reason,
	admin,
}: {
	ws: string
	id: string
	name: string
	reason: string
	admin: boolean
}) {
	const qc = useQueryClient()
	const again = useMutation({
		mutationFn: () => api(`${wsPath(ws)}/services/${id}/import/again`, { method: 'POST' }),
		onSuccess: () => qc.invalidateQueries({ queryKey: ['import', ws, id] }),
	})
	return (
		<Warning
			tone="warn"
			title={`${name} is held: its old data was not brought in`}
			cause={
				again.error?.message ??
				`${reason} The old data is not changed. Put that right, then import again${admin ? '' : ' (an admin can)'}.`
			}
		>
			{admin && (
				<Button size="sm" variant="outline" disabled={again.isPending} onClick={() => again.mutate()}>
					Import again
				</Button>
			)}
		</Warning>
	)
}
