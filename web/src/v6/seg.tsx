// v6's segmented switch (redesign/v6 .seg): a few choices side by side, one on.
// It is a radio group: one tab stop (the choice that is on), and the arrow keys
// move the choice, wrapping at either end.
import type { KeyboardEvent } from 'react'
import { cn } from '@/lib/utils'

const STEP: Record<string, number> = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }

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
	const move = (e: KeyboardEvent<HTMLButtonElement>, i: number) => {
		const step = STEP[e.key]
		if (!step) return
		e.preventDefault()
		const n = (i + step + options.length) % options.length
		onChange(options[n][0])
		const next = e.currentTarget.parentElement?.children[n]
		if (next instanceof HTMLElement) next.focus()
	}
	const on = Math.max(
		0,
		options.findIndex(([v]) => v === value),
	)
	return (
		<div
			role="radiogroup"
			aria-label={label}
			className="inline-flex flex-wrap gap-0.5 rounded-lg bg-sunken p-0.75"
		>
			{options.map(([v, name], i) => (
				// biome-ignore lint/a11y/useSemanticElements: a segmented switch is a row of buttons that act as one radio group.
				<button
					key={v}
					type="button"
					role="radio"
					aria-checked={v === value}
					tabIndex={i === on ? 0 : -1}
					onClick={() => onChange(v)}
					onKeyDown={(e) => move(e, i)}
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
