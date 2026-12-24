// v6's empty state (the v6 drawing app.css .empty): what is missing and the step
// that fixes it, centred, quiet, with no box around it.
import type { ReactNode } from 'react'

/** Nothing here yet, and what to do about it. */
export function Empty({ title, text, action }: { title: string; text?: ReactNode; action?: ReactNode }) {
	return (
		<div className="py-9 text-center text-ink-3">
			<p className="text-h2 font-semibold tracking-h2 text-ink">{title}</p>
			{text && <p className="mx-auto mt-2 max-w-110">{text}</p>}
			{action && <div className="mt-4 flex justify-center gap-2">{action}</div>}
		</div>
	)
}
