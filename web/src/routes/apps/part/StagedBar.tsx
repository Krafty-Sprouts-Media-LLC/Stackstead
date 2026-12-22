// The changes-waiting bar and its Review (#951, drawn in redesign/v6/views/changes2.js).
// One slim light line over the page: a dot, "3 changes waiting · Variables,
// Settings", Review, Deploy. Only the person's changes count; an app never
// deployed says so instead. Review is a side panel: the changes by part, each
// before and after with Undo, what deploying does to each part, and what to
// check first. Deploy hands the changes to that deploy, and the bar follows it
// to "live", then goes. Hidden for viewers. On a phone the bar carries the
// count and Review; Deploy is inside Review.
import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangleIcon, InfoIcon, RocketIcon, Undo2Icon, XIcon } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import {
	projectsQuery,
	type Service,
	type StagedChange,
	serviceQuery,
	workspaceDeploymentsQuery,
} from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Dot } from '@/components/dot'
import { Go } from '@/components/link'
import { Button } from '@/components/ui/button'
import {
	Sheet,
	SheetContent,
	SheetDescription,
	SheetFooter,
	SheetHeader,
	SheetTitle,
} from '@/components/ui/sheet'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'
import {
	andList,
	changeName,
	changesWord,
	effects,
	endFollow,
	kindsLine,
	startFollow,
	useChanges,
	useFollow,
} from '@/routes/apps/changes'
import { appDeploysQuery, failedDeploymentId } from '@/routes/apps/deploy-entries'
import { ProblemRows } from '@/routes/apps/part/DeployDialog'
import {
	deployCheckQuery,
	headProblems,
	unitsOf,
	useRefreshService,
	waitsOnGitHub,
	wsPath,
} from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** How long "Your changes are live" shows before the bar goes. */
const LIVE_FOR = 4000

/** Deploy in the bar and in Review is the brand button, as in the drawing (v6 `btn brand`, #986). */
const DEPLOY_BRAND = 'bg-brand text-brand-ink hover:bg-brand/90'

const HINT =
	'A deploy from CI or the registry takes only the new image; these changes wait for a deploy from here.'

/** One staged change in words: what it is, before and after. Secrets: set / changed only. */
export function describeChange(c: StagedChange): { kind: string; before: string; after: string } {
	if (c.kind === 'service') return { kind: 'Service', before: 'not there', after: 'added' }
	if (c.kind === 'waiting') return { kind: 'Values', before: 'as deployed', after: 'changed since' }
	if (c.kind === 'variable') {
		if (c.secret)
			return {
				kind: 'Secret',
				before: c.change === 'added' ? 'not set' : 'set',
				after: c.change === 'deleted' ? 'removed' : c.change === 'added' ? 'set' : 'set, changed',
			}
		return {
			kind: 'Variable',
			before: c.change === 'added' ? 'not set' : (c.before ?? '(empty)'),
			after: c.change === 'deleted' ? 'removed' : (c.after ?? '(empty)'),
		}
	}
	const show = (v: string | undefined, gone: boolean) =>
		gone ? '(not set)' : v === '' || v == null ? '(empty)' : v
	return {
		kind: c.kind === 'image' ? 'Image' : 'Setting',
		before: show(c.before, c.change === 'added'),
		after: show(c.after, c.change === 'deleted'),
	}
}

/** The bar's frame: one slim line, 44 px, light, centred over the page area. */
function Line({ children, label }: { children: React.ReactNode; label: string }) {
	return (
		<div className="pointer-events-none absolute inset-x-3 bottom-4 z-40 flex justify-center">
			<div
				role="status"
				aria-label={label}
				className="pointer-events-auto flex h-11 max-w-190 min-w-0 items-center gap-2.5 rounded-xl border border-line bg-surface pr-1.5 pl-3.5 text-more shadow-pop max-md:w-full"
			>
				{children}
			</div>
		</div>
	)
}

