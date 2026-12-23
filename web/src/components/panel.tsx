// V10's panel (redesign/v10 workspace.css .panel8, panels.css): a white block on the grey page
// with 15px corners, a hairline and a faint lift, its heading row (a name, a count, and tools or a
// quiet "View all" at the right), the count's chip (.amount8), the state badge (.badge8) and the
// symbol tile (.symbol8). The Overview is made of these; later pages reuse them.
import type { ReactNode } from 'react'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { cn } from '@/lib/utils'

/** A panel: a section with a heading (`title`), or a plain block when it has none. */
export function Panel({
	title,
	count,
	countTone,
	action,
	className,
	children,
	v7,
	label,
}: {
	title?: ReactNode
	/** A count beside the heading, in its chip. */
	count?: number
	/** The chip in red: things that need you (redesign/v10 .queue8 .amount8). */
	countTone?: 'err'
	/** The heading row's right side: tools, a "View all" link. */
	action?: ReactNode
	className?: string
	children: ReactNode
	/** The match check's name for the panel (data-v7). */
	v7?: string
	/** The section's name for a screen reader, when its heading is not plain words. */
	label?: string
}) {
	return (
		<section
			aria-label={label ?? (typeof title === 'string' ? title : undefined)}
			data-v7={v7}
			className={cn(
				'@container min-w-0 rounded-card border border-line bg-surface shadow-panel max-page:rounded-13',
				className,
			)}
		>
			{title != null && (
				<header
					data-v7={v7 && `${v7}-head`}
					className="flex min-h-16.25 flex-wrap items-center justify-between gap-2 px-5.5 py-3.25 max-page:min-h-14.25 @max-dash-m/page:px-4"
				>
					<h2 className="flex min-w-0 items-center gap-2.25 text-h2 leading-snug font-panel tracking-panel">
						{title}
						{count != null && <Amount tone={countTone}>{count}</Amount>}
					</h2>
					{action}
				</header>
			)}
			{children}
		</section>
	)
}

/** A panel's heading with its icon (redesign/v10 block10). */
export function Titled({ icon, children }: { icon: GlyphName; children: ReactNode }) {
	return (
		<>
			<Glyph name={icon} className="text-brand" />
			{children}
		</>
	)
}

/** The count chip beside a panel's heading (redesign/v10 .amount8). */
export function Amount({ children, tone }: { children: ReactNode; tone?: 'err' }) {
	return (
		<span
			data-v7="amount"
			className={cn(
				'inline-grid min-w-5.5 place-items-center rounded-6 px-1.5 py-0.5 text-amount font-badge-s tracking-none tabular-nums',
				tone === 'err' ? 'bg-err-soft text-err-ink' : 'bg-fill text-ink-2',
			)}
		>
			{children}
		</span>
	)
}

/** The quiet link at a panel's right, "View all →" (redesign/v10 jump8). */
export function Jump({
	href,
	children = 'View all',
	className,
}: {
	href: string
	children?: ReactNode
	className?: string
}) {
	return (
		<Go
			href={href}
			data-v7="jump"
			className={cn(
				'inline-flex items-center gap-1.25 text-note font-jump whitespace-nowrap text-brand hover:text-brand-2 hover:underline',
				className,
			)}
		>
			{children}
			<Glyph name="arrow" size="sm" />
		</Go>
	)
}

/** A state badge: a dot and a word on its soft colour (redesign/v10 .badge8). */
export function StateBadge({
	tone,
	children,
	wrap,
	className,
}: {
	tone: 'ok' | 'warn' | 'err' | 'run' | 'off'
	children: ReactNode
	/** Long words wrap inside it, in a narrow column (redesign/v10 .part81 .badge8). */
	wrap?: boolean
	className?: string
}) {
	return (
		<span
			data-v7="badge"
			className={cn(
				'inline-flex items-center gap-1.5 rounded-20 px-2.25 py-0.75 text-tag font-badge',
				wrap ? 'max-w-full' : 'w-max whitespace-nowrap',
				tone === 'ok' && 'bg-ok-soft text-ok-ink',
				tone === 'warn' && 'bg-warn-soft text-warn-ink',
				tone === 'err' && 'bg-err-soft text-err-ink',
				tone === 'run' && 'bg-brand-soft text-brand',
				tone === 'off' && 'bg-fill text-ink-2',
				className,
			)}
		>
			<i aria-hidden className="inline-block size-1.5 shrink-0 rounded-pill bg-current" />
			{children}
		</span>
	)
}

/** A glyph on a soft tile (redesign/v10 .symbol8); round on a timeline. */
export function SymbolTile({
	name,
	tone = 'brand',
	round,
	small,
	className,
}: {
	name: GlyphName
	tone?: 'brand' | 'ok' | 'warn' | 'err' | 'blue' | 'amber'
	round?: boolean
	/** 32px, in a row of a list (redesign/v10 .history82 .symbol8). */
	small?: boolean
	className?: string
}) {
	return (
		<span
			aria-hidden
			data-v7="symbol"
			className={cn(
				'inline-grid shrink-0 place-items-center',
				round
					? 'size-7.75 rounded-pill shadow-ring-surface'
					: small
						? 'size-8 rounded-9'
						: 'size-9.25 rounded-11',
				tone === 'brand' && 'bg-brand-soft text-brand',
				tone === 'ok' && 'bg-ok-soft text-ok-ink',
				tone === 'warn' && 'bg-warn-soft text-warn-ink',
				tone === 'err' && 'bg-err-soft text-err-ink',
				tone === 'blue' && 'bg-blue-soft text-blue',
				tone === 'amber' && 'bg-amber-soft text-amber',
				className,
			)}
		>
			<Glyph name={name} size={round || small ? 'sm' : undefined} />
		</span>
	)
}
