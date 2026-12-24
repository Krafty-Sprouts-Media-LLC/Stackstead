// v6's figures (the v6 drawing .figs): a row of up to four live numbers, each with
// its label, a large value with a small unit, and a note under it.
import type { ReactNode } from 'react'
import { InfoHint } from '@/components/hint'

/** One figure. A live figure has a pulsing dot beside its label. */
export interface Figure {
	label: string
	value: ReactNode
	unit?: string
	note?: ReactNode
	hint?: string
	live?: boolean
}

/** The row of figures. */
export function Figures({ items }: { items: Figure[] }) {
	return (
		<div className="grid grid-cols-2 gap-y-5 md:grid-cols-4">
			{items.map((f) => (
				<div
					key={f.label}
					className="min-w-0 border-line px-5 first:pl-0 max-md:odd:border-l-0 max-md:odd:pl-0 md:border-l md:first:border-l-0 max-md:even:border-l"
				>
					<p className="flex items-center gap-1.5 text-note text-ink-3">
						{f.live && (
							<span data-live aria-hidden="true" className="pulse-dot size-1.5 rounded-full bg-brand" />
						)}
						{f.label}
						{f.hint && <InfoHint text={f.hint} />}
					</p>
					<p className="mt-0.5 text-2xl leading-tight font-semibold tracking-tight tabular-nums">
						{f.value}
						{f.unit && (
							<small className="ml-0.5 text-ui font-medium tracking-normal text-ink-3">{f.unit}</small>
						)}
					</p>
					{f.note && <p className="mt-px text-note text-ink-3">{f.note}</p>}
				</div>
			))}
		</div>
	)
}
