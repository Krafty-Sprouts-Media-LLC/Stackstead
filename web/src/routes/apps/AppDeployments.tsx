// An app's Deployments (redesign/v10 interiors.js tabDeploys7, .livebuild82 and .history82; #2046
// step 4b, on what #1794 says in words). The strip on top is what is live: its version, branch and
// server, then what each part runs and when a push deploys by itself. A deploy that is going is a
// strip with its step in words, Watch it and Cancel. Release history lists every deploy, with
// counts to narrow it; each row opens its own page. Deploy itself is in the page's heading.

import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import type { Environment, Project } from '@/api/apps'
import { serviceQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Jump, Panel, StateBadge, SymbolTile } from '@/components/panel'
import { Seg } from '@/components/seg'
import { Button, buttonVariants } from '@/components/ui/button'
import { localUtcClocks, whenIn, zoneName } from '@/lib/format'
import { shortTag, updateWords } from '@/lib/version'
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
	goingSteps,
	kindOf,
	liveMeta,
	runsRows,
	startedWords,
	titleOf,
	whenAt,
} from '@/routes/apps/deploy-words'
import { PromoteDialog } from '@/routes/apps/part/DeployDialog'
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

/** A deploy's state as its badge's colour. */
const BADGE = { ok: 'ok', bad: 'err', warn: 'warn', run: 'run', off: 'off' } as const

/** What Release history can be narrowed to: how a deploy stands, or what it changed. */
const FILTERS = {
	all: ['All', () => true],
	going: ['Deploying', isGoing],
	live: ['Live', (e) => e.live],
	failed: ['Failed', (e) => e.state === 'failed' || e.state === 'partial'],
	code: ['Code', (e) => kindOf(e) === 'code'],
	settings: ['Settings', (e) => kindOf(e) === 'settings'],
} satisfies Record<string, [string, (e: Entry) => boolean]>
type Filter = keyof typeof FILTERS

/** One fact of the strip on top: a symbol, its name, and what it is. */
function Fact({ glyph, name, children }: { glyph: GlyphName; name: string; children: ReactNode }) {
	return (
		<div className="flex min-w-0 items-center gap-3">
			<Glyph name={glyph} className="shrink-0 text-brand" />
			<div className="min-w-0">
				<dt className="mb-1 text-fine text-ink-3">{name}</dt>
				<dd data-match="live-fact" className="m-0 text-sline font-name wrap-anywhere">
					{children}
				</dd>
			</div>
		</div>
	)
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
			data-match="d7-going"
			className="grid gap-3 rounded-card border border-brand/25 bg-brand-soft px-5.5 py-4.5"
		>
			<div className="flex flex-wrap items-center justify-between gap-3">
				<div>
					<p data-match="d7-gt" className="text-h2 font-semibold">
						Deploying now: {said}
					</p>
					<p data-match="d7-gm" className="mt-1 text-ui text-ink-2">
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
				data-match="d7-prog"
				className="h-2 overflow-hidden rounded-pill bg-surface"
			>
				<i className="block h-full rounded-pill bg-brand" style={{ width: `${pct}%` }} />
			</div>
			<p data-match="d7-gn" className="text-more text-ink-2">
				Visitors keep using the live version until the new copies pass their checks.
			</p>
		</section>
	)
}

