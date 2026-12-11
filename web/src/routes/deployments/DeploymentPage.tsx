// The pipeline screen (design 11, demo/pipeline-v2.html): one deployment,
// from the push to live. A header with the commit, what started it and the
// actions its state allows; a banner; the timeline beside the chosen step's
// log (stacked on a phone). The browser tab's title follows the state.
import { useQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useState } from 'react'
import { projectsQuery } from '@/api/apps'
import { ApiError } from '@/api/client'
import { FormError } from '@/auth/layout'
import type { DotTone } from '@/components/dot'
import { Empty } from '@/components/empty'
import { Go } from '@/components/link'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { when } from '@/lib/format'
import { deployVersion, updateWords } from '@/lib/version'
import { BuiltOnGitHub } from '@/routes/apps/build-where'
import { useAppKey } from '@/routes/apps/PartChoice'
import { Banner, useDeployAction } from '@/routes/deployments/Banners'
import {
	chosen,
	isLive,
	type Pipeline,
	pipelineQuery,
	rows,
	type Step,
	secs,
	stepsQuery,
} from '@/routes/deployments/model'
import { StepLog } from '@/routes/deployments/StepLog'
import { Steps } from '@/routes/deployments/Steps'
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
	const projects = useQuery(projectsQuery(w.id))
	const act = useDeployAction(d)
	const live = isLive(d.status)
	const list = useMemo(() => rows(d, steps), [d, steps])
	const [picked, setPicked] = useState<string>()
	const [whole, setWhole] = useState(false)
	const first = chosen(list)
	const selected = list.find((r) => r.key === picked) ?? first
	const name = d.groupName || d.services.map((s) => s.name).join(', ') || 'Deployment'
	const appName = projects.data?.find((p) => p.id === d.projectId)?.name
	const checksWaiting =
		d.status === 'running' && steps.some((s) => s.key === 'checks' && s.state === 'running')
	const failedAt =
		list.find((r) => r.key === d.failedStep) ?? list.find((r) => r.state === 'failed' && !r.parent)
	const [tone, word, title] = checksWaiting
		? (['warn', 'Waiting for checks', '◷ Waiting for checks'] as const)
		: d.status === 'failed'
			? ([
					'err',
					`Failed at ${(failedAt?.parent ? list.find((r) => r.key === failedAt.parent) : failedAt)?.label ?? 'a step'}`,
					'✕ Failed',
				] as const)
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

	const heading = updateWords(d) ?? (d.commitMessage || deployVersion(d))

	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-start justify-between gap-4">
				<div className="min-w-0 flex-1">
					<p className="text-note text-ink-3">
						<Go
							href={`/${w.id}/apps/${appKey(d.projectId)}`}
							className="text-ink-2 underline decoration-line-strong underline-offset-3 hover:text-ink"
						>
							{appName ?? name}
						</Go>{' '}
						· {d.environmentName}
					</p>
					<h1 className="mt-1 flex flex-wrap items-center gap-3 text-title font-semibold tracking-tight">
						<span className="min-w-0 break-words" title={heading}>
							{heading}
						</span>
						<Tag className={TAG[tone]}>{word}</Tag>
					</h1>
					<p className="mt-1.5 flex flex-wrap gap-x-2.5 gap-y-0.5 text-note text-ink-3">
						{updateWords(d) ? null : d.commit && repo ? (
							<a
								className="font-mono break-all underline decoration-line-strong underline-offset-3 hover:text-ink"
								href={`https://github.com/${repo}/commit/${d.commit}`}
								target="_blank"
								rel="noreferrer"
							>
								{d.commit.slice(0, 7)}
							</a>
						) : (
							<span className="font-mono break-all">{deployVersion(d)}</span>
						)}
						<span>
							{d.startedBy || (TRIGGER[d.trigger] ?? d.trigger)}, {when(d.createdAt)}
						</span>
						<span>{live ? `${elapsed} so far` : `took ${elapsed}`}</span>
						<span>on {d.serverName || 'its server'}</span>
						<BuiltOnGitHub builtOn={d.builtOn} ciRun={d.ciRun} />
						{d.label && !updateWords(d) && <span>{d.label}</span>}
					</p>
				</div>
				{can &&
					(live ? (
						<Button variant="outline" disabled={act.isPending} onClick={() => act.mutate({ path: 'cancel' })}>
							Cancel
						</Button>
					) : d.status === 'cancelled' ? (
						<Button variant="outline" disabled={act.isPending} onClick={() => act.mutate({ path: 'retry' })}>
							Retry from the first step
						</Button>
					) : null)}
			</header>
			<FormError>{act.error?.message}</FormError>
			<Banner d={d} steps={steps} list={list} />
			{list.length === 0 ? (
				<p className="mt-7.5 rounded-xl bg-sunken px-4 py-3.5 text-ui text-ink-2">
					{d.status === 'queued'
						? 'Waiting for its turn: another deploy of these services is running.'
						: 'No steps recorded for this deploy.'}
				</p>
			) : (
				<div className="mt-7.5 grid items-start gap-8 lg:flex">
					<div className="lg:w-80 lg:shrink-0">
						<Steps
							list={list}
							now={end}
							selected={whole ? undefined : selected?.key}
							onSelect={(k) => {
								setPicked(k)
								setWhole(false)
							}}
						/>
					</div>
					<div className="min-w-0 lg:flex-1">
						<StepLog
							ws={w.id}
							d={d}
							row={selected}
							title={logTitle}
							whole={whole}
							onWhole={setWhole}
							automatic={picked === undefined}
						/>
					</div>
				</div>
			)}
		</div>
	)
}

/** The state word's colours, as v6's tags (redesign/v6 .tag.ok, .brand, .warn, .bad). */
const TAG: Record<DotTone, string> = {
	ok: 'bg-ok-soft text-ok',
	run: 'bg-brand-soft text-brand',
	warn: 'bg-warn-soft text-warn',
	err: 'bg-err-soft text-err',
	off: '',
}
