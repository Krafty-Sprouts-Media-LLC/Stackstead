// v6's state word (redesign/v6 .st): a dot and a word in the state's ink.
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
				'inline-flex items-center gap-1.5 font-medium whitespace-nowrap',
				STATE_INK[tone],
				className,
			)}
		>
			<Dot tone={tone} />
			{children}
		</span>
	)
}
