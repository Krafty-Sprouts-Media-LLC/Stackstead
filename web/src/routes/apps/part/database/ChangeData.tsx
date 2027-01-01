// Change data, under a database's tables on the app's Database page (Phase 9
// database tools, compare-phase9-database-v1.html piece 2; #2467): for owners,
// changes for 15 minutes after a snapshot, each statement tried first so the
// button says how many rows it changes. Everyone else sees who is changing data.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import {
	type ChangesStart,
	type ChangeTry,
	changesQuery,
	endChanges,
	pingChanges,
	runChange,
	startChanges,
	tryChange,
} from '@/api/inside'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { clock, size } from '@/lib/format'

/** "Too large for a snapshot (12 GB). Going back would use last night's backup, from 02:00." */
function tooLargeWords(s: { sizeBytes: number; backupAt: string | null }) {
	const back = s.backupAt
		? `Going back would use its newest backup, from ${clock(s.backupAt)}.`
		: 'It has no backup yet, so there would be no going back.'
	return `Too large for a snapshot (${size(s.sizeBytes)}). ${back}`
}

/** Changes while they are allowed to this owner: try, then run. */
function Change({
	ws,
	id,
	refresh,
	mysql,
}: {
	ws: string
	id: string
	refresh: () => void
	mysql?: boolean
}) {
	const [sql, setSql] = useState('')
	const [tried, setTried] = useState<ChangeTry | null>(null)
	const [table, setTable] = useState('')
	// What is in the box now: an answer about an earlier text says nothing of it (#2318).
	const now = useRef('')
	const edit = (v: string) => {
		now.current = v
		setSql(v)
		setTried(null)
		setTable('')
	}
	const attempt = useMutation({
		mutationFn: (asked: string) => tryChange(ws, id, asked),
		onSuccess: (r, asked) => {
			if (asked === now.current) setTried(r)
		},
	})
	const run = useMutation({
		mutationFn: () => runChange(ws, id, sql, tried?.needsTableName ? table : undefined),
		onSuccess: (r) => {
			if (r.error) return
			toast.success(`Changed ${r.rowsAffected} ${r.rowsAffected === 1 ? 'row' : 'rows'}`)
			edit('')
			refresh()
		},
	})
	const ready = tried && !tried.error
	const named = !tried?.needsTableName || table.trim() !== ''
	const n = tried?.rowsAffected ?? 0
	return (
		<div className="mt-3">
			<Textarea
				aria-label="Change in SQL"
				className="font-mono"
				rows={3}
				value={sql}
				onChange={(e) => edit(e.target.value)}
				placeholder={
					mysql
						? "UPDATE wp_posts SET post_status = 'draft' WHERE ID = 42;"
						: "UPDATE tasks SET status = 'done' WHERE id = 42;"
				}
			/>
			{tried?.needsTableName && !tried.error && (
				<div className="mt-2">
					<p className="text-note text-warn-ink">
						This changes every row of {tried.table}. Type the table’s name to go on.
					</p>
					<Input
						aria-label="The table’s name"
						className="mt-1 font-mono"
						value={table}
						onChange={(e) => setTable(e.target.value)}
						placeholder={tried.table}
					/>
				</div>
			)}
			<div className="mt-1.5 flex items-center justify-between gap-3">
				<span className="text-note text-ink-3">
					{mysql
						? 'One INSERT, UPDATE, DELETE or REPLACE at a time. Tried first, then rolled back, to count the rows. Recorded in Activity.'
						: 'Tried first, then undone, to count the rows. Recorded in Activity.'}
				</span>
				{ready ? (
					<Button
						size="sm"
						variant="destructive"
						disabled={!named || run.isPending}
						onClick={() => run.mutate()}
					>
						Change {n} {n === 1 ? 'row' : 'rows'}
					</Button>
				) : (
					<Button size="sm" disabled={!sql.trim() || attempt.isPending} onClick={() => attempt.mutate(sql)}>
						Try
					</Button>
				)}
			</div>
			{attempt.isError && <p className="mt-2 text-note text-err-ink">{attempt.error.message}</p>}
			{tried?.error && (
				<p className="mt-2 rounded-lg bg-err-soft px-3 py-2 text-note text-err-ink">{tried.error}</p>
			)}
			{run.isError && <p className="mt-2 text-note text-err-ink">{run.error.message}</p>}
			{run.data?.error && (
				<p className="mt-2 rounded-lg bg-err-soft px-3 py-2 text-note text-err-ink">{run.data.error}</p>
			)}
		</div>
	)
}

