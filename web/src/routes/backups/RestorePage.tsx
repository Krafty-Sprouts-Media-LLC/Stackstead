// A restore (redesign/v10-refresh core/views/restore.js and interiors.css .restore82; the restore
// study, #196): the backup comes back into a test copy beside the live
// service, is checked, and only then replaces the live data, with what it
// replaced kept 7 days for Undo. On top, the restore's state and the one action
// that fits; the four steps as a bar; the test copy (its address, and its
// password shown once, on the page that started the restore); the checks; what
// comes back and what Apply changes, in plain words; and beside them, which
// backup it is. The parts are chosen when the restore starts; Apply puts back
// all of them (#866 asks for unticking one here).
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
	AlertTriangleIcon,
	CheckIcon,
	CircleCheckIcon,
	CircleXIcon,
	CopyIcon,
	ExternalLinkIcon,
	GlobeIcon,
	LoaderCircleIcon,
	LockIcon,
	RotateCcwIcon,
} from 'lucide-react'
import { type ReactNode, useEffect, useState } from 'react'
import { toast } from 'sonner'
import { projectsQuery, type StagedChange, stagedQuery } from '@/api/apps'
import { backupsPath, post, type Restore, restorePasswords, restoreQuery, storagesQuery } from '@/api/backups'
import { AskButton } from '@/assistant/Dock'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { copy } from '@/components/copy'
import type { DotTone } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { InfoHint } from '@/components/hint'
import { Go } from '@/components/link'
import { Panel } from '@/components/panel'
import { MORE } from '@/components/section'
import { StateWord } from '@/components/state'
import { Button, buttonVariants } from '@/components/ui/button'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { andList, changeName, changesWord, mine } from '@/routes/apps/changes'
import { usePartHref } from '@/routes/apps/PartChoice'
import { describeChange } from '@/routes/apps/part/StagedBar'
import { useRefreshService, wsPath } from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { restoreSettingChange, restoreSettingName } from './restore-settings'

const STATE: Record<Restore['state'], [DotTone, string, string]> = {
	preparing: ['run', 'Preparing', 'Restoring the backup into new volumes and starting the test copy…'],
	checking: ['run', 'Checking', 'The copy is running; its checks are under way…'],
	ready: [
		'ok',
		'Ready to look at',
		'Open the copy and look around, then apply it or discard it. Nothing live has changed.',
	],
	applying: ['run', 'Applying', 'Taking an undo point, then moving the live service onto the restored data…'],
	applied: ['ok', 'Applied', 'The live service runs on the restored data.'],
	discarded: ['off', 'Discarded', 'The test copy was removed. Nothing live changed.'],
	failed: ['err', 'Did not finish', 'Nothing live changed. Discard it, or Undo if it had switched.'],
	undone: ['off', 'Undone', 'The live service is back on the data from before the restore.'],
}

const STEPS = ['Backup selected', 'Prepare copy', 'Verify data', 'Apply'] as const

/** Where a restore is on the four steps: each step before it is done. */
export function restoreStep(s: Restore['state']): number {
	return { preparing: 1, checking: 2, ready: 3, applying: 3, applied: 4, discarded: 3, failed: 1, undone: 4 }[
		s
	]
}

/** A part of a service in words, as "What comes back" names it. */
export function partWords(part: string): string {
	return { database: 'Its database', volumes: 'Its volumes', settings: 'Its settings' }[part] ?? `Its ${part}`
}

