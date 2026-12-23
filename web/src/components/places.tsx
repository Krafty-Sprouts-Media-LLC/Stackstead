// Where a tool works, as buttons in a row (redesign/v10 interiors.css .places82): an app's parts on its
// Terminal, its folders on Files. And the quick commands under a terminal (.commands82).
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** The row, headed by a few words ("Connect to"). */
export function Places({ cap, children }: { cap: string; children: ReactNode }) {
	return (
		<fieldset aria-label={cap} data-v7="places" className="flex min-w-0 flex-wrap items-center gap-1.75">
			<span aria-hidden="true" className="mr-2 text-ui font-name text-ink-2 @max-history/page:w-full">
				{cap}
			</span>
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
	onClick: () => void
}) {
	return (
		<button
			type="button"
			aria-pressed={on}
			disabled={disabled}
			onClick={onClick}
			data-v7={on ? 'place-on' : 'place'}
			className={cn(
				'flex min-h-9 max-w-full items-center gap-2.25 rounded-8 border border-line-strong bg-surface px-3 py-1.75 text-left text-more text-ink-2 transition-rail hover:text-ink',
				'aria-pressed:border-brand aria-pressed:bg-brand-soft aria-pressed:font-semibold aria-pressed:text-brand',
				'disabled:cursor-default disabled:text-ink-3',
			)}
		>
			{mark}
			<span className={cn('min-w-0 wrap-anywhere', mono && 'font-mono text-mono')}>{name}</span>{' '}
			{end && <span className="text-tag font-normal text-ink-3">{end}</span>}
		</button>
	)
}

/** A command to start from: what it types, and what it is for. */
export type Try = { command: string; what: string }

/** The commands under a terminal: one press types one at the prompt, it does not run. */
export function QuickCommands({ tries, onTry }: { tries: Try[]; onTry: (command: string) => void }) {
	return (
		<section
			aria-label="Quick commands"
			data-v7="commands"
			className="flex min-w-0 flex-wrap items-center gap-1.75 rounded-card border border-line bg-surface px-5.5 py-4 shadow-panel max-page:rounded-13 @max-dash-m/page:px-4"
		>
			<h2 className="mr-2 text-ui font-name text-ink-2 @max-history/page:w-full">Quick commands</h2>
			{tries.map((t) => (
				<button
					key={t.command}
					type="button"
					data-v7="command"
					data-tip="Types it at the prompt; press Enter to run it"
					onClick={() => onTry(t.command)}
					className="grid max-w-full min-w-0 gap-1 rounded-7 bg-fill px-2.5 py-1.75 text-left transition-bg hover:bg-brand-soft"
				>
					<code className="text-note font-medium wrap-anywhere text-brand">{t.command}</code>
					<span className="text-fine text-ink-3">{t.what}</span>
				</button>
			))}
		</section>
	)
}