/** Change data: owners allow it for 15 minutes after a snapshot (PostgreSQL) or a fresh backup (MariaDB, MySQL). */
export function ChangeData({
	ws,
	id,
	owner,
	mysql,
}: {
	ws: string
	id: string
	owner: boolean
	mysql?: boolean
}) {
	const qc = useQueryClient()
	const state = useQuery(changesQuery(ws, id))
	/** A change made shows in the tables and rows above, which are read again. */
	const changed = () => void qc.invalidateQueries({ queryKey: ['services', ws, id, 'inside'] })
	const refresh = () => void qc.invalidateQueries({ queryKey: changesQuery(ws, id).queryKey })
	const [asked, setAsked] = useState<Extract<ChangesStart, { tooLarge: true }> | null>(null)
	const [noPlan, setNoPlan] = useState(false)
	const start = useMutation({
		mutationFn: (goOn: boolean) => startChanges(ws, id, goOn),
		onSuccess: (r) => {
			setAsked(r.tooLarge ? r : null)
			setNoPlan(!!r.noBackup)
			if (!r.tooLarge && !r.noBackup) refresh()
		},
	})
	const end = useMutation({ mutationFn: () => endChanges(ws, id), onSuccess: refresh })
	const w = state.data?.window ?? null
	const mine = !!w?.mine
	// The page says it is still open; when it closes, the changes end.
	useEffect(() => {
		if (!mine) return
		const t = setInterval(() => void pingChanges(ws, id).catch(() => {}), 30_000)
		return () => clearInterval(t)
	}, [mine, ws, id])

	if (w && !mine) {
		return (
			<p className="rounded-card border border-line bg-surface px-5.5 py-4 text-note text-ink-2 shadow-panel max-page:px-4">
				{w.openedBy} is changing data until {clock(w.until)}.
			</p>
		)
	}
	if (!owner) return null
	if (w) {
		return (
			<div className="rounded-card bg-surface px-5.5 py-4 shadow-panel ring-1 ring-warn max-page:px-4">
				<div className="flex items-center justify-between gap-3">
					<span className="text-ui font-medium">
						Changes allowed until {clock(w.until)} ·{' '}
						{mysql
							? 'Activity says whether it was backed up first'
							: w.snapshotAt
								? `snapshot taken ${clock(w.snapshotAt)}`
								: 'no snapshot (too large)'}
					</span>
					<Button size="sm" variant="outline" disabled={end.isPending} onClick={() => end.mutate()}>
						End now
					</Button>
				</div>
				<Change ws={ws} id={id} refresh={changed} mysql={mysql} />
			</div>
		)
	}
	return (
		<div className="rounded-card border border-line bg-surface px-5.5 py-4 shadow-panel max-page:px-4">
			<div className="flex items-center justify-between gap-3 max-sm:flex-wrap">
				<span className="text-ui">
					Change data
					<br />
					<span className="text-note text-ink-3">
						{mysql
							? 'Owners only. Takes a backup first, then allows changes for 15 minutes, one INSERT, UPDATE, DELETE or REPLACE at a time; schema changes are for the Terminal. A change to every row needs the table’s name typed.'
							: 'Owners only. Takes a snapshot first, then allows changes for 15 minutes. A change to every row needs the table’s name typed.'}
					</span>
				</span>
				{!asked && !noPlan && (
					<Button
						size="sm"
						variant="outline"
						className="shrink-0"
						disabled={start.isPending}
						onClick={() => start.mutate(false)}
					>
						{start.isPending
							? mysql
								? 'Taking a backup…'
								: 'Taking a snapshot…'
							: 'Allow changes for 15 minutes'}
					</Button>
				)}
			</div>
			{asked && (
				<div className="mt-2 rounded-lg bg-warn-soft px-3 py-2.5">
					<p className="text-note text-warn-ink">{tooLargeWords(asked)}</p>
					<div className="mt-2 flex gap-2">
						<Button size="sm" variant="outline" disabled={start.isPending} onClick={() => start.mutate(true)}>
							Go on without a snapshot
						</Button>
						<Button size="sm" variant="ghost" onClick={() => setAsked(null)}>
							Stop
						</Button>
					</div>
				</div>
			)}
			{noPlan && (
				<div className="mt-2 rounded-lg bg-warn-soft px-3 py-2.5">
					<p className="text-note text-warn-ink">
						It follows no backup plan, so no backup can be taken first and there would be no going back.
					</p>
					<div className="mt-2 flex gap-2">
						<Button size="sm" variant="outline" disabled={start.isPending} onClick={() => start.mutate(true)}>
							Go on without a backup
						</Button>
						<Button size="sm" variant="ghost" onClick={() => setNoPlan(false)}>
							Stop
						</Button>
					</div>
				</div>
			)}
			{start.isError && <p className="mt-2 text-note text-err-ink">{start.error.message}</p>}
		</div>
	)
}
