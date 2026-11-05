// A data table on TanStack Table v9, with the loading, failed and empty states
// every list in the dashboard needs. Columns render from the whole row.
import { createColumnHelper, type RowData, tableFeatures, useTable } from '@tanstack/react-table'
import { type ReactNode, useMemo } from 'react'
import { MUTED } from './tone'

/** One column: a header and how to render a row's cell. */
export type Column<Row> = { id: string; header: ReactNode; cell: (row: Row) => ReactNode; className?: string }

/** Props for Table. `rows` is undefined while loading or after a failure. */
export type TableProps<Row extends RowData> = {
	columns: Column<Row>[]
	rows: Row[] | undefined
	rowKey: (row: Row) => string
	loading?: boolean
	error?: string
	empty?: ReactNode
	onRowClick?: (row: Row) => void
}

// Core features only: sorting and filtering arrive with the screens that need them.
const features = tableFeatures({})
const NO_ROWS: never[] = []

/** A table, or the right message instead of rows. */
export function Table<Row extends RowData>({
	columns,
	rows,
	rowKey,
	loading,
	error,
	empty = 'Nothing here yet.',
	onRowClick,
}: TableProps<Row>) {
	const defs = useMemo(() => {
		const helper = createColumnHelper<typeof features, Row>()
		return helper.columns(
			columns.map((c) =>
				helper.display({ id: c.id, header: () => c.header, cell: (ctx) => c.cell(ctx.row.original) }),
			),
		)
	}, [columns])
	const table = useTable({ features, columns: defs, data: rows ?? NO_ROWS, getRowId: (r: Row) => rowKey(r) })

	if (error) {
		return (
			<div role="alert" className="px-4 py-10 text-center text-[13px] text-rose-700 dark:text-rose-400">
				{error}
			</div>
		)
	}
	if (loading || rows === undefined) {
		return <div className={`px-4 py-10 text-center text-[13px] ${MUTED}`}>Loading...</div>
	}
	if (rows.length === 0) {
		return <div className={`px-4 py-10 text-center text-[13px] ${MUTED}`}>{empty}</div>
	}

	const cls = Object.fromEntries(columns.map((c) => [c.id, c.className ?? '']))
	return (
		<div className="scroll-thin overflow-x-auto">
			<table className="w-full text-[13px]">
				<thead className="border-b border-zinc-200 bg-zinc-50/60 dark:border-zinc-800 dark:bg-zinc-900/60">
					{table.getHeaderGroups().map((g) => (
						<tr key={g.id}>
							{g.headers.map((h) => (
								<th
									key={h.id}
									scope="col"
									className={`whitespace-nowrap px-3 py-2 text-left text-[12px] font-medium ${MUTED} ${cls[h.column.id]}`}
								>
									{h.isPlaceholder ? null : <table.FlexRender header={h} />}
								</th>
							))}
						</tr>
					))}
				</thead>
				<tbody className="divide-y divide-zinc-100 dark:divide-zinc-800">
					{table.getRowModel().rows.map((row) => (
						<tr
							key={row.id}
							onClick={onRowClick ? () => onRowClick(row.original) : undefined}
							className={`hover:bg-zinc-50/70 dark:hover:bg-zinc-800/30 ${onRowClick ? 'cursor-pointer' : ''}`}
						>
							{row.getAllCells().map((cell) => (
								<td key={cell.id} className={`px-3 py-2 align-middle ${cls[cell.column.id]}`}>
									<table.FlexRender cell={cell} />
								</td>
							))}
						</tr>
					))}
				</tbody>
			</table>
		</div>
	)
}
