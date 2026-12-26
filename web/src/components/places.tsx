// A terminal's page: the terminal with its quick commands beside it (redesign/v10-refresh .termdesk10).
import type { ReactNode } from 'react'
import { Glyph } from '@/components/glyph'
import { Panel } from '@/components/panel'

/** A command to start from: what it types, and what it is for. */
export type Try = { command: string; what: string }

/**
 * A terminal's page: what is over the terminal, the terminal, and beside it (under it where narrow) the
 * commands to start from, one press typing one at the prompt without running it, and what is kept.
 */
export function TermDesk({
	children,
	tries,
	onTry,
	note,
}: {
	children: ReactNode
	tries: Try[]
	onTry: (command: string) => void
	note: ReactNode
}) {
	return (
		<div className="@container min-w-0">
			<div
				data-match="term-desk"
				className="grid grid-cols-desk align-start gap-4.5 @max-cells-m:grid-cols-1"
			>
				<div className="grid min-w-0 grid-cols-1 gap-4">{children}</div>
				<Panel
					label="Quick commands"
					match="commands"
					className="pb-2"
					title={
						<>
							<Glyph name="terminal" size="sm" />
							Quick commands
						</>
					}
				>
					{tries.length > 0 && (
						<p className="px-4.5 pb-3.5 text-more leading-lost text-ink-2">
							Press one to type it at the prompt. Enter runs it.
						</p>
					)}
					{tries.map((t) => (
						<button
							key={t.command}
							type="button"
							data-match="command"
							onClick={() => onTry(t.command)}
							className="group mx-2 grid w-shelf grid-cols-try gap-x-2.5 gap-y-1.25 rounded-8 p-3 text-left wrap-anywhere transition-bg hover:bg-brand-soft"
						>
							<code className="text-more font-badge-s text-brand">{t.command}</code>
							<Glyph
								name="left"
								size="sm"
								className="col-start-2 row-span-2 row-start-1 self-center text-ink-3 group-hover:text-brand"
							/>
							<span className="text-note text-ink-3">{t.what}</span>
						</button>
					))}
					<p className="px-4.5 py-3.5 text-more leading-lost text-ink-2">{note}</p>
				</Panel>
			</div>
		</div>
	)
}
