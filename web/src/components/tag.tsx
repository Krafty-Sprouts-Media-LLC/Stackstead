// The tag (the v7 drawing .tag: 20px, 7px sides; a pill, as v10's badges are): a small neutral word beside a name, such as
// Default or You. Never a state: a state is a dot and a word.
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** A small neutral tag. mini is the 17px one inside a choice (with .seg button .tag's 2px margin), brand its brand-coloured form (the v7 drawing .tag.brand). */
export function Tag({
	children,
	className,
	mini,
	brand,
}: {
	children: ReactNode
	className?: string
	mini?: boolean
	brand?: boolean
}) {
	return (
		<span
			className={cn(
				'inline-flex items-center gap-1 rounded-pill px-1.75 font-medium whitespace-nowrap',
				mini ? 'ml-0.5 h-tag-mini text-pick-tag' : 'h-5 text-tag',
				brand ? 'bg-brand-soft text-brand' : 'bg-fill text-ink-2',
				className,
			)}
		>
			{children}
		</span>
	)
}
