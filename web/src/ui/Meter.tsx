// A thin usage bar (disk, memory) that turns amber and then red as it fills.
// It is a real meter element for assistive technology.

/** Props for Meter. Thresholds are percentages. */
export type MeterProps = { pct: number; label: string; warnAt?: number; errAt?: number }

/** A horizontal bar showing pct of 100. */
export function Meter({ pct, label, warnAt = 80, errAt = 92 }: MeterProps) {
	const v = Math.round(Math.max(0, Math.min(100, pct)))
	const fill = v >= errAt ? 'bg-rose-500' : v >= warnAt ? 'bg-amber-500' : 'bg-zinc-800 dark:bg-zinc-300'
	return (
		// biome-ignore lint/a11y/useSemanticElements: the native <meter> cannot be styled consistently across browsers; role="meter" with aria values gives screen readers the same information.
		<div
			role="meter"
			aria-label={label}
			aria-valuenow={v}
			aria-valuemin={0}
			aria-valuemax={100}
			className="h-1.5 w-full overflow-hidden rounded-full bg-zinc-100 dark:bg-zinc-800"
		>
			<div className={`h-full rounded-full ${fill}`} style={{ width: `${v}%` }} />
		</div>
	)
}
