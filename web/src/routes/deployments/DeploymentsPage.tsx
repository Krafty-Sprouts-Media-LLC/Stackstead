// Deployments, v6 (redesign/v6/views/more.js VIEWS.deployments, apps.js
// depRow): one list of every deployment, newest first, no sections and no
// filter (the owner's default for Activity, 2026-11-23; Show older pages back).
// Each line: the app in grey, what was deployed, its state, commit, how it
// started, when and how long. A running deployment is open; any other opens
// in place with its steps and the end of its log, and "Open the deployment"
// leads to its own page. Roll back, Explain and Cancel sit at the line's
// right. Only the apps the person is in (the API filters).
import {
	infiniteQueryOptions,
	useInfiniteQuery,
	useMutation,
	useQuery,
	useQueryClient,
} from '@tanstack/react-query'
import {
	BanIcon,
	ChevronRightIcon,
	CircleCheckIcon,
	CircleDashedIcon,
	CircleXIcon,
	LoaderCircleIcon,
	RotateCcwIcon,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import type { WorkspaceDeployment } from '@/api/apps'
import { api } from '@/api/client'
import { AskButton } from '@/assistant/Dock'
import { Confirm } from '@/components/confirm'
import { Go } from '@/components/link'
import { Button, buttonVariants } from '@/components/ui/button'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion } from '@/lib/version'
import { isLive, STEP_LABEL, stepLog, stepsQuery } from '@/routes/deployments/model'
import { RollbackTag } from '@/routes/services/rollback'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const PAGE = 50

/** The workspace's deployments, newest first, a page at a time ("before" is the last one's start). */
const listQuery = (ws: string) =>
	infiniteQueryOptions({
		queryKey: ['deployments', ws, 'list'],
		queryFn: ({ pageParam }) => {
			const q = new URLSearchParams({ limit: String(PAGE) })
			if (pageParam) q.set('before', pageParam)
			return api<{ deployments: WorkspaceDeployment[] }>(`/api/v1/workspaces/${ws}/deployments?${q}`).then(
				(r) => r.deployments,
			)
		},
		initialPageParam: '',
		getNextPageParam: (last) => (last.length === PAGE ? last[last.length - 1].createdAt : undefined),
		refetchInterval: 10_000,
	})

type Status = WorkspaceDeployment['status']
/** The state word of each state, and its ink; "Replaced" is a succeeded one a newer one took over. */
const STATE: Record<Status | 'replaced', { word: string; text: string }> = {
	queued: { word: 'Queued', text: 'text-ink-3' },
	running: { word: 'Deploying', text: 'text-brand' },
	waiting: { word: 'Waiting for a choice', text: 'text-warn-ink' },
	succeeded: { word: 'Live', text: 'text-ok-ink' },
	replaced: { word: 'Replaced', text: '' },
	failed: { word: 'Failed', text: 'text-err-ink' },
	cancelled: { word: 'Cancelled', text: '' },
}
/** Who or what started it, in the line's words. */
const HOW: Record<string, string> = {
	git: 'a push',
	ci: 'CI',
	registry: 'a new image',
	watch: 'a new image',
	rollback: 'a rollback',
	promote: 'a promotion',
}
const by = (d: WorkspaceDeployment) =>
	d.trigger === 'dashboard' ? d.startedBy || 'the dashboard' : (HOW[d.trigger] ?? d.trigger)

const isRunning = (d: WorkspaceDeployment) => d.status === 'running' || d.status === 'queued'

function Icon({ status }: { status: Status | 'replaced' }) {
	const c = 'mt-0.5 size-4.5 shrink-0'
	if (status === 'succeeded') return <CircleCheckIcon className={cn(c, 'text-ok')} aria-hidden="true" />
	if (status === 'replaced') return <CircleCheckIcon className={cn(c, 'text-ink-3')} aria-hidden="true" />
	if (status === 'failed') return <CircleXIcon className={cn(c, 'text-err')} aria-hidden="true" />
	if (status === 'cancelled') return <BanIcon className={cn(c, 'text-ink-3')} aria-hidden="true" />
	if (status === 'running')
		return <LoaderCircleIcon className={cn(c, 'animate-spin text-brand')} aria-hidden="true" />
	return <CircleDashedIcon className={cn(c, 'text-ink-3')} aria-hidden="true" />
}

