// An app's Deployments tab, second version (redesign/v6/views/deploys2.js, #901).
// One list for the app, each deploy once, with a chip for each part it covered
// and how that part did. The live deploy is pinned first; a running one shows
// each part's progress in place; a failed part's last lines sit in its row; a
// rollback is its own entry and rolls back the whole deploy. A part filter
// (the shared picker) replaces the per-part sections, and one trigger log
// names its parts.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
	CircleCheckIcon,
	CircleDashedIcon,
	CircleXIcon,
	LoaderCircleIcon,
	RocketIcon,
	SparklesIcon,
} from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import type { Environment, Project } from '@/api/apps'
import { api } from '@/api/client'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { FormError } from '@/auth/layout'
import { Go } from '@/components/link'
import { EVERY_PART, PartPick, type PickPart } from '@/components/part-pick'
import { Section } from '@/components/section'
import { Button, buttonVariants } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import {
	appDeploysQuery,
	appTriggersQuery,
	canRollBack,
	type Entry,
	entryTitle,
	entryWord,
	isGoing,
	type PartResult,
	partChip,
	rollbackLine,
	shortVersion,
} from '@/routes/apps/deploy-entries'
import { useRefreshService, wsPath } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

/** A deploy step's name on the page, in the drawing's words. */
const STEP_NAME: Record<string, string> = {
	checks: 'Checks',
	clone: 'Get the code',
	build: 'Build',
	snapshot: 'Snapshot',
	pull: 'Pull',
	before: 'Before',
	release: 'Release step',
	start: 'Start',
	health: 'Start',
	switch: 'Go live',
	stop: 'Stop old',
	after: 'After',
}

const TONE: Record<string, string> = {
	ok: 'bg-ok-soft text-ok-ink',
	bad: 'bg-err-soft text-err-ink',
	run: 'bg-brand-soft text-brand',
	wait: 'bg-sunken text-ink-3',
}

const WORD_TONE: Record<string, string> = {
	ok: 'text-ok-ink',
	bad: 'text-err-ink',
	warn: 'text-warn-ink',
	run: 'text-brand',
	off: 'text-ink-3',
}

/** Who asked for a deploy, in the trigger log's words. */
const FROM: Record<string, string> = {
	git: 'GitHub',
	dashboard: 'You',
	ci: 'CI',
	registry: 'Registry',
	watch: 'Registry',
	rollback: 'Rollback',
	promote: 'Promotion',
	refresh: 'Password refresh',
}

const OUTCOME: Record<string, string> = {
	deployed: 'Deployed',
	failed: 'Failed',
	ignored: 'Ignored',
	queued: 'Queued',
}

const HOW: Record<string, string> = {
	git: 'a push',
	dashboard: 'the dashboard',
	ci: 'CI',
	registry: 'a new image',
	watch: 'a new image',
	rollback: 'a rollback',
	promote: 'a promotion',
	refresh: 'a new database password',
}

/** How new versions reach the app, from the triggers its deploys came by. */
function arrivals(list: Entry[]): string {
	const seen = new Set(list.map((d) => d.trigger))
	const how: string[] = []
	if (seen.has('registry') || seen.has('watch')) how.push("when a part's registry shows a new image")
	if (seen.has('ci')) how.push('from CI, with a deploy token')
	how.push('when you press Deploy')
	return how.join(', or ')
}

