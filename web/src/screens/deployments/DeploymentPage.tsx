// The pipeline screen (design 11, demo/pipeline-v2.html): one deployment,
// from the push to live. A header with the commit, what started it and the
// actions its state allows; a banner; the timeline beside the chosen step's
// log (stacked on a phone). The browser tab's title follows the state.
import { useQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useState } from 'react'
import { ApiError } from '@/api/client'
import { FormError } from '@/auth/layout'
import type { DotTone } from '@/components/dot'
import { Empty } from '@/components/empty'
import { Go } from '@/components/link'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { when } from '@/lib/format'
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
} from '@/routes/deployments/model'
import { useAppKey } from '@/screens/apps/PartChoice'
import { Banner, useDeployAction } from '@/screens/deployments/Banners'
import { StepLog } from '@/screens/deployments/StepLog'
import { Timeline } from '@/screens/deployments/Timeline'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const STATE: Record<string, [DotTone, string, string]> = {
	queued: ['off', 'Queued', '◷ Queued'],
	running: ['run', 'Deploying', '◐ Deploying'],
	waiting: ['warn', 'Waiting for a choice', '◷ Waiting for a choice'],
	succeeded: ['ok', 'Live', '✓ Live'],
	failed: ['err', 'Failed', '✕ Failed'],
	cancelled: ['off', 'Cancelled', '– Cancelled'],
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
			<div className="mx-auto max-w-270 space-y-3 py-3" role="status" aria-label="Loading the deployment">
				<Skeleton className="h-8 w-72" />
				<Skeleton className="h-64 w-full" />
			</div>
		)
	if (dep.isError || !dep.data) {
		const gone = dep.error instanceof ApiError && dep.error.status === 404
		return (
			<div className="mx-auto max-w-270 py-3">
				<header>
					<h1 className="text-title font-semibold tracking-tight">Deployment</h1>
				</header>
				<div className="mt-7">
					{gone ? (
						<Empty title="Deployment not found" text="It may belong to a project you cannot see." />
					) : (
						<FormError>{dep.error?.message}</FormError>
					)}
				</div>
			</div>
		)
	}
	return <View d={dep.data} steps={steps.data ?? []} now={now} />
}

function View({ d, steps, now }: { d: Pipeline; steps: Step[]; now: number }) {
	const appKey = useAppKey()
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

	const heading = d.commitMessage || (d.commit ? d.commit.slice(0, 7) : d.tag)

	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-start justify-between gap-4">
				<div className="min-w-0 flex-1">
					<div className="flex flex-wrap items-center gap-3">
						<h1 className="min-w-0 text-title font-semibold tracking-tight break-words" title={heading}>
							{heading}
						</h1>
						<StateWord tone={tone}>{word}</StateWord>
					</div>
					<p className="mt-1.5 text-ink-2">
						<span className="block">
							{d.commit && repo ? (
								<a
									className="font-mono break-all text-ink underline underline-offset-2"
									href={`https://github.com/${repo}/commit/${d.commit}`}
									target="_blank"
									rel="noreferrer"
								>
									{d.commit.slice(0, 7)}
								</a>
							) : (
								<span className="font-mono break-all">{d.tag}</span>
							)}{' '}
							to <b className="font-medium text-ink">{d.environmentName}</b> · started by{' '}
							{TRIGGER[d.trigger] ?? d.trigger}
							{d.startedBy ? ` (${d.startedBy})` : ''} at {when(d.createdAt)} ·{' '}
							{live ? `${elapsed} so far` : `took ${elapsed}`}
							{d.label && ` · ${d.label}`}
						</span>
						<span className="mt-0.5 block">
							{d.groupName ? (
								<>
									Deploy group <b className="font-medium text-ink">{d.groupName}</b>: {d.services.length}{' '}
									service
									{d.services.length === 1 ? '' : 's'} that go live together
								</>
							) : (
								d.services.map((s) => s.name).join(', ')
							)}{' '}
							· on{' '}
							<Go
								href={`/${w.id}/apps/${appKey(d.projectId)}`}
								className="font-medium text-ink underline underline-offset-2"
							>
								{d.serverName || 'its server'}
							</Go>
						</span>
					</p>
				</div>
				{can &&
					(live ? (
						<Button
							size="sm"
							variant="outline"
							className="border-line-strong"
							disabled={act.isPending}
							onClick={() => act.mutate({ path: 'cancel' })}
						>
							Cancel
						</Button>
					) : d.status === 'failed' || d.status === 'cancelled' ? (
						<Button size="sm" disabled={act.isPending} onClick={() => act.mutate({ path: 'retry' })}>
							Retry from the {d.status === 'failed' ? stepWord(d.failedStep) : 'first'} step
						</Button>
					) : null)}
			</header>
			<div className="mt-7">
				<FormError>{act.error?.message}</FormError>
				<Banner d={d} steps={steps} list={list} />
				{list.length === 0 ? (
					<p className="rounded-2xl px-5 py-4 text-ui text-ink-2 ring-1 ring-line">
						{d.status === 'queued'
							? 'Waiting for its turn: another deploy of these services is running.'
							: 'No steps recorded for this deploy.'}
					</p>
				) : (
					<div className="mt-6 grid items-start gap-6 lg:grid-cols-9">
						<div className="lg:col-span-5">
							<Timeline
								list={list}
								start={d.createdAt}
								end={end}
								live={live}
								selected={selected?.key}
								onSelect={setPicked}
							/>
						</div>
						<div className="lg:sticky lg:top-20 lg:col-span-4">
							<StepLog ws={w.id} d={d} row={selected} title={logTitle} now={end} />
						</div>
					</div>
				)}
				<p className="mt-3 text-note text-ink-3">
					Logs are kept with the deployment, so they are still here after a reload or a restart. Secret values
					are masked.
				</p>
			</div>
		</div>
	)
}
