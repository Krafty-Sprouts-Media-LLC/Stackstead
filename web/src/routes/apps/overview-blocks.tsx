// The pieces of an app's Overview, V7 version c (the v7 drawing views/apps.js
// tabOverview, envs7.js env7Overview, approved 2026-11-30): the line about a copy
// that differs from production; What happened, deploys, problems and backups in
// one line of time; and the cells of What it is made of (code, server, backups,
// variables and, last, the Stackstead way). Each cell reads its own data.
import { useQuery } from '@tanstack/react-query'
import { GitBranchIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import type { Alert } from '@/api/alerts'
import { type Environment, serviceQuery, type WorkspaceDeployment } from '@/api/apps'
import { coverageQuery } from '@/api/backups'
import { FactCell } from '@/components/facts-strip'
import { Glyph, type GlyphName } from '@/components/glyph'
import { InfoHint } from '@/components/hint'
import { Go } from '@/components/link'
import { Jump, Panel, SymbolTile } from '@/components/panel'
import { Button } from '@/components/ui/button'
import { agoTiny, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion, updateWords, versionLabel } from '@/lib/version'
import { differsFromProduction, isProduction } from '@/routes/apps/env-switch'
import { memWords } from '@/routes/apps/overview-how'
import { alertStrip } from '@/routes/apps/trouble'
import { BackUpNow } from '@/routes/backups/BackUpNow'
import { serversQuery } from '@/routes/servers/queries'
import { serviceVarsQuery } from '@/routes/services/queries'

/** A brand link under a fact. */
const LINK = 'font-medium text-brand hover:underline hover:underline-offset-3'

/**
 * One line per copy that runs another version than production (V7 env7Overview):
 * which, both versions, Look, and Promote (a whole copy cannot be promoted yet).
 */
export function CopiesLines({
	envs,
	live,
	base,
}: {
	envs: Environment[]
	/** Each copy's live commit, by environment id. */
	live: Record<string, string | undefined>
	/** The app's own address, /<ws>/apps/<app>. */
	base: string
}) {
	const production = envs.find(isProduction)
	const differ = envs.filter((e) => differsFromProduction(e, live, production))
	if (!production || differ.length === 0) return null
	return (
		<div className="grid gap-1">
			{differ.map((e) => (
				<section
					key={e.id}
					aria-label={`${e.name} differs from production`}
					className="flex flex-wrap items-center gap-x-3 gap-y-2 rounded-xl bg-sunken px-4 py-2.5"
				>
					<GitBranchIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
					<p className="min-w-0 flex-1">
						<b className="font-semibold">{e.name} differs from production</b>
						<span className="text-ink-3">
							{' · '}
							{e.name} runs <span className="font-mono">{live[e.id]?.slice(0, 7)}</span>, production runs{' '}
							<span className="font-mono">{live[production.id]?.slice(0, 7)}</span>
						</span>
					</p>
					<Go
						href={`${base}?env=${encodeURIComponent(e.name)}`}
						className="inline-flex h-7 items-center rounded-lg px-2.5 text-ui font-medium hover:bg-fill-2"
					>
						Look
					</Go>
					<Button
						size="sm"
						disabled
						title="Promoting a whole copy is coming soon. One part is promoted from Deployments."
					>
						Promote
						<span className="text-tag font-normal">Coming soon</span>
					</Button>
				</section>
			))}
		</div>
	)
}

/** One moment of What happened. */
interface Moment {
	key: string
	at: string
	icon: GlyphName
	tone: 'ok' | 'warn' | 'err' | 'brand'
	title: string
	meta: ReactNode
	href: string
}

const WORD = {
	queued: 'Queued',
	running: 'Deploying',
	waiting: 'Waiting',
	failed: 'Failed',
	cancelled: 'Cancelled',
} as const

/** A deploy's symbol on the timeline: a rocket, red when it failed, the brand's while it runs. */
const SYMBOL: Record<WorkspaceDeployment['status'], [GlyphName, Moment['tone']]> = {
	queued: ['clock', 'brand'],
	running: ['spin', 'brand'],
	waiting: ['clock', 'brand'],
	succeeded: ['rocket', 'ok'],
	failed: ['badc', 'err'],
	cancelled: ['ban', 'warn'],
}

/**
 * What happened to the copy shown, newest first (V7's line of time in v10's timeline panel,
 * redesign/v10 performance.js activity8): its last five deploys, its open problems and its last
 * backup, seven at most.
 */
export function WhatHappened({
	ws,
	app,
	projectId,
	env,
	deploys,
	alerts,
	read = true,
}: {
	ws: string
	app: string
	projectId: string
	env: Environment
	/** The workspace's recent deploys, newest first. */
	deploys: WorkspaceDeployment[]
	/** The open alerts on this copy's parts. */
	alerts: Alert[]
	/** The deploys have been read: until then the panel says it is looking, never "nothing". */
	read?: boolean
}) {
	const cov = useQuery(coverageQuery(ws))
	const mine = deploys.filter((d) => d.projectId === projectId && d.environmentId === env.id).slice(0, 5)
	// The newest deploy that went live is live; the ones before it were replaced.
	const liveId = mine.find((d) => d.status === 'succeeded')?.id
	const kept = (cov.data ?? []).filter((c) => c.projectId === projectId && c.env === env.name)
	const lastBackup = kept
		.map((c) => c.lastOk)
		.filter((t): t is string => !!t)
		.sort()
		.at(-1)
	const moments: Moment[] = [
		...mine.map((d) => ({
			key: d.id,
			at: d.createdAt,
			icon: SYMBOL[d.status][0],
			tone: SYMBOL[d.status][1],
			title: updateWords(d) ?? (d.commitMessage || deployVersion(d)),
			meta: (
				<>
					{d.status === 'succeeded'
						? d.id === liveId
							? 'Live'
							: 'Replaced'
						: d.status === 'failed' && d.failedStep
							? `Failed at ${d.failedStep}`
							: WORD[d.status]}
					{!updateWords(d) && <span className="font-mono"> · {deployVersion(d)}</span>}
				</>
			),
			href: `/${ws}/deployments/${d.id}`,
		})),
		...alerts.map((a) => ({
			key: a.id,
			at: a.openedAt,
			icon: (alertStrip(a).tone === 'warn' ? 'warn' : 'alert') as GlyphName,
			tone: (alertStrip(a).tone === 'warn' ? 'warn' : 'err') as Moment['tone'],
			title: a.title,
			meta: 'Still open',
			href: a.link,
		})),
		...(lastBackup
			? [
					{
						key: 'backup',
						at: lastBackup,
						icon: 'database' as GlyphName,
						tone: 'ok' as const,
						title: 'Backed up',
						meta: kept.map((c) => c.name).join(', '),
						href: `/${ws}/backups?app=${projectId}`,
					},
				]
			: []),
	]
		.sort((a, b) => Date.parse(b.at) - Date.parse(a.at))
		.slice(0, 7)
	return (
		<Panel
			title="What happened"
			match="timeline"
			action={<Jump href={`/${ws}/apps/${app}/deployments`}>Every deploy</Jump>}
		>
			<ol className="timeline m-0 list-none px-5.5 pb-3.5 @max-dash-m/page:px-4 @max-row-xs:pb-2">
				{moments.map((m) => (
					<li key={m.key} data-match="moment" className="relative">
						<Go href={m.href} className="group flex items-start gap-2.75 pt-2.5 pb-3.5">
							<SymbolTile name={m.icon} tone={m.tone} round />
							<span className="grid min-w-0 flex-1">
								<b className="truncate text-more leading-issue font-name group-hover:text-brand">{m.title}</b>
								<small className="mt-0.75 text-fine leading-small8 wrap-anywhere text-ink-3">{m.meta}</small>
							</span>
							<time dateTime={m.at} className="text-tag whitespace-nowrap text-ink-3">
								{agoTiny(m.at)}
							</time>
						</Go>
					</li>
				))}
				{moments.length === 0 && (
					<li className="py-6.25 text-center text-ink-3">
						{read ? 'Nothing yet. Its first deploy will show here.' : 'Looking…'}
					</li>
				)}
			</ol>
		</Panel>
	)
}

/** Where the code comes from: the repository of the app's main part and its branch, or its image. */
export function CodeFact({ ws, mainId, branch }: { ws: string; mainId?: string; branch?: string }) {
	const s = useQuery({ ...serviceQuery(ws, mainId ?? ''), enabled: !!mainId })
	const git = s.data?.source?.active === 'git' ? s.data.source.git : undefined
	if (!git?.fullName)
		return (
			<FactCell
				label="Image"
				value={
					<span className="font-mono">
						{s.data ? `${s.data.image} · ${versionLabel(s.data.tag ?? '')}` : '…'}
					</span>
				}
				note="Deployed from its image; no branch to push to."
			/>
		)
	return (
		<FactCell
			label="Code"
			value={git.fullName}
			note={
				branch ? (
					<>
						Deploys on every push to <code className="rounded-sm bg-fill-2 px-1 font-mono">{branch}</code>
					</>
				) : (
					'Deploys only when you press Deploy'
				)
			}
		/>
	)
}

/** The server, and the app's memory limits against the server's memory. */
export function ServerFact({
	ws,
	server,
	serverId,
	held,
}: {
	ws: string
	server: string
	serverId: string
	held: number
}) {
	const servers = useQuery(serversQuery(ws))
	const total = servers.data?.find((x) => x.id === serverId)?.memTotalBytes
	return (
		<FactCell
			label="Server"
			value={
				<Go href={`/${ws}/servers/${server}`} className="hover:text-brand">
					{server}
				</Go>
			}
			note={
				held ? `${memWords(held)} limits${total ? ` of ${memWords(total)}` : ''}` : 'No memory figures yet'
			}
		/>
	)
}

/** The app's backups: when the last good copy was made, how they are kept, and Back up now. */
export function BackupsFact({
	ws,
	projectId,
	env,
	appName,
}: {
	ws: string
	projectId: string
	env?: string
	appName: string
}) {
	const cov = useQuery(coverageQuery(ws))
	const mine = (cov.data ?? []).filter((c) => c.projectId === projectId && (!env || c.env === env))
	const last = mine
		.map((c) => c.lastOk)
		.filter((t): t is string => !!t)
		.sort()
		.at(-1)
	if (mine.length === 0)
		return (
			<FactCell label="Backups" value="Nothing to back up" note={`${appName} keeps no data on the server`} />
		)
	return (
		<FactCell
			label="Backups"
			value={last ? `Last good copy ${when(last)}` : 'No backup yet'}
			note={
				<>
					{mine[0]?.policy ? `${mine[0].policy[0].toUpperCase()}${mine[0].policy.slice(1)} · ` : ''}
					<BackUpNow
						ws={ws}
						parts={mine}
						name={appName}
						seeHref={`/${ws}/backups?app=${projectId}`}
						button={(b) => (
							<button type="button" className={LINK} disabled={b.disabled} onClick={b.onClick}>
								{b.label}
							</button>
						)}
					/>
				</>
			}
		/>
	)
}

/** The variables the app's main part gets: how many, and how many are empty. */
export function VariablesFact({ ws, app, mainId }: { ws: string; app: string; mainId?: string }) {
	const vars = useQuery({ ...serviceVarsQuery(ws, mainId ?? ''), enabled: !!mainId })
	const all = vars.data ?? []
	const empty = all.filter((v) => !v.secret && v.value === '').length
	return (
		<FactCell
			label="Variables"
			value={
				<Go href={`/${ws}/apps/${app}/variables`} className="hover:text-brand">
					{vars.data ? `${all.length} set` : '…'}
				</Go>
			}
			note={vars.data && (empty ? <span className="text-warn-ink">{empty} empty</span> : 'None empty')}
		/>
	)
}

/**
 * The Stackstead way, the strip's last cell (V7, approved 2026-11-30): To do left
 * and exceptions, opening the way page, and the next To do (or the first
 * exception kept on purpose when nothing is left).
 */
export function WayFact({
	href,
	appName,
	of,
	left,
	exceptions,
	next,
	keep,
}: {
	href: string
	appName: string
	of: number
	left: number
	exceptions: number
	/** The first To do not done yet. */
	next?: string
	/** The first exception, when nothing is left to do. */
	keep?: string
}) {
	return (
		<FactCell
			label={
				<span className="inline-flex items-center gap-1.5">
					The Stackstead way
					<InfoHint
						text={`How ${appName} fits what Stackstead expects of an app, and what Stackstead does for it. Something to finish once, not to watch, so it is here and not a tab.`}
					/>
				</span>
			}
			value={
				<Go href={href} className={cn('hover:text-brand')}>
					{left ? `${left} To do left` : 'Follows it'}
					{exceptions > 0 && `, ${exceptions} ${exceptions === 1 ? 'exception' : 'exceptions'}`}
				</Go>
			}
			note={
				left > 0 && next
					? `Next: ${next}`
					: keep
						? `Kept on purpose: ${keep}`
						: of > 0
							? `${of} of ${of} done`
							: undefined
			}
		/>
	)
}

/** A quick link's look on the Overview (redesign/v10 .quick81): a brand link with its icon. */
const QUICK =
	'inline-flex items-center gap-1.5 text-note font-jump text-brand hover:text-brand-2 hover:underline'

/**
 * The row under an app's Architecture (redesign/v10 overview.js quick81): the Stackstead way's
 * To do left, its variables, an address to add, its backup settings, when it was last backed up,
 * and Back up now. Each reads its own data and says nothing until it has.
 */
export function QuickLinks({
	ws,
	base,
	q,
	projectId,
	env,
	appName,
	way,
	mainId,
	address,
	developer,
}: {
	ws: string
	/** The app's own address, /<ws>/apps/<app>. */
	base: string
	/** The environment kept in links, as "?env=staging", or empty. */
	q: string
	projectId: string
	env: string
	appName: string
	/** The setup list; undefined until it is read. */
	way?: { of: number; left: number; exceptions: number; next?: string; keep?: string }
	mainId?: string
	/** The address of its part on the internet, if it has one. */
	address?: { has: boolean; part: string }
	developer: boolean
}) {
	const cov = useQuery(coverageQuery(ws))
	const mine = (cov.data ?? []).filter((c) => c.projectId === projectId && c.env === env)
	const last = mine
		.map((c) => c.lastOk)
		.filter((t): t is string => !!t)
		.sort()
		.at(-1)
	const vars = useQuery({ ...serviceVarsQuery(ws, mainId ?? ''), enabled: !!mainId && developer })
	const empty = (vars.data ?? []).filter((v) => !v.secret && v.value === '').length
	// Never "Setup complete" before the list is read.
	const wayWords = way
		? `${way.left ? `${way.left} setup ${way.left === 1 ? 'task' : 'tasks'} left` : 'Setup complete'}${
				way.exceptions ? `, ${way.exceptions} ${way.exceptions === 1 ? 'exception' : 'exceptions'}` : ''
			}`
		: 'The Stackstead way'
	const wayNote =
		way?.left && way.next ? `Next: ${way.next}` : way?.keep ? `Kept on purpose: ${way.keep}` : undefined
	const envQ = q ? `${q.slice(1)}&` : ''
	return (
		<div data-match="quick" className="flex flex-wrap items-center gap-x-6 gap-y-3 px-1.5">
			<span className="flex min-w-0 flex-wrap items-baseline gap-x-2">
				<Jump href={`${base}/way${q}`}>{wayWords}</Jump>
				{wayNote && <span className="max-w-80 truncate text-note text-ink-3">{wayNote}</span>}
			</span>
			{developer && vars.data && (
				<Jump href={`${base}/variables${q}`}>
					{`${vars.data.length} ${vars.data.length === 1 ? 'variable' : 'variables'}`}
					{empty > 0 && <span className="text-warn-ink">, {empty} empty</span>}
				</Jump>
			)}
			{developer && address && (
				<Jump href={`${base}/domains?${envQ}part=${encodeURIComponent(address.part)}`}>
					{address.has ? 'Add a domain' : 'Add an address'}
				</Jump>
			)}
			{developer && <Jump href={`${base}/settings?${envQ}sec=backups`}>Backup settings</Jump>}
			<span className="ml-auto flex flex-wrap items-center gap-x-3 gap-y-1 text-note text-ink-3">
				{cov.data &&
					(mine.length === 0
						? `${appName} keeps no data on the server`
						: last
							? `Last good copy ${when(last)}`
							: 'No backup yet')}
				{mine.length > 0 && (
					<BackUpNow
						ws={ws}
						parts={mine}
						name={appName}
						seeHref={`/${ws}/backups?app=${projectId}`}
						button={(b) => (
							<button type="button" className={QUICK} disabled={b.disabled} onClick={b.onClick}>
								<Glyph name="database" size="sm" />
								{b.label}
							</button>
						)}
					/>
				)}
			</span>
		</div>
	)
}
