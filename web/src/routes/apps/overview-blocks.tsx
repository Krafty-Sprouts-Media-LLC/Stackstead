// The pieces of an app's Overview, V7 version c (redesign/v7 views/apps.js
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
import { Glyph } from '@/components/glyph'
import { InfoHint } from '@/components/hint'
import { Go } from '@/components/link'
import { MORE } from '@/components/section'
import { Button } from '@/components/ui/button'
import { ago, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion, updateWords, versionLabel } from '@/lib/version'
import { differsFromProduction, isProduction } from '@/routes/apps/env-switch'
import { memWords } from '@/routes/apps/overview-how'
import { alertStrip } from '@/routes/apps/trouble'
import { BackUpNow } from '@/routes/backups/BackUpNow'
import { StepIcon } from '@/routes/deployments/StepIcon'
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
						title="Promoting a whole copy is coming soon. A part is promoted from its deploys."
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
	icon: ReactNode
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

/** A deploy's state as the steps' icon draws it. */
const STEP = {
	queued: 'waiting',
	running: 'running',
	waiting: 'waiting',
	succeeded: 'succeeded',
	failed: 'failed',
	cancelled: 'cancelled',
} as const

/**
 * What happened to the copy shown, newest first (V7): its last five deploys, its
 * open problems and its last backup, seven at most.
 */
export function WhatHappened({
	ws,
	app,
	projectId,
	env,
	deploys,
	alerts,
}: {
	ws: string
	app: string
	projectId: string
	env: Environment
	/** The workspace's recent deploys, newest first. */
	deploys: WorkspaceDeployment[]
	/** The open alerts on this copy's parts. */
	alerts: Alert[]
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
			icon: <StepIcon state={STEP[d.status]} />,
			title: updateWords(d) ?? (d.commitMessage || deployVersion(d)),
			meta: (
				<>
					{d.status === 'succeeded'
						? d.id === liveId
							? 'Live'
							: 'Replaced'
						: d.status === 'failed' && d.failedStep
							? `Failed at ${d.failedStep}`
							: WORD[d.status]}{' '}
					{!updateWords(d) && <span className="font-mono">{deployVersion(d)}</span>}
				</>
			),
			href: `/${ws}/deployments/${d.id}`,
		})),
		...alerts.map((a) => ({
			key: a.id,
			at: a.openedAt,
			icon:
				alertStrip(a).tone === 'warn' ? (
					<Glyph name="warn" className="size-4 text-warn-ink" aria-hidden="true" />
				) : (
					<Glyph name="alert" className="size-4 text-err-ink" aria-hidden="true" />
				),
			title: a.title,
			meta: 'Still open',
			href: a.link,
		})),
		...(lastBackup
			? [
					{
						key: 'backup',
						at: lastBackup,
						icon: <Glyph name="okc" className="size-4 text-ok-ink" aria-hidden="true" />,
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
		<section aria-label="What happened" className="min-w-0">
			<div className="mb-2.5 flex flex-wrap items-center justify-between gap-3">
				<h2 className="text-h2 font-semibold tracking-h2">What happened</h2>
				<Go href={`/${ws}/apps/${app}/deployments`} className={MORE}>
					Every deploy
					<Glyph name="arrow" className="size-3.5" aria-hidden="true" />
				</Go>
			</div>
			{moments.length === 0 ? (
				<p className="text-ink-3">Nothing yet. Its first deploy will show here.</p>
			) : (
				<ol className="relative m-0 list-none p-0 before:absolute before:top-3 before:bottom-3 before:left-2.25 before:w-px before:bg-line">
					{moments.map((m) => (
						<li key={m.key} className="relative grid grid-cols-moment items-start gap-3 py-2.25">
							<span className="relative grid size-5 place-items-center rounded-full bg-surface">
								{m.icon}
							</span>
							<Go href={m.href} className="group grid min-w-0">
								<b className="truncate font-medium group-hover:underline group-hover:underline-offset-3">
									{m.title}
								</b>
								<span className="text-note text-ink-3">{m.meta}</span>
							</Go>
							<time dateTime={m.at} className="pt-px text-note whitespace-nowrap text-ink-3">
								{ago(m.at)}
							</time>
						</li>
					))}
				</ol>
			)}
		</section>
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
