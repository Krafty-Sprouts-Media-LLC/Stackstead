// A restore, v6 (design, section 8): Choose, Prepare, Check, Apply. The test
// copy's address and its password (shown once, on the page that started the
// restore), the checks, which other services an apply would change, and
// Apply, Discard or Undo.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useEffect, useState } from 'react'
import { toast } from 'sonner'
import { backupsPath, post, type Restore, restorePasswords, restoreQuery } from '@/api/backups'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Dot, type DotTone } from '@/components/dot'
import { Go } from '@/components/link'
import { MORE, Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { when } from '@/lib/format'
import { usePartHref } from '@/screens/apps/PartChoice'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const STATE: Record<Restore['state'], [DotTone, string, string]> = {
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
	discarded: ['off', 'Discarded', 'The test copy is gone. Nothing live changed.'],
	failed: ['err', 'Did not finish', 'Nothing live changed unless it says otherwise below.'],
	undone: ['off', 'Undone', 'The live service is back on the data from before the restore.'],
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
	const back = usePartHref(r.data?.serviceId, 'backups')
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
	if (!r.data)
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="text-title font-semibold tracking-tight">Restore</h1>
				<p className="mt-1.5 text-ink-2">
					{r.isError ? `This restore could not be read. ${r.error.message}` : 'Looking at the restore…'}
				</p>
			</div>
		)
	const x = r.data
	const [tone, label, sentence] = STATE[x.state]
	const failedChecks = x.checks.filter((c) => !c.ok)
	const at = step(x.state)
	const facts: [string, ReactNode][] = [
		['Copies of', x.members.join(', ')],
		[
			'Address',
			x.address ? (
				<a
					key="address"
					href={`https://${x.address}`}
					target="_blank"
					rel="noreferrer"
					className="break-all underline"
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
	]
	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-start justify-between gap-3">
				<div className="min-w-0">
					<div className="flex flex-wrap items-center gap-3">
						<h1 className="text-title font-semibold tracking-tight break-words">
							Restore of {x.members[0] ?? 'a service'}
						</h1>
						<StateWord tone={tone}>{label}</StateWord>
					</div>
					<p className="mt-1.5 text-ink-2">
						From {when(x.pointAt)}. {sentence}
					</p>
				</div>
				<div className="flex flex-wrap items-center gap-2">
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
				</div>
			</header>
			<ol className="mt-5 flex flex-wrap gap-x-5 gap-y-2 text-ui" aria-label="Steps">
				{STEPS.map((s, i) => (
					<li
						key={s}
						className={
							i === at ? 'flex items-center gap-2 font-medium text-ink' : 'flex items-center gap-2 text-ink-3'
						}
						aria-current={i === at ? 'step' : undefined}
					>
						<Dot tone={i < at ? 'ok' : i === at ? tone : 'off'} />
						{s}
					</li>
				))}
			</ol>
			{x.error && (
				<div className="mt-5">
					<FormError>{x.error}</FormError>
				</div>
			)}
			<div className="mt-7 grid items-start gap-10 lg:grid-cols-2">
				<Section title="The test copy">
					<dl className="divide-y divide-line">
						{facts.map(([k, v]) => (
							<div key={k} className="flex justify-between gap-4 py-2">
								<dt className="text-ink-2">{k}</dt>
								<dd className="min-w-0 text-right font-medium">{v}</dd>
							</div>
						))}
					</dl>
				</Section>
				<Section title="Checks" count={x.checks.length || undefined}>
					{x.checks.length === 0 ? (
						<p className="text-ink-2">The checks run once the copy is up.</p>
					) : (
						<ul className="divide-y divide-line">
							{x.checks.map((c) => (
								<li key={c.name} className="flex items-start gap-2 py-2">
									<Dot tone={c.ok ? 'ok' : 'err'} className="mt-1.5" />
									<span>
										<b className="font-medium">{c.name}</b>
										<span className="text-ink-2"> · {c.detail}</span>
										<span className="sr-only">{c.ok ? ' (passed)' : ' (did not pass)'}</span>
									</span>
								</li>
							))}
						</ul>
					)}
				</Section>
			</div>
			<Go href={back ?? `/${w.id}/backups`} className={`${MORE} mt-7`}>
				Back to its backups
			</Go>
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
		</div>
	)
}