/** The words in the bar: the bold part, then the quieter rest that gives way first. */
function Words({ bold, rest }: { bold: string; rest?: string }) {
	return (
		<span className="flex min-w-0 items-baseline gap-1.5 overflow-hidden whitespace-nowrap">
			<b className="font-semibold">{bold}</b>
			{rest && <span className="truncate text-ink-3 max-md:hidden">· {rest}</span>}
		</span>
	)
}

/** Changes waiting for a deploy, in the environment `envId`, with Review and Deploy. Shown only on that app's pages (#1190). */
export function StagedBar({ envId }: { envId: string }) {
	const w = useCurrentWorkspace()
	const can = atLeast(w.role, 'developer')
	const qc = useQueryClient()
	const refresh = useRefreshService()
	const projects = useQuery({ ...projectsQuery(w.id), enabled: can })
	const deps = useQuery({ ...workspaceDeploymentsQuery(w.id, 'limit=50'), enabled: can })
	const { rows, everything } = useChanges(w.id, envId, can)
	const follow = useFollow(envId)
	const entries = useQuery({
		...appDeploysQuery(w.id, envId, 'all', 'all'),
		enabled: can && !!follow,
		refetchInterval: follow ? 2000 : false,
	})
	const [review, setReview] = useState(false)
	const [busy, setBusy] = useState<string | null>(null)
	const [error, setError] = useState('')

	const project = projects.data?.find((p) => p.environments.some((e) => e.id === envId))
	const env = project?.environments.find((e) => e.id === envId)
	const entry = follow ? entries.data?.find((e) => e.id === follow.deployId) : undefined

	// The deploy the bar followed ended: live shows for a moment and goes; a
	// failure stays until dismissed, with the changes back in the list.
	const ending = useRef('')
	const state = entry?.state
	useEffect(() => {
		if (!follow || !state) return
		const done = ['succeeded', 'partial', 'failed', 'cancelled'].includes(state)
		if (!done || ending.current === follow.deployId) return
		ending.current = follow.deployId
		// Marked first, so the list read next counts what was changed since.
		startFollow(envId, state === 'succeeded' ? { ...follow, liveAt: Date.now() } : { ...follow, ended: true })
		void refresh(w.id, undefined, envId)
	}, [follow, state, envId, refresh, w.id])
	// "Live" goes after a moment. Its timer hangs only on which deploy went
	// live: before, any re-render cleared it and "live" stayed (#1092).
	const liveId = follow && state === 'succeeded' ? follow.deployId : ''
	useEffect(() => {
		if (!liveId) return
		const t = setTimeout(() => endFollow(envId, liveId), LIVE_FOR)
		return () => clearTimeout(t)
	}, [liveId, envId])
	// A change made after the deploy went live replaces "live" at once: the
	// bar says it waits, with Review and Deploy (#1092).
	const newer = !!liveId && (rows?.length ?? 0) > 0
	useEffect(() => {
		if (newer) endFollow(envId)
	}, [newer, envId])
	// A failure the bar kept goes once a later deploy of the same app, taking
	// the parts that failed, goes live: it no longer says how the app is (#1190).
	// With no part marked failed, the later deploy takes every part this one
	// did not take live; with none known, the failure stays until dismissed
	// (#1218).
	const followed = entry ? Date.parse(entry.createdAt) : Number.NaN
	const failedIds = (entry?.parts ?? []).filter((p) => p.state === 'failed').map((p) => p.serviceId)
	const notLive = (entry?.parts ?? []).filter((p) => p.state !== 'live').map((p) => p.serviceId)
	const needIds = failedIds.length ? failedIds : notLive
	const later =
		!!follow?.ended &&
		!Number.isNaN(followed) &&
		needIds.length > 0 &&
		(entries.data ?? []).some(
			(e) =>
				e.state === 'succeeded' &&
				e.id !== follow.deployId &&
				Date.parse(e.createdAt) > followed &&
				needIds.every((id) => e.parts.some((p) => p.serviceId === id)),
		)
	useEffect(() => {
		if (later && follow) endFollow(envId, follow.deployId)
	}, [later, follow, envId])

	if (!can || !everything || !project || !env) return null
	const app = project.name
	const slug = project.slug ?? project.id
	const q = project.environments.length > 1 ? `?env=${encodeURIComponent(env.name)}` : ''
	const appHref = `/${w.id}/apps/${slug}`
	const first = !follow && rows !== undefined && env.services.length > 0 && isFirst(everything, env.services)

	// --- following a deploy the bar started --------------------------------
	if (follow && !newer) {
		const n = follow.first ? '' : changesWord(follow.n)
		const watch = `${appHref}/deployments${q}`
		// "See the deploy" opens the deploy itself (its failed part first), not
		// the list: from the Deployments tab the list link went nowhere (#1060).
		const shown = entry?.deploymentIds?.length ? failedDeploymentId(entry) : ''
		const seeIt = shown ? `/${w.id}/deployments/${shown}` : watch
		const parts = entry?.parts ?? []
		if (!entry || entry.state === 'queued' || entry.state === 'running' || entry.state === 'waiting') {
			const live = parts.filter((p) => p.state === 'live' || p.state === 'started').length
			const going = parts.filter((p) => p.state === 'starting' || p.state === 'waiting').map((p) => p.name)
			const rest = parts.length
				? `${andList(going.length ? going : follow.names)} restarting, ${Math.min(live + 1, parts.length)} of ${parts.length}`
				: undefined
			return (
				<Line label="Deploy">
					<span className="shrink-0 text-brand" aria-hidden>
						<Spinner />
					</span>
					<Words
						bold={follow.first ? `Deploying ${follow.app ?? app} for the first time` : `Deploying your ${n}`}
						rest={rest}
					/>
					<Go href={watch} className={cn('ml-auto', LINK_BTN)}>
						Watch
					</Go>
				</Line>
			)
		}
		if (entry.state === 'succeeded') {
			const took =
				entry.startedAt && entry.finishedAt ? Date.parse(entry.finishedAt) - Date.parse(entry.startedAt) : 0
			return (
				<Line label="Deploy">
					<Dot tone="ok" />
					<Words
						bold={
							follow.first
								? `${follow.app ?? app} is live`
								: `Your ${n} in ${app} ${follow.n === 1 ? 'is' : 'are'} live`
						}
						rest={took > 0 ? `deployed in ${Math.max(1, Math.round(took / 1000))} s` : undefined}
					/>
					<Go href={seeIt} className={cn('ml-auto', LINK_BTN)}>
						See the deploy
					</Go>
				</Line>
			)
		}
		const failed = parts.filter((p) => p.state === 'failed').map((p) => p.name)
		return (
			<Line label="Deploy">
				<Dot tone="err" />
				<Words
					bold={
						follow.first
							? `${follow.app ?? app} did not go live`
							: entry.state === 'partial'
								? `Part of your ${n} in ${app} did not go live`
								: `Your ${n} in ${app} did not go live`
					}
					rest={`${failed.length ? `${andList(failed)} failed. ` : ''}Nothing is lost: the changes are in that deploy.`}
				/>
				<Go href={seeIt} className={cn('ml-auto', LINK_BTN)}>
					See the deploy
				</Go>
				<Button size="icon-sm" variant="ghost" aria-label="Dismiss" onClick={() => endFollow(envId)}>
					<XIcon />
				</Button>
			</Line>
		)
	}

	const list = rows ?? []
	if (!first && list.length === 0) return null
	const n = list.length

	// What a deploy takes: the parts the changes touch (a database only for its own).
	const touched = new Set(list.map((r) => r.serviceId))
	const targets = first
		? env.services
		: env.services.filter((s) =>
				s.kind === 'database'
					? list.some((r) => r.serviceId === s.id && r.kind !== 'waiting')
					: touched.has(null) || touched.has(s.id),
			)
	const targetIds = new Set(targets.map((t) => t.id))
	// Never two deploys of the same parts at once: the server refuses, and Deploy waits (#908).
	const running = (deps.data ?? []).some(
		(d) =>
			['queued', 'running', 'waiting'].includes(d.status) &&
			d.environmentId === envId &&
			d.serviceIds.some((id) => targetIds.has(id)),
	)
	const discardable = list.filter((r) => r.kind !== 'service' && !r.locked)

	const discard = async (ids: string[] | null, what: string) => {
		setBusy(ids ? ids.join() : 'all')
		setError('')
		try {
			await api(`${wsPath(w.id)}/environments/${envId}/staged/discard`, {
				method: 'POST',
				body: ids ? { ids } : {},
			})
			toast(what)
			await refresh(w.id, undefined, envId)
			if (!ids) setReview(false)
		} catch (e) {
			setError(e instanceof Error ? e.message : 'Nothing was undone. Try again.')
		} finally {
			setBusy(null)
		}
	}

	/** Hands the changes to a deploy. The changes leave the list now; the bar follows the deploy. */
	const start = async () => {
		if (busy) return
		setBusy('deploy')
		setError('')
		try {
			const r = await api<{ deployId: string }>(`${wsPath(w.id)}/environments/${envId}/deploy`, {
				method: 'POST',
				body: { serviceIds: targets.map((t) => t.id) },
			})
			startFollow(envId, {
				deployId: r.deployId,
				ids: (first ? everything : list).map((c) => c.id),
				n: first ? 0 : n,
				names: targets.map((t) => t.name),
				first,
				app,
			})
			setReview(false)
			await refresh(w.id, undefined, envId)
			void qc.invalidateQueries({ queryKey: ['app-deploys', w.id, envId] })
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The deploy did not start. Try again.')
			setReview(true)
		} finally {
			setBusy(null)
		}
	}

	// A first look at the checks from the bar: a problem opens Review, which says it.
	const deployFromBar = async () => {
		if (busy) return
		setBusy('check')
		setError('')
		try {
			const units = unitsOf(targets.filter((t) => t.kind !== 'database' || first))
			const checks = await Promise.all(
				units.map((u) => qc.fetchQuery({ ...deployCheckQuery(w.id, u, ''), staleTime: 0 })),
			)
			if (checks.some((c) => c.problems.length > 0)) {
				setReview(true)
				return
			}
		} catch {
			// The deploy runs the checks again before it changes anything.
		} finally {
			setBusy(null)
		}
		await start()
	}

	const word = first
		? `${app} has not been deployed yet`
		: running
			? 'A deploy is running'
			: `${changesWord(n)} waiting`
	const rest = first
		? `${env.services.length} part${env.services.length === 1 ? '' : 's'}, set up by Add an app`
		: running
			? `your ${changesWord(n)} wait for it`
			: kindsLine(list)

	return (
		<>
			{!review && (
				<Line label="Changes waiting">
					{running ? (
						<span className="shrink-0 text-brand" aria-hidden>
							<Spinner />
						</span>
					) : (
						<Dot tone={first ? 'off' : 'warn'} />
					)}
					<Words bold={word} rest={rest} />
					<span className="ml-auto flex shrink-0 items-center gap-1.5">
						<Button size="sm" variant="ghost" onClick={() => setReview(true)}>
							Review
						</Button>
						<Button
							size="sm"
							className={cn(DEPLOY_BRAND, 'max-md:hidden')}
							disabled={running || !!busy || targets.length === 0}
							title={running ? 'It starts once the running deploy ends' : undefined}
							onClick={deployFromBar}
						>
							{busy === 'check' || busy === 'deploy' ? (
								<Spinner data-icon="inline-start" />
							) : (
								<RocketIcon data-icon="inline-start" />
							)}
							{first ? 'Deploy for the first time' : 'Deploy'}
						</Button>
					</span>
				</Line>
			)}

			<Review
				open={review}
				onOpenChange={setReview}
				appName={app}
				appHref={appHref}
				q={q}
				envId={envId}
				first={first}
				rows={list}
				everything={everything}
				targets={targets}
				running={running}
				busy={busy}
				error={error}
				discardable={discardable}
				someLocked={list.some((r) => r.locked)}
				onDiscard={discard}
				onDeploy={start}
			/>
		</>
	)
}

