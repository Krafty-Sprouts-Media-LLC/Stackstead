// v6's label and value pairs (the v6 drawing .blk rows): one a line, the label
// quiet on the left, the value on the right, split by a line.
import type { ReactNode } from 'react'

/** Label and value pairs. */
export function Pairs({ items }: { items: [label: string, value: ReactNode][] }) {
	return (
		<dl className="divide-y divide-line">
			{items.map(([k, v]) => (
				<div key={k} className="flex justify-between gap-4 py-2">
					<dt className="text-ink-2">{k}</dt>
					<dd className="min-w-0 text-right font-medium break-words">{v}</dd>
				</div>
			))}
		</dl>
	)
}
