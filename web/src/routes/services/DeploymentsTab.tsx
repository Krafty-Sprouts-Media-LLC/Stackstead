// Service deployments tab (demo v4 service-deployments.tsx): the list with
// Roll back, one deployment's steps, failure reason and log (live while it
// runs, over Server-Sent Events), and the trigger log below.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { RotateCcwIcon } from 'lucide-react'
import { useState } from 'react'
import type { Service } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { A, EmptyState, Panel, SimpleTable, Status, type Tone } from '@/components/kit'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { ago, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { RollbackDialog } from './DeployDialog'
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
} from './queries'
import { TriggerLog } from './TriggerLog'

/** The deploy steps, in the order a deploy runs them (design 9). */
const STEPS: [key: string, name: string][] = [
	['checks', 'Checks'],
	['pull', 'Pull'],
	['release', 'Release step'],
	['start', 'Start new copies'],
	['health', 'Health check'],
	['switch', 'Switch'],
	['stop', 'Stop old copies'],
]

const STEP_NAME: Record<string, string> = Object.fromEntries(STEPS)

function stepState(d: Deployment, i: number): [Tone, string] {
	if (d.status === 'succeeded') return ['ok', 'Done']
	if (d.status === 'cancelled') return ['idle', 'Cancelled']
	if (d.status === 'failed') {
		const at = STEPS.findIndex(([k]) => k === d.failedStep)
		if (at < 0) return i === 0 ? ['err', 'Failed'] : ['idle', 'Skipped']
		return i < at ? ['ok', 'Done'] : i === at ? ['err', 'Failed'] : ['idle', 'Skipped']
	}
	return ['idle', 'Waiting']
}

const depStatus = (s: string): [Tone, string] => DEP_STATUS[s] ?? ['idle', s]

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
		<>
			{running.map((d) => (
				<LiveDeployment key={d.id} d={d} onOpen={() => setOpen(d.id)} />
			))}
			<Panel
				title="Deployments"
				hint={
					<>
						Runs <span className="font-mono">{s.image}</span>. Each deployment keeps a snapshot of its image
						and settings; the last 5 are kept for rollback.
					</>
				}
				pad={false}
			>
				{deps.isPending ? (
					<Skeleton className="m-4 h-24" role="status" aria-label="Loading deployments" />
				) : deps.isError ? (
					<div className="space-y-2 p-4">
						<FormError>{deps.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => deps.refetch()}>
							Try again
						</Button>
					</div>
				) : list.length === 0 ? (
					<EmptyState
						icon="ph-rocket-launch"
						title="No deployments yet"
						text={`Nothing of ${s.name} runs until its first deploy. Each deployment keeps a snapshot of its image and settings for rollback.`}
						action={can && <Button onClick={onDeploy}>Deploy now</Button>}
					/>
				) : (
					<div className="overflow-x-auto">
						<SimpleTable
							rows={list}
							rowKey={(d) => d.id}
							onRow={(d) => setOpen(d.id)}
							cols={[
								{
									id: 'status',
									h: 'Status',
									cell: (d) => {
										const [t, word] = depStatus(d.status)
										return <Status tone={t}>{d === current ? 'Live' : word}</Status>
									},
								},
								{
									id: 'tag',
									h: 'Version',
									cell: (d) => (
										<>
											<span className="mr-2 text-[12px] text-muted-foreground">
												{d.source === 'git' ? 'Built from Git' : 'From registry'}
											</span>
											<A
												to="/w/$ws/deployments/$id"
												params={{ ws: w.id, id: d.id }}
												className="font-mono text-[12px]"
												onClick={(e) => e.stopPropagation()}
											>
												{d.source === 'git' && d.commit ? d.commit.slice(0, 7) : d.tag}
											</A>
											{d.commitMessage && (
												<span
													className="block max-w-[340px] truncate text-[13px] text-foreground"
													title={d.commitMessage}
												>
													{d.commitMessage}
												</span>
											)}
											{d.label && <span className="block text-[12px] text-muted-foreground">{d.label}</span>}
											{d.status === 'failed' && (
												<span className="block max-w-[340px] truncate text-[12px] text-muted-foreground">
													Failed at {STEP_NAME[d.failedStep ?? ''] ?? d.failedStep}: {d.reason}
												</span>
											)}
										</>
									),
								},
								{ id: 'via', h: 'From', cell: (d) => TRIGGER_WORD[d.trigger] ?? d.trigger },
								{ id: 'by', h: 'By', className: 'hidden md:table-cell', cell: (d) => d.startedBy },
								{
									id: 'when',
									h: 'Started',
									cell: (d) => <span className="whitespace-nowrap">{ago(d.createdAt)}</span>,
								},
								{
									id: 'took',
									h: 'Took',
									className: 'hidden sm:table-cell',
									cell: (d) =>
										d.finishedAt ? (
											took(d.startedAt ?? d.createdAt, d.finishedAt)
										) : (
											<span className="text-muted-foreground">running</span>
										),
								},
								{
									id: 'act',
									h: <span className="sr-only">Actions</span>,
									className: 'text-right',
									cell: (d) =>
										can && d.status === 'succeeded' && d !== current ? (
											<Button
												variant="outline"
												size="sm"
												onClick={(e) => {
													e.stopPropagation()
													setRollback(d)
												}}
											>
												<RotateCcwIcon data-icon="inline-start" />
												Roll back
											</Button>
										) : null,
								},
							]}
						/>
					</div>
				)}
			</Panel>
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
		</>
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
		<div className="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950">
			<pre
				className="scroll-thin max-h-[420px] overflow-auto p-3 font-mono text-[12px] leading-5 whitespace-pre-wrap text-zinc-200"
				role="log"
				aria-label="Deployment log"
			>
				{text || <span className="font-sans text-zinc-500">{empty}</span>}
			</pre>
		</div>
	)
}

