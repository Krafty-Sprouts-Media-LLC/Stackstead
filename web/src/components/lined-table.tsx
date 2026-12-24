// V7's lined-up table (the v7 drawing app.css .tb7): a quiet header row on the
// sidebar's colour, then rows split by a hairline, every row laid out on the
// same column template as the header, so the columns line up however long a
// cell is. One rounded outline around it all; a row lights on hover. Each
// column says its width in the template (`w`, for example "minmax(0, 2fr)").
import { type CSSProperties, Fragment, type ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** One column: its header, its width in the grid, and its cell. */
export interface LinedCol<T> {
	id: string
	h: ReactNode
	/** The header's name for screen readers when the drawing's header cell is empty (an arrow, a mark). */
	hLabel?: string
	/** A grid track: "minmax(0, 2fr)", "120px", "auto". */
	w: string
	cell: (row: T) => ReactNode
	className?: string
	/**
	 * Its place when the table is narrow (the v7 drawing .tb7 under 560px): the
	 * header goes, the row's name and its end (the arrow or its buttons, .tb7-a)
	 * share the first line, and every other cell stacks under the name.
	 */
	role?: 'name' | 'end'
	/** When narrow, an end cell gets its own row under the name instead of sharing its line (#1948). */
	narrowBelow?: boolean
}

// The drawing's narrow row (@container max-width 560px, the --container-row token): two columns, the end on the first line.
const NARROW_ROW = '@max-row:grid-cols-(--cols-narrow) @max-row:gap-x-3.5 @max-row:gap-y-1.5'
const NARROW_CELL = { name: '', end: '@max-row:col-2 @max-row:row-1' } as const
const narrowCell = (role?: 'name' | 'end') => (role ? NARROW_CELL[role] : '@max-row:col-1')
// An end cell on a row of its own under the name, the whole width (#1948).
const NARROW_BELOW = '@max-row:col-span-full'
// A stacked cell's label (#1779): beside its value, in a column of its own,
// so the values line up; only when the table is narrow.
const NARROW_LABELLED =
	'@max-row:col-span-full @max-row:grid @max-row:grid-cols-(--cols-label) @max-row:items-baseline @max-row:gap-x-3'
const NARROW_LABEL = 'hidden text-note text-ink-3 @max-row:block'

/** The table. An empty one says what is missing instead. */
export function LinedTable<T>({
	label,
	cols,
	rows,
	rowKey,
	empty,
	className,
	hideHead,
	linkRows,
	group,
	detail,
	rowClass,
	emptyInside,
	narrowCols,
}: {
	label: string
	cols: LinedCol<T>[]
	rows: T[]
	rowKey: (row: T) => string
	empty: ReactNode
	className?: string
	/** The drawing's table without a header row (Activity): the columns keep their names for screen readers. */
	hideHead?: boolean
	/** The drawing's rows that are links (a.tb7-r): their text is ink, not the quieter ink-2. */
	linkRows?: boolean
	/** Rows in runs under a heading line (the v7 drawing .ad7-g, Addresses): the heading of a run, drawn above its first row. */
	group?: { of: (row: T) => string; head: (row: T) => ReactNode }
	/** What opens under a row (the v7 drawing .ad7-open), or null. */
	detail?: (row: T) => ReactNode
	/** Extra classes for a row (a lit one, say). */
	rowClass?: (row: T) => string | undefined
	/** An empty table keeps its header and says so inside it (the v7 drawing .empty), not in place of it. */
	emptyInside?: boolean
	/**
	 * The narrow row's columns, for a table that lays its cells out its own way on a phone
	 * (Activity: the face beside what happened, the time under it) with each column's className (#1779).
	 */
	narrowCols?: string
}) {
	if (rows.length === 0 && !emptyInside) return <p className="py-9 text-center text-ink-3">{empty}</p>
	const gridTemplateColumns = cols.map((c) => c.w).join(' ')
	// The template rides in a variable, so the narrow layout can replace it.
	const lineStyle = {
		'--cols': gridTemplateColumns,
		'--cols-narrow': narrowCols ?? 'minmax(0, 1fr) auto',
		'--cols-label': '7rem minmax(0, 1fr)',
	} as CSSProperties
	const line = 'grid grid-cols-(--cols) items-center gap-4 px-4.5'
	return (
		// A real table laid out as a grid: every row uses the header's column template.
		<div
			className={cn(
				'@container overflow-x-auto rounded-card bg-surface ring-1 ring-line ring-inset',
				className,
			)}
		>
			<table aria-label={label} className="block w-full">
				<thead className={hideHead ? 'sr-only' : 'block @max-row:sr-only'}>
					<tr
						style={lineStyle}
						className={cn(
							line,
							'h-9.5 border-b border-line bg-side text-xs leading-normal font-medium text-ink-3',
						)}
					>
						{cols.map((c) => (
							<th
								key={c.id}
								scope="col"
								aria-label={c.hLabel}
								className={cn('min-w-0 text-left font-medium', c.className)}
							>
								{c.h}
							</th>
						))}
					</tr>
				</thead>
				<tbody className="block">
					{rows.length === 0 && (
						<tr className="block">
							<td className="block p-4.5 text-center text-ink-3">{empty}</td>
						</tr>
					)}
					{rows.map((r, i) => {
						const first = group ? i === 0 || group.of(rows[i - 1]) !== group.of(r) : i === 0
						const open = detail?.(r)
						return (
							<Fragment key={rowKey(r)}>
								{group && first && (
									<tr className={cn('flex px-4.5 pt-3.5 pb-1.5', i > 0 && 'border-t border-line')}>
										<td className="flex min-w-0">{group.head(r)}</td>
									</tr>
								)}
								<tr
									style={lineStyle}
									className={cn(
										line,
										NARROW_ROW,
										'relative min-h-13.5 border-t border-line py-2.25 transition-colors hover:bg-side',
										!group && 'text-more',
										linkRows ? 'text-ink' : 'text-ink-2',
										!hideHead && !group && 'first:border-t-0',
										group && first && 'border-t-0',
										rowClass?.(r),
									)}
								>
									{cols.map((c) => {
										// Narrow, the header row goes: a stacked cell says what it is (#1779). Its
										// column's header already names it for screen readers.
										const said = !hideHead && !c.role && c.h ? c.h : null
										return (
											<td
												key={c.id}
												className={cn(
													'min-w-0',
													said ? NARROW_LABELLED : c.narrowBelow ? NARROW_BELOW : narrowCell(c.role),
													c.className,
												)}
											>
												{said && (
													<span data-narrow-label aria-hidden="true" className={NARROW_LABEL}>
														{said}
													</span>
												)}
												{/* One block for the value, so a tag keeps its own width beside its label and a cell of several parts stays in the value's column. */}
												{said ? <div className="min-w-0">{c.cell(r)}</div> : c.cell(r)}
											</td>
										)
									})}
								</tr>
								{open && (
									<tr className="block border-t border-line bg-side">
										<td className="block px-5.5 pt-1 pb-4.5">{open}</td>
									</tr>
								)}
							</Fragment>
						)
					})}
				</tbody>
			</table>
		</div>
	)
}
