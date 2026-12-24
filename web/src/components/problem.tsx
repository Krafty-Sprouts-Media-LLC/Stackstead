// v6's problem row (the v6 drawing .prob): what is wrong, its cause in one or two
// sentences, and the fix as buttons right under it, done where it stands. It is
// an article named by its title, so a list of them reads well aloud.
import { CircleAlertIcon, LightbulbIcon, TriangleAlertIcon } from 'lucide-react'
import { type ReactNode, useId } from 'react'

const ICON = {
	err: <CircleAlertIcon className="mt-0.5 size-4.5 text-err-ink" aria-hidden="true" />,
	warn: <TriangleAlertIcon className="mt-0.5 size-4.5 text-warn-ink" aria-hidden="true" />,
	idea: <LightbulbIcon className="mt-0.5 size-4.5 text-brand" aria-hidden="true" />,
}

/** One problem, or (tone idea) a suggestion. */
export function Problem({
	tone,
	title,
	tag,
	cause,
	children,
}: {
	tone: 'err' | 'warn' | 'idea'
	title: ReactNode
	/** Beside the title, outside its name: a level or a state (v6 alerts). */
	tag?: ReactNode
	cause: ReactNode
	children?: ReactNode
}) {
	const id = useId()
	return (
		<article aria-labelledby={id} className="flex gap-3.5 border-line py-4.5 not-first:border-t">
			{ICON[tone]}
			<div className="min-w-0 flex-1">
				<div className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
					<h3 id={id} className="font-semibold tracking-tight">
						{title}
					</h3>
					{tag}
				</div>
				<p className="mt-0.75 max-w-155 text-ink-2">{cause}</p>
				{children && <div className="mt-2.5 flex flex-wrap items-center gap-2">{children}</div>}
			</div>
		</article>
	)
}
