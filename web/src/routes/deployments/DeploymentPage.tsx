// One deployment (redesign/v10 operations.js VIEWS.deploy; #2046 step 4b): the app, how the deploy
// stands and what it brought, with the one action its state allows; what went wrong or what it waits
// for; its steps in a row; the log of the step chosen; then its details in plain words (#1794). The
// browser tab's title follows the state.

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
import { Go } from '@/components/link'
import { Jump, Panel, StateBadge } from '@/components/panel'
import { Button, buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { when } from '@/lib/format'
import { deployVersion, updateWords } from '@/lib/version'
import { AppTile } from '@/routes/apps/app-header'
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
	stepWord,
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

/** The page's name (redesign/v10 title8). */
const H1 = 'text-page font-title8 tracking-title8 max-page:text-page-s'

/** The page of deployment id. */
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
			<div className="@container/page grid gap-5 pb-3" role="status" aria-label="Loading the deployment">
				<Skeleton className="h-8.75 w-52" />
				<Skeleton className="h-64 w-full rounded-card" />
				<Skeleton className="h-64 w-full rounded-card" />
			</div>
		)
	if (dep.isError || !dep.data) {
		const gone = dep.error instanceof ApiError && dep.error.status === 404
		return (
			<div className="@container/page pb-3">
				<h1 className={H1}>Deployment</h1>
				<div className="mt-6">
					{gone ? (
						<Empty title="Deployment not found" text="It may belong to a project you cannot see." />
					) : (
						<FormError>{dep.error?.message}</FormError>
					)}
				</div>
			</div>
		)
	}
	return <View d={dep.data} steps={steps.data ?? []} read={!steps.isPending} now={now} />
}

