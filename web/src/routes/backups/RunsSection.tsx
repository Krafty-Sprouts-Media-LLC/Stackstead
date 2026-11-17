// Backups, Runs (redesign/v3/backup-runs.html): every backup, newest first,
// with the reason one failed. An admin can keep a restore point for good, so
// retention never removes it.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { type BackupRun, backupsPath, PART_LABEL, post, runsQuery } from '@/api/backups'
import { Panel, SimpleTable, Status, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { ago, gb } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const RUN: Record<BackupRun['status'], [Tone, string]> = {
	queued: ['idle', 'Waiting'],
	running: ['run', 'Running'],
	succeeded: ['ok', 'Done'],
	failed: ['err', 'Failed'],
	skipped: ['warn', 'Skipped'],
}

/** The runs list, for the area or one service. */
export function RunsTable({
	service,
	limit = 100,
	onRestore,
}: {
	service?: string
	limit?: number
	/** Offers Restore on each point that still exists. */
	onRestore?: (r: BackupRun) => void
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const runs = useQuery(runsQuery(w.id, { service, limit }))
	const admin = atLeast(w.role, 'admin')
	const keep = useMutation({
		mutationFn: (r: BackupRun) => post(`${backupsPath(w.id)}/runs/${r.id}/keep`, { keep: !r.kept }),
		onSuccess: (_, r) => {
			toast.success(r.kept ? 'It follows its policy again.' : 'Kept for good: retention never removes it.')
			qc.invalidateQueries({ queryKey: ['backups', w.id] })
		},
		onError: (e) => toast.error(e.message),
	})
	if (runs.isError)
		return <p className="px-5 py-4 text-ink-2">The runs could not be read. {runs.error.message}</p>
	return (
		<div className="overflow-x-auto">
			<SimpleTable
				rows={runs.data ?? []}
				rowKey={(r) => r.id}
				empty="No backups yet. The first runs within a minute of a storage passing its test."
				cols={[
					{
						id: 'when',
						h: 'When',
						cell: (r) => <span title={r.queuedAt}>{ago(r.finishedAt ?? r.queuedAt)}</span>,
					},
					...(service
						? []
						: [
								{
									id: 'service',
									h: 'Service',
									cell: (r: BackupRun) => <span className="font-medium">{r.service}</span>,
								},
							]),
					{ id: 'part', h: 'Part', cell: (r) => PART_LABEL[r.part] ?? r.part },
					{ id: 'storage', h: 'Storage', cell: (r) => r.storage },
					{
						id: 'status',
						h: 'State',
						cell: (r) => (
							<div className="flex flex-wrap items-center gap-1.5">
								<Status tone={RUN[r.status][0]}>{RUN[r.status][1]}</Status>
								{r.trigger === 'manual' && <span className="text-[12px] text-ink-3">by hand</span>}
								{r.trigger === 'undo' && <span className="text-[12px] text-ink-3">undo point</span>}
								{r.kept && <span className="text-[12px] text-ink-3">kept for good</span>}
							</div>
						),
					},
					{ id: 'size', h: 'Added', cell: (r) => (r.status === 'succeeded' ? gb(r.bytes) : '') },
					{
						id: 'why',
						h: 'Reason',
						className: 'max-w-[28rem]',
						cell: (r) => (
							<span className="line-clamp-2 text-[12.5px] text-ink-2" title={r.reason}>
								{r.reason}
							</span>
						),
					},
					...(onRestore
						? [
								{
									id: 'restore',
									h: '',
									className: 'text-right',
									cell: (r: BackupRun) =>
										r.status === 'succeeded' && r.snapshotId && r.part !== 'settings' ? (
											<Button size="sm" variant="outline" onClick={() => onRestore(r)}>
												Restore
											</Button>
										) : null,
								},
							]
						: []),
					...(admin
						? [
								{
									id: 'keep',
									h: '',
									className: 'text-right',
									cell: (r: BackupRun) =>
										r.status === 'succeeded' && r.snapshotId && r.trigger !== 'undo' ? (
											<Button
												size="sm"
												variant="ghost"
												disabled={keep.isPending}
												onClick={() => keep.mutate(r)}
											>
												{r.kept ? 'Stop keeping' : 'Keep for good'}
											</Button>
										) : null,
								},
							]
						: []),
				]}
			/>
		</div>
	)
}

export function RunsSection() {
	return (
		<Panel title="Runs" note="Every backup of every part to every storage, newest first." pad={false}>
			<RunsTable />
		</Panel>
	)
}
