// A short boxed list of facts, a name and its value on each line (redesign/v10-refresh refresh.css .gateForm10 dl):
// what an invitation gives, what connecting GitHub asks for.
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** The list; a long value wraps beside its name. On a page of its own (strong) the values stand out more. */
export function FactRows({ rows, strong }: { rows: [string, ReactNode][]; strong?: boolean }) {
	return (
		<dl data-match="facts" className="rounded-12 border border-line bg-bg px-4 py-1.5 overflow-hidden">
			{rows.map(([k, v]) => (
				<div
					key={k}
					data-match="fact"
					className={cn(
						'flex text-more items-start justify-between gap-3.5 border-line py-2.75 not-first:border-t',
					)}
				>
					<dt className="max-w-12/25 shrink-0 text-ink-2">{k}</dt>
					<dd className={cn('min-w-0 text-right', strong ? 'font-person' : 'font-item')}>{v}</dd>
				</div>
			))}
		</dl>
	)
}
