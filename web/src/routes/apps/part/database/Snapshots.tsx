// The snapshots a PostgreSQL part keeps from before each deploy's release
// step (GET .../databases/{id}/snapshots), shown with the part's backups
// (ruling 2026-11-24: a database's own snapshots live with its app's part).
// Restoring one is database.restore_snapshot: owners and admins, high risk,
// confirmed by typing the database's name, exactly as on a deployment's page.
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, useLast } from '@/components/confirm'
import { Section } from '@/components/section'
import { Table } from '@/components/table'
import { Button } from '@/components/ui/button'
import { when } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** One kept snapshot (internal/databases Snapshot). */
export type Snapshot = {
	id: string
	deploymentId: string | null
	takenAt: string
	size: number
	pgVersion: string
	commit?: string
}

const MB = 1024 ** 2
const size = (b: number) =>
	b >= 1024 * MB ? `${(b / (1024 * MB)).toFixed(1)} GB` : `${Math.max(1, Math.round(b / MB))} MB`

/** A database part's snapshots from before its deploys, with Restore for owners and admins. */
export function SnapshotsSection({ id, name }: { id: string; name: string }) {
	const w = useCurrentWorkspace()
	const admin = atLeast(w.role, 'admin')
	const snaps = useQuery({
		queryKey: ['snapshots', w.id, id],
		queryFn: async () =>
			(await api<{ snapshots: Snapshot[] }>(`/api/v1/workspaces/${w.id}/databases/${id}/snapshots`))
				.snapshots,
	})
	const [restoring, setRestoring] = useState<Snapshot | null>(null)
	const last = useLast(restoring)
	const [rollback, setRollback] = useState(false)

	return (
		<Section
			title="Snapshots before deploys"
			note="Taken just before each deploy's release step, so a bad migration can be undone."
		>
			{snaps.isError ? (
				<FormError>{snaps.error.message}</FormError>
			) : !snaps.data ? (
				<p role="status" className="text-ink-2">
					Looking at its snapshots…
				</p>
			) : (
				<Table
					label={`Snapshots of ${name}`}
					rows={snaps.data}
					rowKey={(s) => s.id}
					empty="No snapshots yet. One is taken before the release step of each deploy."
					cols={[
						{ id: 'at', h: 'Taken', cell: (s) => when(s.takenAt) },
						{
							id: 'commit',
							h: 'Before',
							cell: (s) => <span className="font-mono text-note">{s.commit || 'a deploy'}</span>,
						},
						{ id: 'size', h: 'Size', cell: (s) => <span className="tabular-nums">{size(s.size)}</span> },
						{
							id: 'actions',
							h: <span className="sr-only">Actions</span>,
							className: 'text-right',
							cell: (s) =>
								admin && (
									<Button size="sm" variant="outline" onClick={() => setRestoring(s)}>
										Restore
									</Button>
								),
						},
					]}
				/>
			)}
			{admin && (
				<Confirm
					open={!!restoring}
					onOpenChange={(o) => {
						if (!o) {
							setRestoring(null)
							setRollback(false)
						}
					}}
					title={`Restore ${name}?`}
					desc={
						<>
							<span className="block">{`The parts linked to it stop while it restores, in one transaction: a restore that fails changes nothing. It goes back to how it was at ${last ? when(last.takenAt) : ''}, just before that release step. Changes since then are lost.`}</span>
							{last?.deploymentId && (
								<label className="mt-3 flex items-center gap-2 text-ink">
									<input type="checkbox" checked={rollback} onChange={(e) => setRollback(e.target.checked)} />
									Also roll the app back to the version before that deploy
								</label>
							)}
						</>
					}
					action="Restore"
					typed={name}
					onConfirm={async () => {
						if (!last) return
						await api(`/api/v1/workspaces/${w.id}/snapshots/${last.id}/restore`, {
							method: 'POST',
							body: { confirm: name, rollbackApp: rollback && !!last.deploymentId },
						})
						toast.success(`Restoring ${name}. Activity says when it is done.`)
					}}
				/>
			)}
		</Section>
	)
}
