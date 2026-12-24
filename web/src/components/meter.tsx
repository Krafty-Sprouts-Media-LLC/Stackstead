// v6's meter (the v6 drawing .meter): a thin bar for a share, warn at 80% and err at 90%.
import { cn } from '@/lib/utils'

/** A share as a bar; the label names it for screen readers. */
export function Meter({
	pct,
	label,
	className,
	tone,
}: {
	pct: number
	label: string
	className?: string
	/** brand: a task under way, as the drawing's meter(…, 'brand'). */
	tone?: 'brand'
}) {
	const p = Math.max(0, Math.min(100, pct))
	return (
		// biome-ignore lint/a11y/useSemanticElements: a native <meter> cannot take v6's look in every browser; the role says the same.
		<div
			role="meter"
			aria-label={label}
			aria-valuenow={Math.round(p)}
			aria-valuemin={0}
			aria-valuemax={100}
			className={cn('h-1.5 overflow-hidden rounded-lg bg-fill-2', className)}
		>
			<span
				className={cn(
					'block h-full rounded-lg transition-all duration-500',
					tone === 'brand' ? 'bg-brand' : p >= 90 ? 'bg-err' : p >= 80 ? 'bg-warn' : 'bg-ink-2',
				)}
				style={{ width: `${Math.max(2, p)}%` }}
			/>
		</div>
	)
}
