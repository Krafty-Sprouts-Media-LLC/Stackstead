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
	/** A shorter name for a phone, where the line is two by two (#1948). */
	narrowLabel?: string
	/** What the shorter name leaves out, under the number on a phone. */
	narrowNote?: string
}

/** The line; `label` names it for screen readers. */
export function PageSum({
	label,
	items,
	className,
	v7,
}: {
	label: string
	items: SumItem[]
	className?: string
	/** The name the V7 match check finds it by (e2e/v7-match.mjs); its cells, names and numbers add -cell, -dt and -dd. */
	v7?: string
}) {
	return (
		// On a phone, two by two, so a figure like "2.9 GB of 25 GB" keeps its line (#1779).
		<dl
			aria-label={label}
			data-v7={v7}
			className={cn('m-0 flex gap-0 max-sm:grid max-sm:grid-cols-2 max-sm:gap-y-4', className)}
		>
			{items.map((it) => (
				<div
					key={it.label}
					data-v7={v7 && `${v7}-cell`}
					className="border-l border-line px-6 first:border-l-0 first:pl-0 max-sm:odd:border-l-0 max-sm:odd:pl-0"
				>
					<dt data-v7={v7 && `${v7}-dt`} className="text-note text-ink-3">
						{it.narrowLabel ? (
							<>
								<span className="max-sm:hidden">{it.label}</span>
								<span className="sm:hidden">{it.narrowLabel}</span>
							</>
						) : (
							it.label
						)}
					</dt>
					<dd
						data-v7={v7 && `${v7}-dd`}
						className={cn(
							'm-0 mt-0.5 text-lg leading-normal font-semibold tracking-h2 tabular-nums',
							it.tone,
						)}
					>
						{it.value}
						{it.narrowNote && (
							<span className="block truncate text-note font-normal tracking-normal text-ink-3 sm:hidden">
								{it.narrowNote}
							</span>
						)}
					</dd>
				</div>
			))}
		</dl>
	)
}
