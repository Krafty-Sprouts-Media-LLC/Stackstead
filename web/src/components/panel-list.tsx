// Settings panel entries follow the alert channels layout, with facts and actions below the name.
import type { ReactNode } from 'react'

/** A named list with the same spacing as the channels list in Where alerts go. */
export function PanelList({ label, children }: { label: string; children: ReactNode }) {
	return (
		<ul aria-label={label} className="@container min-w-0 divide-y divide-line text-ui">
			{children}
		</ul>
	)
}

/** A panel entry keeps its name and state together and lets long facts and actions wrap. */
export function PanelListItem({
	label,
	state,
	facts,
	detail,
	actions,
	wideActions = false,
}: {
	label: ReactNode
	state?: ReactNode
	facts?: ReactNode
	detail?: ReactNode
	actions?: ReactNode
	/** The shared channels list aligns actions beside the entry on a full page. */
	wideActions?: boolean
}) {
	return (
		<li
			className={
				wideActions
					? 'grid min-w-0 gap-2 py-3 @cards-4:grid-cols-2 @cards-4:items-center'
					: 'grid min-w-0 gap-2 py-3'
			}
		>
			<div className="grid min-w-0 gap-1">
				<div className="flex min-w-0 items-baseline justify-between gap-3">
					<span className="min-w-0 font-medium wrap-anywhere">{label}</span>
					{state}
				</div>
				{facts && <p className="min-w-0 text-note break-words text-ink-3">{facts}</p>}
				{detail}
			</div>
			{actions && (
				<div
					className={wideActions ? 'flex flex-wrap gap-1.5 @cards-4:justify-end' : 'flex flex-wrap gap-1.5'}
				>
					{actions}
				</div>
			)}
		</li>
	)
}
