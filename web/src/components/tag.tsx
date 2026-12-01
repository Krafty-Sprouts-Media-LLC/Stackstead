// The tag (redesign/v7 .tag: 20px, 6px corners, 7px sides): a small neutral word beside a name, such as
// Default or You. Never a state: a state is a dot and a word.
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** A small neutral tag. */
export function Tag({ children, className }: { children: ReactNode; className?: string }) {
	return (
		<span
			className={cn(
				'inline-flex h-5 items-center gap-1 rounded-chip bg-fill px-1.75 text-tag font-medium whitespace-nowrap text-ink-2',
				className,
			)}
		>
			{children}
		</span>
	)
}
