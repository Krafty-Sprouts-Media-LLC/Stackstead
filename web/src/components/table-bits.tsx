// Pieces of a V7 lined-up table's cells (redesign/v7 app.css .tb7-bar, .tb7-a, .s7ic).
import { ChevronRightIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { Go } from '@/components/link'
import { Meter } from '@/components/meter'
import { cn } from '@/lib/utils'

/** A figure over a thin bar (.tb7-bar): the bar's own words are its label. */
export function BarCell({
	pct,
	label,
	children,
	className,
	tone,
}: {
	pct: number
	label: string
	tone?: 'brand'
	children: ReactNode
	className?: string
}) {
	return (
		<span className="grid min-w-0 gap-1">
			<span className={cn('tabular-nums', className)}>{children}</span>
			<Meter pct={pct} label={label} tone={tone} className="h-1.25" />
		</span>
	)
}

/** A row's last cell: the arrow that opens it (.tb7-a). */
export function RowArrow({ href, label }: { href: string; label: string }) {
	return (
		<Go href={href} aria-label={label} className="flex items-center justify-end gap-0.5">
			<ChevronRightIcon className="size-3.75 text-ink-3" aria-hidden="true" />
		</Go>
	)
}

/** The 18px slot an icon sits in beside a name (.s7ic). */
export function IconSlot({ children }: { children: ReactNode }) {
	return (
		<span className="grid size-4.5 flex-none place-items-center *:size-3.75" aria-hidden="true">
			{children}
		</span>
	)
}
