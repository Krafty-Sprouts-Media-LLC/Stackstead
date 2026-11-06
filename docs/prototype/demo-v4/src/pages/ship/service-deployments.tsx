// Service deployments tab: the list with roll back and cancel, and one
// deployment's stage-by-stage view with its failure reason, build log and
// settings snapshot (#/service/<id>?tab=deployments&dep=<id>).
import { ArrowLeftIcon, DownloadIcon, RotateCcwIcon, SparklesIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { A, DepStatus, EmptyState, Panel, SimpleTable, Status, type Tone } from '../../components/kit'
import type { Deployment, Service } from '../../data/types'
import { useApp } from '../../state'
import { ActionDialog, type ActionSpec, depHref, logActivity, nextDepId, recordDeploy } from './common'
import { addTrigger } from './store'
import { TriggerLog } from './triggers'

const STAGES: [name: string, desc: string][] = [
	['Queued', 'Waiting for a build slot'],
	['Clone', 'Fetching the code'],
	['Build', 'Building the image'],
	['Release', 'Running release command'],
	['Start & check', 'Starting next to the old version and checking health'],
	['Switch traffic', 'Sending visitors to the new version'],
]
const DUR = ['2 s', '4 s', '1 m 38 s', '9 s', '22 s', '1 s']

function stageState(d: Deployment, i: number): [Tone, string] {
	if (d.status === 'failed') return i < (d.failedStage ?? 0) ? ['ok', 'Done'] : i === d.failedStage ? ['err', 'Failed'] : ['idle', 'Skipped']
	if (d.status === 'building') return i < (d.stage ?? 0) ? ['ok', 'Done'] : i === d.stage ? ['run', 'Running'] : ['idle', 'Waiting']
	if (d.status === 'queued') return i === 0 ? ['run', 'Waiting'] : ['idle', 'Waiting']
	if (d.status === 'cancelled') return i < 2 ? ['ok', 'Done'] : i === 2 ? ['idle', 'Cancelled'] : ['idle', 'Skipped']
	return ['ok', 'Done']
}

/** Roll back to a kept deployment: image and settings snapshot, no rebuild. */
export function rollbackSpec(s: Service, d: Deployment, update: ReturnType<typeof useApp>['update'], after?: () => void): ActionSpec {
	return {
		title: `Roll back to ${d.id}?`,
		desc: "Runs that deployment's image again. Database changes are not undone, and variables keep their current values.",
		bullets: [`"${d.msg}"${d.commit ? ` (${d.commit})` : ''}, from ${d.started}`, 'Only the image changes: settings and variables stay as they are now', 'Database changes are not undone, so the old version must still work with the database as it is', 'The current version is kept, so you can roll forward again'],
		steps: ['Using the kept image (no rebuild needed)', 'Variables keep their current values', 'Health check passed', 'Traffic switched'],
		confirm: 'Roll back',
		icon: 'ph-arrow-counter-clockwise',
		onDone: () => {
			update((w) => {
				for (const x of w.deployments) if (x.svc === s.id && x.status === 'live') x.status = 'superseded'
				const x = w.deployments.find((y) => y.id === d.id)
				if (x) x.status = 'live'
				const sv = w.services.find((y) => y.id === s.id)
				if (sv) sv.lastDeploy = d.id
				logActivity(w, `rolled back to ${d.id}`, s.name)
			})
			after?.()
			toast.success('Rolled back in 9 seconds.')
		},
	}
}

export function DeploymentsTab({ s, depId, onDeploy }: { s: Service; depId?: string; onDeploy: () => void }) {
	const { ws, wsId, update, go } = useApp()
	const rollback = (d: Deployment) => rollbackSpec(s, d, update, () => addTrigger(wsId, s, ws, { at: 'just now', source: 'Rollback', outcome: 'deployed', reason: `rolled back to ${d.id}; database changes were not undone and variables kept their current values`, dep: d.id }))
	const [action, setAction] = useState<ActionSpec | null>(null)
	const deps = ws.deployments.filter((d) => d.svc === s.id)
	const cancel = (d: Deployment) => {
		update((w) => {
			const x = w.deployments.find((y) => y.id === d.id)
			if (x) {
				x.status = 'cancelled'
				x.duration = '2m 10s'
			}
			logActivity(w, `cancelled ${d.id}`, s.name)
		})
		toast(`Cancelled ${d.id}. The live version was not touched.`)
	}

	if (depId) {
		const d = deps.find((x) => x.id === depId)
		return (
			<>
				<div className="mb-4">
					<a href={`#/service/${s.id}?tab=deployments`} className="inline-flex items-center gap-1 text-[13px] text-muted-foreground hover:underline">
						<ArrowLeftIcon className="size-3.5" /> All deployments
					</a>
				</div>
				{d ? (
					<Detail s={s} d={d} onRollback={() => setAction(rollback(d))} onCancel={() => cancel(d)} onDeploy={onDeploy} onRetry={() => setAction(retrySpec(s, d))} />
				) : (
					<EmptyState icon="ph-rocket" title="Deployment not found" text={`${depId} is not a deployment of ${s.name}.`} />
				)}
				<ActionDialog spec={action} onClose={() => setAction(null)} />
			</>
		)
	}

	function retrySpec(sv: Service, d: Deployment): ActionSpec {
		return {
			title: `Retry ${d.id}`,
			desc: 'Runs the same change again with a 5-minute health-check window, so a slow migration can finish.',
			bullets: ['The previous version keeps serving until the new one is healthy', 'If it fails again, nothing changes for visitors'],
			steps: ['Pulling the image (already cached)', 'Starting next to the current version', 'Migration add_goal_props finished in 2 m 14 s', 'Health check passed 3 of 3', 'Traffic switched'],
			confirm: 'Retry with 5 min window',
			icon: 'ph-arrow-clockwise',
			onDone: () => {
				const id = nextDepId()
				update((w) => {
					recordDeploy(w, sv.id, d.msg, 'Retry', { id, by: 'Kingsley', duration: '3m 02s' })
					w.issues = w.issues.filter((i) => !(i.target === sv.id && i.kind === 'Deploy failed'))
				})
				toast.success('The update is live. The failed-deploy alert is closed.')
				go(`#/service/${sv.id}?tab=deployments&dep=${id}`)
			},
		}
	}

	return (
		<>
			<Panel
				title={
					s.source?.type === 'git' ? (
						<>
							Deployments
							<span className="mt-0.5 block text-[12px] font-normal text-muted-foreground">
								Deploys automatically on every push to <b className="font-medium text-foreground">{s.source.branch}</b> of {s.source.repo} after GitHub checks pass. Pull requests get preview environments.
							</span>
						</>
					) : (
						<>
							Deployments
							<span className="mt-0.5 block text-[12px] font-normal text-muted-foreground">
								Runs the image <span className="font-mono">{s.source?.image}</span>. Checked for updates every night.
							</span>
						</>
					)
				}
				actions={
					<Button variant="outline" size="sm" nativeButton={false} render={<a href={`#/service/${s.id}?tab=settings&section=deploy`} />}>
						Deploy settings
					</Button>
				}
				pad={false}
			>
				{deps.length === 0 ? (
					<EmptyState
						icon="ph-rocket-launch"
						title="No deployments yet"
						text={`${s.name} is running the version it was created with. Each deployment from now on keeps a snapshot of code and settings for rollback.`}
						action={<Button onClick={onDeploy}>Deploy now</Button>}
					/>
				) : (
					<div className="overflow-x-auto">
						<SimpleTable
							rows={deps}
							onRow={(d) => go(depHref(d))}
							cols={[
								{ h: 'Status', cell: (d) => <DepStatus status={d.status} /> },
								{ h: 'ID', cell: (d) => <A to={depHref(d)} className="font-mono text-[12px]">{d.id}</A> },
								{
									h: 'Change',
									cell: (d) => (
										<>
											<span className="block max-w-[340px] truncate">{d.msg}</span>
											<span className="text-[12px] text-muted-foreground">
												{d.commit ? (
													<>
														<span className="font-mono">{d.commit}</span> on {d.branch}
													</>
												) : (
													d.via
												)}
											</span>
										</>
									),
								},
								{
									h: 'By',
									className: 'hidden md:table-cell',
									cell: (d) => (
										<>
											{d.by}
											<div className="text-[12px] text-muted-foreground">{d.via}</div>
										</>
									),
								},
								{ h: 'Started', cell: (d) => <span className="whitespace-nowrap">{d.started}</span> },
								{ h: 'Duration', className: 'hidden sm:table-cell', cell: (d) => d.duration ?? <span className="text-muted-foreground">running</span> },
								{
									h: <span className="sr-only">Actions</span>,
									className: 'text-right',
									cell: (d) =>
										d.status === 'superseded' ? (
											<Button
												variant="outline"
												size="sm"
												onClick={(e) => {
													e.stopPropagation()
													setAction(rollback(d))
												}}
											>
												<RotateCcwIcon data-icon="inline-start" />
												Roll back
											</Button>
										) : d.status === 'building' ? (
											<Button
												variant="ghost"
												size="sm"
												onClick={(e) => {
													e.stopPropagation()
													cancel(d)
												}}
											>
												Cancel
											</Button>
										) : null,
								},
							]}
						/>
					</div>
				)}
			</Panel>
			<TriggerLog s={s} />
			<ActionDialog spec={action} onClose={() => setAction(null)} />
		</>
	)
}

function Detail({ s, d, onRollback, onCancel, onDeploy, onRetry }: { s: Service; d: Deployment; onRollback: () => void; onCancel: () => void; onDeploy: () => void; onRetry: () => void }) {
	const { ask } = useApp()
	const build: [cls: string, line: string][] = [
		['text-zinc-500', '#1 [internal] load build definition from Dockerfile'],
		['text-zinc-500', '#2 [internal] load metadata for docker.io/library/php:8.4-fpm-alpine'],
		['text-zinc-200', '#5 [deps 2/4] RUN composer install --no-dev --optimize-autoloader'],
		['text-zinc-200', '#5 Installing dependencies from lock file (98 packages)'],
		['text-emerald-300', '#5 DONE 41.2s'],
		['text-zinc-200', '#7 [assets 3/4] RUN npm ci && npm run build'],
		...(d.status === 'building'
			? ([['text-zinc-200', '#7 [assets 3/4] vite v8.3.6 building for production...']] as [string, string][])
			: ([
					['text-emerald-300', '#7 DONE 33.9s'],
					['text-zinc-200', `#9 exporting to image, pushing registry.local/${s.name}:${d.commit || 'latest'}`],
					['text-emerald-300', '#9 DONE 6.1s'],
					['text-zinc-200', 'release: php artisan config:cache && php artisan route:cache'],
					['text-emerald-300', 'release: done in 2.8s'],
				] as [string, string][])),
		...(d.status === 'failed'
			? ([
					['text-zinc-200', `start: container ${s.name}-2 started`],
					['text-amber-300', 'health: GET /api/health -> timeout (attempt 3/3)'],
					['text-rose-300', 'health: failed after 60s. Rolling back: traffic stays on the previous version.'],
				] as [string, string][])
			: d.status === 'live' || d.status === 'superseded'
				? ([
						['text-emerald-300', 'health: GET /api/health 200 in 41ms (3/3)'],
						['text-emerald-300', 'traffic: switched 100% to new version, old version kept for 24 h'],
					] as [string, string][])
				: d.status === 'cancelled'
					? ([['text-zinc-500', `cancelled by ${d.by}. The live version was not touched.`]] as [string, string][])
					: []),
	]

	return (
		<>
			<div className="mb-4 flex flex-wrap items-start justify-between gap-3">
				<div className="min-w-0">
					<div className="flex flex-wrap items-center gap-2">
						<h2 className="text-lg font-semibold">{d.msg}</h2>
						<DepStatus status={d.status} />
					</div>
					<p className="mt-1 text-[13px] text-muted-foreground">
						<span className="font-mono">{d.id}</span>
						{d.commit && (
							<>
								, commit <span className="font-mono">{d.commit}</span> on {d.branch}
							</>
						)}
						, {d.via} by {d.by}, {d.started}
						{d.duration && `, took ${d.duration}`}
					</p>
				</div>
				<div className="flex gap-1.5">
					{d.status === 'failed' ? (
						<>
							<Button variant="outline" size="sm" onClick={() => ask(`Debug the failed deployment ${d.id} of ${s.name}`)}>
								<SparklesIcon data-icon="inline-start" />
								Debug with AI
							</Button>
							<Button size="sm" onClick={onRetry}>
								Retry
							</Button>
						</>
					) : d.status === 'building' ? (
						<Button variant="outline" size="sm" onClick={onCancel}>
							Cancel
						</Button>
					) : d.status === 'superseded' ? (
						<Button size="sm" onClick={onRollback}>
							<RotateCcwIcon data-icon="inline-start" />
							Roll back to this
						</Button>
					) : (
						<Button variant="outline" size="sm" onClick={onDeploy}>
							Redeploy
						</Button>
					)}
				</div>
			</div>

			{d.status === 'failed' && (
				<Alert variant="destructive" className="mb-5">
					<AlertTitle>This deployment failed at {STAGES[d.failedStage ?? 0][0]}</AlertTitle>
					<AlertDescription>
						<p>
							<span className="font-medium">What happened:</span> {d.failReason}
						</p>
						<div className="mt-2 flex flex-wrap gap-1.5">
							<Button size="sm" onClick={onRetry}>
								Retry with 5 min window
							</Button>
						</div>
					</AlertDescription>
				</Alert>
			)}

			<Panel title="Pipeline">
				<ol className="grid gap-2 sm:grid-cols-3 lg:grid-cols-6">
					{STAGES.map(([n, desc], i) => {
						const [tone, word] = stageState(d, i)
						return (
							<li
								key={n}
								className={cn(
									'rounded-md border p-2.5',
									tone === 'err' && 'border-rose-300 dark:border-rose-900',
									tone === 'run' && 'border-cobalt-300 dark:border-cobalt-800',
								)}
							>
								<div className="flex items-center justify-between gap-2">
									<Status tone={tone}>{word}</Status>
									<span className="text-[11px] text-muted-foreground">{tone === 'ok' ? DUR[i] : tone === 'run' ? 'running' : tone === 'err' ? '60 s' : ''}</span>
								</div>
								<p className="mt-1.5 text-[13px] font-medium">
									{i + 1}. {n}
								</p>
								<p className="text-[11px] text-muted-foreground">{desc}</p>
							</li>
						)
					})}
				</ol>
				{d.status === 'building' && (
					<div className="mt-3 h-1 overflow-hidden rounded bg-muted text-cobalt-500">
						<div className="progress-indeterminate h-full rounded" />
					</div>
				)}
			</Panel>

			<div className="mt-5 grid gap-5 xl:grid-cols-3">
				<div className="min-w-0 xl:col-span-2">
					<Panel
						title="Build and release log"
						actions={
							<Button variant="ghost" size="sm" onClick={() => toast(`Downloaded ${d.id}.log with secrets removed.`)}>
								<DownloadIcon data-icon="inline-start" />
								Download
							</Button>
						}
					>
						<div className="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950">
							<pre className="scroll-thin max-h-[380px] overflow-auto p-3 font-mono text-[12px] leading-5">
								{build.map(([c, l], i) => (
									<span key={i} className={cn('block', c)}>
										{l}
									</span>
								))}
							</pre>
						</div>
					</Panel>
				</div>
				<Panel title="Settings snapshot">
					<p className="text-[13px] text-muted-foreground">What this deployment ran with. Rolling back runs this image again; settings and variables keep their current values, and database changes are not undone.</p>
					<dl className="mt-3 space-y-1.5 text-[13px]">
						{(
							[
								['Image', `${s.name}:${d.commit || 'image'}`],
								['CPU limit', `${s.cpuLimit} core`],
								['Memory limit', `${s.memLimitMb} MB`],
								['Replicas', String(s.replicas ?? 1)],
								['Health check', 'GET /api/health, 30 s'],
								['Env vars', '14 (3 secret)'],
							] as const
						).map(([k, v]) => (
							<div key={k} className="flex justify-between gap-2">
								<dt className="text-muted-foreground">{k}</dt>
								<dd className="truncate font-mono text-[12px]">{v}</dd>
							</div>
						))}
					</dl>
					<p className="mt-3 text-[12px] font-medium">Changed in this deployment</p>
					<p className="font-mono text-[12px] text-emerald-700 dark:text-emerald-400">
						<span aria-label="added">+</span> CACHE_DRIVER=redis
					</p>
					<p className="font-mono text-[12px] text-rose-700 line-through dark:text-rose-400">
						<span aria-label="removed">-</span> CACHE_DRIVER=file
					</p>
				</Panel>
			</div>
		</>
	)
}
