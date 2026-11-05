// A bordered section with an optional title bar (title, hint, actions).
import type { ReactNode } from 'react'
import { MUTED } from './tone'

/** Props for Card. `pad={false}` lets tables and charts reach the edges. */
export type CardProps = {
	title?: ReactNode
	hint?: ReactNode
	actions?: ReactNode
	pad?: boolean
	children: ReactNode
}

/** A card. With a title it is a labelled section. */
export function Card({ title, hint, actions, pad = true, children }: CardProps) {
	return (
		<section className="rounded-lg border border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-900">
			{title != null && (
				<div className="flex items-center justify-between gap-3 border-b border-zinc-200 px-4 py-2.5 dark:border-zinc-800">
					<div className="min-w-0">
						<h2 className="text-sm font-semibold">{title}</h2>
						{hint != null && <p className={`mt-0.5 text-[12px] ${MUTED}`}>{hint}</p>}
					</div>
					{actions != null && <div className="flex shrink-0 items-center gap-1.5">{actions}</div>}
				</div>
			)}
			<div className={pad ? 'p-4' : ''}>{children}</div>
		</section>
	)
}
