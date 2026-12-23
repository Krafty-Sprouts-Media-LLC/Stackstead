// A short boxed list of facts, a name and its value on each line (redesign/v10 workflows.css .facts10):
// what an invitation gives, what connecting GitHub asks for.
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** The list; a long value wraps beside its name. On a page of its own (strong) the values stand out more. */
export function FactRows({ rows, strong }: { rows: [string, ReactNode][]; strong?: boolean }) {
	return (
		<dl data-v7="facts" className="overflow-hidden rounded-12 border border-line text-more">
			{rows.map(([k, v]) => (
				<div
					key={k}
					data-v7="fact"
					className={cn(
						'flex items-start justify-between border-line px-3.75 py-3.25 not-first:border-t',
						strong ? 'gap-6' : 'gap-5.5',
					)}
				>
					<dt className="max-w-12/25 shrink-0 text-ink-2">{k}</dt>
					<dd className={cn('min-w-0 text-right', strong ? 'font-person' : 'font-item')}>{v}</dd>
				</div>
			))}
		</dl>
	)
}
