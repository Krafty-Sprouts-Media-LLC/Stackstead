// V7's find box (redesign/v7 .searchbox .input in a .v7-bar): a 36px field with a
// magnifier inside its left edge, 280px at most.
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
}: {
	label: string
	/** Its hint, when it says more than its name (Add an app's "Type to find a repository (try hap)"). */
	placeholder?: string
	id?: string
	/** Its width: 280px at most by default (redesign/v7 width:min(280px,100%)); the settings rail's fills its column. */
	className?: string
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
				type="search"
				id={id}
				aria-label={label}
				placeholder={placeholder ?? label}
				value={value}
				onChange={(e) => onChange(e.target.value)}
				className="h-9 w-full rounded-lg bg-surface pr-2.75 pl-8.5 text-ink shadow-edge transition-edge outline-none placeholder:text-ink-3 focus:shadow-focus"
			/>
		</label>
	)
}
