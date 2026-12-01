// V7's problem strip (redesign/v7 app.css .v7c-alert, apps.js tabOverview "version c"):
// one flat surface in the state's soft colour, with what is wrong, its cause and
// the fix inside it. No box in a box: nothing inside draws a card of its own. A
// fixed problem stays a moment, green. On a wide strip the fix sits at the right.
import { CircleAlertIcon, CircleCheckIcon, LightbulbIcon, TriangleAlertIcon } from 'lucide-react'
import { type ReactNode, useId } from 'react'
import { cn } from '@/lib/utils'

/** What a strip says: an error, a warning, a suggestion, or a problem just fixed. */
export type StripTone = 'err' | 'warn' | 'idea' | 'done'

const SURFACE: Record<StripTone, string> = {
	err: 'bg-err-soft',
	warn: 'bg-warn-soft',
	idea: 'bg-brand-soft',
	done: 'bg-ok-soft',
}

const ICON: Record<StripTone, ReactNode> = {
	err: <CircleAlertIcon className="size-4.5 shrink-0 text-err" aria-hidden="true" />,
	warn: <TriangleAlertIcon className="size-4.5 shrink-0 text-warn" aria-hidden="true" />,
	idea: <LightbulbIcon className="size-4.5 shrink-0 text-brand" aria-hidden="true" />,
	done: <CircleCheckIcon className="size-4.5 shrink-0 text-ok" aria-hidden="true" />,
}

/**
 * One problem as a flat strip (redesign/v7 .v7c-alert > .prob). Narrow, the fix sits under the
 * words, in the column of the words; from 1100px of the page's own width it sits at the right,
 * the strip's one row centred. The page that holds it is the container (an `@container`).
 */
export function ProblemStrip({
	tone,
	title,
	cause,
	tag,
	children,
	className,
}: {
	tone: StripTone
	title: ReactNode
	cause: ReactNode
	/** Beside the title, outside its name: a level or a state. */
	tag?: ReactNode
	children?: ReactNode
	className?: string
}) {
	const id = useId()
	return (
		<article
			aria-labelledby={id}
			data-tone={tone}
			className={cn('rounded-card px-5', SURFACE[tone], className)}
		>
			<div className="grid grid-cols-prob gap-x-3.5 gap-y-1 py-4 @strip:grid-cols-prob-wide @strip:items-center">
				<span className="mt-0.5 @strip:self-start">{ICON[tone]}</span>
				<div className="min-w-0">
					<div className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
						<h3 id={id} className="font-semibold tracking-h2">
							{title}
						</h3>
						{tag}
					</div>
					<p className="mt-0.75 max-w-180 text-ink-2">{cause}</p>
				</div>
				{children && (
					<div className="col-start-2 mt-2.5 flex flex-wrap items-center gap-2 @strip:col-start-3 @strip:row-start-1 @strip:mt-0 @strip:flex-nowrap">
						{children}
					</div>
				)}
			</div>
		</article>
	)
}
