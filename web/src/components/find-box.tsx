// V7's find box (the v7 drawing .searchbox .input in a .v7-bar): a 36px field with a
// magnifier inside its left edge, 280px at most.
import type { Ref } from 'react'
import { Glyph } from '@/components/glyph'
import { cn } from '@/lib/utils'

/** A search field; `label` names it for screen readers and is its hint. */
export function FindBox({
	label,
	value,
	onChange,
	className,
	placeholder,
	id,
	tall,
	inputRef,
}: {
	label: string
	/** Its hint, when it says more than its name (Add an app's "Type to find a repository (try hap)"). */
	placeholder?: string
	id?: string
	/** Its width: 280px at most by default (the v7 drawing width:min(280px,100%)); the settings rail's fills its column. */
	className?: string
	/** In a side panel (redesign/v10-refresh drawers.css #inspect8 .find82): 41px high, on the page's ground. */
	tall?: boolean
	/** The field itself, for a panel that opens with the keyboard in it. */
	inputRef?: Ref<HTMLInputElement>
	value: string
	onChange: (v: string) => void
}) {
	return (
		<label className={cn('relative block', className ?? 'w-find')}>
			<Glyph
				name="search"
				size="sm"
				className="pointer-events-none absolute top-1/2 left-2.75 -translate-y-1/2 text-ink-3"
			/>
			<input
				ref={inputRef}
				type="search"
				id={id}
				aria-label={label}
				placeholder={placeholder ?? label}
				value={value}
				onChange={(e) => onChange(e.target.value)}
				className={cn(
					'w-full pr-2.75 pl-8.5 text-ink shadow-edge transition-edge outline-none placeholder:text-ink-3 focus:shadow-focus',
					tall ? 'h-10.25 rounded-10 bg-bg' : 'h-9 rounded-lg bg-surface',
				)}
			/>
		</label>
	)
}
