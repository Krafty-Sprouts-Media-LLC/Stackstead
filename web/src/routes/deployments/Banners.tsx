// The banner above the timeline: what happened in plain words and what to
// do now. A failure says what still runs, how to try again and which
// snapshot to restore, with the full error behind a disclosure; a deploy
// waiting for checks offers to go live without them (owners and admins); a
// newer push says it replaced this one; a waiting deploy asks its question.
// Trying again is the page's own button, beside the deploy's name.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Glyph } from '@/components/glyph'
import { Button } from '@/components/ui/button'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { type Pipeline, type Row, type Step, stepWord } from '@/routes/deployments/model'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const short = (sha: string) => sha.slice(0, 7)

/** Calls one of a deployment's actions and refreshes it. */
export function useDeployAction(d: Pipeline) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	return useMutation({
		mutationFn: ({ path, body }: { path: string; body?: object }) =>
			api(`/api/v1/workspaces/${w.id}/deployments/${d.id}/${path}`, { method: 'POST', body: body ?? {} }),
		onSuccess: () => qc.invalidateQueries({ queryKey: ['pipeline', w.id, d.id] }),
	})
}

/** The banner for a deployment's state. */
export function Banner({
	d,
	steps,
	list,
	first = false,
}: {
	d: Pipeline
	steps: Step[]
	list: Row[]
	/** Nothing ran before this deploy, so nothing is still live. */
	first?: boolean
}) {
	const w = useCurrentWorkspace()
	const act = useDeployAction(d)
	const can = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const failedRow = list.find((r) => r.key === d.failedStep) ?? list.find((r) => r.state === 'failed')
	const checksWaiting =
		d.status === 'running' && steps.some((s) => s.key === 'checks' && s.state === 'running')

	if (d.status === 'failed') {
		const word = stepWord(d.failedStep)
		const step = (failedRow?.parent ? undefined : failedRow?.label) ?? (word === 'deploy' ? 'start' : word)
		const snaps = steps.filter((s) => s.key.startsWith('snapshot:') && s.state === 'succeeded')
		const raw = failedRow?.message && failedRow.message !== d.reason ? failedRow.message : ''
		return (
			<div className={cn(BOX, 'bg-err-soft')}>
				<div className="flex flex-wrap items-start gap-x-4 gap-y-3">
					<Glyph name="alert" className="shrink-0 text-err-ink" />
					<div className="min-w-0 flex-1 basis-60">
						<p className="font-semibold text-err-ink">
							It stopped at {step.toLowerCase()}.{' '}
							{first ? 'Nothing was live before it.' : 'The version before is still live.'}
						</p>
						{d.reason && <p className="mt-0.5 text-ink-2 whitespace-pre-line">{d.reason}</p>}
						{raw && (
							<details className="mt-1.5 text-note text-ink-2">
								<summary className="cursor-pointer underline decoration-line-strong underline-offset-3">
									Show the error
								</summary>
								<pre className="mt-2 rounded-lg bg-term px-3 py-2.5 font-mono text-note break-words whitespace-pre-wrap text-term-err">
									{raw}
								</pre>
							</details>
						)}
					</div>
					<div className="flex flex-wrap items-center gap-1.5">
						{admin &&
							snaps.map((s) => (
								<RestoreSnapshot key={s.key} d={d} databaseId={s.key.slice('snapshot:'.length)} />
							))}
					</div>
				</div>
				<FormError>{act.error?.message}</FormError>
			</div>
		)
	}
	if (d.status === 'cancelled') {
		const newer = /^replaced by a newer push \((\w+)\)/.exec(d.reason ?? '')
		return (
			<div className={cn(BOX, 'bg-sunken')}>
				{newer
					? `A newer push (${newer[1]}) replaced this deploy. Nothing changed; the newer one deploys instead.`
					: `Cancelled. Nothing changed. ${d.reason ?? ''}`}
			</div>
		)
	}
	if (d.status === 'waiting') {
		const what = /Retry the backup|without a backup/.test(d.reason ?? '') ? 'backup' : 'snapshot'
		const choices: [string, string][] = /Retry the (snapshot|backup)/.test(d.reason ?? '')
			? [
					['retry', `Retry the ${what}`],
					['continue', 'Go on without it'],
					['cancel', 'Cancel'],
				]
			: [
					['continue', `Continue without a ${what}`],
					['cancel', 'Cancel'],
				]
		return (
			<div className={cn(BOX, 'bg-warn-soft')}>
				<p className="font-semibold text-warn-ink">This deploy is waiting for a choice.</p>
				{d.reason && <p className="mt-0.5">{d.reason}</p>}
				{can && (
					<div className="mt-2.5 flex flex-wrap items-center gap-1.5">
						{choices.map(([c, label]) => (
							<Button
								key={c}
								size="sm"
								variant={c === 'cancel' ? 'outline' : 'default'}
								disabled={act.isPending}
								onClick={() => act.mutate({ path: 'snapshot-choice', body: { choice: c } })}
							>
								{label}
							</Button>
						))}
					</div>
				)}
				<FormError>{act.error?.message}</FormError>
			</div>
		)
	}
	if (checksWaiting)
		return (
			<div className={cn(BOX, 'bg-brand-soft')}>
				<p>
					<b className="font-semibold text-ink">The images are built and waiting for GitHub's checks.</b> They
					go live only when every check on {short(d.commit)} passes; the version before keeps serving until
					then.
				</p>
				{admin && (
					<Button
						size="sm"
						variant="outline"
						className="mt-2"
						disabled={act.isPending}
						onClick={() => act.mutate({ path: 'skip-checks' })}
					>
						Go live without waiting
					</Button>
				)}
				<FormError>{act.error?.message}</FormError>
			</div>
		)
	// A live deploy needs no banner: its state word says it (v6 drawing).
	return null
}

