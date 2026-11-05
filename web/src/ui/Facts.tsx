// A strip of labelled facts ("Operating system: Ubuntu 26.04"), as a
// description list so labels and values stay paired for screen readers.
import type { ReactNode } from 'react'
import { MUTED } from './tone'

/** Props for Facts: [label, value] pairs. */
export type FactsProps = { items: [label: string, value: ReactNode][] }

const COLS = [
	'',
	'lg:grid-cols-1',
	'lg:grid-cols-2',
	'lg:grid-cols-3',
	'lg:grid-cols-4',
	'lg:grid-cols-5',
	'lg:grid-cols-6',
]

/** A grid of label and value cells. */
export function Facts({ items }: FactsProps) {
	return (
		<dl
			className={`grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-zinc-200 bg-zinc-200 sm:grid-cols-3 dark:border-zinc-800 dark:bg-zinc-800 ${COLS[Math.min(items.length, 6)]}`}
		>
			{items.map(([label, value]) => (
				<div key={label} className="bg-white px-3.5 py-2.5 dark:bg-zinc-900">
					<dt className={`text-[12px] ${MUTED}`}>{label}</dt>
					<dd className="mt-0.5 truncate text-[13px] font-medium">{value}</dd>
				</div>
			))}
		</dl>
	)
}
