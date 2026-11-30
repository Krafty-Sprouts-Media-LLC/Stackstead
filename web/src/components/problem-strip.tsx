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
	err: <CircleAlertIcon className="mt-0.5 size-4.5 shrink-0 text-err" aria-hidden="true" />,
	warn: <TriangleAlertIcon className="mt-0.5 size-4.5 shrink-0 text-warn" aria-hidden="true" />,
	idea: <LightbulbIcon className="mt-0.5 size-4.5 shrink-0 text-brand" aria-hidden="true" />,
	done: <CircleCheckIcon className="mt-0.5 size-4.5 shrink-0 text-ok" aria-hidden="true" />,
}

/** One problem as a flat strip; children are its fix (buttons and links). */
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
			className={cn('@container rounded-2xl px-5 py-4', SURFACE[tone], className)}
		>
			<div className="flex flex-wrap gap-x-3.5 gap-y-2.5 @3xl:flex-nowrap @3xl:items-center">
				<div className="flex min-w-0 flex-1 basis-full gap-3.5 @3xl:basis-auto">
					{ICON[tone]}
					<div className="min-w-0">
						<div className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
							<h3 id={id} className="font-semibold tracking-tight">
								{title}
							</h3>
							{tag}
						</div>
						<p className="mt-0.75 max-w-180 text-ink-2">{cause}</p>
					</div>
				</div>
				{children && (
					<div className="ml-8 flex flex-wrap items-center gap-2 @3xl:ml-0 @3xl:shrink-0 @3xl:flex-nowrap">
						{children}
					</div>
				)}
			</div>
		</article>
	)
}