/** The four steps (redesign/v10-refresh .restore82): each done one ticked, the one under way in brand. */
function StepBar({
	at,
	finished,
	last,
	children,
}: {
	at: number
	finished: boolean
	last: string
	children: ReactNode
}) {
	return (
		<Panel match="steps" label="How far it is" className="my-5 p-5.5 max-page:p-4">
			<ol aria-label="Steps" className="my-3.5 flex flex-wrap gap-3">
				{STEPS.map((s, i) => {
					const past = i < at || finished
					const now = i === at && !finished
					return (
						<li
							key={s}
							data-match={now ? 'step-now' : 'step'}
							aria-current={now ? 'step' : undefined}
							aria-label={past ? `${s}, done` : undefined}
							className={cn(
								'flex flex-restore-step items-center gap-2.5 text-more font-badge-s',
								now ? 'text-brand' : 'text-ink-3',
							)}
						>
							<b
								aria-hidden="true"
								className={cn(
									'grid size-6.5 shrink-0 place-items-center rounded-full font-black',
									past ? 'bg-ok-soft text-ok-ink' : now ? 'bg-brand text-brand-ink' : 'bg-fill',
								)}
							>
								{past ? <Glyph name="check" size="sm" /> : i + 1}
							</b>
							{i === 3 ? last : s}
						</li>
					)
				})}
			</ol>
			<p className="mt-2 pt-3.25 text-note text-ink-3">{children}</p>
		</Panel>
	)
}

function H2({ children, hint }: { children: ReactNode; hint?: string }) {
	return (
		<h2 className="flex items-center gap-1.75 text-h2 font-panel tracking-step">
			{children}
			{hint && <InfoHint text={hint} />}
		</h2>
	)
}

/**
 * Under "Its settings": what they are, and each one the backup would change
 * against today's (#1098). Variables are not settings: they stay as they are.
 */
function SettingsBack({ x }: { x: Restore }) {
	const what =
		'Memory, copies, start command, health check and its other settings, as they were in the backup. Variables stay as they are.'
	const sub = 'text-note text-ink-3'
	if (!x.settings)
		return (
			<p className={sub} data-match="todo-sub">
				{what}
			</p>
		)
	if (x.settings.length === 0)
		return (
			<p className={sub} data-match="todo-sub">
				The backup’s settings are the same as today’s, so nothing changes.
			</p>
		)
	return (
		<>
			<p className={sub} data-match="todo-sub">
				The backup’s settings differ from today’s in{' '}
				{x.settings.length === 1 ? 'one place' : `${x.settings.length} places`}:
			</p>
			<ul aria-label="Settings that change" className="mt-1 text-note">
				{x.settings.map((c) => (
					<li key={c.target}>
						{restoreSettingName(c)} <span className="text-ink-3">{restoreSettingChange(c)}</span>
					</li>
				))}
			</ul>
		</>
	)
}

/** The person's changes waiting on the services a restore's Apply deploys: they would go live with it, so Apply waits (#1099). */
function useApplyWaiting(ws: string, x: Restore | undefined, enabled: boolean): StagedChange[] {
	const env = x?.environmentId ?? ''
	const staged = useQuery({ ...stagedQuery(ws, env), enabled: enabled && !!env })
	const ids = new Set(x?.deploys ?? [])
	// A shared variable's change goes live with any deploy in its environment,
	// the restore's included (#1141).
	return mine(staged.data ?? []).filter((r) => (r.serviceId ? ids.has(r.serviceId) : r.kind === 'variable'))
}

