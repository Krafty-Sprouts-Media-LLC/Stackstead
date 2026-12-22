// One app, V7 (redesign/v7 views/apps.js tabOverview "version c", approved
// 2026-11-30): its header and tabs (AppTop), then the Overview in four layers,
// each answering one question and nothing boxed twice. Does it need me? Flat
// problem strips with the fix inside, or one quiet line when it is fine, and a
// line when a copy differs from production. How is it doing? Four chart cards.
// What is it and what happened? The parts map, a part opening in place, beside
// one line of time. What is it made of? One strip of facts, the Stackstead way
// its last cell. The copy shown is in the address (?env=<name>), production first.
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { type AppMap, appMapQuery } from '@/api/app-map'
import { projectNotesQuery, projectsQuery, workspaceDeploymentsQuery } from '@/api/apps'
import { movesQuery } from '@/api/imports'
import { Dot } from '@/components/dot'
import { FactCell, FactsStrip } from '@/components/facts-strip'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { ProblemStrip } from '@/components/problem-strip'
import { MORE } from '@/components/section'
import { buttonVariants } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion } from '@/lib/version'
import { appState } from '@/routes/apps/AppsPage'
import { AppTop } from '@/routes/apps/AppTop'
import { liveCommits } from '@/routes/apps/env-switch'
import { NewServiceDialog } from '@/routes/apps/NewServiceDialog'
import {
	BackupsFact,
	CodeFact,
	CopiesLines,
	ServerFact,
	VariablesFact,
	WayFact,
	WhatHappened,
} from '@/routes/apps/overview-blocks'
import { HowItIsDoing } from '@/routes/apps/overview-how'
import { PartPanel } from '@/routes/apps/part-panel'
import { FigureAge, PartsMap } from '@/routes/apps/parts-map'
import {
	alertStrip,
	backupGroups,
	groupStrips,
	healthLine,
	partBackups,
	partsOnServer,
	partTrouble,
	serverAlerts,
	unreachableServers,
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
	const notes = useQuery(projectNotesQuery(w.id, p?.id ?? id))
	// Moves are the owner's to see; only they are shown the Dokploy strip.
	const moves = useQuery({ ...movesQuery(w.id), enabled: w.role === 'owner' })
	const fromDokploy = (moves.data?.length ?? 0) > 0
	const [selected, setSelected] = useState<string | null>(null)
	const [adding, setAdding] = useState(false)

	if (projects.isPending) return <p className="py-6 text-ink-2">Looking at the app…</p>
	if (projects.isError)
		return <p className="py-6 text-ink-2">The app could not be read. {projects.error.message}</p>
	if (!p)
		return (
			<div className="py-3">
				<h1 className="text-title font-semibold tracking-tight">App not found</h1>
				<p className="mt-1.5 text-ink-2">It was deleted, or you may not see it.</p>
				<Go href={`/${w.id}/apps`} className={cn(OUTLINE, 'mt-4')}>
					All apps
				</Go>
			</div>
		)

	const m = map.data
	const shown = m?.environment ? envs.find((e) => e.id === m.environment?.id) : undefined
	// Trouble comes from alerts and failed deploys: a part's own status only says new or running.
	const trouble = partTrouble(alerts.data ?? [], deps.data ?? [])
	// A backup problem is a warning under the part, never its state: the part still runs (#1637).
	const backups = partBackups(alerts.data ?? [])
	// A silent server leaves what its parts do unknown, not running (#1712).
	const serverId = m?.environment?.serverId
	const onServer = partsOnServer(m?.parts ?? [], alerts.data ?? [], serverId)
	const parts = onServer.map((x) => {
		if (x.status === 'unknown') return x
		const t = trouble.get(x.id)
		const backup = backups.get(x.id)?.why
		// The card says why: an alert's title, or how its deploy failed (#1199).
		return t
			? { ...x, status: t.tone === 'err' ? 'failed' : 'warning', why: t.why, backup }
			: { ...x, backup }
	})
	const main =
		parts.find((x) => x.public && x.kind !== 'database') ?? parts.find((x) => x.kind !== 'database')
	const address = parts.find((x) => x.public)?.domains[0]
	const q = shown && envs.length > 1 ? `?env=${encodeURIComponent(shown.name)}` : ''
	const dev = atLeast(w.role, 'developer')
	const owner = w.role === 'owner'
	// The header speaks of the environment shown, never of another one.
	const selPart = parts.find((x) => x.id === selected)
	const set = parts.reduce((t, x) => t + (x.limitBytes || x.memBytes), 0)
	// What needs you in the copy shown: the open alerts of its parts, as on Home.
	// Its server's own alerts are its trouble too (#1712).
	// Red first: an amber one (a disk forecast weeks away) never comes before one that affects visitors (#1798).
	const mine = [
		...serverAlerts(alerts.data ?? [], serverId),
		...backupGroups(
			alerts.data ?? [],
			serverId,
			parts.map((x) => x.id),
		),
		...(alerts.data ?? []).filter(
			(a) => a.state === 'open' && a.serviceId && parts.some((x) => x.id === a.serviceId),
		),
	].sort((a, b) => Number(alertStrip(a).tone === 'warn') - Number(alertStrip(b).tone === 'warn'))
	const todos = (notes.data ?? []).filter((n) => n.kind === 'todo')
	const todoLeft = todos.filter((n) => !n.doneAt).length
	const exceptions = (notes.data ?? []).filter((n) => n.kind === 'exception')
	// Only offered where there is somewhere to bring data from: this workspace has made a
	// Dokploy move (any state, read from Imports; #1908). A new app from GitHub has nothing to bring.
	const freshData = fromDokploy && parts.some((x) => x.kind === 'database' && x.status === 'new')
	const base = `/${w.id}/apps/${p.slug ?? p.id}`
	const st = appState(
		parts,
		trouble,
		!!serverId && unreachableServers(alerts.data ?? []).has(serverId),
		backups,
	)
	const live = shown
		? (deps.data ?? []).find(
				(d) => d.projectId === p.id && d.environmentId === shown.id && d.status === 'succeeded',
			)
		: undefined
	// What is running is the part's own status, as Metrics says it: an open alert or a failed deploy
	// colours its card but does not stop it (the count read 0 of 4 while Metrics said Running on all four).
	const up = onServer.filter((x) => x.kind !== 'outside' && x.status === 'running').length
	const own = parts.filter((x) => x.kind !== 'outside').length

	return (
		<div className="pb-3">
			<AppTop p={p} env={env} tab="overview" />

			{/* redesign/v7 .tab-body (28px over the page), then .v7c (6px more). */}
			<div data-v7="tab-body" className="pt-7">
				<div data-v7="v7c" className="@container mt-1.5 grid gap-8.5">
					{mine.length > 0 && (
						<div className="grid gap-2">
							{/* One strip per cause: parts whose backups fail for one reason share it (#1637).
							    A strip of one alert reads as that alert does: a disk forecast is the server's,
							    amber until it is an outage, with its own action (#1798). */}
							{groupStrips(mine).map((s) => {
								const one = s.alerts.length === 1 ? alertStrip(s.alerts[0]) : null
								return (
									<ProblemStrip
										key={s.key}
										tone={one ? one.tone : s.alerts[0].severity === 'advisory' || s.backup ? 'warn' : 'err'}
										title={one ? one.title : s.title}
										cause={one ? one.cause : s.cause}
									>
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
											<Go href={one.action.link} className={OUTLINE}>
												{one.action.label}
											</Go>
										)}
										<Go href={s.link} className={OUTLINE}>
											Open it
										</Go>
									</ProblemStrip>
								)
							})}
						</div>
					)}

					{owner && freshData && (
						<ProblemStrip
							tone="idea"
							title="Its data can still come from Dokploy"
							cause="Its databases have not started yet, so they can take Dokploy's data before anything runs."
						>
							<Go href={`/${w.id}/imports?into=${p.id}`} className={OUTLINE}>
								Bring its data from Dokploy
							</Go>
						</ProblemStrip>
					)}

					{mine.length === 0 && st.tone === 'ok' && (
						<p className="flex flex-wrap items-baseline gap-x-2.5 gap-y-1 text-base">
							<Dot tone="ok" className="self-center" />
							<b className="font-semibold">{p.name} is healthy.</b>
							<span className="text-ink-2">
								{healthLine(parts)}
								{live && (
									<>
										, live on <span className="font-mono">{deployVersion(live)}</span> since{' '}
										{ago(live.createdAt)}
									</>
								)}
								.
							</span>
						</p>
					)}

					<CopiesLines envs={envs} live={liveCommits(deps.data ?? [], p.id)} base={base} />

					{map.isError && (
						<p className="text-ink-2">The app's parts could not be read. {map.error.message}</p>
					)}

					{m && !m.environment && (
						<div className="py-9 text-center text-ink-3">
							<p className="font-semibold">{p.name} has no environment yet</p>
							<p className="mx-auto mt-1 max-w-110 text-ink-2">
								An environment is one copy of the app on one server, for example production. Its parts live in
								it.
							</p>
							{atLeast(w.role, 'admin') && (
								<Go href={`${base}/settings`} className={cn(OUTLINE, 'mt-4')}>
									Add an environment
								</Go>
							)}
						</div>
					)}

					{m?.environment && shown && (
						<>
							{parts.length > 0 && <HowItIsDoing ws={w.id} app={p.slug ?? p.id} parts={parts} />}

							<div data-v7="v7c-grid" className="grid grid-cols-1 gap-x-12 gap-y-9 @map:grid-cols-map">
								<section aria-label="Its parts" className="min-w-0">
									<div className="mb-2.5 flex flex-wrap items-center justify-between gap-3">
										<div className="flex min-w-0 flex-wrap items-baseline gap-x-3">
											<h2 className="text-h2 font-semibold tracking-h2">
												Its parts{' '}
												{own > 0 && (
													<span className="ml-1 font-medium text-ink-3 tabular-nums">
														{up} of {own} running
													</span>
												)}
											</h2>
											<FigureAge
												readAt={sampleReadAt(m, map.dataUpdatedAt)}
												className="text-note text-ink-3"
											/>
										</div>
										<Go href={`${base}/settings`} className={MORE}>
											Sizes and copies
											<Glyph name="arrow" className="size-3.5" aria-hidden="true" />
										</Go>
									</div>
									{parts.length === 0 ? (
										<p className="text-ink-2">
											Nothing in {m.environment.name} yet.{' '}
											{dev
												? 'Add a part from an image, import a Compose file, or add a database.'
												: 'A developer, admin or owner can add parts.'}
										</p>
									) : (
										<PartsMap
											parts={parts}
											selected={selected}
											onSelect={(x) => setSelected((s) => (s === x ? null : x))}
											appName={p.name}
											appId={p.id}
										/>
									)}
									{selPart && (
										<PartPanel
											ws={w.id}
											app={p.slug ?? p.id}
											part={selPart}
											onClose={() => setSelected(null)}
											developer={dev}
											admin={atLeast(w.role, 'admin')}
											owner={atLeast(w.role, 'owner')}
											appName={p.name}
											env={q ? shown?.name : undefined}
										/>
									)}
								</section>
								<WhatHappened
									ws={w.id}
									app={p.slug ?? p.id}
									projectId={p.id}
									env={shown}
									deploys={deps.data ?? []}
									alerts={mine}
								/>
							</div>

							<section aria-label="What it is made of" className="min-w-0">
								<h2
									data-v7="v7c-made-h"
									className="mb-3 flex items-center gap-1.75 text-h2 font-semibold tracking-h2"
								>
									What it is made of
								</h2>
								<FactsStrip label={`What ${p.name} is made of`}>
									<FactCell
										label="Address"
										value={address ?? 'None, kept private'}
										note={
											main &&
											dev && (
												<>
													{address ? 'HTTPS, renewed by itself · ' : ''}
													<Go
														href={`${base}/domains?part=${encodeURIComponent(main.name)}`}
														className="font-medium text-brand hover:underline hover:underline-offset-3"
													>
														{address ? 'Add a domain' : 'Add an address'}
													</Go>
												</>
											)
										}
									/>
									<CodeFact ws={w.id} mainId={main?.id} branch={shown.gitBranch} />
									<ServerFact
										ws={w.id}
										server={m.environment.serverName}
										serverId={m.environment.serverId}
										held={set}
									/>
									<BackupsFact ws={w.id} projectId={p.id} env={shown.name} appName={p.name} />
									<VariablesFact ws={w.id} app={p.slug ?? p.id} mainId={main?.id} />
									<WayFact
										href={`${base}/way${q}`}
										appName={p.name}
										of={todos.length}
										left={todoLeft}
										exceptions={exceptions.length}
										next={todos.find((n) => !n.doneAt)?.text}
										keep={exceptions[0]?.text}
									/>
								</FactsStrip>
							</section>
						</>
					)}
				</div>
			</div>

			{dev && shown && <NewServiceDialog envId={shown.id} open={adding} onOpenChange={setAdding} />}
		</div>
	)
}
