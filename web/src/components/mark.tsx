// Stackstead's marks: in its dark tile (the control server's sign wherever it is listed with other
// servers), as v10 draws it (three layers), and those layers large.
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

/** Stackstead's mark (redesign/v10 workspace.js brand8): three layers, lightest on top. */
export function BrandMark({ className }: { className?: string }) {
	return (
		<svg viewBox="0 0 32 32" aria-hidden="true" className={cn('size-8 shrink-0', className)}>
			<path className="fill-logo-1" d="M1 9 16 1l15 8-15 8z" />
			<path className="fill-logo-2" d="M1 16l4.5-2.5L16 19l10.5-5.5L31 16l-15 8z" />
			<path className="fill-logo-3" d="M1 23l4.5-2.5L16 26l10.5-5.5L31 23l-15 8z" />
		</svg>
	)
}

/** The product mark's three layers, large (redesign/v10 signin.js layers11). Decoration only. */
export function Layers({ className }: { className?: string }) {
	return (
		<svg viewBox="0 0 320 300" aria-hidden className={cn('text-logo-1', className)}>
			<g fill="none" stroke="currentColor" opacity="0.22">
				<path d="M160 14 306 92l-146 78L14 92z" />
				<path d="M14 208l146 78 146-78" />
			</g>
			<path fill="var(--logo-3)" d="M46 176l114 61 114-61v26l-114 61-114-61z" opacity="0.75" />
			<path fill="var(--logo-2)" d="M46 134l114 61 114-61v26l-114 61-114-61z" opacity="0.88" />
			<path fill="var(--layers-top)" d="m46 104 114-61 114 61-114 61z" />
		</svg>
	)
}
