// V7's rail beside a page's work (redesign/v7 app.css .l7-fs, .l7-cap, .l7-f,
// .l7-note), shared by an app's Terminal and Files: a group of choices under a
// small heading, one row per choice (a mark, a name, a few words at the right),
// and a note under them. Below 1100px of screen the rows become chips and the
// heading and note go, as drawn.
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** A group of rows under its heading (redesign/v7 .l7-fs, .l7-cap). */
export function RailGroup({ cap, children, v7 }: { cap: string; children: ReactNode; v7?: string }) {
	return (
		<div data-v7={v7 ?? 'l7-fs'} className="grid gap-px max-rail:flex max-rail:flex-wrap max-rail:gap-1">
			<p
				data-v7="l7-cap"
				className="mx-2.5 mb-1.5 text-tag font-medium tracking-cap text-ink-3 max-rail:hidden"
			>
				{cap}
			</p>
			{children}
		</div>
	)
}

/** One choice on the rail (redesign/v7 .l7-f): the mark, its name, its words at the right. */
export function RailItem({
	on,
	disabled,
	mark,
	name,
	nameClass,
	end,
	label,
	onClick,
}: {
	on: boolean
	disabled?: boolean
	/** A state dot or an icon. */
	mark: ReactNode
	name: string
	/** A mono name (a folder): redesign/v7 .nm.mono. */
	nameClass?: string
	end: ReactNode
	label?: string
	onClick: () => void
}) {
	return (
		<button
			type="button"
			aria-pressed={on}
			aria-label={label}
			disabled={disabled}
			onClick={onClick}
			data-v7={on ? 'l7-f-on' : 'l7-f'}
			className={cn(
				'flex h-8 items-center gap-2.25 rounded-8 px-2.5 text-left text-ui text-ink-2 transition-rail hover:bg-fill hover:text-ink',
				'max-rail:h-7.5 max-rail:border max-rail:border-line',
				on && 'bg-fill font-semibold text-ink',
			)}
		>
			{mark}
			<span data-v7="l7-nm" className={cn('min-w-0 flex-1 truncate', nameClass)}>
				{name}
			</span>
			<span data-v7="l7-n" className="min-w-5.5 text-right text-note font-medium text-ink-3">
				{end}
			</span>
		</button>
	)
}

/** The rail's note under its groups (redesign/v7 .l7-note). */
export function RailNote({ children, className }: { children: ReactNode; className?: string }) {
	return (
		<p
			data-v7="l7-note"
			className={cn('mx-2.5 text-fine leading-normal text-ink-3 max-rail:hidden', className)}
		>
			{children}
		</p>
	)
}
