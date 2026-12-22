// The pipeline screen (design 11, demo/pipeline-v2.html): one deployment,
// from the push to live. A header with the commit, what started it and the
// actions its state allows; a banner; the timeline beside the chosen step's
// log (stacked on a phone). The browser tab's title follows the state.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { type ReactNode, useEffect, useMemo, useState } from 'react'
import { toast } from 'sonner'
import { projectsQuery } from '@/api/apps'
import { ApiError, api } from '@/api/client'
import { AskButton } from '@/assistant/Dock'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import type { DotTone } from '@/components/dot'
import { Empty } from '@/components/empty'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Tag } from '@/components/tag'
import { Button, buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { LOCAL_TIMES_NOTE, localLogLines, when, zoneName } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion, updateWords } from '@/lib/version'
import { BuiltOnGitHub } from '@/routes/apps/build-where'
import { appDeploysQuery, canRollBack, isGoing, type PartResult } from '@/routes/apps/deploy-entries'
import { byWords, joinNames, runsRows, titleOf } from '@/routes/apps/deploy-words'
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
import { changesText, happenedOf, saidOf } from '@/routes/deployments/plain'
import { StepLog } from '@/routes/deployments/StepLog'
import { Steps } from '@/routes/deployments/Steps'
import { wsPath } from '@/routes/services/queries'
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
	const me = useMe()
	const qc = useQueryClient()
	const navigate = useNavigate()
	const projects = useQuery(projectsQuery(w.id))
	const act = useDeployAction(d)
	const live = isLive(d.status)
	const list = useMemo(() => rows(d, steps), [d, steps])
	const [picked, setPicked] = useState<string>()
	const [whole, setWhole] = useState(false)
	// A failed deploy opens its log: that is what the person came for.
	const [showLog, setShowLog] = useState(d.status === 'failed')
	const first = chosen(list)
	const selected = list.find((r) => r.key === picked) ?? first
	const name = d.groupName || d.services.map((s) => s.name).join(', ') || 'Deployment'
	const project = projects.data?.find((p) => p.id === d.projectId)
	const appName = project?.name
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

	// The deploy this deployment belongs to, cut to this deployment's own parts (all of them when none match).
	const nameOf = (p: PartResult) => d.services.find((s) => s.id === p.serviceId)?.name ?? p.name
	const envParts = project?.environments.find((e) => e.id === d.environmentId)?.services.length
	const own = d.entry?.parts.filter((p) => p.deploymentId === d.id) ?? []
	const mine = d.entry ? { ...d.entry, parts: own.length > 0 ? own : d.entry.parts } : null
	// The title is the whole deploy's, so the page and its row in the list agree.
	// "First deploy of every part" needs the environment's parts: wait for the projects, so the title does not change under the reader.
	const known = projects.isSuccess || projects.isError
	const heading = d.entry
		? titleOf(d.entry, nameOf, envParts)
		: (updateWords(d) ?? (d.commitMessage || deployVersion(d)))
	const said = mine ? saidOf(mine, { me: me.data?.user.id, nameOf }) : ''
	const changes = mine ? changesText(mine, nameOf) : ''
	const runs = mine
		? runsRows(
				mine.parts.map((p) => ({
					id: p.serviceId,
					name: nameOf(p),
					kind: p.kind,
					image: p.version?.image ?? '',
					tag: p.version?.tag ?? '',
					git: !!p.version?.commit,
				})),
				[mine],
			)
		: []
	const happened = happenedOf(list, mine ?? undefined, d)
	const state = mine
		? d.status === 'succeeded'
			? mine.live || mine.versionLive
				? 'Done · running now'
				: 'Done · replaced'
			: word
		: word
	const by = mine
		? byWords(mine, me.data?.user.id, undefined)
		: d.startedBy || (TRIGGER[d.trigger] ?? d.trigger)
	const envQuery = `?env=${encodeURIComponent(d.environmentName)}`
	const appPage = `/${w.id}/apps/${appKey(d.projectId)}/deployments`

	// What "again" means for this deployment, said once and labelled to match: a failed or cancelled one is tried
	// again, an older one is rolled back to (the tab asks first), and one that is live deploys its app parts as they
	// are set now, after asking: that is not this version, but whatever is set and staged today.
	const everyDeploy = useQuery({
		...appDeploysQuery(w.id, d.environmentId, 'all', 'all'),
		enabled: d.status === 'failed' || d.status === 'cancelled',
	})
	const appIds =
		d.entry?.parts.filter((p) => p.kind === 'app' && p.deploymentId === d.id).map((p) => p.serviceId) ?? []
	// The server refuses a retry of a preview, of a failed Turn on, and of one a newer deploy has passed (pipeline.go).
	const retryable = (() => {
		if (
			d.trigger === 'preview' ||
			d.label === 'Turned on pgvector' ||
			d.entry?.label === 'Turned on pgvector'
		)
			return false
		if (!d.entry) return true
		const list = everyDeploy.data
		// Not read: the server decides when the person presses it.
		if (!list) return everyDeploy.isError
		// This deployment row's own parts, not the whole deploy's: a sibling's newer deploy does not pass it.
		const mine = new Set(d.serviceIds)
		return !list.some(
			(x) =>
				x.id !== d.entry?.id &&
				x.createdAt > (d.entry?.createdAt ?? '') &&
				x.parts.some((p) => mine.has(p.serviceId)) &&
				(isGoing(x) || x.parts.some((p) => mine.has(p.serviceId) && p.state === 'live')),
		)
	})()
	const [asking, setAsking] = useState(false)
	const action =
		d.status === 'failed' || d.status === 'cancelled'
			? retryable
				? ({ kind: 'retry', label: 'Try this deploy again' } as const)
				: null
			: d.entry && canRollBack(d.entry)
				? ({ kind: 'roll', label: 'Roll back to this…' } as const)
				: d.entry && (d.entry.live || d.entry.versionLive) && d.status === 'succeeded' && appIds.length > 0
					? ({ kind: 'again', label: 'Deploy now…' } as const)
					: null
	const again = useMutation({
		mutationFn: async () => {
			if (action?.kind === 'retry')
				return api(`${wsPath(w.id)}/deployments/${d.id}/retry`, { method: 'POST', body: {} })
			return api(`${wsPath(w.id)}/environments/${d.environmentId}/deploy`, {
				method: 'POST',
				body: { serviceIds: appIds },
			})
		},
		onSuccess: async () => {
			toast('Deploying again. It is added to the list.')
			await Promise.all([
				qc.invalidateQueries({ queryKey: ['app-deploys'] }),
				qc.invalidateQueries({ queryKey: ['pipeline', w.id, d.id] }),
			])
			setAsking(false)
			navigate({ href: `${appPage}${envQuery}` })
		},
	})
	const download = () => {
		const lines = localLogLines(d.log.split('\n'), d.createdAt)
		const url = URL.createObjectURL(
			new Blob([`${LOCAL_TIMES_NOTE()}\n${lines.join('\n')}\n`], { type: 'text/plain' }),
		)
		const a = document.createElement('a')
		a.href = url
		a.download = `deployment-${d.id.slice(0, 8)}.log`
		a.click()
		URL.revokeObjectURL(url)
	}

	return (
		<div className="mx-auto grid max-w-270 gap-7 py-3">
			<header className="grid gap-2">
				<Go
					href={`${appPage}${envQuery}`}
					className="text-ui text-brand hover:underline hover:underline-offset-3"
				>
					← {appName ?? name} deployments
				</Go>
				<div className="flex flex-wrap items-center justify-between gap-4">
					<div className="flex min-w-0 flex-wrap items-center gap-3">
						{known ? (
							<h1 className="min-w-0 text-title font-semibold tracking-tight break-words" title={heading}>
								{heading}
							</h1>
						) : (
							<Skeleton className="h-8 w-72" />
						)}
						<Tag className={TAG[tone]}>{state}</Tag>
					</div>
					{can &&
						(live ? (
							<Button
								variant="outline"
								disabled={act.isPending}
								onClick={() => act.mutate({ path: 'cancel' })}
							>
								Cancel
							</Button>
						) : d.status === 'cancelled' ? (
							<Button
								variant="outline"
								disabled={act.isPending}
								onClick={() => act.mutate({ path: 'retry' })}
							>
								Retry from the first step
							</Button>
						) : null)}
				</div>
				{said && (
					<p data-v7="d7p-said" className="max-w-180 text-sec text-ink-2">
						{said}
					</p>
				)}
				<FormError>{act.error?.message}</FormError>
			</header>
			<Banner d={d} steps={steps} list={list} />
			<dl
				data-v7="d7p-facts"
				className="m-0 grid grid-cols-facts gap-x-6 gap-y-4 rounded-card bg-side px-6 py-4.5 shadow-line"
			>
				<Fact k="Started">
					{when(d.createdAt)}, by {by}
				</Fact>
				<Fact k={live ? 'Running for' : 'Took'}>{elapsed}</Fact>
				<Fact k="On">{d.serverName ? `${d.environmentName}, on ${d.serverName}` : d.environmentName}</Fact>
				{d.builtOn === 'github' && (
					<Fact k="Built">
						<BuiltOnGitHub builtOn={d.builtOn} ciRun={d.ciRun} />
					</Fact>
				)}
				{mine ? (
					runs.map((r) => (
						<Fact key={r.label} k={r.label}>
							{r.kind === 'code' ? (
								<>
									your code
									{r.code && ', '}
									{r.code && repo ? (
										<a
											className="font-mono text-mono underline decoration-line-strong underline-offset-3 hover:text-ink"
											href={`https://github.com/${repo}/commit/${d.commit}`}
											target="_blank"
											rel="noreferrer"
										>
											{r.code}
										</a>
									) : (
										r.code && <span className="font-mono text-mono">{r.code}</span>
									)}
								</>
							) : r.image ? (
								<>
									{r.text}, from the image <span className="font-mono text-mono">{r.image}</span>
								</>
							) : (
								<>
									the image <span className="font-mono text-mono">{r.text}</span>
								</>
							)}
						</Fact>
					))
				) : (
					<Fact k="Version">
						{updateWords(d) ??
							(d.commit && repo ? (
								<a
									className="font-mono text-mono underline decoration-line-strong underline-offset-3 hover:text-ink"
									href={`https://github.com/${repo}/commit/${d.commit}`}
									target="_blank"
									rel="noreferrer"
								>
									{d.commit.slice(0, 7)}
								</a>
							) : (
								<span className="font-mono text-mono">{deployVersion(d)}</span>
							))}
					</Fact>
				)}
				{changes && <Fact k="What changed">{changes}</Fact>}
			</dl>

			{happened.length > 0 && (
				<section aria-label="What happened">
					<h2 className="text-sec font-semibold tracking-h2">What happened</h2>
					<ol className="m-0 mt-3.5 grid list-none p-0">
						{happened.map((h) => (
							<li key={h.id} className="flex gap-3.5 border-t border-line py-3">
								<span
									aria-hidden="true"
									className={cn(
										'grid size-6 shrink-0 place-items-center rounded-half',
										h.state === 'ok' && 'bg-ok-soft text-ok-ink',
										h.state === 'bad' && 'bg-err-soft text-err-ink',
										h.state === 'run' && 'bg-brand-soft text-brand',
										h.state === 'wait' && 'bg-surface text-ink-3 shadow-line',
									)}
								>
									<Glyph
										name={{ ok: 'check', bad: 'x', run: 'spin', wait: 'minus' }[h.state] as GlyphName}
										size="sm"
									/>
								</span>
								<div className="min-w-0 flex-1">
									<p className="text-sec font-medium">{h.name}</p>
									<p className="mt-0.75 text-ui text-ink-2">{h.said}</p>
								</div>
								<span className="shrink-0 text-more text-ink-3 tabular-nums">{h.at}</span>
							</li>
						))}
					</ol>
				</section>
			)}

			<section aria-label="The technical log" className="grid gap-3">
				<div className="flex flex-wrap items-center justify-between gap-3">
					<div>
						<h2 className="text-sec font-semibold tracking-h2">The technical log</h2>
						<p className="mt-1 text-ui text-ink-3">
							Every line Stackstead wrote, for when something goes wrong. Times are in your time ({zoneName()}
							).
						</p>
					</div>
					<div className="flex flex-wrap gap-2.5">
						<Button
							variant="outline"
							aria-expanded={showLog}
							aria-controls="deployment-log"
							onClick={() => setShowLog((v) => !v)}
						>
							{showLog ? 'Hide the log' : 'Show the log'}
						</Button>
						<Button variant="outline" onClick={download}>
							<Glyph name="download" />
							Download
						</Button>
					</div>
				</div>
				<div id="deployment-log" hidden={!showLog}>
					{showLog &&
						(list.length === 0 ? (
							<p className="rounded-xl bg-sunken px-4 py-3.5 text-ui text-ink-2">
								{d.status === 'queued'
									? 'Waiting for its turn: another deploy of these services is running.'
									: 'No steps recorded for this deploy.'}
							</p>
						) : (
							<div className="mt-2 grid items-start gap-8 lg:flex">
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
						))}
				</div>
			</section>

			<section className="flex flex-wrap items-center gap-3 border-t border-line pt-4">
				{can &&
					!live &&
					(action?.kind === 'roll' ? (
						<Go
							href={`${appPage}${envQuery}&roll=${d.entry?.id}`}
							className={buttonVariants({ variant: 'outline' })}
						>
							{action.label}
						</Go>
					) : action?.kind === 'again' ? (
						<Button variant="outline" aria-expanded={asking} onClick={() => setAsking((v) => !v)}>
							{action.label}
						</Button>
					) : action ? (
						<Button variant="outline" disabled={again.isPending} onClick={() => again.mutate()}>
							{action.label}
						</Button>
					) : null)}
				<AskButton
					label="Ask the assistant about it"
					question="What happened in this deploy, and is anything wrong?"
					subject={{ label: heading, context: { kind: 'explain', deploymentId: d.id } }}
				/>
				<FormError>{again.error?.message}</FormError>
				{can && action?.kind === 'again' && asking && (
					<section
						aria-label="Deploy now"
						className="grid basis-full gap-2.5 rounded-12 bg-fill px-4 py-3.5 text-ui"
					>
						<p>
							Deploys{' '}
							{joinNames(d.entry?.parts.filter((p) => appIds.includes(p.serviceId)).map(nameOf) ?? [])} as
							they are set now, with any changes waiting to deploy.
						</p>
						<div className="flex gap-2">
							<Button size="sm" disabled={again.isPending} onClick={() => again.mutate()}>
								Deploy now
							</Button>
							<Button size="sm" variant="ghost" onClick={() => setAsking(false)}>
								Cancel
							</Button>
						</div>
					</section>
				)}
			</section>
		</div>
	)
}

/** One fact: its name, then what it is. */
function Fact({ k, children }: { k: string; children: ReactNode }) {
	return (
		<div>
			<dt className="text-note text-ink-3">{k}</dt>
			<dd className="m-0 mt-1 text-sline">{children}</dd>
		</div>
	)
}

/** The state word's colours, as v6's tags (redesign/v6 .tag.ok, .brand, .warn, .bad). */
const TAG: Record<DotTone, string> = {
	ok: 'bg-ok-soft text-ok-ink',
	run: 'bg-brand-soft text-brand',
	warn: 'bg-warn-soft text-warn-ink',
	err: 'bg-err-soft text-err-ink',
	off: '',
}
