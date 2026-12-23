// The heading of one machine's page, a server's or the control server's (redesign/v10 .app-head on
// #/server/…): its mark, its name with its state, a line of facts, what it reports about itself, and
// the page's actions. The same on every one of its tabs.
import type { ReactNode } from 'react'
import { Dot, type DotTone } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { StateWord } from '@/components/state'

/** One thing the machine reports: its name, its tone and its words. */
export type Check = [name: string, tone: DotTone, words: string]

/** The heading. */
export function MachineHead({
	name,
	state,
	meta,
	notes,
	checks,
	actions,
}: {
	name: string
	state: { tone: DotTone; word: string }
	/** The line under the name. */
	meta: ReactNode
	/** What needs saying before the checks: why it does not report. */
	notes?: ReactNode
	checks: Check[]
	actions?: ReactNode
}) {
	return (
		<header
			data-v7="app-head"
			className="flex flex-wrap items-center justify-between gap-4.5 max-page:items-start max-page:gap-3.25"
		>
			<div data-v7="app-id" className="flex min-w-0 items-center gap-3.5 max-md:items-start">
				<span
					aria-hidden="true"
					data-v7="machine-mark"
					className="mt-0.5 grid size-10 shrink-0 place-items-center self-start rounded-11 bg-brand-soft text-brand max-md:size-9"
				>
					<Glyph name="server" className="size-5" />
				</span>
				<div className="min-w-0">
					<h1
						data-v7="h1"
						className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 text-page font-hello tracking-title8 break-words"
					>
						<span className="min-w-0 wrap-anywhere">{name}</span>{' '}
						<StateWord tone={state.tone} className="text-more tracking-none">
							{state.word}
						</StateWord>
					</h1>
					<div
						data-v7="app-meta"
						className="mt-1.5 flex flex-wrap gap-x-4 gap-y-1 text-ui text-ink-3 max-page:mt-1.25"
					>
						{meta}
					</div>
					{notes}
					{checks.length > 0 && (
						<p data-v7="checks" className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-note">
							{checks.map(([n, tone, words]) => (
								<span key={n} className="inline-flex items-center gap-1.5">
									<Dot tone={tone} />
									<b className="font-medium">{n}</b>
									<span className="text-ink-3">{words}</span>
								</span>
							))}
						</p>
					)}
				</div>
			</div>
			{actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
		</header>
	)
}
