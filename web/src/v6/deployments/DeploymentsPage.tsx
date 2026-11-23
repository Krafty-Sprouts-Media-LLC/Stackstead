// Deployments, v6 (redesign/v6/views/more.js VIEWS.deployments, apps.js
// depRow): what runs now first, then every deployment newest first, each with
// its message, its app and environment, its parts, commit, how it started,
// who, when and its state. A deployment opens in place with its steps and the
// end of the log of the step that failed or runs; "Open the deployment" leads
// to its own page. A filter by state and Older page back. Only the apps the
// person is in (the API filters).
import { useQuery } from '@tanstack/react-query'
import {
	ChevronDownIcon,
	ChevronRightIcon,
	CircleCheckIcon,
	CircleDashedIcon,
	CircleXIcon,
	LoaderCircleIcon,
} from 'lucide-react'
import { useState } from 'react'
import { type WorkspaceDeployment, workspaceDeploymentsQuery } from '@/api/apps'
import { buttonVariants } from '@/components/ui/button'
import { ago, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { STEP_LABEL, stepLog, stepsQuery } from '@/routes/deployments/model'
import { useCurrentWorkspace } from '@/workspace'
import { Go } from '../link'
import { Section } from '../section'
import { Seg } from '../seg'

type Status = WorkspaceDeployment['status']
const STATE: Record<Status, { word: string; text: string }> = {
	queued: { word: 'Queued', text: 'text-ink-3' },
	running: { word: 'Deploying', text: 'text-brand' },
	waiting: { word: 'Waiting for a choice', text: 'text-warn-ink' },
	succeeded: { word: 'Live', text: 'text-ok-ink' },
	failed: { word: 'Failed', text: 'text-err-ink' },
	cancelled: { word: 'Cancelled', text: 'text-ink-3' },
}
const HOW: Record<string, string> = {
	git: 'a push',
	dashboard: 'the dashboard',
	ci: 'CI',
	watch: 'a new image',
	rollback: 'a rollback',
	promote: 'a promotion',
}
const FILTERS: [string, string][] = [
	['', 'All'],
	['succeeded', 'Live'],
	['failed', 'Failed'],
	['waiting', 'Waiting'],
	['cancelled', 'Cancelled'],
]

function Icon({ status }: { status: string }) {
	if (status === 'succeeded')
		return <CircleCheckIcon className="size-4.5 shrink-0 text-ok" aria-hidden="true" />
	if (status === 'failed') return <CircleXIcon className="size-4.5 shrink-0 text-err" aria-hidden="true" />
	if (status === 'running')
		return <LoaderCircleIcon className="size-4.5 shrink-0 animate-spin text-brand" aria-hidden="true" />
	return <CircleDashedIcon className="size-4.5 shrink-0 text-ink-3" aria-hidden="true" />
}

/** A step's name; a step of one part names the part ("Build · booking-api"). */
const stepName = (key: string, d: WorkspaceDeployment) => {
	const [stage, part] = key.split(':')
	const name = STEP_LABEL[stage] ?? stage
	if (!part) return name
	const i = d.serviceIds.indexOf(part)
	return `${name} · ${i >= 0 ? d.serviceNames[i] : part}`
}
const took = (a: string | null, b: string | null) => {
	if (!a || !b) return ''
	const s = Math.max(0, Math.round((Date.parse(b) - Date.parse(a)) / 1000))
	return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, '0')} s`
}

/** A deployment opened in place: its steps and the end of the log that matters. */
function Opened({ ws, d, title }: { ws: string; d: WorkspaceDeployment; title: string }) {
	const live = d.status === 'running' || d.status === 'queued'
	const steps = useQuery(stepsQuery(ws, d.id, live)).data ?? []
	// The step whose log matters: the last one that failed (a part's own step, after its
	// stage's), else the last running or waiting one, else the last; as the deployment page picks.
	const last = (st: string) => steps.filter((s) => s.state === st).at(-1)
	const focus = last('failed') ?? last('running') ?? last('waiting') ?? steps.at(-1)
	const log = useQuery({
		queryKey: ['deployments', ws, d.id, 'log', focus?.key ?? ''],
		queryFn: () => stepLog(ws, d.id, focus?.key ?? ''),
		enabled: !!focus,
		refetchInterval: live ? 3000 : false,
	})
	const lines = (log.data ?? '').trimEnd().split('\n').slice(-10)
	return (
		<section aria-label={title} className="mb-3 ml-8 rounded-2xl px-5 py-4 ring-1 ring-line">
			<ol className="grid gap-1">
				{steps.map((s) => (
					<li
						key={s.key}
						className={cn(
							'flex items-center gap-2.5 text-ui',
							s.state === 'failed'
								? 'font-medium text-err-ink'
								: s.state === 'running'
									? 'font-medium'
									: 'text-ink-2',
						)}
					>
						<Icon status={s.state} />
						<span className="flex-1">
							{stepName(s.key, d)}
							{s.message && <span className="block text-note font-normal text-ink-3">{s.message}</span>}
						</span>
						<span className="font-mono text-note text-ink-3">
							{took(s.runAt ?? s.startedAt, s.finishedAt)}
						</span>
					</li>
				))}
			</ol>
			{focus && lines.join('').trim() && (
				<pre className="mt-3 max-h-48 overflow-auto rounded-xl bg-term px-4 py-3 font-mono text-note leading-relaxed text-term-ink">
					{lines.join('\n')}
				</pre>
			)}
			<Go
				href={`/w/${ws}/deployments/${d.id}`}
				className={cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'mt-3 border-line-strong')}
			>
				Open the deployment
			</Go>
		</section>
	)
}

/** One deployment's line; it opens in place. */
function Line({
	ws,
	d,
	open,
	onToggle,
}: {
	ws: string
	d: WorkspaceDeployment
	open: boolean
	onToggle: () => void
}) {
	const st = STATE[d.status] ?? STATE.queued
	const title = d.commitMessage || d.label || d.tag
	return (
		<li className="border-line not-first:border-t">
			<button
				type="button"
				onClick={onToggle}
				aria-expanded={open}
				className="flex w-full items-start gap-3 py-3 text-left"
			>
				<Icon status={d.status} />
				<span className="min-w-0 flex-1">
					<span className="block truncate font-medium">{title}</span>
					<span className="mt-0.5 flex flex-wrap gap-x-3 gap-y-0.5 text-note text-ink-3">
						<span className={cn('font-medium', st.text)}>{st.word}</span>
						<span>
							{d.projectName} · {d.environmentName}
						</span>
						<span>{d.serviceNames.join(', ')}</span>
						{d.commit && <span className="font-mono">{d.commit.slice(0, 7)}</span>}
						<time dateTime={d.createdAt} title={ago(d.createdAt)}>
							{when(d.createdAt)}
						</time>
						<span>
							by {HOW[d.trigger] ?? d.trigger}
							{d.startedBy ? `, ${d.startedBy}` : ''}
						</span>
					</span>
				</span>
				<span className="hidden shrink-0 text-note text-ink-3 sm:block">{ago(d.createdAt)}</span>
				{open ? (
					<ChevronDownIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
				) : (
					<ChevronRightIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
				)}
			</button>
			{open && <Opened ws={ws} d={d} title={title} />}
		</li>
	)
}

/** The workspace's deployments. */
export function DeploymentsPage() {
	const w = useCurrentWorkspace()
	const [status, setStatus] = useState('')
	const [before, setBefore] = useState<string[]>([])
	const [open, setOpen] = useState<string | null>(null)
	const query = [
		'limit=50',
		status && `status=${status}`,
		before.length && `before=${encodeURIComponent(before[before.length - 1])}`,
	]
		.filter(Boolean)
		.join('&')
	const running = useQuery(workspaceDeploymentsQuery(w.id, 'status=running'))
	const list = useQuery(workspaceDeploymentsQuery(w.id, query))
	const deps = list.data ?? []
	const now = running.data ?? []
	const toggle = (id: string) => setOpen((o) => (o === id ? null : id))
	return (
		<div className="mx-auto max-w-270 py-3">
			<header>
				<h1 className="text-title font-semibold tracking-tight">Deployments</h1>
				<p className="mt-1.5 text-ink-2">
					Every deployment, newest first. Open one to see its steps and the end of its log. Times in your time
					zone, {Intl.DateTimeFormat().resolvedOptions().timeZone}.
				</p>
			</header>

			{now.length > 0 && (
				<Section title="Running now" count={now.length} className="mt-7">
					<ul>
						{now.map((d) => (
							<Line
								key={d.id}
								ws={w.id}
								d={d}
								open={open === `now-${d.id}`}
								onToggle={() => toggle(`now-${d.id}`)}
							/>
						))}
					</ul>
				</Section>
			)}

			<Section
				title="Every deployment"
				className="mt-7"
				action={
					<Seg
						label="Show"
						small
						value={status}
						options={FILTERS}
						onChange={(v) => {
							setStatus(v)
							setBefore([])
						}}
					/>
				}
			>
				{list.isError && (
					<p className="text-ink-2">The deployments could not be read. {list.error.message}</p>
				)}
				{list.isSuccess && deps.length === 0 && (
					<p className="text-ink-2">
						{status
							? 'No deployment in this state.'
							: 'Nothing has been deployed yet. Add an app, and its first deploy shows here.'}
					</p>
				)}
				<ul>
					{deps.map((d) => (
						<Line key={d.id} ws={w.id} d={d} open={open === d.id} onToggle={() => toggle(d.id)} />
					))}
				</ul>
				{(before.length > 0 || deps.length === 50) && (
					<div className="mt-3 flex gap-2">
						{before.length > 0 && (
							<button
								type="button"
								className={buttonVariants({ variant: 'ghost', size: 'sm' })}
								onClick={() => setBefore(before.slice(0, -1))}
							>
								Newer
							</button>
						)}
						{deps.length === 50 && (
							<button
								type="button"
								className={buttonVariants({ variant: 'outline', size: 'sm' })}
								onClick={() => setBefore([...before, deps[deps.length - 1].createdAt])}
							>
								Older
							</button>
						)}
					</div>
				)}
			</Section>
		</div>
	)
}
