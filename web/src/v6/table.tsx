// v6's plain table (redesign/v6 .tbl): quiet headers, rows split by a line,
// no card around it. An empty table says what is missing instead.
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** One column. */
export interface Col<T> {
	/** Unique within the table. */
	id: string
	h: ReactNode
	cell: (row: T) => ReactNode
	className?: string
}

/** Rows under headers; scrolls sideways on a phone. */
export function Table<T>({
	cols,
	rows,
	rowKey,
	empty,
	label,
}: {
	cols: Col<T>[]
	rows: T[]
	rowKey: (row: T) => string
	empty: ReactNode
	label?: string
}) {
	if (rows.length === 0)
		return <p className="rounded-2xl px-6 py-8 text-center text-ink-2 ring-1 ring-line">{empty}</p>
	return (
		// relative: a hidden (sr-only) header is placed against this box, not the page.
		<div className="relative overflow-x-auto">
			<table aria-label={label} className="w-full text-ui">
				<thead>
					<tr className="border-b border-line">
						{cols.map((c) => (
							<th
								key={c.id}
								scope="col"
								className={cn('py-2 pr-4 text-left text-note font-medium text-ink-3 last:pr-0', c.className)}
							>
								{c.h}
							</th>
						))}
					</tr>
				</thead>
				<tbody className="divide-y divide-line">
					{rows.map((r) => (
						<tr key={rowKey(r)}>
							{cols.map((c) => (
								<td key={c.id} className={cn('py-2.5 pr-4 align-middle last:pr-0', c.className)}>
									{c.cell(r)}
								</td>
							))}
						</tr>
					))}
				</tbody>
			</table>
		</div>
	)
}
