// One app's Overview, v10 (redesign/v10 overview.js tabOverview, orbit.js, orbit-topology.js;
// HANDOFF.md step 4a): its heading (AppTop), then what needs you as warnings, each with its fix;
// the Architecture (Orbit, Map or List) beside the part chosen; that part's whole panel when
// Details is open; the quick links (the Stackstead way, variables, an address, backups); the copies
// and previews, folded; and Performance beside What happened. A part is always chosen: the one in
// the middle of Orbit until another is picked. The copy shown is in the address (?env=<name>),
// production first.

import { useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { alertsQuery, appAlertsQuery } from '@/api/alerts'
import { type AppMap, appMapQuery } from '@/api/app-map'
import {
	copyQuery,
	mainEnv,
	projectNotesQuery,
	projectsQuery,
	serviceQuery,
	workspaceDeploymentsQuery,
} from '@/api/apps'
import { movesQuery } from '@/api/imports'
import { serviceMetricsQuery } from '@/api/observe'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Panel } from '@/components/panel'
import { Button, buttonVariants } from '@/components/ui/button'
import { WARNING_BUTTON, WARNING_LINK, Warning } from '@/components/warning'
import { cn } from '@/lib/utils'
import { versionLabel } from '@/lib/version'
import { AddEnvironmentDialog } from '@/routes/apps/AddEnvironment'
import { AppTop } from '@/routes/apps/AppTop'
import { Architecture } from '@/routes/apps/app-architecture'
import { AppPerformance } from '@/routes/apps/app-performance'
import { frontPart } from '@/routes/apps/app-state'
import { CopiesFold } from '@/routes/apps/copies-fold'
import { liveCommits } from '@/routes/apps/env-switch'
import { ImportHeld } from '@/routes/apps/import-held'
import { NewServiceDialog } from '@/routes/apps/NewServiceDialog'
import { hubOf } from '@/routes/apps/orbit-shape'
import { QuickLinks, WhatHappened } from '@/routes/apps/overview-blocks'
import { PartInspector } from '@/routes/apps/part-inspector'
import { PartPanel } from '@/routes/apps/part-panel'
import { FigureAge } from '@/routes/apps/parts-map'
import {
	alertStrip,
	copyAlerts,
	groupStrips,
	healthLine,
	partsOnServer,
	shownParts,
} from '@/routes/apps/trouble'
import { WrongPortFix } from '@/routes/apps/wrong-port'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/**
 * The moment, on this browser's clock, that the map's newest sample was as old as the map was when
 * it was read (#1795): the sample's age on the server's own clock (its `now` less the sample's
 * time) before the read, then the time since. 0 with no sample. Without the server's `now` (an
 * older control server) the read itself stands in for it.
 */
function sampleReadAt(m: AppMap | undefined, dataUpdatedAt: number): number {
	const newest = (m?.parts ?? []).reduce(
		(t, x) => Math.max(t, x.sampledAt ? Date.parse(x.sampledAt) || 0 : 0),
		0,
	)
	if (!newest || !dataUpdatedAt) return 0
	const serverNow = m?.now ? Date.parse(m.now) || dataUpdatedAt : dataUpdatedAt
	return dataUpdatedAt - Math.max(0, serverNow - newest)
}

const OUTLINE = cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong bg-surface')

/** The newest whole step of a series: its last step is still being counted, so it reads low. */
const newestWhole = (v: (number | null)[] | undefined) =>
	(v ?? [])
		.slice(0, -1)
		.reverse()
		.find((x): x is number => x != null)

