// An app's Database page (redesign/v10-refresh database.js databaseView10, the choice at the top from
// redesign/app-settings database47; #2467): every database of the app across the top, then its tables
// beside the one chosen, as Rows, Structure or SQL. PostgreSQL and ClickHouse, reading only: the database
// itself refuses a change (internal/agent dbquery.go, chquery.go). Rows are the table's first 500, sorted
// and searched here; SQL asks anything else. For owners, Change data is under it (PostgreSQL, MariaDB and
// MySQL). What was asked is recorded in Activity; answers stay on this page.
import { useMutation, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import type { MapPart } from '@/api/app-map'
import { askInside, type InsideAnswer, type InsideTable, insideTablesQuery } from '@/api/inside'
import { copy } from '@/components/copy'
import { Empty } from '@/components/empty'
import { FindBox } from '@/components/find-box'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Amount } from '@/components/panel'
import { partHref } from '@/components/part-pick'
import { Seg } from '@/components/seg'
import { SidePanel } from '@/components/side-panel'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { size } from '@/lib/format'
import { ChangeData } from '@/routes/apps/part/database/ChangeData'
import { canLookInside, engineName } from '@/routes/apps/part/database/look'
import { PartBar, partSays } from '@/routes/apps/part-bar'

/** How many rows Rows reads, and how many one page of a grid shows. */
const FIRST = 500
const PAGE = 25

const SELECT = 'h-9 max-w-full min-w-0 rounded-lg bg-surface px-2.75 text-ui text-ink shadow-edge'

const plural = (n: number, one: string) => `${n.toLocaleString('en-US')} ${n === 1 ? one : `${one}s`}`

/** "612,004 rows", or "about 4,210,377 rows" from the database's own estimate. */
const rowsWords = (t: InsideTable) => `${t.estimated ? 'about ' : ''}${plural(t.rows, 'row')}`

const COMPACT = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })

export function AppDatabase({
	ws,
	app,
	parts,
	part,
	href,
	terminalHref,
	developer,
	owner,
}: {
	ws: string
	/** The app's name. */
	app: string
	parts: MapPart[]
	/** The part in the address (?part=). */
	part?: string
	/** This page's address, and the Terminal's, with the environment shown. */
	href: string
	terminalHref: string
	developer: boolean
	owner: boolean
}) {
	const list = parts.filter((p) => canLookInside(p, developer, owner))
	const chosen = list.find((p) => p.name === part || p.id === part) ?? list[0]
	if (!chosen)
		return (
			<Empty
				title="No database to look inside"
				text={`${app} has no PostgreSQL or ClickHouse database that Stackstead runs. Owners can also change the data of a MariaDB or MySQL one here.`}
			/>
		)
	const kind = canLookInside(chosen, developer, owner)
	return (
		<div data-match="database" className="grid min-w-0 grid-cols-1 gap-5 max-page:gap-3.5">
			<PartBar
				app={app}
				parts={list}
				current={chosen.id}
				href={(p) => partHref(href, p?.name)}
				all={false}
				says={(p) => {
					const s = partSays(p)
					return s.tone === 'ok' ? { ...s, text: engineName(p.engine) } : s
				}}
				bare
			/>
			{kind === 'my' ? (
				<p className="rounded-card border border-line bg-surface px-5.5 py-4 text-ink-2 shadow-panel max-page:px-4">
					To read the tables of {chosen.name}, use its{' '}
					<Go href={partHref(terminalHref, chosen.name)} className="text-brand hover:underline">
						Terminal
					</Go>
					: {engineName(chosen.engine)} opens there.
				</p>
			) : (
				<Browser key={chosen.id} ws={ws} id={chosen.id} name={chosen.name} />
			)}
			{kind !== 'ch' && (
				<ChangeData key={`${chosen.id}-change`} ws={ws} id={chosen.id} owner={owner} mysql={kind === 'my'} />
			)}
		</div>
	)
}

type Mode = 'rows' | 'structure' | 'sql'

