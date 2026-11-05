// Picks the time range for metric charts. The five ranges are the ones the
// metrics API accepts (internal/metrics ParseRange). Built on real radio
// inputs, so arrow keys and screen readers work without extra code.
import { useId } from 'react'
import type { MetricsRange } from '../api/types'

/** The ranges, shortest first. */
export const RANGES: MetricsRange[] = ['1h', '6h', '24h', '7d', '30d']

/** Props for RangeSelector. */
export type RangeSelectorProps = { value: MetricsRange; onChange: (r: MetricsRange) => void }

/** A segmented control. */
export function RangeSelector({ value, onChange }: RangeSelectorProps) {
	const name = useId()
	return (
		<fieldset className="inline-flex rounded-md border border-zinc-200 bg-zinc-50 p-0.5 dark:border-zinc-800 dark:bg-zinc-900">
			<legend className="sr-only">Time range</legend>
			{RANGES.map((r) => (
				<label key={r} className="relative">
					<input
						type="radio"
						name={name}
						value={r}
						checked={r === value}
						onChange={() => onChange(r)}
						className="peer sr-only"
					/>
					<span className="inline-flex h-6 cursor-pointer items-center rounded px-2 text-[12px] font-medium text-zinc-500 peer-checked:bg-white peer-checked:text-zinc-900 peer-checked:shadow-xs peer-focus-visible:outline-2 peer-focus-visible:outline-accent-500 hover:text-zinc-800 dark:peer-checked:bg-zinc-700 dark:peer-checked:text-zinc-100 dark:hover:text-zinc-200">
						{r}
					</span>
				</label>
			))}
		</fieldset>
	)
}
