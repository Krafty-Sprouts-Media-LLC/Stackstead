// The heading of one machine's page, a server's or the control server's (redesign/v10-refresh refresh.css
// .hostTitle10): its mark, its name with its state, a line of facts, and the page's actions. What it
// reports about itself is in System details on its Overview; its other tabs say here what is wrong.
import type { ReactNode } from 'react'
import { Dot, type DotTone } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { StateBadge } from '@/components/panel'

/** One thing the machine reports: its name, its tone and its words. */
export type Check = [name: string, tone: DotTone, words: string]

/** The heading. */
export function MachineHead({
	name,
	state,
	meta,
	notes,
	checks = [],
	actions,
}: {
	name: string
	state: { tone: DotTone; word: string }
	/** The line under the name. */
	meta: ReactNode
	/** What needs saying before the checks: why it does not report. */
	notes?: ReactNode
	/** What is wrong, on a tab that does not say it below. */
	checks?: Check[]
	actions?: ReactNode
}) {
	return (
		<header data-v7="app-head" className="flex flex-wrap items-center justify-between gap-x-2.75 gap-y-3">
			<div data-v7="app-id" className="flex min-w-0 items-center gap-3.5 max-md:items-start">
				<span
					aria-hidden="true"
					data-v7="machine-mark"
					className="grid size-12 shrink-0 place-items-center self-start rounded-13 bg-brand-soft text-brand max-md:size-9 max-md:rounded-11"
				>
					<Glyph name="server" className="size-6 max-md:size-5" />
				</span>
				<div className="min-w-0">
					<h1
						data-v7="h1"
						className="flex min-w-0 flex-wrap items-center gap-2.25 text-page font-hello tracking-title8 break-words max-page:text-page-s"
					>
						<span className="min-w-0 wrap-anywhere">{name}</span>{' '}
						<StateBadge tone={state.tone} wrap className="tracking-none">
							{state.word}
						</StateBadge>
					</h1>
					<div data-v7="app-meta" className="mt-1.25 flex flex-wrap gap-x-2 gap-y-1 text-more text-ink-2">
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
