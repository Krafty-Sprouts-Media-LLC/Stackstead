// The header of a settings section: its name, one sentence and its actions.
// Its own file, so the sections and the page that lists them import it without a cycle.
import type { ReactNode } from 'react'

/** A section's header: its name and one sentence. */
export function SettingsHead({
	title,
	sentence,
	actions,
}: {
	title: ReactNode
	sentence?: ReactNode
	actions?: ReactNode
}) {
	return (
		<header className="mb-7 flex flex-wrap items-start justify-between gap-3">
			<div className="min-w-0">
				<h1 className="text-title font-semibold tracking-tight">{title}</h1>
				{sentence && <p className="mt-1.5 max-w-170 text-ink-2">{sentence}</p>}
			</div>
			{actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
		</header>
	)
}
