// The banner above the timeline: what happened in plain words and what to
// do now. A failure says what still runs, how to try again and which
// snapshot to restore, with the full error behind a disclosure; a deploy
// waiting for checks offers to go live without them (owners and admins); a
// newer push says it replaced this one; a waiting deploy asks its question.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { AskButton } from '@/assistant/Dock'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { when } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { type Pipeline, type Row, type Step, stepWord } from './model'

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
export function Banner({ d, steps, list }: { d: Pipeline; steps: Step[]; list: Row[] }) {
	const w = useCurrentWorkspace()
	const act = useDeployAction(d)
	const can = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const failedRow = list.find((r) => r.key === d.failedStep) ?? list.find((r) => r.state === 'failed')
	const checksWaiting =
		d.status === 'running' && steps.some((s) => s.key === 'checks' && s.state === 'running')

	if (d.status === 'failed') {
		const word = stepWord(d.failedStep)
		const snaps = steps.filter((s) => s.key.startsWith('snapshot:') && s.state === 'succeeded')
		return (
			<Alert variant="destructive" className="mb-3">
				<AlertTitle>
					Failed at the {word === 'deploy' ? 'start' : word} step, so nothing was switched. The current
					version keeps running.
				</AlertTitle>
				<AlertDescription>
					<p>{d.reason}</p>
					{failedRow?.message && failedRow.message !== d.reason && (
						<details className="mt-1">
							<summary className="cursor-pointer">The full error</summary>
							<pre className="mt-1 text-[12px] whitespace-pre-wrap">{failedRow.message}</pre>
						</details>
					)}
					<div className="mt-2 flex flex-wrap gap-2">
						{can && (
							<Button size="sm" disabled={act.isPending} onClick={() => act.mutate({ path: 'retry' })}>
								Retry from the {word} step
							</Button>
						)}
						{admin &&
							snaps.map((s) => (
								<RestoreSnapshot key={s.key} d={d} databaseId={s.key.slice('snapshot:'.length)} />
							))}
						<AskButton
							label="Debug with AI"
							question={`Why did this deploy fail at the ${word} step, and how do I fix it?`}
							subject={{
								label: d.services.length === 1 ? d.services[0].name : d.label || 'this deploy',
								context: { kind: 'debug', deploymentId: d.id },
							}}
						/>
					</div>
					<FormError>{act.error?.message}</FormError>
				</AlertDescription>
			</Alert>
		)
	}
	if (d.status === 'cancelled') {
		const newer = /^replaced by a newer push \((\w+)\)/.exec(d.reason ?? '')
		return (
			<div className="mb-3 rounded-md border bg-muted/40 px-3.5 py-2.5 text-[13px]">
				{newer
					? `A newer push (${newer[1]}) replaced this deploy. Nothing changed; the newer one deploys instead.`
					: `Cancelled. Nothing changed. ${d.reason ?? ''}`}
			</div>
		)
	}
	if (d.status === 'waiting') {
		const choices: [string, string][] = /Retry the snapshot/.test(d.reason ?? '')
			? [
					['retry', 'Retry the snapshot'],
					['continue', 'Go on without it'],
					['cancel', 'Cancel'],
				]
			: [
					['continue', 'Continue without a snapshot'],
					['cancel', 'Cancel'],
				]
		return (
			<div className="mb-3 rounded-md border border-amber-300 bg-amber-50 px-3.5 py-2.5 text-[13px] dark:bg-amber-950/30">
				<p className="font-medium">This deploy is waiting for a choice.</p>
				<p>{d.reason}</p>
				{can && (
					<div className="mt-2 flex flex-wrap gap-2">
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
			<div className="mb-3 rounded-md border border-sky-200 bg-sky-50 px-3.5 py-2.5 text-[13px] dark:bg-sky-950/30">
				<p>
					<b className="font-medium">The images are built and waiting for GitHub checks.</b> They go live as
					soon as every check on {short(d.commit)} passes. A failed check stops the deploy and nothing
					changes.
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
	if (d.status === 'succeeded')
		return (
			<div className="mb-3 rounded-md border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-[13px] dark:bg-emerald-950/30">
				<b className="font-medium">Live{d.finishedAt ? ` since ${when(d.finishedAt)}` : ''}.</b>{' '}
				{d.services.map((s) => s.name).join(', ')} run{d.services.length === 1 ? 's' : ''}{' '}
				{d.commit ? short(d.commit) : d.tag}.{d.label && ` ${d.label}.`}
			</div>
		)
	return null
}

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
						<label className="mt-3 flex items-center gap-2 text-foreground">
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
