// A database's own numbers on its part panel (Phase 9 database tools,
// compare-phase9-database-v1.html, piece 1 and 4): read from PostgreSQL or
// Redis themselves, never the container's. PostgreSQL shows connections
// against the most allowed, queries a second, size with this week's growth,
// how much is answered from memory, and where its time went in the last 24
// hours; Redis its keys, memory against its limit, how often a key is found,
// and keys pushed out today. Nothing read yet says so, never zeros.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { type DatabaseEngine, serviceMetricsQuery, statementsQuery, turnOnStatements } from '@/api/observe'
import { Button } from '@/components/ui/button'
import { size } from '@/lib/format'

/** A number with its label, as the part panel's other numbers. */
function Num({ label, value, of, note }: { label: string; value: string; of?: string; note?: string }) {
	return (
		<div>
			<p className="text-note text-ink-3">{label}</p>
			<p className="text-lg font-semibold tabular-nums">
				{value}
				{of && <span className="text-note font-normal text-ink-3"> {of}</span>}
			</p>
			{note && <p className="text-note text-ink-3">{note}</p>}
		</div>
	)
}

/** Whole numbers with separators; a small rate keeps one decimal. */
function count(n: number): string {
	return n < 10 && !Number.isInteger(n) ? n.toFixed(1) : Math.round(n).toLocaleString('en-US')
}

/** "48 of 128 MB": both in the limit's unit. */
function memOf(used: number, max: number): [string, string] {
	const unit = size(max).split(' ')[1]
	const div = 1024 ** ['bytes', 'KB', 'MB', 'GB', 'TB'].indexOf(unit)
	const v = used / div
	return [v < 10 ? v.toFixed(1) : String(Math.round(v)), `of ${size(max)}`]
}

/** "+60 MB this week", or what it shrank by. */
function growth(bytes: number): string {
	return `${bytes >= 0 ? '+' : '−'}${size(Math.abs(bytes))} this week`
}

function PostgresNumbers({ e }: { e: DatabaseEngine }) {
	const l = e.latest
	return (
		<div className="grid gap-5 sm:grid-cols-4">
			<Num
				label="Connections"
				value={l.connections == null ? '—' : count(l.connections)}
				of={l.max_connections == null ? undefined : `of ${count(l.max_connections)}`}
			/>
			<Num label="Queries a second" value={l.queries_per_s == null ? '—' : count(l.queries_per_s)} />
			<Num
				label="Size"
				value={l.size_bytes == null ? '—' : size(l.size_bytes)}
				note={e.growthWeekBytes == null ? undefined : growth(e.growthWeekBytes)}
			/>
			<Num
				label="Answered from memory"
				value={l.cache_hit_pct == null ? '—' : `${Math.floor(l.cache_hit_pct)}%`}
			/>
		</div>
	)
}

function RedisNumbers({ e }: { e: DatabaseEngine }) {
	const l = e.latest
	const [used, of] =
		l.mem_used == null
			? ['—', undefined]
			: l.mem_max
				? memOf(l.mem_used, l.mem_max)
				: [size(l.mem_used), undefined]
	return (
		<div className="grid gap-5 sm:grid-cols-4">
			<Num label="Keys" value={l.keys == null ? '—' : count(l.keys)} />
			<Num label="Memory used" value={used} of={of} />
			<Num label="Found when asked" value={l.hit_pct == null ? '—' : `${Math.round(l.hit_pct)}%`} />
			<Num label="Pushed out today" value={e.evictedDay == null ? '—' : count(e.evictedDay)} />
		</div>
	)
}

/** The three statements with the most time in the last 24 hours, or Turn on. */
function TimeGoes({ ws, id, admin }: { ws: string; id: string; admin: boolean }) {
	const qc = useQueryClient()
	const q = useQuery({ ...statementsQuery(ws, id), enabled: !!ws })
	const on = useMutation({
		mutationFn: () => turnOnStatements(ws, id),
		onSuccess: () => {
			toast.success('Turned on', { description: 'The database restarts once, for a few seconds.' })
			void qc.invalidateQueries({ queryKey: ['services', ws, id, 'statements'] })
		},
		onError: (err: Error) => toast.error(err.message),
	})
	if (!q.data) return null
	return (
		<div className="mt-3.5">
			<p className="text-note text-ink-3">Where its time goes, last 24 hours</p>
			{!q.data.on ? (
				<div className="mt-1.5 flex flex-wrap items-center gap-3 text-note">
					{admin ? (
						<>
							<Button size="sm" variant="outline" disabled={on.isPending} onClick={() => on.mutate()}>
								Turn on
							</Button>
							<span className="text-ink-3">Restarts the database once, for a few seconds.</span>
						</>
					) : (
						<span className="text-ink-3">Not tracked yet. An admin or owner can turn it on.</span>
					)}
				</div>
			) : q.data.statements.length === 0 ? (
				<p className="mt-1.5 text-note text-ink-3">
					Nothing yet. Its slowest statements show within the hour.
				</p>
			) : (
				<ul className="mt-1.5 grid gap-1">
					{q.data.statements.map((s, i) => (
						<li key={s.query} className="flex items-center gap-3 text-note">
							<code className="min-w-0 flex-1 truncate rounded-md bg-sunken px-2 py-0.5 font-mono text-ink-2">
								{s.query}
							</code>
							<span className="w-20 shrink-0 text-right tabular-nums">
								{Math.round(s.sharePct)}%{i === 0 ? ' of time' : ''}
							</span>
							{s.wholeTable ? (
								<span className="w-36 shrink-0 text-warn-ink">reads the whole table</span>
							) : (
								<span className="w-36 shrink-0 tabular-nums text-ink-3">
									{s.msPerCall < 10 ? s.msPerCall.toFixed(1).replace(/\.0$/, '') : Math.round(s.msPerCall)} ms
									each
								</span>
							)}
						</li>
					))}
				</ul>
			)}
		</div>
	)
}

/** A database part's own numbers. `redis` picks Redis's; `admin` may turn on statements. */
export function DatabaseNumbers({
	ws,
	id,
	redis,
	statements = !redis,
	admin,
}: {
	ws: string
	id: string
	redis: boolean
	/** Where its time goes: PostgreSQL's statements, not MariaDB's or MySQL's. */
	statements?: boolean
	admin: boolean
}) {
	const m = useQuery({ ...serviceMetricsQuery(ws, id, '1h'), enabled: !!ws, refetchInterval: 60_000 })
	const e = m.data?.engine
	return (
		<div className="mt-3.5">
			{m.data && !e ? (
				<p className="text-note text-ink-3">Its numbers show once it is running.</p>
			) : e ? (
				redis ? (
					<RedisNumbers e={e} />
				) : (
					<PostgresNumbers e={e} />
				)
			) : null}
			{statements && <TimeGoes ws={ws} id={id} admin={admin} />}
		</div>
	)
}