/** One database: its tables, and the one chosen. */
function Browser({ ws, id, name }: { ws: string; id: string; name: string }) {
	const q = useQuery(insideTablesQuery(ws, id))
	const [find, setFind] = useState('')
	const [picked, setPicked] = useState<string>()
	const [mode, setMode] = useState<Mode>('rows')
	const [sql, setSql] = useState<string>()
	if (q.isPending)
		return (
			<p role="status" className="text-ink-3">
				Reading its tables…
			</p>
		)
	if (q.isError)
		return (
			<div
				role="alert"
				className="grid justify-items-start gap-3 rounded-card border border-line bg-surface px-5.5 py-4 shadow-panel max-page:px-4"
			>
				<p className="text-err-ink">{q.error.message}</p>
				<Button size="sm" variant="outline" disabled={q.isFetching} onClick={() => q.refetch()}>
					Try again
				</Button>
			</div>
		)
	const tables = q.data.tables
	const table = tables.find((t) => t.name === picked) ?? tables[0]
	const shown = tables.filter((t) => t.name.toLowerCase().includes(find.trim().toLowerCase()))
	// "shop." before every name says nothing in the narrow list: it is left out there.
	const first = tables[0]?.name ?? ''
	const lead = first.slice(0, first.indexOf('.') + 1)
	const same = lead && tables.every((t) => t.name.startsWith(lead)) ? lead.length : 0
	// A database with no table yet can still be asked in SQL.
	const view = table ? mode : 'sql'
	const example = table ? `SELECT * FROM ${fromOf(table)} LIMIT 100;` : 'SELECT 1;'
	return (
		<section
			aria-label={`Inside ${name}`}
			className="grid min-w-0 grid-cols-db overflow-hidden rounded-card border border-line bg-surface shadow-panel max-page:rounded-13 @max-dm7/page:grid-cols-1"
		>
			<div className="min-w-0 border-r border-line bg-side px-3 py-5 @max-dm7/page:hidden">
				<h2 className="mx-1.5 mb-3.75 flex items-center gap-2.25 text-h2 font-panel tracking-panel">
					Tables <Amount>{tables.length}</Amount>
				</h2>
				{tables.length > 0 && (
					<FindBox label="Find a table" value={find} onChange={setFind} className="mb-3 w-full" />
				)}
				<ul aria-label="Tables" className="scroll-thin max-h-db overflow-y-auto">
					{shown.map((t) => (
						<li key={t.name}>
							<button
								type="button"
								aria-pressed={t === table}
								onClick={() => setPicked(t.name)}
								className="mb-0.5 flex min-h-9.5 w-full items-center gap-2.25 rounded-8 px-2.5 text-left text-ui text-ink-2 hover:bg-fill aria-pressed:bg-brand-soft aria-pressed:font-semibold aria-pressed:text-brand"
							>
								<span className="min-w-0 flex-1 truncate" title={t.name}>
									{t.name.slice(same)}
								</span>
								<small className="text-fine tabular-nums">{COMPACT.format(t.rows)}</small>
							</button>
						</li>
					))}
				</ul>
				{shown.length === 0 && (
					<p className="px-1.5 text-note text-ink-3">
						{tables.length ? 'No table by that name.' : 'No tables yet.'}
					</p>
				)}
			</div>
			<div className="min-w-0">
				{tables.length > 0 && (
					<div className="hidden px-4 pt-4 @max-dm7/page:block">
						<select
							aria-label="Table"
							value={table?.name}
							onChange={(e) => setPicked(e.target.value)}
							className={`${SELECT} w-full`}
						>
							{tables.map((t) => (
								<option key={t.name} value={t.name}>
									{t.name} · {rowsWords(t)}
								</option>
							))}
						</select>
					</div>
				)}
				<div className="flex flex-wrap items-center justify-between gap-3 px-5.5 pt-4.5 pb-3.75 @max-dm7/page:px-4">
					<div className="min-w-0">
						<h2 className="text-h2 leading-snug font-panel tracking-panel wrap-anywhere">
							{table ? table.name : 'No tables yet'}
						</h2>
						{table && (
							<p className="text-note text-ink-3">
								{[
									rowsWords(table),
									table.columns && plural(table.columns.length, 'column'),
									size(table.sizeBytes),
								]
									.filter(Boolean)
									.join(' · ')}
							</p>
						)}
					</div>
					<div className="flex flex-wrap items-center gap-3">
						<span className="inline-flex items-center gap-1.25 text-note font-medium text-ok-ink">
							<Glyph name="lock" size="sm" />
							Reading only
						</span>
						{table && (
							<Seg
								label="Show"
								small
								value={mode}
								onChange={setMode}
								options={[
									['rows', 'Rows'],
									['structure', 'Structure'],
									['sql', 'SQL'],
								]}
							/>
						)}
					</div>
				</div>
				{table && view === 'rows' && <Rows key={table.name} ws={ws} id={id} table={table} />}
				{table && view === 'structure' && <Structure table={table} />}
				{view === 'sql' && (
					<Ask ws={ws} id={id} table={table} sql={sql ?? example} onSql={setSql} example={example} />
				)}
			</div>
		</section>
	)
}

