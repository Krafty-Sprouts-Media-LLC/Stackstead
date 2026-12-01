// V7's number line under a page title (redesign/v7 app.css .d7-sum): a few
// numbers side by side, each with its name over it, split by a hairline.
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** One number of the line. */
export interface SumItem {
	label: string
	value: ReactNode
	/** The figure's colour (redesign/v7 .bad-t, .warn-t, .ok-t, .brand-t), as a class such as `text-err-ink`. */
	tone?: string
}

/** The line; `label` names it for screen readers. */
export function PageSum({
	label,
	items,
	className,
}: {
	label: string
	items: SumItem[]
	className?: string
}) {
	return (
		<dl aria-label={label} className={cn('m-0 flex flex-wrap gap-0', className)}>
			{items.map((it) => (
				<div key={it.label} className="border-l border-line px-6 first:border-l-0 first:pl-0">
					<dt className="text-note text-ink-3">{it.label}</dt>
					<dd
						className={cn(
							'm-0 mt-0.5 text-lg leading-normal font-semibold tracking-h2 tabular-nums',
							it.tone,
						)}
					>
						{it.value}
					</dd>
				</div>
			))}
		</dl>
	)
}
