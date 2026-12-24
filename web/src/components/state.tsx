// v6's state word (the v6 drawing .st): a dot and a word in the state's ink.
// Colour only ever means state, and it never stands alone.
import type { ReactNode } from 'react'
import { Dot, type DotTone } from '@/components/dot'
import { cn } from '@/lib/utils'

/** The ink of each state's word. */
export const STATE_INK: Record<DotTone, string> = {
	ok: 'text-ok-ink',
	warn: 'text-warn-ink',
	err: 'text-err-ink',
	run: 'text-brand',
	off: 'text-ink-3',
}

/** The state word's own colours (the v7 drawing .state): the state's colour itself, not its text ink. */
const STATE_COLOUR: Record<DotTone, string> = {
	ok: 'text-ok-ink',
	warn: 'text-warn-ink',
	err: 'text-err-ink',
	run: 'text-brand',
	off: 'text-ink-3',
}

/** A dot and a word. */
export function StateWord({
	tone,
	children,
	className,
}: {
	tone: DotTone
	children: ReactNode
	className?: string
}) {
	return (
		<span
			className={cn(
				'inline-flex items-center gap-1.5 text-more font-medium whitespace-nowrap',
				STATE_COLOUR[tone],
				className,
			)}
		>
			{/* On the first line when the words wrap. */}
			<span className="flex h-lh shrink-0 items-center">
				<Dot tone={tone} />
			</span>
			{children}
		</span>
	)
}
