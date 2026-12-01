// V7's find box (redesign/v7 .searchbox .input in a .v7-bar): a 36px field with a
// magnifier inside its left edge, 280px at most.
import { SearchIcon } from 'lucide-react'

/** A search field; `label` names it for screen readers and is its hint. */
export function FindBox({
	label,
	value,
	onChange,
}: {
	label: string
	value: string
	onChange: (v: string) => void
}) {
	return (
		<label className="relative block w-full max-w-70">
			<SearchIcon
				className="pointer-events-none absolute top-1/2 left-2.75 size-3.75 -translate-y-1/2 text-ink-3"
				aria-hidden="true"
			/>
			<input
				type="search"
				aria-label={label}
				placeholder={label}
				value={value}
				onChange={(e) => onChange(e.target.value)}
				className="h-9 w-full rounded-lg bg-bg pr-2.75 pl-8.5 text-ink ring-1 ring-line-strong transition-shadow ring-inset outline-none placeholder:text-ink-3 focus:ring-brand"
			/>
		</label>
	)
}
