// The head of a V7 list page (redesign/v7 views/lists7.js): the title with one
// line under it, and the page's one action at the right, level with the title's
// foot; a number line (PageSum) follows.
import type { ReactNode } from 'react'

/** The title, its line, and the action. */
export function ListHead({ title, lead, action }: { title: string; lead?: ReactNode; action?: ReactNode }) {
	// With an action the head is a row (redesign/v7 .row-flex); without, it is a plain block.
	// The same elements either way, so an action arriving later does not remount the words.
	return (
		<header className={action ? 'flex flex-wrap items-end justify-between gap-3' : undefined}>
			<div>
				<h1 className="text-title font-semibold tracking-tight max-md:text-title-s">{title}</h1>
				{lead && <p className="mt-1.5 text-ink-2">{lead}</p>}
			</div>
			{action}
		</header>
	)
}