/** The table as SQL names it; helpers before 3.3.0 give only its name. */
const fromOf = (t: InsideTable) => t.from ?? t.name

/** The table's first rows. Reading them is a question like any other, so Activity has it once. */
function Rows({ ws, id, table }: { ws: string; id: string; table: InsideTable }) {
	const sql = `SELECT * FROM ${fromOf(table)} LIMIT ${FIRST}`
	const q = useQuery({
		queryKey: ['services', ws, id, 'inside', 'rows', sql],
		queryFn: () => askInside(ws, id, sql),
		// Read once, and again only when asked: each reading is recorded and costs the database work.
		staleTime: Number.POSITIVE_INFINITY,
		retry: false,
	})
	const [find, setFind] = useState('')
	const [by, setBy] = useState('')
	if (q.isPending)
		return (
			<p role="status" className="px-5.5 pb-6 text-ink-3">
				Reading its rows…
			</p>
		)
	const wrong = q.isError ? q.error.message : q.data.error
	if (wrong || !q.data)
		return (
			<div role="alert" className="grid justify-items-start gap-3 px-5.5 pb-6">
				<p className="text-err-ink">{wrong}</p>
				<Button size="sm" variant="outline" disabled={q.isFetching} onClick={() => q.refetch()}>
					Try again
				</Button>
			</div>
		)
	const cols = q.data.columns ?? []
	const part = !!q.data.truncated || q.data.rowCount >= FIRST
	return (
		<>
			<div className="flex flex-wrap items-center gap-2.25 px-5.5 pb-4 @max-dm7/page:px-4">
				<FindBox label="Search rows" value={find} onChange={setFind} />
				<select aria-label="Search in" value={by} onChange={(e) => setBy(e.target.value)} className={SELECT}>
					<option value="">All columns</option>
					{cols.map((c) => (
						<option key={c} value={c}>
							{c}
						</option>
					))}
				</select>
				<Button size="sm" variant="ghost" disabled={q.isFetching} onClick={() => q.refetch()}>
					<Glyph name="refresh" size="sm" />
					Read again
				</Button>
			</div>
			<Grid
				a={q.data}
				table={table}
				find={find}
				by={by}
				of={part ? `the first ${plural(q.data.rowCount, 'row')}` : undefined}
			/>
			{part && (
				<p className="border-t border-line px-5.5 py-3 text-note text-ink-3 @max-dm7/page:px-4">
					Search and sort look at these rows only. Ask in SQL for the rest.
				</p>
			)}
		</>
	)
}

/** The table's columns. */
function Structure({ table }: { table: InsideTable }) {
	if (!table.columns)
		return (
			<p className="px-5.5 pb-6 text-ink-2">
				Its columns show here once the helper on its server is updated.
			</p>
		)
	return (
		<div className="scroll-thin max-h-db overflow-auto">
			<table aria-label={`Columns of ${table.name}`} className="w-full text-left text-ui">
				<thead>
					<tr>
						{['Column', 'Type', 'Key'].map((h) => (
							<th key={h} scope="col" className={HEAD}>
								{h}
							</th>
						))}
					</tr>
				</thead>
				<tbody>
					{table.columns.map((c) => (
						<tr key={c.name}>
							<td className={`${CELL} font-mono text-mono`}>{c.name}</td>
							<td className={CELL}>{c.type}</td>
							<td className={CELL}>{c.key ? 'Primary key' : <span className="text-ink-3">None</span>}</td>
						</tr>
					))}
				</tbody>
			</table>
		</div>
	)
}

