// Pieces of a V7 lined-up table's cells.
import type { ReactNode } from 'react'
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
