// A restore (design, section 8): Choose, Prepare, Check, Apply. The test
// copy's address and its password (shown once, on the page that started the
// restore), the checks, which other services an apply would change, and
// Apply, Discard or Undo.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { backupsPath, post, type Restore, restorePasswords, restoreQuery } from '@/api/backups'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Dot, KV, PageTitle, Panel, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { when } from '@/lib/format'
import { HrefLink } from '@/shell/thing-nav'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const STATE: Record<Restore['state'], [Tone, string, string]> = {
	preparing: ['run', 'Preparing', 'Restoring into new volumes and starting the test copy…'],
	checking: ['run', 'Checking', 'The copy is running; its checks are under way…'],
	ready: ['ok', 'Ready to look at', 'Open the copy, look around, then apply it or discard it.'],
	applying: [
		'run',
		'Applying',
		'Taking an undo point, then switching the live service to the restored data…',
	],
	applied: [
		'ok',
		'Applied',
		'The live service runs on the restored data. What it replaced is kept 7 days for Undo.',
	],
	discarded: ['idle', 'Discarded', 'The test copy is gone. Nothing live changed.'],
	failed: ['err', 'Did not finish', 'Nothing live changed unless it says otherwise below.'],
	undone: ['idle', 'Undone', 'The live service is back on the data from before the restore.'],
}

const STEPS = ['Choose', 'Prepare', 'Check', 'Apply'] as const

function step(s: Restore['state']): number {
	return { preparing: 1, checking: 2, ready: 3, applying: 3, applied: 4, discarded: 3, failed: 1, undone: 4 }[
		s
	]
}

export function RestorePage({ id }: { id: string }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const r = useQuery(restoreQuery(w.id, id))
	const dev = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const [password] = useState(() => restorePasswords.get(id))
	const [confirm, setConfirm] = useState<'apply' | 'undo' | null>(null)
	// Shown once: leaving the page forgets it.
	useEffect(() => () => void restorePasswords.delete(id), [id])
	const act = (what: string) => post(`${backupsPath(w.id)}/restores/${id}/${what}`)
	const discard = useMutation({
		mutationFn: () => act('discard'),
		onSuccess: () => {
			toast.success('Discarding the test copy.')
			qc.invalidateQueries({ queryKey: ['backups', w.id] })
		},
		onError: (e) => toast.error(e.message),
	})
	if (r.isError) return <FormError>{r.error.message}</FormError>
	if (!r.data) return <p className="text-ink-2">Looking at the restore…</p>
	const x = r.data
	const [tone, label, sentence] = STATE[x.state]
	const failedChecks = x.checks.filter((c) => !c.ok)
	return (
		<>
			<PageTitle
				kind="history"
				title={`Restore of ${x.members[0] ?? 'a service'}`}
				state={{ tone, label }}
				sentence={`From ${when(x.pointAt)}. ${sentence}`}
				actions={
					<>
						{admin && x.state === 'ready' && <Button onClick={() => setConfirm('apply')}>Apply</Button>}
						{dev && (x.state === 'ready' || x.state === 'failed') && (
							<Button variant="outline" disabled={discard.isPending} onClick={() => discard.mutate()}>
								Discard
							</Button>
						)}
						{admin && (x.state === 'applied' || x.state === 'failed') && (
							<Button variant="outline" onClick={() => setConfirm('undo')}>
								Undo
							</Button>
						)}
					</>
				}
			/>
			<ol className="mb-5 flex flex-wrap gap-2" aria-label="Steps">
				{STEPS.map((s, i) => (
					<li
						key={s}
						className="flex items-center gap-2 rounded-lg border bg-surface px-3 py-1.5 text-[13px]"
						aria-current={i === step(x.state) ? 'step' : undefined}
					>
						<Dot tone={i < step(x.state) ? 'ok' : i === step(x.state) ? tone : 'idle'} />
						{s}
					</li>
				))}
			</ol>
			<div className="grid gap-5">
				{x.error && <FormError>{x.error}</FormError>}
				<Panel title="The test copy">
					<KV
						items={[
							['Copies of', x.members.join(', ')],
							[
								'Address',
								x.address ? (
									<a
										key="address"
										href={`https://${x.address}`}
										target="_blank"
										rel="noreferrer"
										className="underline"
									>
										{x.address}
									</a>
								) : (
									'No web address (it is not an app with a port)'
								),
							],
							['User name', x.username],
							[
								'Password',
								password ? (
									<code key="password" className="font-mono">
										{password}
									</code>
								) : (
									'Shown once, when the restore started.'
								),
							],
						]}
					/>
				</Panel>
				<Panel title="Checks">
					{x.checks.length === 0 ? (
						<p className="text-ink-2">The checks run once the copy is up.</p>
					) : (
						<ul className="grid gap-2">
							{x.checks.map((c) => (
								<li key={c.name} className="flex items-start gap-2 text-[13.5px]">
									<Dot tone={c.ok ? 'ok' : 'err'} className="mt-1.5" />
									<span>
										<b className="font-medium">{c.name}</b>
										<span className="text-ink-2"> · {c.detail}</span>
									</span>
								</li>
							))}
						</ul>
					)}
				</Panel>
				<HrefLink
					href={`/w/${w.id}/services/${x.serviceId}/backups`}
					className="text-[13px] text-ink-2 underline"
				>
					Back to its backups
				</HrefLink>
			</div>
			<Confirm
				open={confirm === 'apply'}
				onOpenChange={(o) => !o && setConfirm(null)}
				title="Apply this restore?"
				desc={
					<span className="grid gap-2">
						<span>
							An undo point is taken first. Then the test copy stops and {x.members.join(' and ')} switch to
							the restored data through a deploy. What they used is kept 7 days for Undo.
						</span>
						{x.alsoAffected.length > 0 && (
							<span>
								These services share a volume with it and switch too: <b>{x.alsoAffected.join(', ')}</b>.
							</span>
						)}
						{failedChecks.length > 0 && (
							<span>{failedChecks.length} check did not pass. Apply only if you looked and are sure.</span>
						)}
					</span>
				}
				action="Apply"
				onConfirm={async () => {
					await act('apply')
					qc.invalidateQueries({ queryKey: ['backups', w.id] })
					setConfirm(null)
				}}
			/>
			<Confirm
				open={confirm === 'undo'}
				onOpenChange={(o) => !o && setConfirm(null)}
				title="Undo this restore?"
				desc="The services go back to the data they had before the restore, through a deploy. Changes made since the restore was applied are lost."
				action="Undo"
				onConfirm={async () => {
					await act('undo')
					qc.invalidateQueries({ queryKey: ['backups', w.id] })
					setConfirm(null)
				}}
			/>
		</>
	)
}
