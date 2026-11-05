// What a page shows when there is nothing yet: an icon, what is missing, and
// the one step that fixes it.
import type { ReactNode } from 'react'
import { MUTED } from './tone'

/** Props for Empty. */
export type EmptyProps = { icon?: ReactNode; title: string; text?: ReactNode; action?: ReactNode }

/** A centred empty state. */
export function Empty({ icon, title, text, action }: EmptyProps) {
	return (
		<div className="flex min-h-[200px] flex-col items-center justify-center gap-2 px-6 py-10 text-center">
			{icon != null && (
				<span aria-hidden="true" className="text-3xl text-zinc-400">
					{icon}
				</span>
			)}
			<p className="font-medium">{title}</p>
			{text != null && <p className={`max-w-md text-[13px] ${MUTED}`}>{text}</p>}
			{action}
		</div>
	)
}