/** An app never deployed: each of its parts is a new part, set up by Add an app. */
function isFirst(everything: StagedChange[], parts: { id: string }[]): boolean {
	return parts.every((s) => everything.some((r) => r.kind === 'service' && r.serviceId === s.id))
}

const LINK_BTN =
	'inline-flex h-7 items-center rounded-lg px-2.5 text-ui font-medium text-ink-2 hover:bg-sunken hover:text-ink'

type ReviewProps = {
	open: boolean
	onOpenChange: (o: boolean) => void
	appName: string
	appHref: string
	q: string
	envId: string
	first: boolean
	rows: StagedChange[]
	everything: StagedChange[]
	targets: { id: string; name: string; kind: string; groupId: string | null }[]
	running: boolean
	busy: string | null
	error: string
	discardable: StagedChange[]
	// some change cannot be undone (the switch to GitHub's image): Undo all leaves it
	someLocked: boolean
	onDiscard: (ids: string[] | null, what: string) => void
	onDeploy: () => void
}

/** Review, the side panel: the changes by part, what deploying does, what to check first. */
function Review(p: ReviewProps) {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const env = projects.data?.flatMap((x) => x.environments).find((e) => e.id === p.envId)
	const parts = env?.services ?? []

	// What the list looked like when Review opened, to say when someone else changed it.
	const seen = useRef<Map<string, string>>(new Map())
	const latest = useRef(p.rows)
	latest.current = p.rows
	useEffect(() => {
		if (p.open) seen.current = new Map(latest.current.map((r) => [r.id, `${r.after}|${r.change}`]))
	}, [p.open])
	const fresh = p.open
		? p.rows.filter((r) => seen.current.size > 0 && seen.current.get(r.id) !== `${r.after}|${r.change}`)
		: []

	// The pre-deploy checks, for the parts a deploy takes: warnings and what blocks it.
	const units = unitsOf(p.targets.filter((t) => t.kind !== 'database' || p.first))
	const checks = useQueries({
		queries: units.map((u) => ({ ...deployCheckQuery(w.id, u, ''), enabled: p.open })),
	})
	const loading = checks.some((c) => c.isPending)
	const problems = headProblems(
		checks.map((c) => c.data?.problems ?? []),
		units,
	)
	const blocked = problems.some((x) => !x.warning)

	// Parts that build from code first, as their own settings say.
	const touchedIds = p.targets.map((t) => t.id)
	const svc = useQueries({
		queries: touchedIds.map((id) => ({ ...serviceQuery(w.id, id), enabled: p.open && !p.first })),
	})
	const builds = new Set(
		svc.flatMap((s) => {
			const d: Service | undefined = s.data
			return d?.source?.active === 'git' ? [d.id] : []
		}),
	)
	const doing = effects(env, p.rows, builds)

	const groups = new Map<string, StagedChange[]>()
	for (const r of p.rows) groups.set(r.serviceId ?? '', [...(groups.get(r.serviceId ?? '') ?? []), r])
	const order = [...groups.keys()].sort((a, b) => (a === '' ? -1 : b === '' ? 1 : 0))
	const nameOf = (id: string) => (id === '' ? 'Every part' : (parts.find((s) => s.id === id)?.name ?? 'Part'))
	const variables = `${p.appHref}/variables${p.q}`

	return (
		<Sheet open={p.open} onOpenChange={p.onOpenChange}>
			<SheetContent
				side="right"
				className="w-full sm:max-w-115"
				// The page stays readable beside Review, as in the drawing (#986).
				overlayClassName="bg-transparent supports-backdrop-filter:backdrop-blur-none"
				aria-label={p.first ? 'Before the first deploy' : 'Changes waiting'}
			>
				<SheetHeader>
					<SheetTitle className="text-h2 font-semibold">
						{p.first
							? `${p.appName}'s first deploy`
							: `${changesWord(p.rows.length)} waiting in ${p.appName}`}
					</SheetTitle>
					<SheetDescription>
						{p.first
							? 'Add an app set these up. Nothing runs until this deploy; none of it is a change to undo.'
							: 'Saved, not live. Kept until you deploy or undo them, on any device.'}
					</SheetDescription>
				</SheetHeader>
				<div className="min-h-0 flex-1 overflow-y-auto px-4 pb-4">
					{fresh.length > 0 && (
						<div className="mb-3 flex gap-2 rounded-lg bg-brand-soft px-3 py-2.5 text-note">
							<InfoIcon className="mt-0.5 size-3.5 shrink-0 text-brand" aria-hidden />
							<span>
								Something changed since you opened this: {andList(fresh.map(changeName))}. The list below is
								up to date.
							</span>
						</div>
					)}

					{!p.first &&
						order.map((sid) => (
							<section key={sid || 'shared'} className="mt-4 first:mt-0">
								<h3 className="mb-0.5 text-note font-medium text-ink-3">{nameOf(sid)}</h3>
								<ul>
									{(groups.get(sid) ?? []).map((r) => (
										<Change
											key={r.id}
											r={r}
											busy={p.busy}
											onUndo={() => p.onDiscard([r.id], `Undone. ${changeName(r)} is back to what is live.`)}
										/>
									))}
								</ul>
							</section>
						))}

					{p.first && p.everything.some((r) => r.tried) && (
						<div className="mb-3 flex gap-2 rounded-lg bg-warn-soft px-3 py-2.5 text-note">
							<AlertTriangleIcon className="mt-0.5 size-3.5 shrink-0 text-warn-ink" aria-hidden />
							<span>
								A first deploy was tried and failed, so nothing runs yet. Fix what the deploy log says, then
								deploy again.
							</span>
						</div>
					)}

					<h3 className="mt-5 mb-1 text-note font-medium text-ink-2">
						{p.first ? 'What the first deploy does' : 'What deploying does'}
					</h3>
					<dl className="divide-y divide-line rounded-xl border px-3.5 text-ui">
						{p.first ? (
							<FirstDoes parts={parts} />
						) : (
							<>
								{doing.map((d) => (
									<div key={d.part.id} className="flex gap-3 py-2.5">
										<dt className="w-28 shrink-0 font-medium">{d.part.name}</dt>
										<dd className={cn(!d.touched && 'text-ink-3')}>{d.text}</dd>
									</div>
								))}
								<div className="flex gap-3 py-2.5">
									<dt className="w-28 shrink-0 font-medium">Building</dt>
									<dd className="text-ink-3">
										{builds.size > 0
											? `${andList(parts.filter((s) => builds.has(s.id)).map((s) => s.name))} ${builds.size === 1 ? 'builds' : 'build'} from code first`
											: 'Nothing is built: the image stays the same'}
									</dd>
								</div>
							</>
						)}
					</dl>

					<h3 className="mt-5 mb-1.5 text-note font-medium text-ink-2">Before you deploy</h3>
					{loading ? (
						<Spinner />
					) : problems.length > 0 ? (
						<>
							<ProblemRows problems={problems} />
							{blocked && (
								<p className="mt-2 flex items-center gap-2 text-ui">
									<AlertTriangleIcon className="size-3.5 text-warn-ink" aria-hidden />
									<Go href={variables} className="text-brand underline">
										Set the variables
									</Go>
								</p>
							)}
						</>
					) : (
						<ProblemRows problems={[]} />
					)}

					{!p.first && <p className="mt-4 text-note text-ink-3">{HINT}</p>}
					<FormError>{p.error}</FormError>
				</div>
				<SheetFooter className="flex-row items-center justify-start gap-2">
					<Button
						className={DEPLOY_BRAND}
						disabled={p.running || blocked || loading || !!p.busy || p.targets.length === 0}
						onClick={p.onDeploy}
					>
						{p.busy === 'deploy' ? (
							<Spinner data-icon="inline-start" />
						) : (
							<RocketIcon data-icon="inline-start" />
						)}
						{p.first ? 'Deploy for the first time' : 'Deploy'}
					</Button>
					{!p.first && p.discardable.length > 0 && (
						<Button
							variant="ghost"
							disabled={!!p.busy}
							onClick={() =>
								p.onDiscard(
									null,
									p.someLocked
										? "Changes undone, except the switch to GitHub's image. Nothing changed on the server."
										: 'Every change undone. Nothing changed on the server.',
								)
							}
						>
							Undo all
						</Button>
					)}
					{p.running ? (
						<span className="text-note text-ink-3">A deploy is running; these wait for it.</span>
					) : blocked ? (
						<span className="text-note text-ink-3">
							{waitsOnGitHub(problems)
								? 'The first deploy comes from GitHub, not from this button.'
								: 'Fix what blocks it first.'}
						</span>
					) : null}
				</SheetFooter>
			</SheetContent>
		</Sheet>
	)
}