/** V10's strip in the deploy's panel (redesign/v10 .problem81): one at a time, above the steps. */
const BOX = 'mx-5.5 mb-4 rounded-9 px-3.25 py-2.75 text-more text-ink-2 @max-dash-m/page:mx-4'

/** Restores the snapshot taken before this deployment's release step. */
function RestoreSnapshot({ d, databaseId }: { d: Pipeline; databaseId: string }) {
	const w = useCurrentWorkspace()
	const [open, setOpen] = useState(false)
	const [rollback, setRollback] = useState(false)
	const db = useQuery({
		queryKey: ['services', w.id, databaseId],
		queryFn: () => api<{ name: string }>(`/api/v1/workspaces/${w.id}/services/${databaseId}`),
	})
	const snaps = useQuery({
		queryKey: ['snapshots', w.id, databaseId],
		queryFn: async () =>
			(
				await api<{ snapshots: { id: string; deploymentId: string | null; takenAt: string }[] }>(
					`/api/v1/workspaces/${w.id}/databases/${databaseId}/snapshots`,
				)
			).snapshots,
	})
	const snap = snaps.data?.find((s) => s.deploymentId === d.id)
	if (!db.data || !snap) return null
	return (
		<>
			<Button size="sm" variant="outline" onClick={() => setOpen(true)}>
				Restore the snapshot of {db.data.name} from {when(snap.takenAt)}
			</Button>
			<Confirm
				open={open}
				onOpenChange={setOpen}
				title={`Restore ${db.data.name}?`}
				desc={
					<>
						<span className="block">{`The apps linked to it stop while it restores, in one transaction: a restore that fails changes nothing. It goes back to how it was at ${when(snap.takenAt)}, just before this release step. Changes since then are lost.`}</span>
						<label className="mt-3 flex items-center gap-2 text-ink">
							<input type="checkbox" checked={rollback} onChange={(e) => setRollback(e.target.checked)} />
							Also roll the app back to the version before this deploy
						</label>
					</>
				}
				action="Restore"
				typed={db.data.name}
				onConfirm={async () => {
					await api(`/api/v1/workspaces/${w.id}/snapshots/${snap.id}/restore`, {
						method: 'POST',
						body: { confirm: db.data?.name, rollbackApp: rollback },
					})
					toast.success(`Restoring ${db.data?.name}. Activity says when it is done.`)
				}}
			/>
		</>
	)
}