/** The waiting changes in the Apply dialog, each with Discard, and Review on the app's page (#1099). */
function ApplyWaiting({ x, rows }: { x: Restore; rows: StagedChange[] }) {
	const w = useCurrentWorkspace()
	const refresh = useRefreshService()
	const projects = useQuery(projectsQuery(w.id))
	const [busy, setBusy] = useState('')
	const [error, setError] = useState('')
	if (rows.length === 0) return null
	const env = x.environmentId ?? ''
	const project = projects.data?.find((p) => p.environments.some((e) => e.id === env))
	const envName = project?.environments.find((e) => e.id === env)?.name
	const q = project && project.environments.length > 1 && envName ? `?env=${encodeURIComponent(envName)}` : ''
	const names = [...new Set(rows.map((r) => r.serviceName ?? (r.serviceId ? 'A part' : 'Shared variables')))]
	const discardable = rows.filter((r) => r.kind !== 'service')
	const discard = async (ids: string[]) => {
		setBusy(ids.join())
		setError('')
		try {
			await post(`${wsPath(w.id)}/environments/${env}/staged/discard`, { ids })
			toast(
				ids.length === 1
					? `${changeName(rows.find((r) => r.id === ids[0]) ?? rows[0])} is as it was.`
					: 'Discarded.',
			)
			await refresh(w.id, undefined, env)
		} catch (e) {
			setError(e instanceof Error ? e.message : 'Nothing was discarded. Try again.')
		} finally {
			setBusy('')
		}
	}
	return (
		<div className="mt-4 rounded-xl border border-warn/40 bg-warn-soft p-3.5 text-ui">
			<p className="flex items-start gap-2 text-warn-ink">
				<AlertTriangleIcon className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
				<span>
					<b className="font-semibold">
						{andList(names)} {names.length === 1 && names[0] !== 'Shared variables' ? 'has' : 'have'}{' '}
						{changesWord(rows.length)} waiting to deploy.
					</b>{' '}
					They would go live with the restore, so Apply waits until they are deployed or discarded. Nothing is
					lost by waiting.
				</span>
			</p>
			<ul aria-label="Changes waiting" className="mt-2.5 grid gap-1.5">
				{rows.map((r) => {
					const d = describeChange(r)
					return (
						<li key={r.id} className="flex min-w-0 items-center gap-2 rounded-lg bg-surface px-2.5 py-1.5">
							<span className="min-w-0 flex-1 break-words">
								<span className="font-medium">{changeName(r)}</span>
								<span className="text-ink-3">
									{' '}
									{d.before} → {d.after}
								</span>
							</span>
							{r.kind !== 'service' && (
								<Button
									size="sm"
									variant="ghost"
									disabled={!!busy}
									aria-label={`Discard ${changeName(r)}`}
									onClick={() => discard([r.id])}
								>
									Discard
								</Button>
							)}
						</li>
					)
				})}
			</ul>
			<FormError>{error}</FormError>
			<div className="mt-2.5 flex flex-wrap items-center gap-2">
				{project && (
					<Go
						href={`/${w.id}/apps/${project.slug ?? project.id}${q}`}
						className={buttonVariants({ size: 'sm', variant: 'outline' })}
					>
						Review in {project.name}
					</Go>
				)}
				{discardable.length > 1 && (
					<Button
						size="sm"
						variant="ghost"
						disabled={!!busy}
						onClick={() => discard(discardable.map((r) => r.id))}
					>
						Discard all {discardable.length}
					</Button>
				)}
			</div>
		</div>
	)
}

