// Stackstead's mark in its dark tile (redesign/v6 app.js LOGO): the control
// server's sign wherever it is listed with other servers.
import { cn } from '@/lib/utils'

/** The mark in a dark tile; size-6.5 by default, size-8.5 for a list's line. */
export function StacksteadTile({ className, iconClassName }: { className?: string; iconClassName?: string }) {
	return (
		<span
			className={cn('grid size-6.5 shrink-0 place-items-center rounded-lg bg-ink text-surface', className)}
			aria-hidden="true"
		>
			<svg
				viewBox="0 0 24 24"
				aria-hidden="true"
				className={cn('size-3.75', iconClassName)}
				fill="none"
				stroke="currentColor"
				strokeWidth="2.2"
				strokeLinecap="round"
			>
				<path d="M5 7.5h14" />
				<path d="M5 12h14" opacity=".72" />
				<path d="M5 16.5h8" opacity=".45" />
				<circle cx="18" cy="16.5" r="1.6" fill="currentColor" stroke="none" />
			</svg>
		</span>
	)
}
