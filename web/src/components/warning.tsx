// V10's warning (redesign/v10 navigation.css .warning82): one problem on its soft colour, its icon,
// what happened in one line and what it means in another, and its actions at the right. Amber for
// a warning, red for an outage, the brand's soft colour for an idea. Below 700px of the page the
// actions wrap under the words. The page that holds it is the container (`@container/page`).
import { type ReactNode, useId } from 'react'
import { Glyph, type GlyphName } from '@/components/glyph'
import { cn } from '@/lib/utils'

export type WarningTone = 'warn' | 'err' | 'idea'

/** A warning. `children` are its actions. */
export function Warning({
	tone,
	icon,
	title,
	cause,
	children,
	className,
}: {
	tone: WarningTone
	/** Its own icon, in place of the tone's. */
	icon?: GlyphName
	title: ReactNode
	cause?: ReactNode
	children?: ReactNode
	className?: string
}) {
	const id = useId()
	return (
		<article
			aria-labelledby={id}
			data-tone={tone}
			data-match="warning"
			className={cn(
				'flex flex-wrap items-center gap-3.5 rounded-card max-page:rounded-13 px-4.75 py-3.75 text-more @max-dash-s/page:grid @max-dash-s/page:grid-cols-total @max-dash-s/page:gap-2.5 @max-dash-s/page:p-3.75',
				tone === 'warn' && 'bg-warn-soft text-warn-ink',
				tone === 'err' && 'bg-err-soft text-err-ink',
				tone === 'idea' && 'bg-brand-soft text-brand',
			)}
		>
			<Glyph
				name={icon ?? (tone === 'idea' ? 'sparkle' : tone === 'err' ? 'alert' : 'warn')}
				className="mt-0.5 self-start"
			/>
			<div className="min-w-0 flex-1">
				<h3 id={id} className="text-sline font-panel text-ink">
					{title}
				</h3>
				{cause && <p className="mt-0.75 text-ink-2">{cause}</p>}
			</div>
			{children && (
				<div
					className={cn(
						'ml-auto flex flex-wrap items-center gap-2.5 font-medium @max-dash-s/page:col-start-2 @max-dash-s/page:ml-0',
						className,
					)}
				>
					{children}
				</div>
			)}
		</article>
	)
}

/** A warning's plain action (redesign/v10 .warning82 button:first-child): words in its colour, underlined on hover. */
export const WARNING_LINK = 'text-current hover:underline hover:underline-offset-3'

/** A warning's button (redesign/v10 .warning82 .btn): on the panel's white, its edge tinted. */
export const WARNING_BUTTON =
	'inline-flex h-7.5 items-center gap-1.5 rounded-9 border border-line-strong bg-surface px-2.75 text-note font-medium text-ink hover:bg-sunken'