/** A deployment in flight: its live log on the tab, above the list. */
function LiveDeployment({ d, onOpen }: { d: Deployment; onOpen: () => void }) {
	const w = useCurrentWorkspace()
	const { text } = useDeploymentEvents(w.id, d)
	return (
		<Panel
			className="mb-5"
			title={
				<span className="inline-flex items-center gap-2">
					Deploying {d.tag} <Status tone="run">{d.status === 'queued' ? 'Queued' : 'Running'}</Status>
				</span>
			}
			hint="If anything fails, the version running now keeps serving."
			actions={
				<Button size="sm" variant="ghost" onClick={onOpen}>
					Details
				</Button>
			}
		>
			<div className="mb-3 h-1 overflow-hidden rounded bg-muted text-cobalt-500">
				<div className="progress-indeterminate h-full rounded" />
			</div>
			<LogBox text={text} empty="Waiting for the first log lines..." />
		</Panel>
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
			<div className="space-y-3 p-4" role="status" aria-label="Loading deployment">
				<Skeleton className="h-6 w-48" />
				<Skeleton className="h-40 w-full" />
			</div>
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
					Deployment of {d.tag} <Status tone={tone}>{word}</Status>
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
						const [t, wd] = live ? (['idle', 'Waiting'] as [Tone, string]) : stepState(d, i)
						return (
							<li
								key={k}
								className={cn('rounded-md border p-2', t === 'err' && 'border-rose-300 dark:border-rose-900')}
							>
								<Status tone={t}>{wd}</Status>
								<p className="mt-1 text-[12px] font-medium">
									{i + 1}. {n}
								</p>
							</li>
						)
					})}
				</ol>
				{live && (
					<div className="h-1 overflow-hidden rounded bg-muted text-cobalt-500">
						<div className="progress-indeterminate h-full rounded" />
					</div>
				)}
				<div>
					<p className="mb-1.5 text-[13px] font-medium">Log</p>
					<LogBox text={live ? ev.text || d.log : d.log} empty="No log lines." />
					<p className="mt-1 text-[12px] text-muted-foreground">
						Secret values are replaced with ••••. Long logs keep their start and end.
					</p>
				</div>
			</div>
		</>
	)
}