/** A step's name; a step of one part names the part ("Build · booking-api"). */
const stepName = (key: string, d: WorkspaceDeployment) => {
	const [stage, part] = key.split(':')
	const name = STEP_LABEL[stage] ?? stage
	if (!part) return name
	const i = d.serviceIds.indexOf(part)
	return `${name} · ${i >= 0 ? d.serviceNames[i] : part}`
}
const took = (a: string | null | undefined, b: string | null | undefined) => {
	if (!a || !b) return ''
	const s = Math.max(0, Math.round((Date.parse(b) - Date.parse(a)) / 1000))
	return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, '0')} s`
}
/** The offset of the viewer's time zone: "UTC+1". */
function zone() {
	const m = -new Date().getTimezoneOffset()
	if (m === 0) return 'UTC'
	const h = Math.trunc(Math.abs(m) / 60)
	const r = Math.abs(m) % 60
	return `UTC${m > 0 ? '+' : '−'}${h}${r ? `:${String(r).padStart(2, '0')}` : ''}`
}

/** A deployment opened in place: its steps and the end of the log that matters. */
function Opened({ ws, d, title, now }: { ws: string; d: WorkspaceDeployment; title: string; now: number }) {
	// Waiting for a choice is still going: it polls like a running one (#448).
	const live = isLive(d.status)
	const stepsQ = useQuery(stepsQuery(ws, d.id, live))
	const steps = stepsQ.data ?? []
	// The step whose log matters: the last one that failed (a part's own step, after its
	// stage's), else the last running or waiting one, else the last; as the deployment page picks.
	const last = (st: string) => steps.filter((s) => s.state === st).at(-1)
	const focus = last('failed') ?? last('running') ?? last('waiting') ?? steps.at(-1)
	const log = useQuery({
		// The deployment page's cache, so a log read there is not read again here.
		queryKey: ['pipeline', ws, d.id, 'log', focus?.key],
		queryFn: () => stepLog(ws, d.id, focus?.key ?? ''),
		enabled: !!focus,
		refetchInterval: live ? 3000 : false,
	})
	const lines = (log.data ?? '').trimEnd().split('\n').slice(-10)
	const tag = focus ? stepName(focus.key, d).split(' ')[0].toLowerCase() : ''
	return (
		<section aria-label={title} className="mt-3 ml-7.5">
			{stepsQ.isPending && (
				<p role="status" className="text-note text-ink-3">
					Looking at the steps…
				</p>
			)}
			{stepsQ.isError && (
				<p className="text-note text-err-ink">The steps could not be read. {stepsQ.error.message}</p>
			)}
			<ol className="grid gap-0.5">
				{steps.map((s) => (
					<li
						key={s.key}
						className={cn(
							'flex items-center gap-2.5 py-0.75 text-ui',
							s.state === 'failed'
								? 'font-medium text-err-ink'
								: s.state === 'running'
									? 'font-medium text-ink'
									: s.state === 'succeeded'
										? 'text-ink-2'
										: 'text-ink-3',
						)}
					>
						<StepMark state={s.state} />
						<span className="min-w-0 flex-1">
							{stepName(s.key, d)}
							{s.message && <span className="block text-note font-normal text-ink-3">{s.message}</span>}
						</span>
						<time className="font-mono text-xs text-ink-3">
							{took(
								s.runAt ?? s.startedAt,
								s.finishedAt ?? (s.state === 'running' ? new Date(now).toISOString() : null),
							)}
						</time>
					</li>
				))}
			</ol>
			{focus && log.isPending && (
				<p role="status" className="mt-2.5 text-note text-ink-3">
					Looking at the log…
				</p>
			)}
			{focus && log.isError && (
				<p className="mt-2.5 text-note text-err-ink">The log could not be read. {log.error.message}</p>
			)}
			{focus && lines.join('').trim() && (
				// The helper writes each line's time in UTC, not in the page's time zone.
				<div className="mt-2.5">
					<p className="mb-1.5 text-note text-ink-3">Log times are UTC.</p>
					<div className="max-h-48 overflow-auto rounded-xl bg-term px-4 py-3 font-mono text-note leading-relaxed text-term-ink">
						{lines.map((l, i) => (
							// biome-ignore lint/suspicious/noArrayIndexKey: a log line has no id; the tail only moves
							<div key={i} className="flex gap-2.5 break-words whitespace-pre-wrap">
								<span className="text-term-ink/50">{tag}</span>
								<span>{l}</span>
							</div>
						))}
					</div>
				</div>
			)}
		</section>
	)
}

/** A step's mark: done, failed, running or not reached. */
function StepMark({ state }: { state: string }) {
	const c = 'size-4'
	if (state === 'succeeded') return <CircleCheckIcon className={cn(c, 'text-ok')} aria-hidden="true" />
	if (state === 'failed') return <CircleXIcon className={cn(c, 'text-err')} aria-hidden="true" />
	if (state === 'running')
		return <LoaderCircleIcon className={cn(c, 'animate-spin text-brand')} aria-hidden="true" />
	return <span className="mx-auto h-px w-2.5 bg-ink-3" aria-hidden="true" />
}

/** One deployment's line; it opens in place. */
function Line({
	ws,
	d,
	replaced,
	open,
	now,
	can,
	onToggle,
	onRollback,
}: {
	ws: string
	d: WorkspaceDeployment
	replaced: boolean
	open: boolean
	now: number
	can: boolean
	onToggle: () => void
	onRollback: () => void
}) {
	const qc = useQueryClient()
	const cancel = useMutation({
		mutationFn: () =>
			api(`/api/v1/workspaces/${ws}/deployments/${d.id}/cancel`, { method: 'POST', body: {} }),
		onSuccess: () => qc.invalidateQueries({ queryKey: ['deployments', ws] }),
		onError: (e) => toast.error(e.message),
	})
	const key = replaced ? 'replaced' : d.status
	const st = STATE[key]
	// A database's deploy names the part: "PostgreSQL 18 · 64c8b0d", not a bare engine version
	// beside the app's name, which reads like a release of the app (#1042 item 7).
	const engine = d.serviceEngines?.[0]
	const version = deployVersion(d)
	const title = d.commitMessage || d.label || (engine ? `${engine} ${version}` : version)
	const app = d.environmentName === 'production' ? d.projectName : `${d.projectName} · ${d.environmentName}`
	const run = isRunning(d)
	return (
		<li className="border-line py-3.5 not-first:border-t">
			<div className="flex items-start gap-3">
				<Icon status={key} />
				<button type="button" onClick={onToggle} aria-expanded={open} className="min-w-0 flex-1 text-left">
					<span className="block font-semibold">
						<span className="font-medium text-ink-3">{app}</span>
						{engine && !d.commitMessage && !d.label ? ' · ' : ' '}
						{title}
					</span>
					<span className="mt-px flex flex-wrap gap-x-2.5 gap-y-0.5 text-more text-ink-3">
						<span className={cn('font-medium', st.text)}>
							{d.status === 'failed' && d.failedStep
								? `Failed at ${STEP_LABEL[d.failedStep.split(':')[0]] ?? d.failedStep}`
								: st.word}
						</span>
						<RollbackTag d={d} />
						{d.commit && <span className="font-mono">{d.commit.slice(0, 7)}</span>}
						<span>
							{by(d)}, <time dateTime={d.createdAt}>{when(d.createdAt)}</time>
						</span>
						{run ? (
							<span className="font-mono">
								{took(d.startedAt ?? d.createdAt, new Date(now).toISOString())}
							</span>
						) : (
							d.finishedAt && <span>took {took(d.startedAt ?? d.createdAt, d.finishedAt)}</span>
						)}
					</span>
				</button>
				<span className="flex shrink-0 items-center gap-1.5">
					{can && d.status === 'running' && (
						<Button size="sm" variant="outline" disabled={cancel.isPending} onClick={() => cancel.mutate()}>
							Cancel
						</Button>
					)}
					{d.status === 'failed' && (
						<AskButton
							label="Explain"
							question={`Why did this deploy fail at the ${(STEP_LABEL[(d.failedStep ?? '').split(':')[0]] ?? 'last').toLowerCase()} step, and how do I fix it?`}
							subject={{ label: title, context: { kind: 'debug', deploymentId: d.id } }}
						/>
					)}
					{can && replaced && d.serviceIds.length === 1 && (
						<Button size="sm" variant="ghost" onClick={onRollback}>
							<RotateCcwIcon data-icon="inline-start" />
							Roll back to this
						</Button>
					)}
					<Go
						href={`/${ws}/deployments/${d.id}`}
						title="Every step, every part, and the whole log"
						className={buttonVariants({ variant: 'ghost', size: 'sm' })}
					>
						The whole deploy
						<ChevronRightIcon data-icon="inline-end" />
					</Go>
				</span>
			</div>
			{open && <Opened ws={ws} d={d} title={title} now={now} />}
		</li>
	)
}

/** The workspace's deployments. */
export function DeploymentsPage() {
	const w = useCurrentWorkspace()
	const can = atLeast(w.role, 'developer')
	const qc = useQueryClient()
	const q = useInfiniteQuery(listQuery(w.id))
	const [shut, setShut] = useState<string[]>([])
	const [opened, setOpened] = useState<string[]>([])
	const [back, setBack] = useState<WorkspaceDeployment | null>(null)
	const deps = q.data?.pages.flat() ?? []
	// A running deployment ticks its clock; nothing else needs the second.
	const [now, setNow] = useState(() => Date.now())
	const anyRunning = deps.some((d) => d.status === 'running')
	useEffect(() => {
		if (!anyRunning) return
		const t = setInterval(() => setNow(Date.now()), 1000)
		return () => clearInterval(t)
	}, [anyRunning])
	// A succeeded deployment is Live until a newer one of the same service succeeds.
	const seen = new Set<string>()
	const replaced = new Set<string>()
	for (const d of deps) {
		if (d.status !== 'succeeded') continue
		if (d.serviceIds.some((s) => seen.has(s))) replaced.add(d.id)
		for (const s of d.serviceIds) seen.add(s)
	}
	const isOpen = (d: WorkspaceDeployment) => (isRunning(d) ? !shut.includes(d.id) : opened.includes(d.id))
	const toggle = (d: WorkspaceDeployment) => {
		const set = isRunning(d) ? setShut : setOpened
		set((l) => (l.includes(d.id) ? l.filter((x) => x !== d.id) : [...l, d.id]))
	}
	return (
		<div className="mx-auto max-w-270 py-3">
			<header>
				<h1 className="text-title font-semibold tracking-tight">Deployments</h1>
				<p className="mt-1.5 text-ink-2">Every app, newest first. Times in your time zone ({zone()}).</p>
			</header>
			<div className="mt-3.5">
				{q.isPending && (
					<p role="status" className="text-ink-2">
						Looking at the deployments…
					</p>
				)}
				{q.isError && (
					<div className="grid justify-items-start gap-3">
						<p className="text-ink-2">The deployments could not be read. {q.error.message}</p>
						<Button size="sm" variant="outline" onClick={() => q.refetch()}>
							Try again
						</Button>
					</div>
				)}
				{q.isSuccess && deps.length === 0 && (
					<p className="text-ink-2">
						Nothing has been deployed yet. Add an app, and its first deploy shows here.
					</p>
				)}
				<ul aria-label="Deployments">
					{deps.map((d) => (
						<Line
							key={d.id}
							ws={w.id}
							d={d}
							replaced={replaced.has(d.id)}
							open={isOpen(d)}
							now={now}
							can={can}
							onToggle={() => toggle(d)}
							onRollback={() => setBack(d)}
						/>
					))}
				</ul>
				{q.hasNextPage && (
					<Button
						variant="ghost"
						size="sm"
						className="mt-3 -ml-2"
						disabled={q.isFetchingNextPage}
						onClick={() => q.fetchNextPage()}
					>
						Show older
					</Button>
				)}
			</div>
			<Confirm
				open={!!back}
				onOpenChange={(o) => !o && setBack(null)}
				destructive={false}
				title={back ? `Roll ${back.serviceNames[0]} back to ${deployVersion(back)}?` : 'Roll back?'}
				desc={
					<>
						Runs the image and settings of the deployment from {back ? when(back.createdAt) : ''} again.
						Database changes are not undone, and variables keep their current values. The version running now
						is kept, so you can deploy it again.
					</>
				}
				action="Roll back"
				onConfirm={async () => {
					if (!back) return
					await api(`/api/v1/workspaces/${w.id}/deployments/${back.id}/rollback`, { method: 'POST' })
					toast.success(`Rolling ${back.serviceNames[0]} back.`)
					await qc.invalidateQueries({ queryKey: ['deployments', w.id] })
					await qc.invalidateQueries({ queryKey: ['projects', w.id] })
				}}
			/>
		</div>
	)
}
