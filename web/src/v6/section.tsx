// v6's section (redesign/v6 .sec, .sec-h, .h2): a heading with an optional
// count and ⓘ hint, an action at its right, and its body.
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { InfoHint } from './hint'

/** A titled block of a page. */
export function Section({
	title,
	count,
	hint,
	note,
	action,
	className,
	children,
}: {
	title: string
	count?: number
	hint?: string
	/** Visible text under the heading, for what must not hide behind ⓘ: what is shown once or lost for good. */
	note?: ReactNode
	action?: ReactNode
	className?: string
	children: ReactNode
}) {
	return (
		<section aria-label={title} className={cn('min-w-0', className)}>
			<div className="mb-2.5 flex flex-wrap items-center justify-between gap-3">
				<div className="flex items-center gap-1.75">
					<h2 className="flex items-center gap-1.75 text-sm font-semibold tracking-tight">
						{title}
						{count != null && <span className="font-medium text-ink-3 tabular-nums">{count}</span>}
					</h2>
					{hint && <InfoHint text={hint} />}
				</div>
				{action}
			</div>
			{note && <p className="-mt-1 mb-3 max-w-170 text-note text-ink-3">{note}</p>}
			<div>{children}</div>
		</section>
	)
}

/** A quiet "All …" link at a section's right. */
export const MORE = 'inline-flex items-center gap-1 text-ui text-ink-3 hover:text-ink'
