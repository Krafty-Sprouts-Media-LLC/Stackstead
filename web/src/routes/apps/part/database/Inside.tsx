// Look inside a PostgreSQL database (Phase 9 database tools,
// compare-phase9-database-v1.html piece 2): a side panel opened from the
// part panel. Its tables, largest first; a question in SQL that only reads,
// with its limits said; and for owners, changes for 15 minutes after a
// snapshot, each statement tried first so the button says how many rows it
// changes. Answers stay in this panel and are never recorded.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import {
	askInside,
	type ChangesStart,
	type ChangeTry,
	changesQuery,
	endChanges,
	type InsideAnswer,
	insideTablesQuery,
	pingChanges,
	runChange,
	startChanges,
	tryChange,
} from '@/api/inside'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Textarea } from '@/components/ui/textarea'
import { clock, size } from '@/lib/format'

/** "612,004 rows", or "about 4,210,377 rows" from PostgreSQL's estimate. */
function rowsWords(n: number, estimated: boolean) {
	return `${estimated ? 'about ' : ''}${n.toLocaleString('en-US')} ${n === 1 ? 'row' : 'rows'}`
}

/** A question's answer as a table, or the database's words. */
function Answer({ a }: { a: InsideAnswer }) {
	if (a.error) {
		return <p className="mt-2 rounded-lg bg-err-soft px-3 py-2 text-note text-err-ink">{a.error}</p>
	}
	const rows = a.rows ?? []
	return (
		<div className="mt-2">
			{a.columns && (
				<div className="max-h-72 overflow-auto rounded-lg bg-sunken">
					<table className="w-full font-mono text-tag break-normal">
						<thead>
							<tr>
								{a.columns.map((c, i) => (
									// biome-ignore lint/suspicious/noArrayIndexKey: columns can share a name
									<th key={i} className="px-2 py-1 text-left font-medium text-ink-3">
										{c}
									</th>
								))}
							</tr>
						</thead>
						<tbody>
							{rows.map((r, i) => (
								// biome-ignore lint/suspicious/noArrayIndexKey: an answer's rows have no id
								<tr key={i} className="border-t border-line">
									{r.map((v, j) => (
										// biome-ignore lint/suspicious/noArrayIndexKey: cells follow the columns
										<td key={j} className="whitespace-pre px-2 py-1">
											{v ?? <span className="text-ink-3">NULL</span>}
										</td>
									))}
								</tr>
							))}
						</tbody>
					</table>
				</div>
			)}
			<p className="mt-1 text-note text-ink-3">
				{a.rowCount} {a.rowCount === 1 ? 'row' : 'rows'}, {a.ms} ms
				{a.truncated && '. Stopped at the limit; there is more.'}
			</p>
		</div>
	)
}

/** The tables, largest first. */
function Tables({ ws, id }: { ws: string; id: string }) {
	const q = useQuery(insideTablesQuery(ws, id))
	if (q.isPending) return <p className="text-note text-ink-3">Reading its tables…</p>
	if (q.isError) return <p className="text-note text-err-ink">{q.error.message}</p>
	if (q.data.tables.length === 0) return <p className="text-note text-ink-3">No tables yet.</p>
	return (
		<table className="w-full text-ui">
			<tbody>
				{q.data.tables.map((t) => (
					<tr key={t.name} className="border-t border-line first:border-t-0">
						<td className="py-1 font-mono">{t.name}</td>
						<td className="py-1 text-right tabular-nums text-ink-2">{size(t.sizeBytes)}</td>
						<td className="py-1 text-right tabular-nums text-ink-2">{rowsWords(t.rows, t.estimated)}</td>
					</tr>
				))}
			</tbody>
		</table>
	)
}

/** One question that only reads. */
function Ask({ ws, id }: { ws: string; id: string }) {
	const [sql, setSql] = useState('')
	const ask = useMutation({ mutationFn: () => askInside(ws, id, sql) })
	return (
		<div>
			<p className="mt-4 text-note font-medium text-ink-2">Ask in SQL</p>
			<Textarea
				aria-label="Ask in SQL"
				className="mt-1 font-mono"
				rows={3}
				value={sql}
				onChange={(e) => setSql(e.target.value)}
				placeholder="SELECT status, count(*) FROM tasks GROUP BY status;"
			/>
			<div className="mt-1.5 flex items-center justify-between gap-3">
				<span className="text-note text-ink-3">
					Only reads. Stops after 30 seconds or 1,000 rows. Recorded in Activity.
				</span>
				<Button size="sm" disabled={!sql.trim() || ask.isPending} onClick={() => ask.mutate()}>
					Run
				</Button>
			</div>
			{ask.isError && <p className="mt-2 text-note text-err-ink">{ask.error.message}</p>}
			{ask.data && <Answer a={ask.data} />}
		</div>
	)
}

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
	const edit = (v: string) => {
		setSql(v)
		setTried(null)
		setTable('')
	}
	const attempt = useMutation({ mutationFn: () => tryChange(ws, id, sql), onSuccess: setTried })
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
					<Button size="sm" disabled={!sql.trim() || attempt.isPending} onClick={() => attempt.mutate()}>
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
function ChangeData({ ws, id, owner, mysql }: { ws: string; id: string; owner: boolean; mysql?: boolean }) {
	const qc = useQueryClient()
	const state = useQuery(changesQuery(ws, id))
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
			<p className="mt-4 text-note text-ink-2">
				{w.openedBy} is changing data until {clock(w.until)}.
			</p>
		)
	}
	if (!owner) return null
	if (w) {
		return (
			<div className="mt-4 rounded-lg px-3 py-2.5 ring-1 ring-warn">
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
				<Change ws={ws} id={id} refresh={refresh} mysql={mysql} />
			</div>
		)
	}
	return (
		<div className="mt-4">
			<div className="flex items-center justify-between gap-3">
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

/** The Look inside side panel. `title` names the database, as "Telema’s PostgreSQL". */
export function InsidePanel({
	ws,
	id,
	title,
	owner,
	open,
	onOpenChange,
	mysql,
}: {
	ws: string
	id: string
	title: string
	owner: boolean
	/** MariaDB or MySQL: Change data only, as their tables and questions are not read here (decision 0020). */
	mysql?: boolean
	open: boolean
	onOpenChange: (open: boolean) => void
}) {
	const state = useQuery({ ...changesQuery(ws, id), enabled: open })
	const changing = !!state.data?.window?.mine
	return (
		<Sheet open={open} onOpenChange={onOpenChange}>
			<SheetContent side="right" className="w-full sm:max-w-xl">
				<SheetHeader>
					<SheetTitle>Inside {title}</SheetTitle>
					<SheetDescription>
						{changing ? 'Changes allowed' : mysql ? 'Change data' : 'Reading only'}
					</SheetDescription>
				</SheetHeader>
				{open && (
					<div className="min-h-0 flex-1 overflow-y-auto px-4 pb-6">
						{!mysql && (
							<>
								<p className="text-note font-medium text-ink-2">Tables, largest first</p>
								<div className="mt-1">
									<Tables ws={ws} id={id} />
								</div>
								<Ask ws={ws} id={id} />
							</>
						)}
						<ChangeData ws={ws} id={id} owner={owner} mysql={mysql} />
					</div>
				)}
			</SheetContent>
		</Sheet>
	)
}
