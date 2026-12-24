// V7's facts strip (the v7 drawing app.css .v7c-facts): one strip across the width,
// cells side by side split by a hairline, each a fact's name, its value and a
// note or link under it. The cells wrap on a narrow screen, never shrinking
// below about 200px.
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** One cell of the strip. */
export interface Fact {
	id: string
	label: ReactNode
	value: ReactNode
	note?: ReactNode
}

/** One cell, for a strip whose cells read their own data (children of FactsStrip). */
export function FactCell({ label, value, note }: Omit<Fact, 'id'>) {
	return (
		<div data-match="v7c-fact" className="min-w-0 bg-surface px-4.5 pt-3.75 pb-4">
			<dt data-match="v7c-fact-dt" className="text-note font-medium text-ink-3">
				{label}
			</dt>
			<dd
				data-match="v7c-fact-dd"
				className="m-0 mt-0.75 flex min-w-0 items-center gap-1.5 font-medium wrap-anywhere"
			>
				{value}
			</dd>
			{note && (
				<dd
					data-match="v7c-fact-n"
					className="m-0 mt-0.5 block items-center gap-1.5 text-note font-normal text-ink-3"
				>
					{note}
				</dd>
			)}
		</div>
	)
}

/** The strip; `label` names it for screen readers. Cells come as `items`, or as FactCell children. */
export function FactsStrip({
	label,
	items,
	children,
	className,
}: {
	label: string
	items?: Fact[]
	children?: ReactNode
	className?: string
}) {
	return (
		<dl
			aria-label={label}
			data-match="v7c-facts"
			className={cn(
				'm-0 grid grid-cols-facts gap-px overflow-hidden rounded-card bg-line shadow-ring',
				className,
			)}
		>
			{items?.map((f) => (
				<FactCell key={f.id} label={f.label} value={f.value} note={f.note} />
			))}
			{children}
		</dl>
	)
}