function View({ d, steps, read, now }: { d: Pipeline; steps: Step[]; read: boolean; now: number }) {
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
	const first = chosen(list)
	const selected = list.find((r) => r.key === picked) ?? first
	const name = d.groupName || d.services.map((s) => s.name).join(', ') || 'Deployment'
	const project = projects.data?.find((p) => p.id === d.projectId)
	const appName = project?.name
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
				// A part whose version was not recorded has nothing to say here.
				mine.parts
					.filter((p) => p.version?.image || p.version?.commit)
					.map((p) => ({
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
	// Live only while what it brought still runs: a newer deploy replaces it.
	const replaced = d.status === 'succeeded' && !!mine && !mine.live && !mine.versionLive
	const state = replaced ? 'Replaced' : word
	const badge = replaced ? 'off' : tone
	// The step chosen, as a sentence; a part's is its step's.
	const saidStep = happened.find((h) => h.id === (parent?.key ?? selected?.key))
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
				? ({
						kind: 'retry',
						label:
							d.status === 'failed'
								? `Retry from the ${stepWord(d.failedStep)} step`
								: 'Retry from the first step',
					} as const)
				: null
			: d.entry && canRollBack(d.entry)
				? ({ kind: 'roll', label: 'Roll back to this…' } as const)
				: d.entry && (d.entry.live || d.entry.versionLive) && d.status === 'succeeded' && appIds.length > 0
					? ({ kind: 'again', label: 'Deploy now…' } as const)
					: null
	const again = useMutation({
		mutationFn: () =>
			api(`${wsPath(w.id)}/environments/${d.environmentId}/deploy`, {
				method: 'POST',
				body: { serviceIds: appIds },
			}),
		onSuccess: async () => {
			toast('Deploying again. It is added to the list.')
			await qc.invalidateQueries({ queryKey: ['app-deploys'] })
			setAsking(false)
			navigate({ href: `${appPage}${envQuery}` })
		},
	})
	// A retry goes on in this same deployment: the page stays, and follows it.
	const retry = () => {
		setPicked(undefined)
		act.mutate({ path: 'retry' }, { onSuccess: () => qc.invalidateQueries({ queryKey: ['app-deploys'] }) })
	}

	return (
		<div data-match="deploy" className="@container/page grid grid-cols-1 gap-5 pb-3 tracking-body">
			<header className="mb-1 flex flex-wrap items-center justify-between gap-3.5">
				<h1 className={H1}>Deployment</h1>
				<Jump href={`${appPage}${envQuery}`}>History</Jump>
			</header>

			<Panel label="This deployment" match="release">
				<header className="flex flex-wrap items-center gap-x-3.5 gap-y-3 px-5.5 py-5 @max-dash-m/page:px-4">
					<AppTile name={appName ?? name} head />
					<div className="min-w-0 flex-1 basis-52">
						<h2 className="flex flex-wrap items-center gap-2 text-h2 font-panel tracking-panel">
							<Go href={`${appPage.replace(/\/deployments$/, '')}${envQuery}`} className="hover:text-brand">
								{appName ?? name}
							</Go>
							<StateBadge tone={badge}>{state}</StateBadge>
						</h2>
						{known ? (
							<p data-match="deploy-title" className="mt-1.25 text-more wrap-anywhere text-ink-2">
								{heading}
							</p>
						) : (
							<Skeleton className="mt-1.25 h-5 w-60 max-w-full" />
						)}
						<p className="mt-1 text-fine wrap-anywhere text-ink-3 tabular-nums">
							{d.source === 'git' && d.commit ? `${d.commit.slice(0, 7)} · ` : ''}
							{when(d.createdAt)} · {elapsed}
						</p>
					</div>
					<div className="flex flex-wrap items-center gap-2">
						<AskButton
							label="Ask about it"
							question={
								d.status === 'failed'
									? `Why did this deploy fail at the ${stepWord(d.failedStep)} step, and how do I fix it?`
									: 'What happened in this deploy, and is anything wrong?'
							}
							subject={{
								label: heading,
								context: { kind: d.status === 'failed' ? 'debug' : 'explain', deploymentId: d.id },
							}}
						/>
						{can &&
							(live ? (
								<Button
									variant="outline"
									disabled={act.isPending}
									onClick={() => act.mutate({ path: 'cancel' })}
								>
									Cancel
								</Button>
							) : action?.kind === 'roll' ? (
								<Go href={`${appPage}${envQuery}&roll=${d.entry?.id}`} className={buttonVariants()}>
									{action.label}
								</Go>
							) : action?.kind === 'again' ? (
								<Button aria-expanded={asking} onClick={() => setAsking((v) => !v)}>
									{action.label}
								</Button>
							) : action ? (
								<Button disabled={act.isPending} onClick={retry}>
									{action.label}
								</Button>
							) : null)}
					</div>
				</header>
				{(act.error || again.error) && (
					<div className="px-5.5 pb-4 @max-dash-m/page:px-4">
						<FormError>{act.error?.message ?? again.error?.message}</FormError>
					</div>
				)}
				{can && action?.kind === 'again' && asking && (
					<section
						aria-label="Deploy now"
						className="mx-5.5 mb-4 grid gap-2.5 rounded-12 bg-fill px-4 py-3.5 text-more @max-dash-m/page:mx-4"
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
				<Banner d={d} steps={steps} list={list} first={!!mine && mine.parts.every((p) => !p.before)} />
				{list.length > 0 ? (
					<Steps
						list={list}
						now={end}
						live={live}
						selected={whole ? undefined : selected?.key}
						onSelect={(k) => {
							setPicked(k)
							setWhole(false)
						}}
					/>
				) : (
					<p className="border-t border-line px-5.5 py-4.5 text-more text-ink-2 @max-dash-m/page:px-4">
						{!read
							? 'Reading the steps…'
							: d.status === 'queued'
								? 'Waiting for its turn: another deploy of these services is running.'
								: 'No steps recorded for this deploy.'}
					</p>
				)}
			</Panel>

			<StepLog
				ws={w.id}
				d={d}
				row={selected}
				title={logTitle}
				whole={whole || list.length === 0}
				onWhole={list.length > 0 ? setWhole : undefined}
				automatic={picked === undefined}
				said={saidStep}
			/>

			<Panel title="Details" match="details">
				<div className="grid gap-4.5 border-t border-line px-5.5 py-4.5 @max-dash-m/page:px-4">
					{said && <p className="max-w-180 text-sline text-ink-2">{said}</p>}
					<dl className="m-0 grid grid-cols-facts gap-x-6 gap-y-4">
						<Fact k="Started">
							{when(d.createdAt)}, by {by}
						</Fact>
						<Fact k={live ? 'Running for' : 'Took'}>{elapsed}</Fact>
						<Fact k="On">
							{d.serverName ? `${d.environmentName}, on ${d.serverName}` : d.environmentName}
						</Fact>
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
				</div>
			</Panel>
		</div>
	)
}

/** One fact: its name, then what it is. */
function Fact({ k, children }: { k: string; children: ReactNode }) {
	return (
		<div>
			<dt className="text-fine text-ink-3">{k}</dt>
			<dd className="m-0 mt-1 text-more wrap-anywhere">{children}</dd>
		</div>
	)
}
