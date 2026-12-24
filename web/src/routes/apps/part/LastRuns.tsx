// A scheduled part's newest runs, where another part shows its CPU and memory (#2003): the last one in
// words and when it runs next, then the last five with a failed one's output a press away, and a link
// to all of them.
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import type { MapPart } from '@/api/app-map'
import { Go } from '@/components/link'
import { when, whenExact } from '@/lib/format'
import { cn } from '@/lib/utils'
import { runLine } from '@/routes/apps/parts-map'
import { runsQuery, took } from '@/routes/services/queries'

const SHOWN = 5

export function LastRuns({ ws, part, href }: { ws: string; part: MapPart; href: string }) {
	const runs = useQuery({ ...runsQuery(ws, part.id), enabled: !!ws })
	const list = (runs.data ?? []).slice(0, SHOWN)
	// The newest failed run is open, until another is chosen (null: none).
	const [picked, setPicked] = useState<string | null | undefined>(undefined)
	const newest = list.find((r) => r.outcome !== 'skipped')
	const open = picked === undefined ? (newest && newest.outcome !== 'succeeded' ? newest.id : null) : picked
	return (
		<div className="mt-1.5 grid gap-2.5 text-more">
			<p className="text-ink-2">
				{part.status === 'new' ? 'It runs after its first deploy.' : runLine(part)}
			</p>
			{runs.isError ? (
				<p className="text-note text-err-ink">Its runs could not be read. {runs.error.message}</p>
			) : (
				list.length > 0 && (
					<ul aria-label={`${part.name}’s last runs`} className="border-t border-line">
						{list.map((r) => (
							<li key={r.id} className="border-b border-line">
								<button
									type="button"
									aria-expanded={open === r.id}
									onClick={() => setPicked(open === r.id ? null : r.id)}
									className="flex w-full items-baseline gap-2.5 py-2 text-left hover:text-ink"
								>
									<span className="min-w-0 flex-1" title={whenExact(r.startedAt)}>
										{when(r.startedAt)}
									</span>
									<span className="text-note text-ink-3">{took(r.startedAt, r.finishedAt)}</span>
									<span
										className={cn(
											'font-medium',
											r.outcome === 'succeeded'
												? 'text-ok-ink'
												: r.outcome === 'skipped'
													? 'text-ink-3'
													: 'text-err-ink',
										)}
									>
										{OUTCOME[r.outcome] ?? r.outcome}
										{r.outcome === 'failed' && r.exitCode != null && r.exitCode >= 0
											? ` (exit ${r.exitCode})`
											: ''}
									</span>
								</button>
								{open === r.id && (
									<pre className="scroll-thin mb-2.5 max-h-50 overflow-auto rounded-lg bg-term p-3 font-mono text-note break-words whitespace-pre-wrap text-term-ink">
										{r.output || 'It printed nothing.'}
									</pre>
								)}
							</li>
						))}
					</ul>
				)
			)}
			<Go href={href} className="justify-self-start font-medium text-brand hover:underline">
				All its runs
			</Go>
		</div>
	)
}

const OUTCOME: Record<string, string> = {
	succeeded: 'OK',
	failed: 'Failed',
	skipped: 'Skipped',
	'timed out': 'Timed out',
}
