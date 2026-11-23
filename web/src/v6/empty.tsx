// v6's empty state (redesign/v6 .empty): what is missing and the step that
// fixes it, in a quiet outlined box.
import type { ReactNode } from 'react'

/** Nothing here yet, and what to do about it. */
export function Empty({ title, text, action }: { title: string; text?: ReactNode; action?: ReactNode }) {
	return (
		<div className="rounded-2xl px-6 py-8 text-center ring-1 ring-line">
			<p className="font-semibold">{title}</p>
			{text && <p className="mx-auto mt-1 max-w-110 text-ink-2">{text}</p>}
			{action && <div className="mt-4 flex justify-center gap-2">{action}</div>}
		</div>
	)
}
