// v6's segmented switch, as V7 draws it (the v7 drawing app.css .seg) in v10's look (.switch8): a few choices side by side, one on.
// It is a radio group: one tab stop (the choice that is on), and the arrow keys
// move the choice, wrapping at either end.
import type { KeyboardEvent, ReactNode } from 'react'
import { cn } from '@/lib/utils'

const STEP: Record<string, number> = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }

/** A segmented switch of a few named choices. */
export function Seg<T extends string>({
	label,
	value,
	options,
	onChange,
	small,
	dark,
	disabled,
	current,
	tint,
	fit,
}: {
	label: string
	value: T
	/** A choice's name may carry an icon or a mark, so it is more than text. */
	options: [T, ReactNode][]
	onChange: (v: T) => void
	small?: boolean
	/** On the terminal's dark bar (the v7 drawing .t7-who .seg): a lighter ground, no lifted choice. */
	dark?: boolean
	/** Choices that cannot be picked yet (Coming soon): greyed, and skipped by the arrow keys. */
	disabled?: T[]
	/** The choice that is what it is now (the v7 drawing .seg button.cur): struck through and not pickable; the others are the changes. */
	current?: T
	/** On a strip tinted by its state (the v7 drawing .v7c-alert .seg): the ground is the page's, seen through. */
	tint?: boolean
	/** Many choices or long ones: on a phone they sit two to a row, each as wide as the other, instead of one left over on a line of its own (#1779). */
	fit?: boolean
}) {
	const off = (v: T) => (disabled?.includes(v) ?? false) || v === current
	const move = (e: KeyboardEvent<HTMLButtonElement>, i: number) => {
		const step = STEP[e.key]
		if (!step) return
		e.preventDefault()
		let n = (i + step + options.length) % options.length
		for (let k = 0; k < options.length && off(options[n][0]); k++)
			n = (n + step + options.length) % options.length
		if (off(options[n][0])) return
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
			data-match="seg"
			className={cn(
				'inline-flex flex-wrap gap-0.5 rounded-10 p-0.75',
				tint ? 'seg-tint' : 'bg-fill',
				!dark && 'shadow-line',
				dark && 'bg-term-seg',
				fit && 'max-sm:grid max-sm:w-full max-sm:grid-cols-2',
			)}
		>
			{options.map(([v, name], i) => (
				// biome-ignore lint/a11y/useSemanticElements: a segmented switch is a row of buttons that act as one radio group.
				<button
					key={v}
					type="button"
					role="radio"
					aria-checked={v === value}
					aria-disabled={off(v) || undefined}
					tabIndex={i === on ? 0 : -1}
					onClick={() => !off(v) && onChange(v)}
					onKeyDown={(e) => move(e, i)}
					data-match={v === value ? 'seg-on' : 'seg-btn'}
					className={cn(
						'inline-flex items-center gap-1.5 rounded-7 font-medium whitespace-nowrap transition-seg aria-disabled:cursor-not-allowed aria-disabled:text-ink-3 aria-disabled:opacity-70 aria-disabled:hover:text-ink-3',
						small ? 'h-6 px-2.25 text-note' : 'h-7 px-2.75 text-more',
						fit && 'justify-center',
						dark
							? 'text-term-seg-ink aria-checked:bg-term-seg-on aria-checked:text-term-seg-on-ink'
							: 'text-ink-2 hover:text-brand aria-checked:bg-surface aria-checked:text-brand aria-checked:shadow-seg',
						v === current &&
							'pointer-events-none text-ink-3 line-through decoration-line-strong aria-disabled:opacity-100',
					)}
				>
					{name}
				</button>
			))}
		</div>
	)
}