/** One question in SQL that only reads. */
function Ask({
	ws,
	id,
	table,
	sql,
	onSql,
	example,
}: {
	ws: string
	id: string
	table?: InsideTable
	sql: string
	onSql: (sql: string | undefined) => void
	example: string
}) {
	const ask = useMutation({ mutationFn: () => askInside(ws, id, sql) })
	const wrong = ask.isError ? ask.error.message : ask.data?.error
	return (
		<>
			<form
				className="px-5.5 pb-4.5 @max-dm7/page:px-4"
				onSubmit={(e) => {
					e.preventDefault()
					ask.mutate()
				}}
			>
				<Textarea
					aria-label="Ask in SQL"
					className="font-mono"
					rows={4}
					spellCheck={false}
					value={sql}
					onChange={(e) => onSql(e.target.value)}
				/>
				<div className="mt-2.5 flex flex-wrap items-center justify-between gap-3">
					<span className="text-note text-ink-3">
						Only reads. Stops after 30 seconds or 1,000 rows. Recorded in Activity.
					</span>
					<span className="flex items-center gap-2">
						{sql !== example && (
							<Button size="sm" variant="ghost" onClick={() => onSql(undefined)}>
								Example
							</Button>
						)}
						<Button type="submit" size="sm" disabled={!sql.trim() || ask.isPending}>
							<Glyph name="play" size="sm" />
							{ask.isPending ? 'Running…' : 'Run'}
						</Button>
					</span>
				</div>
				{wrong && (
					<p
						role="alert"
						className="mt-3 rounded-lg bg-err-soft px-3 py-2 text-note text-err-ink wrap-anywhere"
					>
						{wrong}
					</p>
				)}
			</form>
			{ask.data && !wrong && (
				<>
					<Grid key={ask.submittedAt} a={ask.data} table={table} />
					<p className="border-t border-line px-5.5 py-3 text-note text-ink-3 @max-dm7/page:px-4">
						{plural(ask.data.rowCount, 'row')}, {ask.data.ms} ms
						{ask.data.truncated && '. Stopped at the limit; there is more.'}
					</p>
				</>
			)}
		</>
	)
}

const HEAD =
	'sticky top-0 z-1 border-y border-line bg-fill px-4 py-2.25 align-middle text-note font-medium whitespace-nowrap text-ink-3'
const CELL = 'border-b border-line px-4 py-2.75 align-middle whitespace-nowrap'

const Null = () => <em className="font-mono text-fine text-ink-3">NULL</em>