export function RestorePage({ id }: { id: string }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const r = useQuery(restoreQuery(w.id, id))
	const storages = useQuery(storagesQuery(w.id))
	const back = usePartHref(r.data?.serviceId, 'backups')
	const dev = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const [password] = useState(() => restorePasswords.get(id))
	const [confirm, setConfirm] = useState<'apply' | 'undo' | 'discard' | null>(null)
	const waiting = useApplyWaiting(w.id, r.data, admin && r.data?.state === 'ready')
	// Shown once: leaving the page forgets it.
	useEffect(() => () => void restorePasswords.delete(id), [id])
	const act = (what: string) => post(`${backupsPath(w.id)}/restores/${id}/${what}`)
	const done = () => qc.invalidateQueries({ queryKey: ['backups', w.id] })
	const discard = useMutation({
		mutationFn: () => act('discard'),
		onSuccess: () => {
			toast.success('Discarding the test copy. Nothing live changed.')
			done()
		},
		onError: (e) => toast.error(e.message),
	})
	if (!r.data)
		return (
			<div>
				<h1 className="text-page font-hello tracking-title8">Restore</h1>
				<p className="mt-1.5 text-ink-2">
					{r.isError ? `This restore could not be read. ${r.error.message}` : 'Looking at the restore…'}
				</p>
			</div>
		)
	const x = r.data
	const name = x.members[0] ?? 'a service'
	const [tone, label, sentence] = STATE[x.state]
	const at = restoreStep(x.state)
	const finished = x.state === 'applied' || x.state === 'undone'
	const copyUp = x.state === 'ready' || x.state === 'applying'
	const passed = x.checks.filter((c) => c.ok).length
	const failedChecks = x.checks.length - passed
	const storage = storages.data?.find((s) => s.id === x.storageId)?.name
	const lead =
		x.state === 'applied'
			? 'Applied after its test copy was checked.'
			: x.state === 'undone'
				? 'Applied, then undone.'
				: 'Into a test copy first: nothing live changes until you apply it.'

	return (
		<div className="@container/page tracking-body">
			<header className="flex flex-wrap items-start justify-between gap-3.5">
				<div className="min-w-0">
					<div
						data-match="h1"
						className="flex flex-wrap items-center gap-3 text-page font-hello tracking-title8"
					>
						<h1 className="break-words">Restore {name}</h1>
						<span className="text-more tracking-body">
							<StateWord tone={tone}>{label}</StateWord>
						</span>
					</div>
					<p data-match="lead" className="mt-1.5 text-ink-2">
						From the backup of {when(x.pointAt)}. {lead}
					</p>
				</div>
				<div className="flex flex-wrap items-center gap-2">
					{dev && (x.state === 'ready' || x.state === 'failed') && (
						<Button variant="ghost" disabled={discard.isPending} onClick={() => setConfirm('discard')}>
							Discard
						</Button>
					)}
					{admin && x.state === 'ready' && <Button onClick={() => setConfirm('apply')}>Apply</Button>}
					{admin && (x.state === 'applied' || x.state === 'failed') && (
						<Button variant="outline" onClick={() => setConfirm('undo')}>
							<RotateCcwIcon data-icon="inline-start" />
							Undo
						</Button>
					)}
				</div>
			</header>

			<StepBar at={at} finished={finished} last={x.state === 'undone' ? 'Undone' : 'Apply'}>
				{sentence}
			</StepBar>

			{x.error && (
				<div className="mb-5">
					<FormError>{x.error}</FormError>
				</div>
			)}
			{x.state === 'applied' && (
				<div className="mb-5 flex items-center gap-3 rounded-card bg-ok-soft px-5.5 py-3.5 max-page:rounded-13 max-page:px-4">
					<CircleCheckIcon className="size-4.5 shrink-0 text-ok-ink" aria-hidden="true" />
					<div className="min-w-0">
						<p className="font-semibold">{name} runs on the restored data</p>
						<p className="text-more text-ink-2">
							What it replaced is kept, labelled “before restore”, until{' '}
							{when(new Date(Date.parse(x.updatedAt) + 7 * 86_400_000).toISOString())}. Undo puts it back.
						</p>
					</div>
				</div>
			)}

			<div className="mt-1.5 grid grid-cols-1 gap-10 @min-restore-s/page:grid-cols-restore-s @min-restore/page:grid-cols-restore @min-restore/page:gap-14">
				<Panel match="restore-main" label="What is restored" className="p-5.5 max-page:p-4">
					<section aria-label="The test copy">
						<H2 hint="A copy of the service on the restored data, beside the live one, at its own address. It is removed when you apply or discard.">
							The test copy
						</H2>
						{copyUp ? (
							<ul className="mt-1.5">
								<li
									data-match="line"
									className="flex min-h-13 items-center gap-3.5 py-2.5 @max-restore-s/page:flex-wrap"
								>
									<GlobeIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
									<div className="min-w-0 flex-1">
										<p className="font-mono text-more leading-5 font-medium break-all">
											{x.address || 'No web address (it is not an app with a port)'}
										</p>
										{x.address && (
											<p className="text-note text-ink-3">Behind a password, so only you see it</p>
										)}
									</div>
									{x.address && (
										<a
											href={`https://${x.address}`}
											target="_blank"
											rel="noreferrer"
											className={buttonVariants({ variant: 'outline', size: 'sm' })}
										>
											Open
											<ExternalLinkIcon data-icon="inline-end" />
										</a>
									)}
								</li>
								<li className="flex min-h-13 items-center gap-3.5 border-t border-line py-2.5 @max-restore-s/page:flex-wrap">
									<LockIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
									<div className="min-w-0 flex-1">
										<p>
											<span className="text-note text-ink-3">User</span>{' '}
											<b className="font-mono font-medium">{x.username}</b>{' '}
											<span className="ml-2.5 text-note text-ink-3">Password</span>{' '}
											{password ? (
												<b className="font-mono text-more leading-5 font-medium break-all">{password}</b>
											) : (
												<span className="text-ink-3">shown once, when the restore started</span>
											)}
										</p>
										<p className="text-note text-ink-3">
											{password ? 'Shown once, here. It goes with the copy.' : 'It goes with the copy.'}
										</p>
									</div>
									{password && (
										<Button
											size="sm"
											variant="ghost"
											onClick={() => {
												copy(password)
												toast.success('Password copied.')
											}}
										>
											<CopyIcon data-icon="inline-start" />
											Copy
										</Button>
									)}
								</li>
							</ul>
						) : (
							<p className="mt-2 text-ink-3">
								{x.state === 'preparing' || x.state === 'checking'
									? 'It opens here once it is running.'
									: x.state === 'failed'
										? 'It did not start.'
										: `Removed: the restore is ${label.toLowerCase()}.`}
							</p>
						)}
					</section>

					<section aria-label="Checks" className="mt-11">
						<H2>
							Checks
							{x.checks.length > 0 && (
								<span className="font-medium text-ink-3 tabular-nums">
									{passed} of {x.checks.length}
								</span>
							)}
						</H2>
						{x.checks.length === 0 ? (
							<p className="mt-2 text-ink-3">
								{x.state === 'checking' ? (
									<span className="inline-flex items-center gap-2">
										<LoaderCircleIcon className="size-4 animate-spin text-brand" aria-hidden="true" />
										Under way…
									</span>
								) : (
									'They run once the copy is up.'
								)}
							</p>
						) : (
							<ul className="mt-1.5 divide-y divide-line">
								{x.checks.map((c) => (
									<li key={c.name} className="flex min-h-10.5 items-center gap-3.5 py-2">
										{c.ok ? (
											<CircleCheckIcon className="size-4 shrink-0 text-ok-ink" aria-hidden="true" />
										) : (
											<CircleXIcon className="size-4 shrink-0 text-err-ink" aria-hidden="true" />
										)}
										<span className="min-w-0">
											{c.name}
											{c.detail && <span className="text-ink-3">: {c.detail}</span>}
											<span className="sr-only">{c.ok ? ' (passed)' : ' (did not pass)'}</span>
										</span>
									</li>
								))}
							</ul>
						)}
					</section>

					{(x.state === 'ready' || x.state === 'applying') && (
						<>
							<section aria-label="What to put back" className="mt-11" data-match="put-back">
								<H2 hint="The parts chosen when the restore started. Apply puts back all of them.">
									What to put back
								</H2>
								<ul className="mt-1">
									{x.parts.map((p) => (
										<li
											key={p}
											className="flex items-start gap-3 border-line py-3 not-first:border-t"
											data-match="todo"
										>
											<span
												data-match="tick"
												className="mt-px grid size-4.5 shrink-0 place-items-center rounded-5 border border-brand bg-brand text-center text-knob transition-bg"
												aria-hidden="true"
											>
												<CheckIcon className="size-3.5" strokeWidth={2.6} />
											</span>
											<div className="min-w-0">
												<p data-match="todo-title">{partWords(p)}</p>
												{p === 'settings' ? (
													<SettingsBack x={x} />
												) : (
													<p className="text-note text-ink-3" data-match="todo-sub">
														{p === 'volumes'
															? 'Its files become the backup’s'
															: 'Its data becomes the backup’s'}
													</p>
												)}
											</div>
										</li>
									))}
								</ul>
								<p className="text-note text-ink-3">
									To put back fewer, discard this and start again with only those ticked.
								</p>
							</section>

							<section aria-label="What Apply changes" className="mt-11" data-match="apply-changes">
								<H2>What Apply changes</H2>
								<dl className="mt-1.5">
									{(
										[
											[
												'Replaced',
												`${x.members.join(', ')}: ${x.parts.map((p) => partWords(p).toLowerCase()).join(', ')}`,
											],
											...(x.alsoAffected.length
												? [['Also switched', `${x.alsoAffected.join(', ')}: they share a volume with it`]]
												: []),
											[
												'Left alone',
												x.parts.includes('settings')
													? 'Its code, variables and addresses'
													: 'Its code, variables, addresses and settings',
											],
											['How', 'Through a deploy, after an undo point is taken'],
											['Kept for Undo', 'What it used, labelled “before restore”, 7 days'],
										] as [string, string][]
									).map(([k, v]) => (
										<div
											key={k}
											className="flex items-baseline justify-between gap-4 border-line py-2.25 not-first:border-t"
											data-match="kv"
										>
											<dt className="shrink-0 text-ink-3">{k}</dt>
											<dd className="min-w-0 text-right font-medium">{v}</dd>
										</div>
									))}
								</dl>
								<p className="mt-2 text-note text-ink-3">
									Anything written to {name} since {when(x.pointAt)} is not in the backup. Look at the copy
									first.
									{failedChecks > 0 &&
										` ${failedChecks} ${failedChecks === 1 ? 'check' : 'checks'} did not pass.`}
								</p>
							</section>
						</>
					)}
				</Panel>

				<aside
					data-match="restore-side"
					className="min-w-0 divide-y divide-line rounded-card border border-line bg-surface p-5.5 max-page:rounded-13 max-page:p-4"
					aria-label="About this restore"
				>
					<div className="pb-3.5">
						<p
							data-match="side-label"
							className="mb-0.75 flex items-center gap-1.25 text-more leading-4.5 font-badge-s text-ink-3"
						>
							Backup
						</p>
						<p className="font-medium">{when(x.pointAt)}</p>
						{storage && <p className="mt-0.5 text-note text-ink-3">From {storage}</p>}
					</div>
					<div className="py-3.5">
						<p className="mb-0.75 flex items-center gap-1.25 text-more leading-4.5 font-badge-s text-ink-3">
							What comes back
						</p>
						<p className="font-medium">
							{x.parts.map((p, i) => (i ? partWords(p).toLowerCase() : partWords(p))).join(', ')}
						</p>
						<p className="mt-0.5 text-note text-ink-3">Of {x.members.join(', ')}</p>
					</div>
					<div className="py-3.5">
						<p className="mb-0.75 flex items-center gap-1.25 text-more leading-4.5 font-badge-s text-ink-3">
							Started
						</p>
						<p className="font-medium">{when(x.createdAt)}</p>
						<p className="mt-0.5 text-note text-ink-3">Recorded in Activity</p>
					</div>
					<div className="grid justify-items-start gap-1 pt-3.5">
						<AskButton
							label="Ask about restoring"
							question={`What does restoring ${name} change?`}
							subject={{ label: name, context: { kind: 'explain', serviceId: x.serviceId } }}
						/>
						<Go href={back ?? `/${w.id}/backups`} className={MORE}>
							Back to its backups
						</Go>
					</div>
				</aside>
			</div>

			<Confirm
				open={confirm === 'apply'}
				onOpenChange={(o) => !o && setConfirm(null)}
				title={`Apply this restore to ${name}?`}
				desc={
					<span className="grid gap-2">
						<span>
							An undo point is taken first. Then the test copy stops and {x.members.join(' and ')}{' '}
							{x.members.length === 1 ? 'switches' : 'switch'} to the restored data through a deploy. What
							they used is kept 7 days for Undo.
						</span>
						{x.alsoAffected.length > 0 && (
							<span>
								{x.alsoAffected.length === 1
									? 'This service shares a volume with it and switches too'
									: 'These services share a volume with it and switch too'}
								: <b>{x.alsoAffected.join(', ')}</b>.
							</span>
						)}
						{failedChecks > 0 && (
							<span>
								{failedChecks} {failedChecks === 1 ? 'check' : 'checks'} did not pass. Apply only if you
								looked and are sure.
							</span>
						)}
					</span>
				}
				body={<ApplyWaiting x={x} rows={waiting} />}
				blocked={waiting.length > 0}
				action="Apply"
				onConfirm={async () => {
					await act('apply')
					done()
					setConfirm(null)
				}}
			/>
			<Confirm
				open={confirm === 'discard'}
				onOpenChange={(o) => !o && setConfirm(null)}
				destructive={false}
				title="Discard the test copy?"
				desc={`The copy and its address go. ${name} was never touched, so nothing changes for it.`}
				action="Discard"
				onConfirm={async () => {
					await discard.mutateAsync()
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
					done()
					setConfirm(null)
				}}
			/>
		</div>
	)
}
