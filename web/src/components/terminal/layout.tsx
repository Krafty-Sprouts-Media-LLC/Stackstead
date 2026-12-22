// V7's terminal page for a server (redesign/v7 views/servers7.js srv7Terminal;
// an app's is part/Terminal.tsx): a rail with its warning, a few commands to start from and
// what is kept, and the terminal filling the height beside it. Below 1100px of
// screen the rail goes over the terminal, its groups side by side.
import { TriangleAlertIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import type { Try } from '@/components/places'
import { RailGroup, RailNote } from '@/components/rail'

/** The rail and the panel. */
export function TerminalLayout({
	warning,
	tries,
	onTry,
	note,
	label,
	children,
}: {
	warning?: ReactNode
	tries: Try[]
	onTry: (command: string) => void
	note: ReactNode
	/** The rail's name for screen readers. */
	label?: string
	children: ReactNode
}) {
	return (
		<div
			data-v7="l7"
			className="mt-5.5 grid min-h-0 grid-cols-term align-start gap-x-8 gap-y-0 max-rail:grid-cols-1 max-rail:gap-3.5"
		>
			<aside
				aria-label={label}
				data-v7="l7-rail"
				className="sticky top-4 grid gap-4.5 max-rail:static max-rail:grid-cols-rail max-rail:align-start max-rail-s:grid-cols-1"
			>
				{warning && (
					<div
						className="flex items-start gap-2.25 rounded-warn bg-warn-soft p-3 text-note text-ink-2"
						role="note"
					>
						<TriangleAlertIcon aria-hidden="true" className="mt-0.5 size-3.75 flex-none text-warn-ink" />
						<p>{warning}</p>
					</div>
				)}
				{tries.length > 0 && (
					<RailGroup cap="Try" v7="l7-try">
						{tries.map((t) => (
							<button
								key={t.command}
								type="button"
								data-v7="t7-try"
								onClick={() => onTry(t.command)}
								className="grid gap-px rounded-try px-2.5 py-1.75 text-left transition-try hover:bg-fill"
							>
								<code data-v7="t7-try-c" className="rounded-sm text-note text-ink">
									{t.command}
								</code>
								<span data-v7="t7-try-w" className="text-fine text-ink-3">
									{t.what}
								</span>
							</button>
						))}
					</RailGroup>
				)}
				<RailNote>{note}</RailNote>
			</aside>
			{children}
		</div>
	)
}
