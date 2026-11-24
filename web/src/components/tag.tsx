// v6's tag (redesign/v6 .tag): a small neutral word beside a name, such as
// Default or You. Never a state: a state is a dot and a word.
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** A small neutral tag. */
export function Tag({ children, className }: { children: ReactNode; className?: string }) {
	return (
		<span
			className={cn(
				'inline-flex h-5 items-center rounded-sm bg-fill-2 px-1.5 text-tag font-medium whitespace-nowrap text-ink-2',
				className,
			)}
		>
			{children}
		</span>
	)
}