/** Seconds between two times, in words: "38 s" or "6 min 30 s". */
function took(a: string | null, b: string | null): string {
	if (!a || !b) return ''
	const s = Math.max(0, Math.round((Date.parse(b) - Date.parse(a)) / 1000))
	return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, '0')} s`
}

/** One part's result, as a chip: its colour and its words. */
function Chip({ p, prev }: { p: PartResult; prev: string }) {
	const c = partChip(p, prev)
	return (
		<span
			className={cn(
				'inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-note whitespace-nowrap',
				TONE[c.tone],
			)}
		>
			{p.name} <span className="opacity-80">{c.word}</span>
		</span>
	)
}

/** An entry row: the deploy in words, its part chips, its failure, and its actions. */
function Row({
	e,
	appName,
	parts,
	live,
	onRollback,
	confirming,
	onConfirm,
	onCancelConfirm,
	busy,
}: {
	e: Entry
	appName: string
	parts: Map<string, string>
	live: Entry | undefined
	onRollback: (e: Entry) => void
	confirming: boolean
	onConfirm: (e: Entry) => void
	onCancelConfirm: () => void
	busy: boolean
}) {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
	const word = entryWord(e)
	const failed = e.parts.filter((p) => p.state === 'failed')
	const rb = rollbackLine(e, when)
	const names = (p: PartResult) => parts.get(p.serviceId) ?? p.name
	const prevName = (i: number) => (i > 0 ? names(e.parts[i - 1]) : '')
	const t = took(e.startedAt, e.finishedAt)
	const meta = [e.startedBy || FROM[e.trigger] || HOW[e.trigger] || e.trigger, when(e.createdAt)]
	const builtHere = e.source === 'git'
	return (
		<li className="flex flex-wrap items-start gap-x-3 gap-y-1 border-line py-3.5 not-first:border-t">
			<span className="pt-0.5">
				{e.state === 'failed' || e.state === 'partial' ? (
					<CircleXIcon className="size-4.5 text-err" aria-hidden="true" />
				) : isGoing(e) ? (
					<LoaderCircleIcon className="size-4.5 animate-spin text-brand" aria-hidden="true" />
				) : e.live ? (
					<CircleCheckIcon className="size-4.5 text-ok" aria-hidden="true" />
				) : (
					<CircleDashedIcon className="size-4.5 text-ink-3" aria-hidden="true" />
				)}
			</span>
			<div className="min-w-0 flex-1 basis-64">
				<p className="font-semibold break-words">
					{rb ? (
						<>
							{rb} <span className="font-normal text-ink-3">· {entryTitle(e, appName)}</span>
						</>
					) : (
						entryTitle(e, appName)
					)}
				</p>
				<p className="mt-0.5 flex flex-wrap gap-x-3 gap-y-0.5 text-note text-ink-3">
					<span className={cn('font-medium', WORD_TONE[word.tone])}>{word.text}</span>
					<span>
						{meta[0]}, {meta[1]}
						{builtHere && <span>built here from Git</span>}
					</span>
					{t && <span>took {t}</span>}
				</p>
				<div className="mt-2 flex flex-wrap gap-1.5">
					{e.parts.map((p, i) => (
						<Chip key={p.serviceId} p={{ ...p, name: names(p) }} prev={prevName(i)} />
					))}
				</div>
				{isGoing(e) && e.steps && e.steps.length > 0 && (
					<p className="mt-2 text-note text-ink-3">
						{e.steps.map((s, i) => (
							<span
								key={`${s.deploymentId}-${s.key}`}
								className={cn(s.state === 'running' && 'font-semibold text-ink')}
							>
								{i > 0 && ' › '}
								{STEP_NAME[s.key.split(':')[0]] ?? s.key}
							</span>
						))}
					</p>
				)}
				{failed.map((p) => (
					<div key={p.serviceId} className="mt-2 rounded-lg bg-err-soft px-3 py-2 text-note text-ink">
						<p>
							{p.before
								? `${names(p)} kept the ${when(p.before.at)} version. Its last lines:`
								: `Nothing was live for ${names(p)} before, so it is not running. Its last lines:`}
						</p>
						<pre className="mt-1 overflow-x-auto font-mono whitespace-pre-wrap text-ink-2">
							{(p.lastLines ?? [p.reason ?? '']).join('\n')}
						</pre>
					</div>
				))}
				{confirming && (
					<div className="mt-3 rounded-xl bg-sunken p-3.5 text-ui">
						<p className="font-semibold">
							Roll {appName} back to the {when(e.createdAt)} deploy?
						</p>
						<ul className="mt-2 grid gap-1.5 text-note">
							{e.parts.map((p) => {
								const cur = live?.parts.find((x) => x.serviceId === p.serviceId)?.version ?? null
								return (
									<li key={p.serviceId} className="flex justify-between gap-3">
										<span>{names(p)}</span>
										<span>
											{shortVersion(cur)} (live now) → {shortVersion(p.version)}
										</span>
									</li>
								)
							})}
							<li className="flex justify-between gap-3 text-ink-3">
								<span>Databases</span>
								<span>Not touched. Data is never rolled back.</span>
							</li>
							<li className="flex justify-between gap-3 text-ink-3">
								<span>Variables</span>
								<span>Keep their current values</span>
							</li>
						</ul>
						<div className="mt-3 flex gap-2">
							<Button size="sm" disabled={busy} onClick={() => onConfirm(e)}>
								{busy ? <Spinner data-icon="inline-start" /> : null}
								Roll back
							</Button>
							<Button size="sm" variant="ghost" onClick={onCancelConfirm}>
								Cancel
							</Button>
						</div>
					</div>
				)}
			</div>
			<div className="flex flex-wrap items-center gap-1.5 pl-7 sm:ml-auto sm:pl-0">
				{e.parts.some((p) => p.state === 'failed') && assistant && (
					<button
						type="button"
						className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'text-brand')}
						onClick={() =>
							assistant.shortcut(
								{ label: 'Explain', context: { kind: 'explain', deploymentId: e.deploymentIds[0] } },
								'Why did this deploy fail?',
							)
						}
					>
						<SparklesIcon className="size-3.5" aria-hidden="true" />
						Explain
					</button>
				)}
				{canRollBack(e) && !confirming && (
					<Button size="sm" variant="ghost" disabled={busy} onClick={() => onRollback(e)}>
						Roll back to this
					</Button>
				)}
				{e.live || e.versionLive ? <span className="text-note text-ink-3">This version is live</span> : null}
				<Go href={`/${w.id}/deployments/${e.deploymentIds[0]}`} className="text-note text-brand">
					The whole deploy
				</Go>
			</div>
		</li>
	)
}

/** The app's deployments in the environment shown. */
export function AppDeployments({
	p,
	env,
	canDeploy,
	onDeploy,
}: {
	p: Project
	env?: Environment
	canDeploy: boolean
	onDeploy: () => void
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const refresh = useRefreshService()
	const [part, setPart] = useState(EVERY_PART)
	const [state, setState] = useState('all')
	const [confirmId, setConfirmId] = useState<string | null>(null)
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const q = useQuery(appDeploysQuery(w.id, env?.id ?? '', state, part))
	const trig = useQuery({ ...appTriggersQuery(w.id, env?.id ?? ''), enabled: !!env })
	// Deploys of every part, so a row can name them whatever the filter is.
	const all = useQuery({ ...appDeploysQuery(w.id, env?.id ?? '', 'all', EVERY_PART), enabled: !!env })
	const list = q.data ?? []
	const everything = all.data ?? list
	const live = everything.find((e) => e.live)
	const going = everything.some(isGoing)
	const names = new Map((env?.services ?? []).map((s) => [s.id, s.name]))
	const partsList: PickPart[] = (env?.services ?? []).map((s) => ({
		id: s.id,
		name: s.name,
		runsCode: s.kind === 'app',
	}))
	const branch = env?.gitBranch
	const builds = everything.some((e) => e.source === 'git')
	const running = list.filter(isGoing)
	const pinned = live && list.some((e) => e.id === live.id) ? live : undefined
	const rest = list.filter((e) => e !== pinned && !isGoing(e))
	const appName = p.name

	const roll = async (e: Entry) => {
		setBusy(true)
		setError('')
		try {
			await api(`${wsPath(w.id)}/deploys/${e.id}/rollback`, { method: 'POST', body: {} })
			toast('Rolling back. A new entry is added to the list.')
			setConfirmId(null)
			await Promise.all([
				qc.invalidateQueries({ queryKey: ['app-deploys'] }),
				qc.invalidateQueries({ queryKey: ['app-triggers'] }),
				env ? refresh(w.id, undefined, env.id) : Promise.resolve(),
			])
		} catch (err) {
			setError(err instanceof Error ? err.message : 'Nothing was rolled back. Try again.')
		} finally {
			setBusy(false)
		}
	}

	return (
		<div className="grid gap-6">
			<div className="flex flex-wrap items-start justify-between gap-3">
				<p className="max-w-155 text-ink-2">
					{builds && branch ? (
						<>
							Every push to <code className="rounded bg-sunken px-1 font-mono text-note">{branch}</code>{' '}
							deploys by itself, once GitHub's checks pass.
						</>
					) : (
						`New versions arrive ${arrivals(everything)}.`
					)}{' '}
					Times in {Intl.DateTimeFormat().resolvedOptions().timeZone}.
				</p>
				{canDeploy && (
					<Button
						disabled={going}
						onClick={onDeploy}
						title={going ? 'A deploy is running; another waits until it ends' : undefined}
					>
						<RocketIcon data-icon="inline-start" />
						{going ? 'Deploying' : builds && branch ? `Deploy ${branch}` : 'Deploy'}
					</Button>
				)}
			</div>

			<div className="flex flex-wrap items-center justify-between gap-3">
				<PartPick parts={partsList} value={part} onChange={setPart} />
				<select
					aria-label="State"
					value={state}
					onChange={(e) => setState(e.target.value)}
					className="h-8 rounded-lg border border-line bg-surface px-2 text-ui text-ink"
				>
					<option value="all">Every state</option>
					<option value="failed">Failed or partly</option>
					<option value="done">Replaced</option>
				</select>
			</div>

			<FormError>{error}</FormError>
			{q.isError && <p className="text-ink-2">The deployments could not be read. {q.error.message}</p>}

			{running.length > 0 && (
				<ul className="rounded-xl px-4 ring-1 ring-line">
					{running.map((e) => (
						<Row
							key={e.id}
							e={e}
							appName={appName}
							parts={names}
							live={live}
							onRollback={(x) => setConfirmId(x.id)}
							confirming={false}
							onConfirm={roll}
							onCancelConfirm={() => setConfirmId(null)}
							busy={busy}
						/>
					))}
				</ul>
			)}

			{pinned && (
				<div>
					<p className="text-note font-medium text-ink-3">Live now</p>
					<ul className="mt-1 rounded-xl px-4 ring-1 ring-line">
						<Row
							e={pinned}
							appName={appName}
							parts={names}
							live={live}
							onRollback={(e) => setConfirmId(e.id)}
							confirming={confirmId === pinned.id}
							onConfirm={roll}
							onCancelConfirm={() => setConfirmId(null)}
							busy={busy}
						/>
					</ul>
				</div>
			)}

			<ul>
				{q.isSuccess && list.length === 0 && <li className="py-3 text-ink-2">No deploys yet.</li>}
				{rest.map((e) => (
					<Row
						key={e.id}
						e={e}
						appName={appName}
						parts={names}
						live={live}
						onRollback={(x) => setConfirmId(x.id)}
						confirming={confirmId === e.id}
						onConfirm={roll}
						onCancelConfirm={() => setConfirmId(null)}
						busy={busy}
					/>
				))}
			</ul>

			<Section
				title="What asked for a deploy"
				hint="Every request to deploy, from you, CI or the registry, and what happened. Checks that found nothing new are not listed."
			>
				<div className="overflow-x-auto">
					<table className="w-full text-ui">
						<thead>
							<tr className="text-left text-note text-ink-3">
								<th className="py-1.5 pr-3 font-medium">At</th>
								<th className="hidden py-1.5 pr-3 font-medium sm:table-cell">Parts</th>
								<th className="py-1.5 pr-3 font-medium">From</th>
								<th className="py-1.5 font-medium">What happened</th>
							</tr>
						</thead>
						<tbody>
							{(trig.data?.triggers ?? []).map((t) => (
								<tr key={t.id} className="border-t border-line align-top">
									<td className="py-2 pr-3 tabular-nums">{when(t.at)}</td>
									<td className="hidden py-2 pr-3 sm:table-cell">
										{t.parts.map((x) => names.get(x.id) ?? x.name).join(', ') || 'Every part'}
									</td>
									<td className="py-2 pr-3">{t.startedBy || FROM[t.source] || t.source}</td>
									<td className="py-2">
										<span className="font-medium">{OUTCOME[t.outcome] ?? t.outcome}</span>
										{t.reason && <span className="block text-ink-3">{t.reason}</span>}
									</td>
								</tr>
							))}
						</tbody>
					</table>
				</div>
				{(trig.data?.registry ?? []).length > 0 && (
					<p className="text-note text-ink-3">
						Registry: last checked{' '}
						{(trig.data?.registry ?? []).map((r) => (r.checkedAt ? when(r.checkedAt) : 'not yet')).join(', ')}
						. Checks that found nothing new are not listed.
					</p>
				)}
			</Section>
		</div>
	)
}
