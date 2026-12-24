// One thing with its facts under it (redesign/v10-refresh refresh.css .envItem10, .domainLine10): an icon,
// its name and state, what can be done with it at the right, then its facts in a quiet box, each with its
// name over it. An app's copies, previews and addresses are listed this way.
import type { ReactNode } from 'react'
import { Glyph, type GlyphName } from '@/components/glyph'
import { cn } from '@/lib/utils'

/** One fact: its name (with an icon, when it helps) and its value. */
export interface Cell {
	label: string
	icon?: GlyphName
	value: ReactNode
}

/** The facts in a row; `three` for an address's three, `plain` with no box behind them. */
export function Cells({ cells, three, plain }: { cells: Cell[]; three?: boolean; plain?: boolean }) {
	return (
		<dl
			data-match="cells"
			className={cn(
				'm-0 grid gap-4 wrap-anywhere',
				!plain && 'mt-3.75 rounded-10 bg-bg px-4.25 py-3.5',
				three
					? 'grid-cols-cells-3 @max-cells-s:grid-cols-1'
					: 'grid-cols-4 @max-cells-m:grid-cols-2 @max-cells-xs:grid-cols-1',
			)}
		>
			{cells.map((c) => (
				<div key={c.label} data-match="cell" className="min-w-0">
					<dt className="mb-1.75 flex items-center gap-1.5 text-fine font-medium text-ink-3">
						{c.icon && <Glyph name={c.icon} size="sm" />}
						{c.label}
					</dt>
					<dd className="m-0 flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1 text-ui text-ink-2">
						{c.value}
					</dd>
				</div>
			))}
		</dl>
	)
}

/** The row. */
export function DataRow({
	icon,
	tint,
	name,
	sub,
	state,
	actions,
	cells,
	three,
	children,
	className,
	match,
	label,
	host,
}: {
	icon: GlyphName
	/** The main one of the list: its icon in the brand's colour. */
	tint?: boolean
	name: ReactNode
	/** A quiet line under the name. */
	sub?: ReactNode
	state?: ReactNode
	actions?: ReactNode
	cells: Cell[]
	three?: boolean
	/** What else there is to say, under the facts. */
	children?: ReactNode
	className?: string
	match: string
	/** Its name for a screen reader. */
	label: string
	/** The address it is, for a check to find it by. */
	host?: string
}) {
	return (
		<article
			aria-label={label}
			data-match={match}
			data-host={host}
			className={cn('min-w-0 border-t border-line px-5.5 py-4.5 max-page:px-4', className)}
		>
			<div data-match={`${match}-top`} className="flex flex-wrap items-center gap-x-3.25 gap-y-2.25">
				<span
					aria-hidden
					className={cn(
						'grid size-9 shrink-0 place-items-center rounded-10',
						tint ? 'bg-brand-soft text-brand' : 'bg-fill text-ink-2',
					)}
				>
					<Glyph name={icon} />
				</span>
				<div className="min-w-0 max-w-full wrap-anywhere">
					<div className="flex min-w-0 flex-wrap items-center gap-2 text-h2 font-panel">{name}</div>
					{sub && <div className="text-fine text-ink-3">{sub}</div>}
				</div>
				{state}
				{actions && (
					<div className="ml-auto flex flex-wrap items-center gap-1.5 empty:hidden @max-cells-s:ml-0">
						{actions}
					</div>
				)}
			</div>
			<Cells cells={cells} three={three} />
			{children && <div className="mt-3.5 grid gap-1 text-note text-ink-2 empty:hidden">{children}</div>}
		</article>
	)
}