/** One change: its name, before → after, and Undo. */
function Change({ r, busy, onUndo }: { r: StagedChange; busy: string | null; onUndo: () => void }) {
	const d = describeChange(r)
	return (
		<li className="flex items-center gap-2.5 border-t border-line py-2.5">
			<div className="min-w-0 flex-1">
				<p className={cn('text-ui font-medium', r.kind === 'variable' && 'font-mono text-note')}>
					{changeName(r)}
				</p>
				<p className="mt-0.5 text-note break-words text-ink-3">
					{r.kind === 'service' ? (
						r.tried ? (
							'Its first deploy failed, so nothing runs yet. Fix what the deploy log says, then deploy again.'
						) : (
							'Added. Nothing runs until the deploy. To drop it, delete the part.'
						)
					) : (
						<>
							<s>{d.before}</s> <span aria-hidden>→</span>
							<span className="sr-only">becomes</span> <b className="font-medium text-ink">{d.after}</b>
						</>
					)}
				</p>
				{r.locked && <p className="mt-0.5 text-note text-ink-3">{r.locked}</p>}
			</div>
			{r.kind !== 'service' && !r.locked && (
				<Button
					size="xs"
					variant="ghost"
					disabled={!!busy}
					aria-label={`Undo ${changeName(r)}`}
					onClick={onUndo}
				>
					{busy === r.id ? <Spinner data-icon="inline-start" /> : <Undo2Icon data-icon="inline-start" />}
					Undo
				</Button>
			)}
		</li>
	)
}

/** For an app never deployed: what starts first, then the rest. */
function FirstDoes({ parts }: { parts: { id: string; name: string; kind: string }[] }) {
	const data = parts.filter((s) => s.kind === 'database')
	const app = parts.filter((s) => s.kind !== 'database')
	return (
		<>
			{data.length > 0 && (
				<div className="flex gap-3 py-2.5">
					<dt className="w-28 shrink-0 font-medium">Starts first</dt>
					<dd>{andList(data.map((s) => s.name))}, each waited for until ready</dd>
				</div>
			)}
			{app.length > 0 && (
				<div className="flex gap-3 py-2.5">
					<dt className="w-28 shrink-0 font-medium">{data.length > 0 ? 'Then' : 'Starts'}</dt>
					<dd>{andList(app.map((s) => s.name))}</dd>
				</div>
			)}
		</>
	)
}
