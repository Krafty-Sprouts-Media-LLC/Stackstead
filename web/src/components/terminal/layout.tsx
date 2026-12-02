// V7's terminal page (redesign/v7 views/servers7.js srv7Terminal): a rail with what
// the shell is, a few commands to start from and what is kept, and the terminal
// filling the height beside it.
import { TriangleAlertIcon } from 'lucide-react'
import type { ReactNode } from 'react'

/** A command to start from: what it types, and what it is for. */
export type Try = { command: string; what: string }

/** The rail and the panel. */
export function TerminalLayout({
	warning,
	tries,
	onTry,
	note,
	children,
}: {
	warning?: ReactNode
	tries: Try[]
	onTry: (command: string) => void
	note: ReactNode
	children: ReactNode
}) {
	return (
		<div className="mt-5.5 grid grid-cols-1 items-start gap-x-8 gap-y-3.5 lg:grid-cols-term">
			<aside className="grid gap-4.5 lg:sticky lg:top-4">
				{warning && (
					<div
						className="flex items-start gap-2.25 rounded-warn bg-warn-soft p-3 text-note text-ink-2"
						role="note"
					>
						<TriangleAlertIcon aria-hidden="true" className="mt-0.5 size-3.75 flex-none text-warn-ink" />
						<p>{warning}</p>
					</div>
				)}
				<div className="grid gap-px">
					<p className="mx-2.5 mb-1.5 text-tag font-medium tracking-cap text-ink-3">Try</p>
					{tries.map((t) => (
						<button
							key={t.command}
							type="button"
							onClick={() => onTry(t.command)}
							className="grid gap-px rounded-try px-2.5 py-1.75 text-left transition-colors hover:bg-fill"
						>
							<code className="rounded-sm text-note text-ink">{t.command}</code>
							<span className="text-fine text-ink-3">{t.what}</span>
						</button>
					))}
				</div>
				<p className="mx-2.5 text-fine leading-normal text-ink-3">{note}</p>
			</aside>
			{children}
		</div>
	)
}
