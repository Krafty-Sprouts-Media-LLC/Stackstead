// A part's Deployments, v6 (first drawn as demo v4 service-deployments.tsx): the list with
// Roll back, one deployment's steps, failure reason and log (live while it
// runs, over Server-Sent Events), and the trigger log below.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { RotateCcwIcon } from 'lucide-react'
import { useState } from 'react'
import type { Service } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { Dot, type DotTone } from '@/components/dot'
import { Empty } from '@/components/empty'
import { Go } from '@/components/link'
import { MORE, Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { ago, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { updateWords, versionLabel } from '@/lib/version'
import { RollbackDialog } from '@/routes/apps/part/DeployDialog'
import { TriggerLog } from '@/routes/apps/part/TriggerLog'
import { dot } from '@/routes/apps/part/tone'
import {
	DEP_STATUS,
	type Deployment,
	type DeploymentDetail,
	deploymentQuery,
	deploymentsQuery,
	TRIGGER_WORD,
	took,
	useEventStream,
	wsPath,
} from '@/routes/services/queries'
import { RollbackTag } from '@/routes/services/rollback'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** The deploy steps, in the order a deploy runs them (design 9). */
const STEPS: [key: string, name: string][] = [
	['checks', 'Checks'],
	['pull', 'Pull'],
	['before', 'Before'],
	['release', 'Release step'],
	['start', 'Start new copies'],
	['health', 'Health check'],
	['switch', 'Switch'],
	['stop', 'Stop old copies'],
	['after', 'After'],
]

const STEP_NAME: Record<string, string> = Object.fromEntries(STEPS)

function stepState(d: Deployment, i: number): [DotTone, string] {
	if (d.status === 'succeeded') return ['ok', 'Done']
	if (d.status === 'cancelled') return ['off', 'Cancelled']
	if (d.status === 'failed') {
		const at = STEPS.findIndex(([k]) => k === d.failedStep)
		if (at < 0) return i === 0 ? ['err', 'Failed'] : ['off', 'Skipped']
		return i < at ? ['ok', 'Done'] : i === at ? ['err', 'Failed'] : ['off', 'Skipped']
	}
	return ['off', 'Waiting']
}

const depStatus = (s: string): [DotTone, string] => {
	const d = DEP_STATUS[s]
	return d ? [dot(d[0]), d[1]] : ['off', s]
}

/** The Deployments tab. */
export function DeploymentsTab({ s, onDeploy }: { s: Service; onDeploy: () => void }) {
	const w = useCurrentWorkspace()
	const can = atLeast(w.role, 'developer')
	const deps = useQuery(deploymentsQuery(w.id, s.id))
	const [open, setOpen] = useState<string | null>(null)
	const [rollback, setRollback] = useState<Deployment | null>(null)
	const list = deps.data ?? []
	const current = list.find((d) => d.status === 'succeeded')
	const running = list.filter((d) => d.status === 'running' || d.status === 'queued')

	return (
		<div className="grid grid-cols-1 gap-10">
			{running.map((d) => (
				<LiveDeployment key={d.id} d={d} onOpen={() => setOpen(d.id)} />
			))}
			<Section
				title="Deployments"
				note={
					<>
						Runs <span className="font-mono break-all">{s.image}</span>. Each deployment keeps a snapshot of
						its image and settings; the last 5 are kept for rollback.
					</>
				}
			>
				{deps.isPending ? (
					<p role="status" className="text-ink-2">
						Looking at its deployments…
					</p>
				) : deps.isError ? (
					<div className="grid justify-items-start gap-2">
						<FormError>{deps.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => deps.refetch()}>
							Try again
						</Button>
					</div>
				) : list.length === 0 ? (
					<Empty
						title="No deployments yet"
						text={`Nothing of ${s.name} runs until its first deploy. Each deployment keeps a snapshot of its image and settings for rollback.`}
						action={can && <Button onClick={onDeploy}>Deploy now</Button>}
					/>
				) : (
					// v6's deploy rows (redesign/v6 apps.js depRow): the state's icon, what was
					// deployed, one line of where it came from, who, when and how long, and its actions.
					<ul aria-label="Deployments" className="divide-y divide-line">
						{list.map((d) => {
							const [t, word] = depStatus(d.status)
							const live = d === current
							return (
								<li key={d.id} className="flex items-start gap-3 py-3.5 first:pt-0">
									<Dot tone={live ? 'ok' : t} className="mt-1.5" />
									<div className="min-w-0 flex-1">
										<p className="font-semibold break-words">
											{updateWords(d) ??
												(d.commitMessage || versionLabel(d.tag, d.source === 'git' ? d.commit : null))}
										</p>
										<p className="mt-px flex flex-wrap gap-x-2.5 text-more text-ink-3">
											<span className={cn('font-medium', live ? 'text-ok' : TONE_INK[t])}>
												{live ? 'Live' : word}
											</span>
											<RollbackTag d={d} />
											<span>{d.source === 'git' ? 'Built from Git' : 'From registry'}</span>
											<Go
												href={`/${w.id}/deployments/${d.id}`}
												className="font-mono underline decoration-line-strong underline-offset-2 hover:text-ink"
											>
												{updateWords(d)
													? 'Details'
													: versionLabel(d.tag, d.source === 'git' ? d.commit : null)}
											</Go>
											<span>
												{d.startedBy || (TRIGGER_WORD[d.trigger] ?? d.trigger)}, {ago(d.createdAt)}
											</span>
											{d.finishedAt ? (
												<span>took {took(d.startedAt ?? d.createdAt, d.finishedAt)}</span>
											) : (
												<span>running</span>
											)}
										</p>
										{d.label && !updateWords(d) && <p className="text-note text-ink-3">{d.label}</p>}
										{d.status === 'failed' && (
											<p className="text-note text-ink-3 break-words">
												Failed at {STEP_NAME[d.failedStep ?? ''] ?? d.failedStep}: {d.reason}
											</p>
										)}
									</div>
									<div className="flex shrink-0 items-center gap-1.5">
										{can && d.status === 'succeeded' && !live && (
											<Button variant="ghost" size="sm" onClick={() => setRollback(d)}>
												<RotateCcwIcon data-icon="inline-start" />
												Roll back to this
											</Button>
										)}
										<Button variant="ghost" size="sm" onClick={() => setOpen(d.id)}>
											Details
										</Button>
										<Go href={`/${w.id}/deployments/${d.id}`} className={MORE}>
											The whole deploy
										</Go>
									</div>
								</li>
							)
						})}
					</ul>
				)}
			</Section>
			<TriggerLog s={s} onOpen={setOpen} />

			<Sheet open={!!open} onOpenChange={(o) => !o && setOpen(null)}>
				<SheetContent side="right" className="w-full sm:max-w-2xl">
					{open && (
						<Detail
							id={open}
							canRollback={
								can &&
								list.find((d) => d.id === open)?.status === 'succeeded' &&
								list.find((d) => d.id === open) !== current
							}
							onRollback={() => setRollback(list.find((d) => d.id === open) ?? null)}
						/>
					)}
				</SheetContent>
			</Sheet>
			{can && (
				<RollbackDialog
					deployment={rollback}
					serviceName={s.name}
					onOpenChange={(o) => !o && setRollback(null)}
					onDone={(id) => setOpen(id)}
				/>
			)}
		</div>
	)
}

/** Follows a running deployment: its log text and status as they change. */
function useDeploymentEvents(ws: string, d: Pick<Deployment, 'id' | 'status'>) {
	const qc = useQueryClient()
	const [text, setText] = useState('')
	const [status, setStatus] = useState<Pick<Deployment, 'status' | 'failedStep' | 'reason'> | null>(null)
	const live = d.status === 'running' || d.status === 'queued'
	const state = useEventStream(
		live ? `${wsPath(ws)}/deployments/${d.id}/events` : null,
		['log', 'status'],
		(event, data) => {
			if (event === 'log') setText((t) => t + (data as { text: string }).text)
			else {
				const st = data as Pick<Deployment, 'status' | 'failedStep' | 'reason'>
				setStatus(st)
				if (st.status !== 'running' && st.status !== 'queued') {
					void qc.invalidateQueries({ queryKey: ['services', ws] })
					void qc.invalidateQueries({ queryKey: ['deployments', ws, d.id] })
					// The deploy took the staged changes live: refresh the bar and the lists.
					void qc.invalidateQueries({ queryKey: ['staged', ws] })
					void qc.invalidateQueries({ queryKey: ['projects', ws] })
				}
			}
		},
	)
	return { text, status, state }
}

function LogBox({ text, empty }: { text: string; empty: string }) {
	return (
		<div className="overflow-hidden rounded-xl bg-term ring-1 ring-line">
			<pre
				className="scroll-thin max-h-105 overflow-auto p-3 font-mono text-note leading-5 break-words whitespace-pre-wrap text-term-ink"
				role="log"
				aria-label="Deployment log"
			>
				{text || <span className="font-sans opacity-60">{empty}</span>}
			</pre>
		</div>
	)
}

/** A deployment in flight: its live log on the tab, above the list. */
function LiveDeployment({ d, onOpen }: { d: Deployment; onOpen: () => void }) {
	const w = useCurrentWorkspace()
	const { text } = useDeploymentEvents(w.id, d)
	return (
		<Section
			title={updateWords(d) ?? `Deploying ${versionLabel(d.tag, d.source === 'git' ? d.commit : null)}`}
			hint="If anything fails, the version running now keeps serving."
			action={
				<Button size="sm" variant="ghost" onClick={onOpen}>
					Details
				</Button>
			}
		>
			<p className="mb-2">
				<StateWord tone="run">{d.status === 'queued' ? 'Queued' : 'Running'}</StateWord>
			</p>
			<div className="mb-3 h-1 overflow-hidden rounded-sm bg-fill-2 text-brand">
				<div className="progress-indeterminate h-full rounded-sm" />
			</div>
			<LogBox text={text} empty="Waiting for the first log lines..." />
		</Section>
	)
}

function Detail({
	id,
	canRollback,
	onRollback,
}: {
	id: string
	canRollback: boolean
	onRollback: () => void
}) {
	const w = useCurrentWorkspace()
	const q = useQuery(deploymentQuery(w.id, id))
	const base: DeploymentDetail | undefined = q.data
	const ev = useDeploymentEvents(w.id, base ?? { id, status: 'succeeded' })
	if (q.isPending)
		return (
			<p className="p-4 text-ink-2" role="status">
				Looking at the deployment…
			</p>
		)
	if (q.isError)
		return (
			<div className="p-4">
				<SheetTitle>Deployment</SheetTitle>
				<FormError>{q.error.message}</FormError>
			</div>
		)
	const d: DeploymentDetail = { ...q.data, ...(ev.status ?? {}) }
	const [tone, word] = depStatus(d.status)
	const live = d.status === 'running' || d.status === 'queued'
	return (
		<>
			<SheetHeader>
				<SheetTitle className="flex flex-wrap items-center gap-2">
					{updateWords(d) ?? `Deployment of ${versionLabel(d.tag, d.source === 'git' ? d.commit : null)}`}{' '}
					<StateWord tone={tone}>{word}</StateWord>
				</SheetTitle>
				<SheetDescription>
					{TRIGGER_WORD[d.trigger] ?? d.trigger} by {d.startedBy}, {when(d.createdAt)}
					{d.finishedAt && `, took ${took(d.startedAt ?? d.createdAt, d.finishedAt)}`}.
				</SheetDescription>
			</SheetHeader>
			<div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-4 pb-4">
				{canRollback && (
					<Button size="sm" onClick={onRollback}>
						<RotateCcwIcon data-icon="inline-start" />
						Roll back to this
					</Button>
				)}
				{d.status === 'failed' && (
					<Alert variant="destructive">
						<AlertTitle>
							This deployment failed at {STEP_NAME[d.failedStep ?? ''] ?? d.failedStep ?? 'a step'}
						</AlertTitle>
						<AlertDescription>
							<p>{d.reason}</p>
							<p className="mt-1">The version before it kept running; nothing changed for visitors.</p>
						</AlertDescription>
					</Alert>
				)}
				<ol className="grid gap-2 sm:grid-cols-4">
					{STEPS.map(([k, n], i) => {
						const [t, wd] = live ? (['off', 'Waiting'] as [DotTone, string]) : stepState(d, i)
						return (
							<li
								key={k}
								className={cn('rounded-lg p-2 ring-1 ring-line', t === 'err' && 'bg-err-soft ring-err')}
							>
								<StateWord tone={t}>{wd}</StateWord>
								<p className="mt-1 text-note font-medium">
									{i + 1}. {n}
								</p>
							</li>
						)
					})}
				</ol>
				{live && (
					<div className="h-1 overflow-hidden rounded-sm bg-fill-2 text-brand">
						<div className="progress-indeterminate h-full rounded-sm" />
					</div>
				)}
				<div>
					<p className="mb-1.5 text-ui font-medium">Log</p>
					<LogBox text={live ? ev.text || d.log : d.log} empty="No log lines." />
					<p className="mt-1 text-note text-ink-3">
						Secret values are replaced with ••••. Long logs keep their start and end.
					</p>
				</div>
			</div>
		</>
	)
}

/** A state word's colour (redesign/v6 .ok-t, .bad-t, .brand-t). */
const TONE_INK: Record<DotTone, string> = {
	ok: 'text-ok',
	warn: 'text-warn',
	err: 'text-err',
	run: 'text-brand',
	off: 'text-ink-3',
}
