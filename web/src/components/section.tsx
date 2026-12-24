// v6's section (the v6 drawing .sec, .sec-h, .h2): a heading with an optional
// count and ⓘ hint, an action at its right, and its body.
import { createContext, type ReactNode, useContext } from 'react'
import { InfoHint } from '@/components/hint'
import { cn } from '@/lib/utils'

/** The names a Settings group already shows as its own heading: a Section with one of these draws no heading again. */
export const GroupNames = createContext<string[]>([])

/** A titled block of a page. */
export function Section({
	title,
	count,
	hint,
	badge,
	note,
	action,
	className,
	id,
	children,
}: {
	title: string
	/** A number, or words such as "2 parts" or "6 variables in .env.example". */
	count?: number | string
	hint?: string
	/** A mark beside the heading, such as Staged; not part of its name. */
	badge?: ReactNode
	/** Visible text under the heading, for what must not hide behind ⓘ: what is shown once or lost for good. */
	note?: ReactNode
	action?: ReactNode
	className?: string
	/** For a link to it on the page (scrolled to below the top bar). */
	id?: string
	children: ReactNode
}) {
	const named = useContext(GroupNames).includes(title)
	if (named)
		return (
			<div id={id} className={cn('min-w-0', className)}>
				{action && <div className="mb-2.5 flex justify-end gap-3">{action}</div>}
				{note && <p className="mb-3 max-w-170 text-note text-ink-3">{note}</p>}
				<div>{children}</div>
			</div>
		)
	return (
		<section id={id} aria-label={title} className={cn('min-w-0 scroll-mt-28', className)}>
			<div className="mb-2.5 flex flex-wrap items-center justify-between gap-3">
				<div className="flex items-center gap-1.75">
					<h2 className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">
						{title}
						{count != null && ' '}
						{count != null && <span className="font-medium text-ink-3 tabular-nums">{count}</span>}
					</h2>
					{hint && <InfoHint text={hint} />}
					{badge}
				</div>
				{action}
			</div>
			{note && <p className="-mt-1 mb-3 max-w-170 text-note text-ink-3">{note}</p>}
			<div>{children}</div>
		</section>
	)
}

/** A quiet "All …" link at a section's right. */
export const MORE = 'inline-flex items-center gap-1 text-more text-ink-3 hover:text-ink'