/** One deploy: its state's symbol, its title, what started it and its parts, its commit, how it ended, and when. */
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
	const tone = BADGE[word.tone]
	const t = took(e.startedAt, e.finishedAt)
	return (
		<li
			data-match="history-row"
			className="relative grid grid-cols-history items-center gap-3 border-t border-line px-5.5 py-3.75 text-more transition-bg last:rounded-b-card hover:bg-fill @max-dash-m/page:px-4 @max-history:grid-cols-history-s @max-history:gap-x-2.5 @max-history:gap-y-1.5"
		>
			<SymbolTile
				name={e.state === 'failed' || e.state === 'partial' ? 'badc' : isGoing(e) ? 'spin' : 'rocket'}
				tone={tone === 'off' || tone === 'run' ? 'brand' : tone}
				small
			/>
			<div className="min-w-0">
				{/* The title opens the deploy, and its whole row does too. */}
				<Go
					href={`/${w.id}/deployments/${failedDeploymentId(e)}`}
					data-match="history-title"
					className="text-sline font-name wrap-anywhere text-ink after:absolute after:inset-0"
				>
					{title}
				</Go>
				<p data-match="history-sub" className="mt-0.75 text-fine wrap-anywhere text-ink-3">
					{why}
					{e.parts.length > 0 && ` · ${e.parts.map(names).join(', ')}`}
					{e.builtOn === 'github' && (
						<>
							{' · '}
							<span className="relative z-1">
								<BuiltOnGitHub builtOn={e.builtOn} ciRun={e.ciRun} />
							</span>
						</>
					)}
				</p>
			</div>
			{e.commit ? (
				<code
					data-match="history-code"
					className="justify-self-start rounded-6 bg-fill px-1.75 py-1 font-mono text-more leading-5 text-ink-2 @max-history:col-start-2"
				>
					{e.commit.slice(0, 7)}
				</code>
			) : (
				<span className="@max-history:hidden" />
			)}
			<StateBadge
				tone={tone}
				className="justify-self-start @max-history:col-start-3 @max-history:row-start-1 @max-history:justify-self-end"
			>
				{word.text}
			</StateBadge>
			<span
				data-match="history-at"
				className="text-right text-ink-2 tabular-nums @max-history:col-start-3 @max-history:text-fine"
			>
				{whenIn(e.createdAt)}
				{t && <small className="mt-0.75 block text-fine text-ink-3">{t}</small>}
			</span>
			<Glyph name="right" size="sm" className="text-ink-3 @max-history:hidden" />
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
		<Panel
			title="Deploy requests"
			action={
				<Button variant="ghost" size="sm" aria-expanded={open} onClick={() => setOpen(!open)}>
					{open ? 'Hide deploy requests' : 'Show deploy requests'}
				</Button>
			}
		>
			{open && (
				<>
					<ul className="border-t border-line">
						{triggers.length === 0 && (
							<li className="py-9 text-center text-ink-3">Nothing has asked for a deploy yet.</li>
						)}
						{triggers.map((t) => {
							const dep = t.deployId ? deploymentOf(t.deployId) : undefined
							return (
								<li
									key={t.id}
									className="flex flex-wrap items-center gap-x-4 gap-y-1.5 border-t border-line px-5.5 py-3.5 first:border-t-0 @max-dash-m/page:px-4"
								>
									<span
										title={t.startedBy || undefined}
										className="w-44 shrink-0 truncate text-more font-medium text-ink"
									>
										{t.startedBy || FROM[t.source] || t.source}
									</span>
									<span className="w-20 shrink-0 text-more text-ink-2">
										{OUTCOME[t.outcome] ?? t.outcome}
									</span>
									<span className="min-w-0 flex-deploy-words text-more text-ink-2 wrap-anywhere">
										{localUtcClocks(t.reason.replace(/@sha256:[0-9a-f]{64}/g, ''), t.at)}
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
					<p className="border-t border-line px-5.5 py-3.5 text-fine text-ink-3 @max-dash-m/page:px-4">
						Every request to deploy, from you, CI or the registry, and what happened. Checks that found
						nothing new are not listed. The last 500 are kept.
					</p>
				</>
			)}
		</Panel>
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
			data-match="d7-roll"
			className="grid gap-3 rounded-card border border-line bg-surface px-5.5 py-4.5 shadow-panel outline-none"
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
	settingsHref,
}: {
	p: Project
	env?: Environment
	canDeploy: boolean
	/** The app's settings on how it deploys. */
	settingsHref: string
}) {
	const w = useCurrentWorkspace()
	const me = useMe()
	const qc = useQueryClient()
	const refresh = useRefreshService()
	const [filter, setFilter] = useState<Filter>('all')
	const [rolling, setRolling] = useState(false)
	const [promoting, setPromoting] = useState(false)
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
	const shown = everything.filter(FILTERS[filter][1])
	const firstApp = (env?.services ?? []).find((x) => x.kind === 'app') ?? env?.services[0]
	const titles = new Map(everything.map((e) => [e.id, titleOf(e, nameOf, env?.services.length)]))
	const back = earlier.filter(canRollBack)
	const rollTarget = back.find((e) => e.id === pick)
	// A part is promoted to the app's other copies; a pull request's preview gives and takes nothing (#1306).
	const others = p.environments
		.filter((e) => e.id !== env?.id && !e.pullRequest)
		.sort((a, b) => Number(!!b.production) - Number(!!a.production))
	const promotable = live && !env?.pullRequest ? (env?.services ?? []).filter((x) => x.kind === 'app') : []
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
		if (!rollTo || asked.current === rollTo || !all.data) return
		const e = all.data.find((x) => x.id === rollTo)
		if (!e && all.isFetching) return // a list kept from before: the new one may have it
		asked.current = rollTo
		if (!e) {
			// Newer deploys have pushed it out of the list, or it was another copy's (#1469).
			toast.message('That deploy is not in this list any more. Choose one below to roll back to.')
			return
		}
		if (canDeploy && canRollBack(e)) {
			setPick(e.id)
			setRolling(true)
		}
	}, [rollTo, all.data, all.isFetching, canDeploy])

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
		<div data-match="deploys" className="grid min-h-0 grid-cols-1 gap-5">
			<Panel label="Live now" match="livebuild">
				<div
					data-match="live-now"
					className="flex flex-wrap items-center justify-between gap-4 px-5.5 py-4.75 @max-dash-m/page:px-4"
				>
					<dl className="m-0 contents">
						<Fact glyph="rocket" name="Live version">
							{all.isPending
								? 'Looking…'
								: all.isError
									? 'Not known'
									: live
										? live.commit.slice(0, 7) || shortTag(live.tag) || 'Live'
										: 'No live version'}
						</Fact>
						{gitIds.size > 0 ? (
							<Fact glyph="branch" name="Branch">
								{branch || 'Not set'}
							</Fact>
						) : (
							firstApp && (
								<Fact glyph="box" name="Image">
									{firstApp.image}
								</Fact>
							)
						)}
						{env?.serverName && (
							<Fact glyph="server" name="Server">
								<Go href={`/${w.id}/servers/${env.serverName}`} className="hover:text-brand">
									{env.serverName}
								</Go>
							</Fact>
						)}
					</dl>
					{canDeploy && (
						<div className="flex flex-wrap items-center gap-4">
							<Button
								variant="outline"
								disabled={back.length === 0}
								onClick={() => setRolling(true)}
								data-tip={
									all.isSuccess && back.length === 0 ? 'There is no earlier deploy to go back to' : undefined
								}
							>
								Roll back…
							</Button>
							{others.length > 0 && promotable.length > 0 && (
								<Button variant="outline" onClick={() => setPromoting(true)}>
									Promote…
								</Button>
							)}
							<Jump href={settingsHref}>Deployment settings</Jump>
						</div>
					)}
				</div>
				<div className="grid gap-4 border-t border-line px-5.5 py-4.5 @max-dash-m/page:px-4">
					{live && (
						<div>
							<h2 className="text-sline font-name wrap-anywhere">{titles.get(live.id)}</h2>
							<p className="mt-0.75 text-more text-ink-2">
								<Mono
									text={liveMeta(live, myId, branch, took(live.startedAt, live.finishedAt))}
									words={[live.commit.slice(0, 7)]}
								/>
							</p>
						</div>
					)}
					<dl className="m-0 grid grid-cols-runs gap-x-6 gap-y-3.5">
						{rows.map((r) => (
							<div key={r.label}>
								<dt className="text-fine text-ink-3">{r.label}</dt>
								<dd className="m-0 mt-1 text-more wrap-anywhere">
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
								<dt className="text-fine text-ink-3">{a.label}</dt>
								<dd className="m-0 mt-1 text-more wrap-anywhere">{a.text}</dd>
							</div>
						))}
					</dl>
					{!canDeploy && (
						<p className="text-fine text-ink-3">
							Deploying and rolling back are for developers and above. Ask an admin if you need to.
						</p>
					)}
				</div>
			</Panel>

			<FormError>{error}</FormError>
			{all.isError && <p className="text-ink-2">The deployments could not be read. {all.error.message}</p>}

			{promoting && env && (
				<PromoteDialog open onOpenChange={setPromoting} parts={promotable} from={env.name} targets={others} />
			)}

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

			<div>
				<Panel
					title="Release history"
					match="history"
					action={
						<Seg
							label="Which deploys"
							value={filter}
							onChange={setFilter}
							options={(Object.keys(FILTERS) as Filter[]).map((k) => [
								k,
								// No count until the deploys are read: a 0 would say there are none.
								all.data ? `${FILTERS[k][0]} · ${everything.filter(FILTERS[k][1]).length}` : FILTERS[k][0],
							])}
						/>
					}
				>
					<ul aria-label="Deploys" className="m-0 list-none p-0">
						{all.isPending && (
							<li className="border-t border-line px-5.5 py-7 text-center text-more text-ink-3">
								Reading the deploys…
							</li>
						)}
						{shown.length === 0 && all.isSuccess && (
							<li className="border-t border-line px-5.5 py-7 text-center text-more text-ink-3">
								{everything.length === 0
									? 'Nothing has been deployed yet.'
									: 'No deployments match this filter.'}
							</li>
						)}
						{shown.map((e) => (
							<Row
								key={e.id}
								e={e}
								title={titles.get(e.id) ?? ''}
								// Its commit has a column of its own here.
								why={startedWords({ ...e, commit: '' }, startedCtx)}
								names={nameOf}
							/>
						))}
					</ul>
				</Panel>
				<p className="mt-2.5 text-fine text-ink-3">
					Replaced means a newer deploy took its place; you can roll back to it. Times are in your time (
					{zoneName()}). Checks of GitHub that found nothing new are not listed.
				</p>
			</div>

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
