// A part's backup runs, newest first, with the reason one failed. An
// admin can keep a restore point for good, so retention never removes it.
// Shown in an app's line on Backups and on a database's Backups tab.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { type BackupRun, backupsPath, PART_LABEL, post, runsQuery } from '@/api/backups'
import type { DotTone } from '@/components/dot'
import { StateWord } from '@/components/state'
import { type Col, Table } from '@/components/table'
import { Button } from '@/components/ui/button'
import { ago, size, whenExact } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'

export const RUN: Record<BackupRun['status'], [DotTone, string]> = {
	queued: ['off', 'Waiting'],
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
	if (runs.isError) return <p className="text-ink-2">The runs could not be read. {runs.error.message}</p>
	if (!runs.data) return <p className="text-ink-2">Looking at the runs…</p>
	const cols: Col<BackupRun>[] = [
		{
			id: 'when',
			h: 'When',
			cell: (r) => (
				<span title={whenExact(r.finishedAt ?? r.queuedAt)} className="whitespace-nowrap">
					{ago(r.finishedAt ?? r.queuedAt)}
				</span>
			),
		},
	]
	if (!service)
		cols.push({ id: 'service', h: 'Service', cell: (r) => <span className="font-medium">{r.service}</span> })
	cols.push(
		{ id: 'part', h: 'Part', cell: (r) => PART_LABEL[r.part] ?? r.part },
		// Never broken mid-name on a narrow screen (#1948).
		{ id: 'storage', h: 'Storage', cell: (r) => <span className="whitespace-nowrap">{r.storage}</span> },
		{
			id: 'status',
			h: 'State',
			cell: (r) => (
				<div className="flex flex-wrap items-center gap-1.5">
					<StateWord tone={RUN[r.status][0]}>{RUN[r.status][1]}</StateWord>
					{r.trigger === 'manual' && <span className="text-note text-ink-3">by hand</span>}
					{r.trigger === 'undo' && <span className="text-note text-ink-3">undo point</span>}
					{r.kept && <span className="text-note text-ink-3">kept for good</span>}
				</div>
			),
		},
		{
			id: 'size',
			h: 'Added',
			cell: (r) =>
				r.status === 'succeeded' ? (
					<span className="whitespace-nowrap tabular-nums">{size(r.bytes)}</span>
				) : (
					''
				),
		},
		{
			id: 'why',
			h: 'Reason',
			className: 'max-w-112',
			cell: (r) => (
				<span className="line-clamp-2 text-note text-ink-2" title={r.reason}>
					{r.reason}
				</span>
			),
		},
	)
	if (onRestore)
		cols.push({
			id: 'restore',
			h: <span className="sr-only">Restore</span>,
			className: 'text-right',
			cell: (r) =>
				r.status === 'succeeded' && r.snapshotId && r.part !== 'settings' ? (
					<Button size="sm" variant="outline" onClick={() => onRestore(r)}>
						Restore
					</Button>
				) : null,
		})
	if (admin)
		cols.push({
			id: 'keep',
			h: <span className="sr-only">Keep</span>,
			className: 'text-right',
			cell: (r) =>
				r.status === 'succeeded' && r.snapshotId && r.trigger !== 'undo' ? (
					<Button size="sm" variant="ghost" disabled={keep.isPending} onClick={() => keep.mutate(r)}>
						{r.kept ? 'Stop keeping' : 'Keep for good'}
					</Button>
				) : null,
		})
	return (
		<Table
			label="Runs"
			rows={runs.data}
			rowKey={(r) => r.id}
			empty="No backups yet. The first runs within a minute of a storage passing its test."
			cols={cols}
		/>
	)
}
