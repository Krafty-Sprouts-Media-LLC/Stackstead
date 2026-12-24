// An app's backups inside the app (#1096): a part's newest moments, each with
// when, size, storage and state, and Restore, as lines in its Backups group on
// Settings (V7's rules, #1039: a new line goes where its group is, no redrawing).
// The full list stays on Backups.
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { type BackupRun, runsQuery } from '@/api/backups'
import { Go } from '@/components/link'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { ago, size } from '@/lib/format'
import { RUN } from '@/routes/backups/Runs'
import { RestoreDialog } from '@/routes/backups/ServiceBackups'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** What a moment was, in a few words: its size and where it is kept. */
export function momentWords(r: Pick<BackupRun, 'status' | 'bytes' | 'storage' | 'reason'>): string {
	if (r.status === 'failed') return r.reason || 'It failed'
	if (r.status !== 'succeeded') return r.storage
	return `${size(r.bytes)} on ${r.storage}`
}

/** A point Restore can go back to: a finished backup of the part's data, still kept. */
export const restorable = (r: BackupRun) =>
	r.status === 'succeeded' && !!r.snapshotId && r.part !== 'settings'

/**
 * A part's newest moments, newest first, each a line: when, its size and storage, its state,
 * and Restore. `seeAll` links to every moment on Backups.
 */
export function Moments({
	service,
	kind,
	postgres,
	seeAll,
	limit = 5,
}: {
	service: { id: string; name: string }
	kind: string
	postgres: boolean
	seeAll: string
	limit?: number
}) {
	const w = useCurrentWorkspace()
	const runs = useQuery(runsQuery(w.id, { service: service.id, limit }))
	const [restoring, setRestoring] = useState<BackupRun | null>(null)
	const dev = atLeast(w.role, 'developer')
	if (runs.isError)
		return <p className="py-3 text-ink-2">Its backups could not be read. {runs.error.message}</p>
	if (!runs.data) return <p className="py-3 text-ink-3">Reading its backups…</p>
	return (
		<div data-match="moments">
			{runs.data.length === 0 ? (
				<p className="py-3 text-ink-3">No backup yet. Back up now makes the first.</p>
			) : (
				<ul aria-label={`${service.name}’s backups`}>
					{runs.data.map((r) => (
						<li
							key={r.id}
							data-match="moment"
							className="flex min-h-13 items-center justify-between gap-4.5 border-line py-2 not-first:border-t max-page:flex-wrap"
						>
							<span className="min-w-0 flex-1">
								<span title={r.finishedAt ?? r.queuedAt}>{ago(r.finishedAt ?? r.queuedAt)}</span>
								<span data-match="s7-sh" className="block text-note leading-sh text-ink-3">
									{momentWords(r)}
									{r.trigger === 'manual' ? ' · by hand' : ''}
									{r.kept ? ' · kept for good' : ''}
								</span>
							</span>
							<span className="flex min-w-0 flex-wrap items-center justify-end gap-2.5 max-page:w-full max-page:justify-start">
								<StateWord tone={RUN[r.status][0]}>{RUN[r.status][1]}</StateWord>
								{dev && restorable(r) && (
									<Button size="sm" variant="outline" onClick={() => setRestoring(r)}>
										Restore
									</Button>
								)}
							</span>
						</li>
					))}
				</ul>
			)}
			<p className="border-t border-line py-3 text-note">
				<Go href={seeAll} className="font-medium text-brand hover:underline">
					Every backup of {service.name}, on Backups
				</Go>
			</p>
			<RestoreDialog
				run={restoring}
				service={service}
				kind={kind}
				postgres={postgres}
				onOpenChange={(o) => !o && setRestoring(null)}
			/>
		</div>
	)
}

/** A part's newest backup, in a line of the app's Backups group, with Restore at its part. */
export function LastBackup({ service, restoreHref }: { service: string; restoreHref: string }) {
	const w = useCurrentWorkspace()
	const runs = useQuery(runsQuery(w.id, { service, limit: 1 }))
	const r = runs.data?.[0]
	// Restore is for developers and up, and only toward a point that can still be put back.
	const canRestore = atLeast(w.role, 'developer') && !!r && restorable(r)
	if (runs.isError) return <span className="text-ink-3">Could not be read</span>
	if (!runs.data) return <span className="text-ink-3">Reading…</span>
	if (!r) return <span className="text-ink-3">No backup yet</span>
	return (
		<span className="flex min-w-0 flex-wrap items-center justify-end gap-2.5">
			<span className="min-w-0 truncate text-ink-2" title={r.finishedAt ?? r.queuedAt}>
				{ago(r.finishedAt ?? r.queuedAt)} · {momentWords(r)}
			</span>
			<StateWord tone={RUN[r.status][0]}>{RUN[r.status][1]}</StateWord>
			{canRestore && (
				<Go
					href={restoreHref}
					className="text-note font-medium text-brand underline-offset-3 hover:underline"
				>
					Restore
				</Go>
			)}
		</span>
	)
}
