// A step's state as an icon, drawn as in demo/pipeline-v2.html: a filled
// circle with a check (done), a cross (failed) or a clock (waiting), a ring
// whose arc turns while the step runs, and an empty ring (not started;
// dashed when skipped or cancelled). The turning stops for people who ask
// for less motion.
import { cn } from '@/lib/utils'
import type { Row } from './model'

/** The icon of a step's state. It is hidden from screen readers: the row says the state in words. */
export function StepIcon({ state, className }: { state: Row['state']; className?: string }) {
	const cls = cn('size-4 shrink-0', className)
	switch (state) {
		case 'succeeded':
			return (
				<svg viewBox="0 0 16 16" className={cn(cls, 'text-emerald-500')} aria-hidden="true">
					<circle cx="8" cy="8" r="7" fill="currentColor" />
					<path
						d="M4.8 8.2l2.1 2.1 4.3-4.6"
						stroke="var(--brand-ink)"
						strokeWidth="1.8"
						fill="none"
						strokeLinecap="round"
					/>
				</svg>
			)
		case 'failed':
			return (
				<svg viewBox="0 0 16 16" className={cn(cls, 'text-rose-500')} aria-hidden="true">
					<circle cx="8" cy="8" r="7" fill="currentColor" />
					<path d="M5.5 5.5l5 5m0-5l-5 5" stroke="var(--brand-ink)" strokeWidth="1.8" strokeLinecap="round" />
				</svg>
			)
		case 'running':
			return (
				<svg
					viewBox="0 0 16 16"
					className={cn(cls, 'text-sky-500 motion-safe:animate-spin')}
					aria-hidden="true"
				>
					<circle
						cx="8"
						cy="8"
						r="6.5"
						stroke="currentColor"
						strokeOpacity="0.2"
						strokeWidth="2.5"
						fill="none"
					/>
					<path
						d="M8 1.5a6.5 6.5 0 0 1 6.5 6.5"
						stroke="currentColor"
						strokeWidth="2.5"
						fill="none"
						strokeLinecap="round"
					/>
				</svg>
			)
		case 'waiting':
			return (
				<svg viewBox="0 0 16 16" className={cn(cls, 'text-amber-400')} aria-hidden="true">
					<circle cx="8" cy="8" r="7" fill="currentColor" />
					<path
						d="M8 4.5V8l2.3 1.6"
						stroke="var(--brand-ink)"
						strokeWidth="1.6"
						fill="none"
						strokeLinecap="round"
					/>
				</svg>
			)
		default:
			return (
				<svg viewBox="0 0 16 16" className={cn(cls, 'text-muted-foreground/60')} aria-hidden="true">
					<circle
						cx="8"
						cy="8"
						r="6.5"
						stroke="currentColor"
						strokeWidth="1.6"
						fill="none"
						strokeDasharray={state === 'idle' ? undefined : '2 2'}
					/>
				</svg>
			)
	}
}

/** A dot that pulses while something is live ("Following", "1 deploying"). */
export function LiveDot() {
	return (
		<span aria-hidden className="inline-block size-1.5 rounded-full bg-current motion-safe:animate-pulse" />
	)
}
