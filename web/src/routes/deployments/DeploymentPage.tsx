// The pipeline screen (design 11, demo/pipeline-v2.html): one deployment,
// from the push to live. A header with the commit, what started it and the
// actions its state allows; a banner; the timeline beside the chosen step's
// log (stacked on a phone). The browser tab's title follows the state.
import { useQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useState } from 'react'
import { ApiError } from '@/api/client'
import { FormError } from '@/auth/layout'
import { A, EmptyState, PageHeader, Panel, Status, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { when } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { Banner, useDeployAction } from './Banners'
import {
	chosen,
	isLive,
	type Pipeline,
	pipelineQuery,
	rows,
	type Step,
	secs,
	stepsQuery,
	stepWord,
} from './model'
import { StepLog } from './StepLog'
import { Timeline } from './Timeline'

const STATE: Record<string, [Tone, string, string]> = {
	queued: ['idle', 'Queued', '◷ Queued'],
	running: ['run', 'Deploying', '◐ Deploying'],
	waiting: ['warn', 'Waiting for a choice', '◷ Waiting for a choice'],
	succeeded: ['ok', 'Live', '✓ Live'],
	failed: ['err', 'Failed', '✕ Failed'],
	cancelled: ['idle', 'Cancelled', '– Cancelled'],
}

const TRIGGER: Record<string, string> = {
	git: 'a push',
	dashboard: 'the dashboard',
	ci: 'CI',
	registry: 'a new image in the registry',
	rollback: 'a rollback',
	promote: 'a promote',
}

/** The pipeline screen of deployment id. */
export function DeploymentPage({ id }: { id: string }) {
	const w = useCurrentWorkspace()
	const dep = useQuery(pipelineQuery(w.id, id))
	const live = isLive(dep.data?.status)
	const steps = useQuery(stepsQuery(w.id, id, live))
	const [now, setNow] = useState(() => Date.now())
	useEffect(() => {
		if (!live) return
		const t = setInterval(() => setNow(Date.now()), 1000)
		return () => clearInterval(t)
	}, [live])

	if (dep.isPending)
		return (
			<div className="space-y-3" role="status" aria-label="Loading the deployment">
				<Skeleton className="h-8 w-72" />
				<Skeleton className="h-64 w-full" />
			</div>
		)
	if (dep.isError || !dep.data) {
		const gone = dep.error instanceof ApiError && dep.error.status === 404
		return (
			<>
				<PageHeader title="Deployment" />
				<Panel>
					{gone ? (
						<EmptyState
							icon="ph-rocket-launch"
							title="Deployment not found"
							text="It may belong to a project you cannot see."
						/>
					) : (
						<FormError>{dep.error?.message}</FormError>
					)}
				</Panel>
			</>
		)
	}
	return <View d={dep.data} steps={steps.data ?? []} now={now} />
}

function View({ d, steps, now }: { d: Pipeline; steps: Step[]; now: number }) {
	const w = useCurrentWorkspace()
	const act = useDeployAction(d)
	const live = isLive(d.status)
	const list = useMemo(() => rows(d, steps), [d, steps])
	const [picked, setPicked] = useState<string>()
	const first = chosen(list)
	const selected = list.find((r) => r.key === picked) ?? first
	const name = d.groupName || d.services.map((s) => s.name).join(', ') || 'Deployment'
	const checksWaiting =
		d.status === 'running' && steps.some((s) => s.key === 'checks' && s.state === 'running')
	const [tone, word, title] = checksWaiting
		? (['warn', 'Waiting for checks', '◷ Waiting for checks'] as const)
		: (STATE[d.status] ?? STATE.queued)

	useEffect(() => {
		const before = document.title
		document.title = `${title} · ${name} · Stackstead`
		return () => {
			document.title = before
		}
	}, [title, name])

	const repo = Object.values(d.images)[0]?.repo
	// "Now" is never before the last thing recorded: a browser's clock may
	// run behind the server's.
	const latest = Math.max(
		new Date(d.createdAt).getTime(),
		...steps.flatMap((x) =>
			[x.startedAt, x.runAt, x.finishedAt].filter(Boolean).map((t) => new Date(t as string).getTime()),
		),
	)
	const end = d.finishedAt ? new Date(d.finishedAt).getTime() : Math.max(now, latest + 1000)
	const elapsed = secs((end - new Date(d.createdAt).getTime()) / 1000)
	const can = atLeast(w.role, 'developer')
	const parent = list.find((r) => r.key === selected?.parent)
	const logTitle = selected ? (parent ? `${parent.label} · ${selected.label}` : selected.label) : 'Log'

	return (
		<>
			<PageHeader
				title={
					<span className="inline-flex flex-wrap items-center gap-2">
						{d.commit ? `${d.commit.slice(0, 7)}` : d.tag} <Status tone={tone}>{word}</Status>
					</span>
				}
				desc={
					<span className="space-y-0.5">
						<span className="block">
							{d.commit && repo ? (
								<a
									className="font-mono underline"
									href={`https://github.com/${repo}/commit/${d.commit}`}
									target="_blank"
									rel="noreferrer"
								>
									{d.commit.slice(0, 7)}
								</a>
							) : (
								<span className="font-mono">{d.tag}</span>
							)}{' '}
							to <b>{d.environmentName}</b> · started by {TRIGGER[d.trigger] ?? d.trigger}
							{d.startedBy ? ` (${d.startedBy})` : ''} at {when(d.createdAt)} ·{' '}
							{live ? `${elapsed} so far` : `took ${elapsed}`}
							{d.label && ` · ${d.label}`}
						</span>
						<span className="block">
							{d.groupName ? (
								<>
									Deploy group <b>{d.groupName}</b>: {d.services.length} service
									{d.services.length === 1 ? '' : 's'} that go live together
								</>
							) : (
								d.services.map((s) => s.name).join(', ')
							)}{' '}
							· on{' '}
							<A to="/w/$ws/projects/$id" params={{ ws: w.id, id: d.projectId }}>
								{d.serverName || 'its server'}
							</A>
						</span>
					</span>
				}
				actions={
					can &&
					(live ? (
						<Button
							size="sm"
							variant="outline"
							disabled={act.isPending}
							onClick={() => act.mutate({ path: 'cancel' })}
						>
							Cancel
						</Button>
					) : d.status === 'failed' || d.status === 'cancelled' ? (
						<Button size="sm" disabled={act.isPending} onClick={() => act.mutate({ path: 'retry' })}>
							Retry from the {d.status === 'failed' ? stepWord(d.failedStep) : 'first'} step
						</Button>
					) : null)
				}
			/>
			<FormError>{act.error?.message}</FormError>
			<Banner d={d} steps={steps} list={list} />
			{list.length === 0 ? (
				<Panel>
					<p className="text-[13px] text-muted-foreground">
						{d.status === 'queued'
							? 'Waiting for its turn: another deploy of these services is running.'
							: 'No steps recorded for this deploy.'}
					</p>
				</Panel>
			) : (
				<div className="grid items-start gap-3.5 lg:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]">
					<Timeline
						list={list}
						start={d.createdAt}
						end={end}
						live={live}
						selected={selected?.key}
						onSelect={setPicked}
					/>
					<StepLog ws={w.id} d={d} row={selected} title={logTitle} now={end} />
				</div>
			)}
			<p className="mt-2.5 text-[12.5px] text-muted-foreground">
				Logs are kept with the deployment, so they are still here after a reload or a restart. Secret values
				are masked.
			</p>
		</>
	)
}