/** An answer as a grid: sorted by a column's heading, a page at a time, a row opening at the side. */
function Grid({
	a,
	table,
	find = '',
	by = '',
	of,
}: {
	a: InsideAnswer
	/** The table shown, for its key and its types. */
	table?: InsideTable
	find?: string
	/** The column searched; every one when empty. */
	by?: string
	/** What the rows are part of: "the first 500 rows". */
	of?: string
}) {
	const [sort, setSort] = useState<{ col: number; down: boolean }>()
	const [at, setAt] = useState({ page: 0, find, by })
	const [open, setOpen] = useState<(string | null)[]>()
	const cols = a.columns ?? []
	const needle = find.trim().toLowerCase()
	const rows = (a.rows ?? []).filter(
		(r) =>
			!needle || r.some((v, i) => (!by || cols[i] === by) && v != null && v.toLowerCase().includes(needle)),
	)
	if (sort)
		rows.sort((x, y) => {
			const [p, q] = [x[sort.col], y[sort.col]]
			// Nothing sorts last, whichever way.
			if (p == null || q == null) return p === q ? 0 : p == null ? 1 : -1
			return (sort.down ? -1 : 1) * p.localeCompare(q, 'en', { numeric: true })
		})
	// Another search starts at its first page.
	const page =
		at.find === find && at.by === by ? Math.min(at.page, Math.max(0, Math.ceil(rows.length / PAGE) - 1)) : 0
	const from = page * PAGE
	const shown = rows.slice(from, from + PAGE)
	const keys = new Set(table?.columns?.filter((c) => c.key).map((c) => c.name))
	const typeOf = (c: string) => table?.columns?.find((x) => x.name === c)?.type
	if (rows.length === 0)
		return (
			<p className="border-t border-line px-5.5 py-9 text-center text-ink-3">
				{needle ? 'No row matches.' : 'No rows.'}
			</p>
		)
	return (
		<>
			{/* biome-ignore lint/a11y/noNoninteractiveTabindex: a wide table scrolls with the keyboard. */}
			<section aria-label="Rows" tabIndex={0} className="scroll-thin max-h-db overflow-auto">
				<table className="w-full border-separate border-spacing-0 text-left text-ui tabular-nums">
					<thead>
						<tr>
							{cols.map((c, i) => (
								<th
									// biome-ignore lint/suspicious/noArrayIndexKey: columns can share a name
									key={i}
									scope="col"
									aria-sort={sort?.col !== i ? 'none' : sort.down ? 'descending' : 'ascending'}
									className={HEAD}
								>
									<button
										type="button"
										onClick={() => {
											setSort(sort?.col === i ? { col: i, down: !sort.down } : { col: i, down: false })
											setAt({ page: 0, find, by })
										}}
										className="flex items-center gap-1.5 hover:text-brand"
									>
										{keys.has(c) && <Glyph name="key" size="sm" />}
										{c}
										{sort?.col === i && <span aria-hidden="true">{sort.down ? '↓' : '↑'}</span>}
									</button>
								</th>
							))}
						</tr>
					</thead>
					<tbody>
						{shown.map((r, i) => (
							// biome-ignore lint/suspicious/noArrayIndexKey: an answer's rows have no id
							<tr key={from + i} className="hover:bg-brand-soft">
								{r.map((v, j) => (
									// biome-ignore lint/suspicious/noArrayIndexKey: cells follow the columns
									<td key={j} className={CELL}>
										{j === 0 ? (
											<button
												type="button"
												aria-label={`Open row ${from + i + 1}`}
												onClick={() => setOpen(r)}
												className="flex max-w-help items-center gap-1.25 text-brand hover:underline"
											>
												<Glyph name="right" size="sm" className="shrink-0" />
												<span className="truncate">{v ?? <Null />}</span>
											</button>
										) : (
											<span className="block max-w-help truncate">{v ?? <Null />}</span>
										)}
									</td>
								))}
							</tr>
						))}
					</tbody>
				</table>
			</section>
			{(rows.length > PAGE || of) && (
				<div className="flex flex-wrap items-center justify-between gap-2 px-5.5 py-3 text-note text-ink-3 @max-dm7/page:px-4">
					<span role="status">
						{(from + 1).toLocaleString('en-US')}–{(from + shown.length).toLocaleString('en-US')} of{' '}
						{needle || !of ? plural(rows.length, 'row') : of}
					</span>
					<span className="flex gap-1.5">
						<Button
							size="icon"
							variant="outline"
							aria-label="Previous page"
							disabled={page === 0}
							onClick={() => setAt({ page: page - 1, find, by })}
						>
							<Glyph name="left" size="sm" />
						</Button>
						<Button
							size="icon"
							variant="outline"
							aria-label="Next page"
							disabled={from + PAGE >= rows.length}
							onClick={() => setAt({ page: page + 1, find, by })}
						>
							<Glyph name="right" size="sm" />
						</Button>
					</span>
				</div>
			)}
			<SidePanel
				open={!!open}
				onOpenChange={(o) => !o && setOpen(undefined)}
				icon="database"
				context="Reading only"
				title="One row"
				footer={
					<Button
						variant="outline"
						size="sm"
						onClick={() =>
							open && copy(JSON.stringify(Object.fromEntries(cols.map((c, i) => [c, open[i]])), null, 2))
						}
					>
						<Glyph name="copy" size="sm" />
						Copy as JSON
					</Button>
				}
			>
				<dl className="text-ui">
					{cols.map((c, i) => (
						// biome-ignore lint/suspicious/noArrayIndexKey: columns can share a name
						<div key={i} className="border-b border-line py-3">
							<dt className="flex flex-wrap items-baseline justify-between gap-2 font-medium">
								{c}
								<small className="text-fine font-normal text-ink-3">{typeOf(c)}</small>
							</dt>
							<dd className="mt-1 whitespace-pre-wrap text-ink-2 wrap-anywhere">{open?.[i] ?? <Null />}</dd>
						</div>
					))}
				</dl>
			</SidePanel>
		</>
	)
}