/** One app's page; env is the environment's name from the address. */
export function AppPage({ id, env }: { id: string; env?: string }) {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const p = projects.data?.find((x) => x.slug === id || x.id === id)
	const envs = p?.environments ?? []
	const chosen = envs.find((e) => e.name === env)
	const map = useQuery({ ...appMapQuery(w.id, p?.id ?? id, chosen?.id), enabled: !!p })
	const deps = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const alerts = useQuery(alertsQuery(w.id))
	const copyId = (chosen ?? (p && mainEnv(p)))?.id
	// What ended keeps its place on the page (#2530).
	const ended = useQuery({
		...appAlertsQuery(w.id, p?.id ?? '', copyId ?? '', 'resolved'),
		enabled: !!p && !!copyId,
	})
	const notes = useQuery({ ...projectNotesQuery(w.id, p?.id ?? id), enabled: !!p })
	// Moves are the owner's to see; only they are shown the Dokploy strip.
	const moves = useQuery({ ...movesQuery(w.id), enabled: w.role === 'owner' })
	const fromDokploy = (moves.data?.length ?? 0) > 0
	// The part chosen is in the address, so the app's own menu lists and chooses the same one (#2159).
	const search = useRouterState({ select: (s) => s.location.search as { part?: string } })
	const picked = search.part
	const navigate = useNavigate()
	const setPicked = (part: string) =>
		navigate({
			to: '.',
			search: ((s: Record<string, unknown>) => ({ ...s, part })) as never,
			replace: true,
			resetScroll: false,
		})
	const pair = useRef<HTMLDivElement>(null)
	// Chosen from the menu, the part may be below what the window shows.
	useEffect(() => {
		if (picked) pair.current?.scrollIntoView?.({ block: 'nearest' })
	}, [picked])
	const [details, setDetails] = useState(false)
	const [adding, setAdding] = useState(false)
	const [addingEnv, setAddingEnv] = useState(false)
	const [allTrouble, setAllTrouble] = useState(false)
	const [copiesOpen, setCopiesOpen] = useState<boolean | null>(null)
	const ownParts = (map.data?.parts ?? []).filter((x) => x.kind !== 'outside')
	// The last hour of the part visitors reach: the requests a minute beside Visitors.
	const pub = frontPart(ownParts)
	const pubHour = useQuery({ ...serviceMetricsQuery(w.id, pub?.id ?? '', '1h'), enabled: !!pub }).data
	const source = useQuery({
		...serviceQuery(w.id, pub?.id ?? ownParts[0]?.id ?? ''),
		enabled: ownParts.length > 0,
	})

	if (projects.isPending) return <p className="py-6 text-ink-2">Looking at the app…</p>
	if (projects.isError)
		return (
			<div className="py-6 text-ink-2">
				<p>The app could not be read. Nothing about it has changed. {projects.error.message}</p>
				<Button variant="outline" size="sm" className="mt-3" onClick={() => void projects.refetch()}>
					Try again
				</Button>
			</div>
		)
	if (!p)
		return (
			<div className="py-3">
				<h1 className="text-page font-title8 tracking-title8">App not found</h1>
				<p className="mt-1.5 text-ink-2">It was deleted, or you may not see it.</p>
				<Go href={`/${w.id}/apps`} className={cn(OUTLINE, 'mt-4')}>
					All apps
				</Go>
			</div>
		)

	const m = map.data
	const shown = m?.environment ? envs.find((e) => e.id === m.environment?.id) : undefined
	// Trouble comes from alerts and failed deploys: a part's own status only says new or running.
	// A silent server leaves what its parts do unknown, not running (#1712).
	const serverId = m?.environment?.serverId
	const onServer = partsOnServer(m?.parts ?? [], alerts.data ?? [], serverId)
	const parts = shownParts(m?.parts ?? [], alerts.data ?? [], deps.data ?? [], serverId)
	const main =
		frontPart(parts.filter((x) => x.kind !== 'database')) ?? parts.find((x) => x.kind !== 'database')
	const address = frontPart(parts)?.domains[0]
	const q = shown && envs.length > 1 ? `?env=${encodeURIComponent(shown.name)}` : ''
	// The same, before another query: a link from staging opens staging's page.
	const envQ = q ? `${q.slice(1)}&` : ''
	const dev = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const owner = w.role === 'owner'
	// A part is always chosen: the one picked, else the one in the middle of Orbit.
	const selPart =
		parts.find((x) => x.id === picked || x.name === picked) ??
		(parts.length ? (hubOf(parts) as (typeof parts)[number]) : undefined)
	// What needs you in the copy shown: the open alerts of its parts, as on Home.
	// Its server's own alerts are its trouble too (#1712).
	// Red first: an amber one (a disk forecast weeks away) never comes before one that affects visitors (#1798).
	const mine = copyAlerts(
		alerts.data ?? [],
		shown && serverId ? { id: shown.id, serverId, services: parts } : undefined,
	).sort((a, b) => Number(alertStrip(a).tone === 'warn') - Number(alertStrip(b).tone === 'warn'))
	const lately = (ended.data ?? []).filter(
		(a) => a.resolvedAt && Date.now() - Date.parse(a.resolvedAt) < 86_400_000,
	)
	const strips = groupStrips(mine)
	const todos = (notes.data ?? []).filter((n) => n.kind === 'todo')
	const todoLeft = todos.filter((n) => !n.doneAt).length
	const exceptions = (notes.data ?? []).filter((n) => n.kind === 'exception')
	// Only offered where there is somewhere to bring data from: this workspace has made a
	// Dokploy move (any state, read from Imports; #1908). A new app from GitHub has nothing to bring.
	const freshData = fromDokploy && parts.some((x) => x.kind === 'database' && x.status === 'new')
	const base = `/${w.id}/apps/${p.slug ?? p.id}`
	const kept = copyQuery(p, chosen)
	const keep = kept && `?${kept}`
	const lastReq = newestWhole(pubHour?.requests?.sum)
	const rpm = lastReq != null && pubHour ? lastReq / ((pubHour.stepSeconds || 60) / 60) : undefined
	// What runs is the part's own status, as Metrics says it: an open alert or a failed deploy
	// colours its part but does not stop it (healthLine reads the parts before their trouble).
	const own = parts.filter((x) => x.kind !== 'outside').length
	const git = source.data?.source?.active === 'git' ? source.data.source.git : undefined
	const code = git?.fullName
		? {
				label: `${git.fullName.split('/').pop()} / ${shown?.gitBranch || 'no branch'}`,
				href: dev ? `${base}/settings?${envQ}sec=code` : undefined,
				git: true,
			}
		: source.data
			? {
					label: `${source.data.image}${source.data.tag ? `:${versionLabel(source.data.tag)}` : ''}`,
					href: dev ? `${base}/settings?${envQ}sec=code` : undefined,
					git: false,
				}
			: undefined

	return (
		<div className="@container/page pb-3 tracking-body">
			<AppTop p={p} env={env} tab="overview" />

			<div
				data-match="dash"
				className="mt-6 grid min-w-0 grid-cols-1 gap-5 max-page:mt-4.5 max-page:gap-3.75"
			>
				{/* The worst one, and the rest on request: five of them pushed the app off the screen (#2169).
				    One warning per cause: parts whose backups fail for one reason share it (#1637). A
				    warning of one alert reads as that alert does: a disk forecast is the server's,
				    amber until it is an outage, with its own action (#1798). */}
				{(allTrouble ? strips : strips.slice(0, 1)).map((s) => {
					const one = s.alerts.length === 1 ? alertStrip(s.alerts[0]) : null
					return (
						<Warning
							key={s.key}
							tone={one ? one.tone : s.alerts[0].severity === 'advisory' || s.backup ? 'warn' : 'err'}
							title={one ? one.title : s.title}
							cause={one ? one.cause : s.cause}
						>
							<Go href={s.link} className={WARNING_LINK}>
								Open it
							</Go>
							{dev && s.alerts.length === 1 && (
								<WrongPortFix
									ws={w.id}
									alert={s.alerts[0]}
									onDone={() => {
										void alerts.refetch()
										void deps.refetch()
									}}
								/>
							)}
							{one?.action && (
								<Go href={one.action.link} className={WARNING_BUTTON}>
									{one.action.label}
									<Glyph name="arrow" size="sm" />
								</Go>
							)}
						</Warning>
					)
				})}

				<ImportHeld ws={w.id} parts={parts} admin={atLeast(w.role, 'admin')} />

				{/* A bad night that ended by itself leaves a trace (#2530): one line, only when nothing is open. */}
				{alerts.data && strips.length === 0 && lately.length > 0 && (
					<Go
						href={`${base}/alerts${keep}`}
						data-match="lately"
						className="flex flex-wrap items-center gap-2.5 rounded-card border border-line bg-surface px-4.75 py-3 text-more shadow-panel hover:border-line-strong max-page:rounded-13"
					>
						<Glyph name="okc" size="sm" className="shrink-0 text-ok-ink" />
						<span className="min-w-0 flex-1 text-ink-2">
							<b className="font-name text-ink">All is well now.</b> {lately.length}{' '}
							{lately.length === 1 ? 'alert' : 'alerts'} ended in the last 24 hours.
						</span>
						<span className="inline-flex items-center gap-1.25 text-note font-jump text-brand">
							See {lately.length === 1 ? 'it' : 'them'}
							<Glyph name="arrow" size="sm" />
						</span>
					</Go>
				)}

				{strips.length > 1 && (
					<button
						type="button"
						aria-expanded={allTrouble}
						onClick={() => setAllTrouble((x) => !x)}
						className="-mt-2 inline-flex items-center gap-1.5 justify-self-start rounded-8 px-2 py-1 text-note font-jump text-brand hover:bg-brand-soft"
					>
						<Glyph name={allTrouble ? 'minus' : 'plus'} size="sm" />
						{allTrouble
							? 'Show only the first'
							: `${strips.length - 1} more ${strips.length === 2 ? 'thing needs' : 'things need'} you`}
					</button>
				)}

				{owner && freshData && (
					<Warning
						tone="idea"
						title="Its data can still come from Dokploy"
						cause="Its databases have not started yet, so they can take Dokploy's data before anything runs."
					>
						<Go href={`/${w.id}/imports?into=${p.id}`} className={WARNING_BUTTON}>
							Bring its data from Dokploy
						</Go>
					</Warning>
				)}

				{map.isError && (
					<Panel>
						<div className="flex flex-wrap items-center justify-between gap-3 px-5.5 py-4.5 text-ink-2">
							<p>The app's parts could not be read. Nothing has changed. {map.error.message}</p>
							<Button variant="outline" size="sm" onClick={() => void map.refetch()}>
								Try again
							</Button>
						</div>
					</Panel>
				)}

				{map.isPending && (
					<Panel title="Architecture" label="Architecture, being read">
						<p className="border-t border-line px-5.5 py-12 text-center text-ink-3">Looking at its parts…</p>
					</Panel>
				)}

				{m && !m.environment && (
					<Panel>
						<div className="px-5.5 py-9 text-center text-ink-3">
							<p className="font-semibold text-ink">{p.name} has no environment yet</p>
							<p className="mx-auto mt-1 max-w-110 text-ink-2">
								An environment is one copy of the app on one server, for example production. Its parts live in
								it.
							</p>
							{admin && (
								<Go href={`${base}/settings`} className={cn(OUTLINE, 'mt-4')}>
									Add an environment
								</Go>
							)}
						</div>
					</Panel>
				)}

				{m?.environment && shown && (
					<>
						<div
							ref={pair}
							data-match="pair"
							className="grid min-w-0 grid-cols-pair gap-5 @max-dash-m/page:grid-cols-pair-m @max-dash-m/page:gap-3.5 @max-pair/page:grid-cols-1"
						>
							<Architecture
								appId={p.id}
								appName={p.name}
								parts={parts}
								selected={selPart?.id ?? null}
								onSelect={(x) => setPicked(x)}
								rpm={rpm}
								source={code}
								manage={dev ? `${base}/settings?${envQ}sec=parts` : undefined}
								age={
									<>
										{own > 0 && <span className="tabular-nums">{healthLine(onServer)}</span>}
										<FigureAge readAt={sampleReadAt(m, map.dataUpdatedAt)} className="text-ink-3" />
									</>
								}
								empty={
									<>
										<p>
											Nothing in {m.environment.name} yet.{' '}
											{dev
												? 'Add a part from an image, import a Compose file, or add a database.'
												: 'A developer, admin or owner can add parts.'}
										</p>
										{dev && (
											<Button variant="outline" size="sm" className="mt-4" onClick={() => setAdding(true)}>
												<Glyph name="plus" size="sm" data-icon="inline-start" />
												Add a part
											</Button>
										)}
									</>
								}
							/>
							{selPart ? (
								<PartInspector
									ws={w.id}
									app={p.slug ?? p.id}
									part={selPart}
									parts={parts}
									onSelect={(x) => setPicked(x)}
									details={details}
									onDetails={() => setDetails((x) => !x)}
									developer={dev}
									owner={owner}
									env={q ? shown.name : undefined}
								/>
							) : (
								<Panel title="Its parts">
									<p className="px-5.5 pb-6 text-ink-2">
										A part shows here once {p.name} has one: its use, its last hour and its actions.
									</p>
								</Panel>
							)}
						</div>

						{details && selPart && (
							<PartPanel
								ws={w.id}
								app={p.slug ?? p.id}
								part={selPart}
								onClose={() => setDetails(false)}
								developer={dev}
								admin={admin}
								owner={owner}
								env={q ? shown?.name : undefined}
							/>
						)}

						<QuickLinks
							ws={w.id}
							base={base}
							q={q}
							projectId={p.id}
							env={shown.name}
							appName={p.name}
							way={
								notes.data && {
									of: todos.length,
									left: todoLeft,
									exceptions: exceptions.length,
									next: todos.find((n) => !n.doneAt)?.text,
									keep: exceptions[0]?.text,
								}
							}
							mainId={main?.id}
							address={main ? { has: !!address, part: main.name } : undefined}
							developer={dev}
						/>

						<CopiesFold
							ws={w.id}
							p={p}
							base={base}
							live={liveCommits(deps.data ?? [], p.id)}
							open={copiesOpen}
							onOpen={setCopiesOpen}
							onAdd={admin ? () => setAddingEnv(true) : undefined}
						/>

						<div
							data-match="pair-2"
							className="grid min-w-0 grid-cols-pair gap-5 @max-dash-m/page:grid-cols-pair-m @max-dash-m/page:gap-3.5 @max-pair/page:grid-cols-1"
						>
							<AppPerformance ws={w.id} app={p.slug ?? p.id} keep={keep} appName={p.name} parts={parts} />
							<WhatHappened
								ws={w.id}
								app={p.slug ?? p.id}
								projectId={p.id}
								env={shown}
								deploys={deps.data ?? []}
								alerts={mine}
								ended={ended.data}
								read={!!deps.data}
								keep={keep}
							/>
						</div>
					</>
				)}
			</div>

			{dev && shown && <NewServiceDialog envId={shown.id} open={adding} onOpenChange={setAdding} />}
			{admin && (
				<AddEnvironmentDialog ws={w.id} p={p} from={shown} open={addingEnv} onOpenChange={setAddingEnv} />
			)}
		</div>
	)
}
