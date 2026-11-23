// v6's segmented switch (redesign/v6 .seg): a few choices side by side, one on.
import { cn } from '@/lib/utils'

/** A segmented switch of a few named choices. */
export function Seg<T extends string>({
	label,
	value,
	options,
	onChange,
	small,
}: {
	label: string
	value: T
	options: [T, string][]
	onChange: (v: T) => void
	small?: boolean
}) {
	return (
		<div
			role="radiogroup"
			aria-label={label}
			className="inline-flex flex-wrap gap-0.5 rounded-lg bg-sunken p-0.75"
		>
			{options.map(([v, name]) => (
				// biome-ignore lint/a11y/useSemanticElements: a segmented switch is a row of buttons that act as one radio group.
				<button
					key={v}
					type="button"
					role="radio"
					aria-checked={v === value}
					onClick={() => onChange(v)}
					className={cn(
						'rounded-md font-medium whitespace-nowrap text-ink-2 transition-colors hover:text-ink aria-checked:bg-bg aria-checked:text-ink aria-checked:shadow-xs aria-checked:ring-1 aria-checked:ring-line',
						small ? 'h-6 px-2.25 text-note' : 'h-7 px-2.75 text-ui',
					)}
				>
					{name}
				</button>
			))}
		</div>
	)
}
