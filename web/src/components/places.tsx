// Where a tool works, as buttons in a row (redesign/v10 interiors.css .places82; the Terminal's are
// redesign/v10-refresh .termTargets10): an app's parts on its Terminal, its folders on Files. And a
// terminal's page: the terminal with its quick commands beside it (.termdesk10).
import type { ReactNode } from 'react'
import { Glyph } from '@/components/glyph'
import { Panel } from '@/components/panel'
import { cn } from '@/lib/utils'

/** The row, headed by a few words ("On apps-01"); `quiet` keeps the words for screen readers. */
export function Places({ cap, quiet, children }: { cap: string; quiet?: boolean; children: ReactNode }) {
	return (
		<fieldset aria-label={cap} data-match="places" className="flex min-w-0 flex-wrap items-center gap-1.75">
			{!quiet && (
				<span aria-hidden="true" className="mr-2 text-ui font-name text-ink-2 @max-history/page:w-full">
					{cap}
				</span>
			)}
			{children}
		</fieldset>
	)
}

/** One place: its mark, its name, and a few quiet words. */
export function PlaceButton({
	on,
	disabled,
	mark,
	name,
	mono,
	end,
	large,
	onClick,
}: {
	on: boolean
	disabled?: boolean
	/** A state dot or an icon. */
	mark: ReactNode
	name: string
	/** A folder's name, as it is typed. */
	mono?: boolean
	end?: string
	/** On the Terminal: a little larger, what opens in it in the code face. */
	large?: boolean
	onClick: () => void
}) {
	return (
		<button
			type="button"
			aria-pressed={on}
			disabled={disabled}
			onClick={onClick}
			data-match={on ? 'place-on' : 'place'}
			className={cn(
				'flex min-h-9 max-w-full items-center gap-2.25 rounded-8 border border-line-strong bg-surface px-3 py-1.75 text-left text-more text-ink-2 transition-rail hover:text-ink',
				'aria-pressed:bg-brand-soft aria-pressed:font-semibold aria-pressed:text-brand',
				'disabled:cursor-default disabled:text-ink-3',
				large ? 'aria-pressed:border-brand-edge-2' : 'aria-pressed:border-brand',
				large &&
					'gap-2 rounded-10 border-line px-3.5 py-2.5 text-sline hover:bg-brand-soft hover:text-brand disabled:hover:bg-surface @max-cells-s:px-2.5 @max-cells-s:py-2 @max-cells-s:text-more',
			)}
		>
			{mark}
			<span className={cn('min-w-0 wrap-anywhere', mono && 'font-mono text-mono')}>{name}</span>{' '}
			{end && (
				<span
					className={cn(
						'font-normal text-ink-3',
						large ? 'font-mono text-fine @max-cells-xs:hidden' : 'text-tag',
					)}
				>
					{end}
				</span>
			)}
		</button>
	)
}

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
