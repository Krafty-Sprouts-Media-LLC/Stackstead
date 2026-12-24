// The pieces a move from Dokploy is drawn with (redesign/v10-refresh migrations.js, workflows.css):
// the white block, the page's heading, a line with its icon, a quiet note, the counts on both sides,
// and the two columns the pages stand in.
import type { ReactNode } from 'react'
import { Glyph, type GlyphName } from '@/components/glyph'
import { cn } from '@/lib/utils'

/** A field or a choice of these pages: 36px, an inset outline, as wide as its column. */
export const PICK =
	'h-9 w-full min-w-0 rounded-9 bg-surface px-2.75 text-ui text-ink shadow-edge transition-input outline-none focus:shadow-focus'

/** The address of a Dokploy without its https://. */
export const hostOf = (url: string) => url.replace(/^https?:\/\//, '').replace(/\/$/, '')

/** The page: its heading, then what it holds. */
export function MovePage({
	back,
	title,
	lead,
	action,
	children,
}: {
	back?: ReactNode
	title: string
	lead: ReactNode
	action?: ReactNode
	children?: ReactNode
}) {
	return (
		<div className="@container/page mx-auto max-w-305 tracking-body">
			{back}
			<header className="mb-6.5 flex flex-wrap items-center justify-between gap-3 max-page:mb-5 max-page:grid max-page:grid-cols-1 max-page:gap-4.5">
				<div className="min-w-0">
					<h1
						data-match="h1"
						className="text-page font-hello tracking-title8 break-words max-page:text-page-s"
					>
						{title}
					</h1>
					<p data-match="lead" className="mt-1.5 leading-start break-words text-ink-2">
						{lead}
					</p>
				</div>
				{action}
			</header>
			{children}
		</div>
	)
}

/** Two columns: the work, and what to know beside it. */
export function MoveGrid({ children, side }: { children: ReactNode; side: ReactNode }) {
	return (
		<div data-match="move-grid" className="grid items-start gap-5 @min-fold/page:grid-cols-moves">
			<div className="grid min-w-0 grid-cols-1 gap-4">{children}</div>
			{side}
		</div>
	)
}

const SHELL = 'min-w-0 rounded-card border border-line-strong bg-surface shadow-panel max-page:rounded-13'

/** A white block with a heading, a state at its right, and a line under them. */
export function Block({
	title,
	badge,
	lead,
	flush,
	aside,
	match,
	children,
}: {
	title: string
	/** The heading row's right side. */
	badge?: ReactNode
	lead?: ReactNode
	/** Its rows reach the block's edges: only the heading keeps the space. */
	flush?: boolean
	/** Beside the work, not part of it. */
	aside?: boolean
	match?: string
	children?: ReactNode
}) {
	const Tag = aside ? 'aside' : 'section'
	const heading = <h2 className="min-w-0 text-h2 font-panel tracking-step break-words">{title}</h2>
	return (
		<Tag aria-label={title} data-match={match} className={cn(SHELL, !flush && 'p-pad10 max-page:p-4')}>
			{badge || flush ? (
				<div
					data-match={match && `${match}-head`}
					className={cn(
						'flex flex-wrap items-center justify-between gap-3.25 @max-move-xs/page:gap-1.25',
						flush && 'px-pad10 py-5 max-page:px-4',
					)}
				>
					{heading}
					{badge}
				</div>
			) : (
				heading
			)}
			{lead && (
				<p data-match={match && `${match}-lead`} className="mt-1.5 leading-start text-ink-2">
					{lead}
				</p>
			)}
			{children}
		</Tag>
	)
}

/** A block that opens (the source's report). */
export function Fold({
	title,
	open,
	match,
	children,
}: {
	title: string
	open?: boolean
	match?: string
	children: ReactNode
}) {
	return (
		<details data-match={match} open={open} className={cn(SHELL, 'p-pad10 max-page:p-4')}>
			<summary data-match={match && `${match}-title`} className="cursor-pointer text-sec font-move">
				{title}
			</summary>
			{children}
		</details>
	)
}

/** A line: an icon, its name, a small line under it, and what stands at its right. */
export function Unit({
	icon,
	name,
	tone = 'brand',
	current,
	end,
	right,
	children,
}: {
	icon: GlyphName
	name: ReactNode
	tone?: 'brand' | 'ok' | 'warn' | 'off'
	/** The step under way. */
	current?: boolean
	/** The block's last thing: no line under it. */
	end?: boolean
	right?: ReactNode
	children?: ReactNode
}) {
	return (
		<li
			data-match="unit"
			aria-current={current ? 'step' : undefined}
			className={cn(
				'flex items-start gap-3.25 border-line pt-4 text-more',
				!end && 'border-b pb-4',
				current && 'text-brand',
			)}
		>
			<Glyph
				name={icon}
				className={cn(
					'shrink-0',
					{ brand: 'text-brand', ok: 'text-ok-ink', warn: 'text-warn-ink', off: 'text-ink-3' }[tone],
				)}
			/>
			<span className="min-w-0 flex-1">
				<b className="font-move break-words">{name}</b>
				{children && <Small className="mt-0.75">{children}</Small>}
			</span>
			{right}
		</li>
	)
}

/** Small words under a name. */
export function Small({ children, className }: { children: ReactNode; className?: string }) {
	return (
		<span className={cn('block text-note font-small break-words text-ink-3', className)}>{children}</span>
	)
}

/** A quiet note on the page's grey, with its icon. */
export function Note({ icon, children }: { icon: GlyphName; children: ReactNode }) {
	return (
		<div
			data-match="move-note"
			className="mt-4 flex items-start gap-2.75 rounded-10 bg-bg p-3.75 text-more text-ink-2"
		>
			<Glyph name={icon} className="mt-px shrink-0 text-brand" />
			<div className="min-w-0 break-words">{children}</div>
		</div>
	)
}

/** The buttons at a block's foot. */
export function Bar({ children }: { children: ReactNode }) {
	return (
		<div data-match="move-bar" className="mt-4 flex flex-wrap items-center justify-end gap-2">
			{children}
		</div>
	)
}
