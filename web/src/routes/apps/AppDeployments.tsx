// An app's Deployments tab, plainer (redesign/v7/views/deploys7.js; #1794, the
// design the owner approved on 2026-12-11). Live now says in words what each
// part runs and when a push deploys by itself, with Roll back and Deploy now
// beside it; a deploy that is going is a strip (progress, the step in words,
// Watch it, Cancel); earlier deploys are grouped by day with All / Code /
// Settings, each row a title, what started it, its parts, the time and how it
// ended, and opens its own page. One footnote explains Replaced.

import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { Fragment, useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import type { Environment, Project } from '@/api/apps'
import { serviceQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Seg } from '@/components/seg'
import { Button, buttonVariants } from '@/components/ui/button'
import { clock, localUtcClocks, whenIn, zoneName } from '@/lib/format'
import { cn } from '@/lib/utils'
import { updateWords } from '@/lib/version'
import { BuiltOnGitHub } from '@/routes/apps/build-where'
import {
	type AppTrigger,
	appDeploysQuery,
	appTriggersQuery,
	canRollBack,
	type Entry,
	entryWord,
	failedDeploymentId,
	isGoing,
	type PartResult,
} from '@/routes/apps/deploy-entries'
import {
	arrivalRows,
	dayName,
	goingSteps,
	kindOf,
	liveMeta,
	runsRows,
	startedWords,
	titleOf,
	whenAt,
} from '@/routes/apps/deploy-words'
import { useRefreshService, wsPath } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

/** Seconds between two times, in words: "38 s" or "6 min 30 s". */
function took(a: string | null, b: string | null): string {
	if (!a || !b) return ''
	const s = Math.max(0, Math.round((Date.parse(b) - Date.parse(a)) / 1000))
	return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, '0')} s`
}

/** How long ago a running deploy started, as the design says it: "19 s ago", "3 min ago". */
function ago(iso: string): string {
	const s = Math.max(0, Math.round((Date.now() - Date.parse(iso)) / 1000))
	return s < 60 ? `${s} s ago` : `${Math.floor(s / 60)} min ago`
}

/** A sentence with its names (a commit) in mono, as the drawing sets them. */
function Mono({ text, words }: { text: string; words: string[] }) {
	const found = words.filter(Boolean).map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
	if (found.length === 0) return <>{text}</>
	return (
		<>
			{text.split(new RegExp(`(${found.join('|')})`)).map((x, i) =>
				i % 2 === 1 ? (
					// biome-ignore lint/suspicious/noArrayIndexKey: the pieces of one sentence never move.
					<span key={i} className="font-mono text-mono">
						{x}
					</span>
				) : (
					x
				),
			)}
		</>
	)
}

/** A deploy's state as a word in a pill, in the tag colours. */
const PILL: Record<string, string> = {
	ok: 'bg-ok-soft text-ok-ink',
	bad: 'bg-err-soft text-err-ink',
	warn: 'bg-warn-soft text-warn-ink',
	run: 'bg-brand-soft text-brand',
	off: 'bg-fill text-ink-2',
}

/** The strip of a deploy that is going: the step in words, Watch it and Cancel. */
function Going({
	e,
	me,
	names,
	canAct,
	busy,
	onStop,
	href,
	envParts,
}: {
	e: Entry
	me: string | undefined
	names: (p: PartResult) => string
	canAct: boolean
	busy: boolean
	onStop: () => void
	href: string
	envParts: number | undefined
}) {
	const { list, at } = goingSteps(e, names)
	const pct = Math.round((at / list.length) * 100)
	const who = e.startedByUserId && e.startedByUserId === me ? 'you' : e.startedBy || 'Stackstead'
	const title = titleOf(e, names, envParts)
	// "updating Redis 8 → 9" for an image update (#1638); only a title Stackstead wrote is lowered, never a commit message.
	const update = updateWords(e)
	const wrote = !(e.commit && e.commitMessage && title === e.commitMessage)
	const said = update
		? update.replace(/^Update /, 'updating ')
		: wrote
			? title.charAt(0).toLowerCase() + title.slice(1)
			: title
	return (
		<section
			aria-label="Deploying now"
			data-v7="d7-going"
			className="grid gap-3 rounded-card bg-brand-soft px-6 py-4.5"
		>
			<div className="flex flex-wrap items-center justify-between gap-3">
				<div>
					<p data-v7="d7-gt" className="text-h2 font-semibold">
						Deploying now: {said}
					</p>
					<p data-v7="d7-gm" className="mt-1 text-ui text-ink-2">
						Started {ago(e.startedAt ?? e.createdAt)} by {who} · step {at} of {list.length}: {list[at - 1]}
					</p>
				</div>
				<div className="flex gap-2.5">
					<Go href={href} className={buttonVariants({ variant: 'outline' })}>
						Watch it
					</Go>
					{canAct && (
						<Button variant="outline" disabled={busy} onClick={onStop}>
							Cancel
						</Button>
					)}
				</div>
			</div>
			<div
				role="progressbar"
				aria-valuemin={0}
				aria-valuemax={100}
				aria-valuenow={pct}
				aria-label="How far the deploy is"
				data-v7="d7-prog"
				className="h-2 overflow-hidden rounded-pill bg-surface"
			>
				<i className="block h-full rounded-pill bg-brand" style={{ width: `${pct}%` }} />
			</div>
			<p data-v7="d7-gn" className="text-more text-ink-2">
				Visitors keep using the live version until the new copies pass their checks.
			</p>
		</section>
	)
}

/** One earlier deploy: its title, what started it, its parts, when and how long, and how it ended. */
function Row({
	e,
	title,
	why,
	names,
}: {
	e: Entry
	title: string
	why: string
	names: (p: PartResult) => string
}) {
	const w = useCurrentWorkspace()
	const word = entryWord(e)
	const t = took(e.startedAt, e.finishedAt)
	return (
		<li
			data-v7="d7-row"
			className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-line px-5 py-4 first:border-t-0"
		>
			<div data-v7="d7-rt" className="grid min-w-0 flex-deploy-words gap-1">
				<Go
					href={`/${w.id}/deployments/${failedDeploymentId(e)}`}
					data-v7="d7-title"
					className="text-h2 font-medium wrap-anywhere text-ink hover:underline hover:underline-offset-3"
				>
					{title}
				</Go>
				<p data-v7="d7-sub" className="text-more text-ink-2">
					{why}
					{e.builtOn === 'github' && (
						<>
							{' · '}
							<BuiltOnGitHub builtOn={e.builtOn} ciRun={e.ciRun} />
						</>
					)}
				</p>
			</div>
			<div data-v7="d7-chips" className="flex flex-deploy-chips flex-wrap gap-1.5">
				{e.parts.map((p) => (
					<span
						key={p.serviceId}
						data-v7="d7-chip"
						className="inline-flex h-5.5 items-center rounded-pill bg-fill px-2.25 text-note text-ink-2"
					>
						{names(p)}
					</span>
				))}
			</div>
			<span data-v7="d7-at" className="w-30 shrink-0 text-more text-ink-2 tabular-nums">
				{clock(e.createdAt)}
				{t && ` · ${t}`}
			</span>
			<span
				data-v7={e.live ? 'd7-state-live' : 'd7-state'}
				className={cn(
					'inline-flex h-5 items-center gap-1 rounded-pill px-1.75 text-tag font-medium whitespace-nowrap',
					PILL[e.live ? 'ok' : word.tone],
				)}
			>
				{word.text}
			</span>
		</li>
	)
}

/** Who or what asked for a deploy, as the trigger log names it. */
const FROM: Record<string, string> = {
	dashboard: 'Dashboard',
	ci: 'CI',
	registry: 'Registry',
	watch: 'Registry',
	rollback: 'Rollback',
	promote: 'Promote',
}

const OUTCOME: Record<string, string> = {
	deployed: 'Deployed',
	failed: 'Failed',
	ignored: 'Ignored',
	queued: 'Queued',
}

/**
 * The trigger log: every request to deploy, with what happened and why,
 * including the ones that changed nothing. Quiet and closed until asked for.
 */
function Requests({
	triggers,
	names,
	deploymentOf,
}: {
	triggers: AppTrigger[]
	names: Map<string, string>
	deploymentOf: (deployId: string) => string | undefined
}) {
	const w = useCurrentWorkspace()
	const [open, setOpen] = useState(false)
	return (
		<section aria-label="Deploy requests" data-v7="d7-req">
			<div data-v7="d7-req-h" className="mb-3 flex flex-wrap items-center justify-between gap-3">
				<h2 className="text-h2 font-semibold tracking-h2">Deploy requests</h2>
				<Button
					variant="ghost"
					size="sm"
					aria-expanded={open}
					data-v7="d7-req-btn"
					onClick={() => setOpen(!open)}
				>
					{open ? 'Hide deploy requests' : 'Show deploy requests'}
				</Button>
			</div>
			{open && (
				<>
					<ul data-v7="d7-req-list" className="overflow-hidden rounded-card bg-surface shadow-line">
						{triggers.length === 0 && (
							<li className="py-9 text-center text-ink-3">Nothing has asked for a deploy yet.</li>
						)}
						{triggers.map((t) => {
							const dep = t.deployId ? deploymentOf(t.deployId) : undefined
							return (
								<li
									key={t.id}
									data-v7="d7-req-row"
									className="flex flex-wrap items-center gap-x-4 gap-y-1.5 border-t border-line px-5 py-3.5 first:border-t-0"
								>
									<span className="w-24 shrink-0 text-more font-medium text-ink">
										{t.startedBy || FROM[t.source] || t.source}
									</span>
									<span className="w-20 shrink-0 text-more text-ink-2">
										{OUTCOME[t.outcome] ?? t.outcome}
									</span>
									<span className="min-w-0 flex-deploy-words text-more text-ink-2 wrap-anywhere">
										{localUtcClocks(t.reason, t.at)}
										{t.parts.length > 0 && (
											<span className="text-ink-3">
												{' '}
												· {t.parts.map((x) => names.get(x.id) ?? x.name).join(', ')}
											</span>
										)}
									</span>
									<span className="w-32 shrink-0 text-more text-ink-3 tabular-nums">{whenAt(t.at)}</span>
									{dep && (
										<Go
											href={`/${w.id}/deployments/${dep}`}
											className="text-more text-ink hover:underline hover:underline-offset-3"
										>
											See the deployment
										</Go>
									)}
								</li>
							)
						})}
					</ul>
					<p className="mt-2.5 text-note text-ink-3">
						Every request to deploy, from you, CI or the registry, and what happened. Checks that found
						nothing new are not listed. The last 500 are kept.
					</p>
				</>
			)}
		</section>
	)
}

/** The roll back question: which earlier deploy, then what changes, and the answer. */
function RollBack({
	list,
	appName,
	dbNames,
	titles,
	chosen,
	onChoose,
	busy,
	onGo,
	onClose,
}: {
	list: Entry[]
	appName: string
	dbNames: string[]
	titles: Map<string, string>
	chosen: Entry | undefined
	onChoose: (e: Entry) => void
	busy: boolean
	onGo: (e: Entry) => void
	onClose: () => void
}) {
	// The question is new on the page: move focus into it, so a keyboard or a reader lands there.
	const box = useRef<HTMLElement>(null)
	useEffect(() => {
		box.current?.focus()
	}, [])
	return (
		<section
			ref={box}
			tabIndex={-1}
			aria-label="Roll back"
			data-v7="d7-roll"
			className="grid gap-3 rounded-card bg-surface px-6 py-4.5 shadow-line outline-none"
		>
			<p className="text-h2 font-semibold">Roll {appName} back to which deploy?</p>
			<div className="grid gap-1.5">
				{list.map((e) => (
					<button
						key={e.id}
						type="button"
						aria-pressed={chosen?.id === e.id}
						onClick={() => onChoose(e)}
						className="flex items-center justify-between gap-3 rounded-10 px-3 py-2 text-left text-ui transition-tint hover:bg-fill aria-pressed:bg-brand-soft"
					>
						<span className="min-w-0 wrap-anywhere">{titles.get(e.id)}</span>
						<span className="shrink-0 text-ink-3">{whenIn(e.createdAt)}</span>
					</button>
				))}
				{list.length === 0 && <p className="text-ink-3">There is no earlier deploy to go back to.</p>}
			</div>
			{chosen && (
				<div className="rounded-12 bg-fill px-4 py-3.5 text-ui">
					<p>
						<b className="font-semibold">
							Roll {appName} back to the {whenIn(chosen.createdAt)} deploy?
						</b>
					</p>
					<ul className="mt-2 grid gap-1">
						<li className="text-ink-2">The parts that run code go back to that version.</li>
						{dbNames.length > 0 && (
							<li className="text-ink-3">{dbNames.join(', ')}: Not touched: data is never rolled back</li>
						)}
						<li className="text-ink-3">Variables: Keep their current values</li>
					</ul>
					<div className="mt-3 flex gap-2">
						<Button size="sm" disabled={busy} onClick={() => onGo(chosen)}>
							Roll back
						</Button>
						<Button size="sm" variant="ghost" onClick={onClose}>
							Cancel
						</Button>
					</div>
				</div>
			)}
			{!chosen && (
				<div>
					<Button size="sm" variant="ghost" onClick={onClose}>
						Cancel
					</Button>
				</div>
			)}
		</section>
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
	const me = useMe()
	const qc = useQueryClient()
	const refresh = useRefreshService()
	const [filter, setFilter] = useState<'all' | 'code' | 'settings'>('all')
	const [rolling, setRolling] = useState(false)
	const [pick, setPick] = useState<string | null>(null)
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const all = useQuery({ ...appDeploysQuery(w.id, env?.id ?? '', 'all', 'all'), enabled: !!env })
	const trig = useQuery({ ...appTriggersQuery(w.id, env?.id ?? ''), enabled: !!env })
	const everything = all.data ?? []
	const myId = me.data?.user.id
	const names = new Map((env?.services ?? []).map((s) => [s.id, s.name]))
	const nameOf = (x: PartResult) => names.get(x.serviceId) ?? x.name
	const dbNames = (env?.services ?? []).filter((s) => s.kind !== 'app').map((s) => s.name)
	// Each app part's real source (not what past deploys came by).
	const sources = useQueries({
		queries: (env?.services ?? [])
			.filter((s) => s.kind === 'app')
			.map((s) => ({ ...serviceQuery(w.id, s.id), enabled: !!env })),
	})
	const fromGit = sources.flatMap((r) => (r.data?.source?.active === 'git' ? [r.data] : []))
	const gitIds = new Set(fromGit.map((x) => x.id))
	const waitedForChecks = fromGit.length > 0 && fromGit.every((x) => x.source?.git.waitForChecks !== false)
	const branch = env?.gitBranch
	const live = everything.find((e) => e.live)
	const going = everything.filter(isGoing)
	const earlier = everything.filter((e) => !isGoing(e))
	const shown = earlier.filter((e) => filter === 'all' || kindOf(e) === filter)
	const titles = new Map(everything.map((e) => [e.id, titleOf(e, nameOf, env?.services.length)]))
	const back = earlier.filter(canRollBack)
	const rollTarget = back.find((e) => e.id === pick)
	const rows = runsRows(
		[...(env?.services ?? [])]
			.sort((a, b) => Number(b.kind === 'app') - Number(a.kind === 'app'))
			.map((s) => ({
				id: s.id,
				name: s.name,
				kind: s.kind,
				image: s.image,
				tag: s.tag,
				git: gitIds.has(s.id),
			})),
		everything,
	)
	const arrivals = arrivalRows(
		{
			git: {
				names: fromGit.filter((x) => !x.sourceAccessLost).map((x) => x.name),
				waitsForChecks: waitedForChecks,
			},
			lost: fromGit.filter((x) => x.sourceAccessLost).map((x) => x.name),
			registry: (trig.data?.registry ?? []).map((r) => ({
				image: r.image,
				tag: r.pattern,
				everySeconds: r.everySeconds,
			})),
			ci: everything.some((e) => e.trigger === 'ci'),
		},
		branch,
	)

	// ?roll=<deploy> (the assistant's roll back card): its Roll back question opens, once. The person still answers it.
	const rollTo = useRouterState({ select: (s) => (s.location.search as { roll?: string }).roll })
	const asked = useRef('')
	useEffect(() => {
		if (!rollTo || asked.current === rollTo) return
		const e = everything.find((x) => x.id === rollTo)
		if (!e) return
		asked.current = rollTo
		if (canDeploy && canRollBack(e)) {
			setPick(e.id)
			setRolling(true)
		}
	}, [rollTo, everything, canDeploy])

	const act = async (path: string, body: string, fail: string, e: Entry) => {
		setBusy(true)
		setError('')
		try {
			await api(`${wsPath(w.id)}/deploys/${e.id}/${path}`, { method: 'POST', body: {} })
			toast(body)
			setRolling(false)
			await Promise.all([
				qc.invalidateQueries({ queryKey: ['app-deploys'] }),
				qc.invalidateQueries({ queryKey: ['app-triggers'] }),
				env ? refresh(w.id, undefined, env.id) : Promise.resolve(),
			])
		} catch (err) {
			setError(err instanceof Error ? err.message : fail)
		} finally {
			setBusy(false)
		}
	}

	const startedCtx = { me: myId, branch, waitedForChecks }
	return (
		<div data-v7="d7" className="mt-6.5 grid min-h-0 gap-7">
			<section
				aria-label="Live now"
				data-v7="d7-live"
				className="overflow-hidden rounded-card bg-surface shadow-line"
			>
				<div data-v7="d7-lh" className="flex flex-wrap justify-between gap-4 bg-side px-6 py-5">
					<div className="min-w-0">
						<p data-v7="d7-lk" className="text-note font-medium text-ok-ink">
							● Live now
						</p>
						{live ? (
							<>
								<h2
									data-v7="d7-lt"
									className="mt-1 text-head leading-snug font-semibold tracking-h2 wrap-anywhere"
								>
									{titles.get(live.id)}
								</h2>
								<p data-v7="d7-lm" className="mt-1 text-ui text-ink-2">
									<Mono
										text={liveMeta(live, myId, branch, took(live.startedAt, live.finishedAt))}
										words={[live.commit.slice(0, 7)]}
									/>
								</p>
							</>
						) : (
							<h2 data-v7="d7-lt" className="mt-1 text-head font-semibold text-ink-3">
								Nothing yet
							</h2>
						)}
					</div>
					{canDeploy ? (
						<div data-v7="d7-la" className="flex items-center gap-2.5">
							<Button
								variant="outline"
								disabled={back.length === 0}
								onClick={() => setRolling(true)}
								data-tip={back.length === 0 ? 'There is no earlier deploy to go back to' : undefined}
							>
								Roll back…
							</Button>
							<Button
								disabled={going.length > 0}
								onClick={onDeploy}
								data-v7="btn-primary"
								data-tip={going.length > 0 ? 'A deploy is running; another waits until it ends' : undefined}
							>
								<Glyph name="rocket" />
								Deploy now
							</Button>
						</div>
					) : (
						<p className="max-w-60 text-right text-note text-ink-3">
							Deploying and rolling back are for developers and above. Ask an admin if you need to.
						</p>
					)}
				</div>
				<dl data-v7="d7-runs" className="m-0 grid grid-cols-runs gap-x-6 gap-y-3.5 px-6 py-4.5">
					{rows.map((r) => (
						<div key={r.label}>
							<dt data-v7="d7-runs-dt" className="text-note text-ink-3">
								{r.label}
							</dt>
							<dd data-v7="d7-runs-dd" className="m-0 mt-1 text-sline">
								{r.kind === 'code' ? (
									<>
										your code{r.code && ', '}
										{r.code && <span className="font-mono text-mono">{r.code}</span>}
									</>
								) : (
									<>
										{r.text}
										{r.image && <span className="text-ink-3"> (image {r.image})</span>}
									</>
								)}
							</dd>
						</div>
					))}
					{arrivals.map((a) => (
						<div key={a.label}>
							<dt className="text-note text-ink-3">{a.label}</dt>
							<dd className="m-0 mt-1 text-sline">{a.text}</dd>
						</div>
					))}
				</dl>
			</section>

			<FormError>{error}</FormError>
			{all.isError && <p className="text-ink-2">The deployments could not be read. {all.error.message}</p>}

			{rolling && canDeploy && (
				<RollBack
					list={back}
					appName={p.name}
					dbNames={dbNames}
					titles={titles}
					chosen={rollTarget}
					onChoose={(e) => setPick(e.id)}
					busy={busy}
					onGo={(e) =>
						act(
							'rollback',
							'Rolling back. A new entry is added to the list.',
							'Nothing was rolled back. Try again.',
							e,
						)
					}
					onClose={() => setRolling(false)}
				/>
			)}

			{going.map((e) => (
				<Going
					key={e.id}
					e={e}
					me={myId}
					names={nameOf}
					canAct={canDeploy}
					busy={busy}
					href={`/${w.id}/deployments/${failedDeploymentId(e)}`}
					envParts={env?.services.length}
					onStop={() =>
						act(
							'cancel',
							'Cancelling. What is live now keeps running.',
							'The deploy was not cancelled. Try again.',
							e,
						)
					}
				/>
			))}

			<section aria-label="Earlier deploys">
				<div data-v7="d7-hh" className="mb-3 flex flex-wrap items-center justify-between gap-3">
					<h2 className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">Earlier deploys</h2>
					<Seg
						label="Which deploys"
						value={filter}
						onChange={setFilter}
						options={[
							['all', 'All'],
							['code', 'Code'],
							['settings', 'Settings'],
						]}
					/>
				</div>
				<ul
					aria-label="Deploys"
					data-v7="d7-list"
					className="m-0 list-none overflow-hidden rounded-card bg-surface p-0 shadow-line"
				>
					{shown.length === 0 && all.isSuccess && (
						<li data-v7="d7-empty" className="py-9 text-center text-ink-3">
							No deploys of this kind yet.
						</li>
					)}
					{shown.map((e, i) => (
						<Fragment key={e.id}>
							{(i === 0 || dayName(shown[i - 1].createdAt) !== dayName(e.createdAt)) && (
								<li
									data-v7="d7-day"
									className="block border-t border-line bg-side px-5 py-2.5 text-note font-medium text-ink-2 first:border-t-0"
								>
									<h3 className="font-medium">{dayName(e.createdAt)}</h3>
								</li>
							)}
							<Row e={e} title={titles.get(e.id) ?? ''} why={startedWords(e, startedCtx)} names={nameOf} />
						</Fragment>
					))}
				</ul>
				<p data-v7="d7-foot" className="mt-2.5 text-note text-ink-3">
					Replaced means a newer deploy took its place; you can roll back to it. Times are in your time (
					{zoneName()}). Checks of GitHub that found nothing new are not listed.
				</p>
			</section>

			<Requests
				triggers={trig.data?.triggers ?? []}
				names={names}
				deploymentOf={(id) => {
					const e = everything.find((x) => x.id === id)
					return e ? failedDeploymentId(e) : undefined
				}}
			/>
		</div>
	)
}
