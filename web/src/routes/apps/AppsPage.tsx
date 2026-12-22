// Apps, V7 (redesign/v7 views/lists7.js VIEWS.apps): a number line, a filter and a
// find box, then one lined-up table: every app the person may see, with its parts,
// state, server, requests, memory and last deploy. An app is a
// project; its parts are the services and databases of its environments.
// Limited members get only their apps from the API, so the page shows what it
// is given.
import { useQueries, useQuery } from '@tanstack/react-query'
import { FlagIcon, PlusIcon } from 'lucide-react'
import { Fragment, useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { type Project, projectsQuery, type ServiceSummary, workspaceDeploymentsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { overviewQuery } from '@/api/overview'
import type { DotTone } from '@/components/dot'
import { FindBox } from '@/components/find-box'
import { LinedTable } from '@/components/lined-table'
import { Go } from '@/components/link'
import { ListHead } from '@/components/list-head'
import { PageSum } from '@/components/page-sum'
import { Seg } from '@/components/seg'
import { StateWord } from '@/components/state'
import { BarCell, RowArrow } from '@/components/table-bits'
import { Tag } from '@/components/tag'
import { buttonVariants } from '@/components/ui/button'
import { agoShort, mem } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import {
	type BackupNote,
	backupNote,
	mainEnv,
	onSilent,
	partBackups,
	partTrouble,
	silentServers,
	type Trouble,
	unreachableServers,
} from '@/routes/apps/trouble'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** A part's dot from its status. */
export function statusTone(status: string): DotTone {
	if (status === 'running') return 'ok'
	if (status === 'new' || status === 'stopped' || status === 'paused') return 'off'
	if (status === 'deploying' || status === 'starting' || status === 'restarting') return 'run'
	if (status === 'failed' || status === 'crashed' || status === 'unhealthy') return 'err'
	return 'warn'
}

/** The statuses of a part whose container runs, well or not. */
const RUNS = new Set(['running', 'deploying', 'starting', 'restarting', 'unhealthy', 'crashed'])

/** A part's tone: its trouble when it has any, else its status. */
export function partTone(id: string, status: string, trouble: Map<string, Trouble>): DotTone {
	return trouble.get(id)?.tone ?? statusTone(status)
}

/**
 * An app's state in a word: the worst of its parts (id and status) in one
 * environment. unreachable: its server serves it, but visitors cannot reach
 * that server on ports 80 and 443 (#455).
 */
export function appState(
	parts: { id: string; status: string }[],
	trouble: Map<string, Trouble>,
	unreachable = false,
	backups?: Map<string, BackupNote>,
): { tone: DotTone; word: string; note?: string } {
	// A part outside the server (object storage the variables name) has no
	// status of its own: it never makes the app need you (#1712).
	parts = parts.filter((s) => s.status !== 'outside')
	if (parts.length === 0) return { tone: 'off', word: 'Nothing in it yet' }
	// Stackstead holds a part stopped for an upgrade, a conversion (whose old
	// part it may keep for good), an import or a Dokploy switch. Like a
	// stopped part, one held never takes the state of the others (#1712).
	if (parts.every((s) => s.status === 'paused')) return { tone: 'off', word: 'Held stopped by Stackstead' }
	// Nothing has ever run, so nothing can be "Running" with parts that need you.
	// A first deploy that went wrong is trouble, not "not yet": its parts stay new until one succeeds.
	// Only a failed deploy says so: an open alert alone (an advisory, say) does not (#1032).
	if (parts.every((s) => s.status === 'new')) {
		return parts.some((s) => trouble.get(s.id)?.deployFailed)
			? { tone: 'err', word: 'First deploy failed' }
			: { tone: 'off', word: 'Not deployed yet' }
	}
	// A silent server: what its parts do is not known (#1712).
	if (parts.some((s) => s.status === 'unknown'))
		return { tone: 'warn', word: 'Not known: its server is not reporting', note: backupNote(parts, backups) }
	const tone = (s: { id: string; status: string }) => partTone(s.id, s.status, trouble)
	const bad = parts.filter((s) => tone(s) === 'err' || tone(s) === 'warn').length
	if (bad) {
		// Nothing runs: never "Running", even with parts that need you (#1744).
		const state = parts.some((s) => RUNS.has(s.status))
			? 'Running'
			: parts.some((s) => s.status === 'paused')
				? 'Held stopped by Stackstead'
				: 'Stopped'
		return {
			tone: parts.some((s) => tone(s) === 'err') ? 'err' : 'warn',
			word: bad === 1 ? `${state}, 1 part needs you` : `${state}, ${bad} parts need you`,
			note: backupNote(parts, backups),
		}
	}
	// A backup problem is a warning beside the state, never the state: the parts still run (#1637).
	const note = backupNote(parts, backups)
	if (parts.some((s) => tone(s) === 'run')) return { tone: 'run', word: 'Deploying', note }
	// Nothing runs: never "Running" (#1716). Parts held by Stackstead, or stopped.
	if (!parts.some((s) => s.status === 'running'))
		return parts.some((s) => s.status === 'paused')
			? { tone: 'off', word: 'Held stopped by Stackstead', note }
			: { tone: 'off', word: 'Stopped', note }
	if (unreachable) return { tone: 'warn', word: 'Running, but visitors cannot reach it', note }
	return { tone: 'ok', word: 'Running', note }
}

const ENGINES: [RegExp, string][] = [
	[/postgres/, 'PostgreSQL'],
	[/valkey/, 'Valkey'],
	[/redis/, 'Redis'],
	[/clickhouse/, 'ClickHouse'],
	[/mariadb/, 'MariaDB'],
	[/mysql/, 'MySQL'],
	[/mongo/, 'MongoDB'],
]

/**
 * A part as the Apps list names it (v6): a database by its engine and major
 * version ("PostgreSQL 18"), anything else by its own name.
 */
export function partLabel(s: Pick<ServiceSummary, 'kind' | 'name' | 'image' | 'tag'>): string {
	if (s.kind !== 'database') return s.name
	const engine = ENGINES.find(([re]) => re.test(s.image.toLowerCase()))?.[1]
	if (!engine) return s.name
	const major = /^\d+/.exec(s.tag ?? '')?.[0]
	return major ? `${engine} ${major}` : engine
}

type Note = { kind: 'todo' | 'exception'; text: string; doneAt: string | null }

/** The Apps list. */
export function AppsPage() {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const deps = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const alerts = useQuery(alertsQuery(w.id))
	const trouble = partTrouble(alerts.data ?? [], deps.data ?? [])
	const backups = partBackups(alerts.data ?? [])
	const cut = unreachableServers(alerts.data ?? [])
	const silent = silentServers(alerts.data ?? [])
	const stateOf = (p: Project) => {
		const e = mainEnv(p)
		// A silent server's parts are not known here either (#1716).
		return appState(
			onSilent(e?.services ?? [], !!e && silent.has(e.serverId)),
			trouble,
			!!e && cut.has(e.serverId),
			backups,
		)
	}
	const overview = useQuery(overviewQuery(w.id, '1h'))
	const notes = useQueries({
		queries: (projects.data ?? []).map((p) => ({
			queryKey: ['projects', w.id, p.id, 'notes'],
			queryFn: () =>
				api<{ notes: Note[] }>(`/api/v1/workspaces/${w.id}/projects/${p.id}/notes`).then((r) => r.notes),
		})),
	})
	const [filter, setFilter] = useState<'all' | 'needs' | 'exc'>('all')
	const [q, setQ] = useState('')
	const list = projects.data ?? []
	const parts = list.reduce((t, p) => t + p.environments.reduce((u, e) => u + e.services.length, 0), 0)
	const needs = list.filter((p) => ['err', 'warn'].includes(stateOf(p).tone) || !!stateOf(p).note)
	// An app's exceptions: the notes it keeps about what is not the Stackstead way.
	const exceptionsOf = new Map(
		list.map((p, i) => [p.id, (notes[i]?.data ?? []).filter((n) => n.kind === 'exception')]),
	)
	const exc = list.filter((p) => (exceptionsOf.get(p.id)?.length ?? 0) > 0)
	// What each app uses now, summed over its parts, from the workspace overview.
	const use = new Map<string, { used: number; limit: number }>()
	for (const sv of overview.data?.servers ?? [])
		for (const a of sv.apps) {
			const t = use.get(a.projectId) ?? { used: 0, limit: 0 }
			for (const part of a.parts) {
				t.used += part.memBytes
				t.limit += part.limitBytes
			}
			use.set(a.projectId, t)
		}
	const rpm = (id: string) => overview.data?.appRequests?.[id] ?? 0
	const query = q.trim().toLowerCase()
	// Apps that need you come first, then the busiest, as in the drawing.
	const first = (p: Project) => (needs.includes(p) ? 0 : 1)
	const shown = (filter === 'needs' ? needs : filter === 'exc' ? exc : list)
		.slice()
		.sort((a, b) => first(a) - first(b) || rpm(b.id) - rpm(a.id))
		.filter(
			(p) =>
				!query ||
				[p.name, ...p.environments.flatMap((e) => [e.serverName, ...e.services.map((s) => s.name)])]
					.join(' ')
					.toLowerCase()
					.includes(query),
		)
	const admin = atLeast(w.role, 'admin')
	const lastDeploy = (id: string) => (deps.data ?? []).find((d) => d.projectId === id)
	const hrefOf = (p: Project) => `/${w.id}/apps/${p.slug ?? p.id}`
	return (
		<div>
			<ListHead
				title="Apps"
				lead={
					projects.isError
						? `The apps could not be read. ${projects.error.message}`
						: projects.isPending
							? 'Looking at the apps…'
							: 'Each app is everything it needs to run: its code, its databases, its files.'
				}
				action={
					admin && (
						<Go href={`/${w.id}/new/app`} className={buttonVariants()}>
							<PlusIcon aria-hidden="true" />
							Add an app
						</Go>
					)
				}
			/>
			<PageSum
				label="The apps in numbers"
				className="mt-5.5"
				items={[
					{ label: 'Apps', value: list.length },
					{ label: 'Parts', value: parts },
					{
						label: 'Requests a minute',
						value: overview.data ? Math.round(overview.data.lastMinute.requests) : '—',
					},
					{
						label: 'Needs you',
						value: needs.length,
						tone: needs.length > 0 ? 'text-err-ink' : undefined,
					},
				]}
			/>
			{list.length > 0 && (
				<div className="mt-5.5 flex flex-wrap items-center gap-2.5">
					<Seg
						label="Show"
						value={filter}
						onChange={setFilter}
						options={[
							['all', 'All'],
							[
								'needs',
								<>
									Needs you{' '}
									<Tag className="ml-0.5 h-4.25 bg-err-soft text-err-ink tabular-nums">{needs.length}</Tag>
								</>,
							],
							[
								'exc',
								<>
									Exceptions{' '}
									<Tag className="ml-0.5 h-4.25 bg-warn-soft text-warn-ink tabular-nums">{exc.length}</Tag>
								</>,
							],
						]}
					/>
					<FindBox label="Find an app or a part" value={q} onChange={setQ} />
				</div>
			)}
			{projects.isSuccess && list.length === 0 && (
				<div className="mt-10 rounded-2xl px-6 py-10 text-center ring-1 ring-line">
					<p className="font-semibold">No apps yet</p>
					<p className="mx-auto mt-1 max-w-110 text-ink-2">
						An app is everything one product needs to run: its code, its databases, its addresses. Stackstead
						reads its repository and proposes the rest.
					</p>
					{admin && (
						<Go href={`/${w.id}/new/app`} className={cn(buttonVariants({ size: 'sm' }), 'mt-4')}>
							Add an app
						</Go>
					)}
				</div>
			)}
			{list.length > 0 && (
				<LinedTable
					linkRows
					label="Apps"
					className="mt-3.5"
					rows={shown}
					rowKey={(p) => p.id}
					empty={
						<>
							No app matches.
							{admin && (
								<>
									{' '}
									<Go href={`/${w.id}/new/app`} className="text-brand hover:underline">
										Add one
									</Go>
								</>
							)}
						</>
					}
					cols={[
						{
							id: 'app',
							role: 'name',
							h: 'App',
							w: 'minmax(220px, 1.6fr)',
							cell: (p) => (
								<Go href={hrefOf(p)} className="group flex min-w-0 items-center gap-2.5 text-ink">
									<AppTile name={p.name} row />
									<span className="flex min-w-0 flex-wrap items-baseline gap-x-1.5">
										<b className="font-semibold group-hover:text-brand">{p.name}</b>
										<small className="block w-full text-xs leading-normal text-ink-3">
											{(mainEnv(p)?.services ?? []).map((s, i) => (
												<Fragment key={s.id}>
													{i > 0 && ' · '}
													<span className={trouble.get(s.id)?.tone === 'err' ? 'text-err-ink' : undefined}>
														{partLabel(s)}
													</span>
												</Fragment>
											))}
										</small>
									</span>
								</Go>
							),
						},
						{
							id: 'state',
							h: 'State',
							w: 'minmax(170px, 1.2fr)',
							cell: (p) => {
								const st = stateOf(p)
								const ex = exceptionsOf.get(p.id)?.[0]
								return (
									<span>
										<StateWord tone={st.tone}>{st.word}</StateWord>
										{st.note && <span className="text-warn-ink"> · {st.note}</span>}
										{ex && (
											<>
												{' '}
												<Tag className="bg-warn-soft text-warn-ink">
													<FlagIcon className="size-3.75" role="img" aria-label="Exception" />
													<span className="sr-only">{ex.text}</span>
												</Tag>
											</>
										)}
									</span>
								)
							},
						},
						{
							id: 'server',
							h: 'Server',
							w: '100px',
							cell: (p) => [...new Set(p.environments.map((e) => e.serverName).filter(Boolean))].join(', '),
						},
						{
							id: 'requests',
							h: 'Requests',
							w: '110px',
							cell: (p) => (
								<span className="tabular-nums">
									<b className="font-semibold">{Math.round(rpm(p.id))}</b>{' '}
									<span className="text-ink-3">a min</span>
								</span>
							),
						},
						{
							id: 'memory',
							h: 'Memory',
							w: 'minmax(120px, 1fr)',
							cell: (p) => {
								const u = use.get(p.id)
								if (!u || u.used <= 0) return <span className="text-ink-3">No live data</span>
								return (
									<BarCell pct={u.limit > 0 ? (u.used / u.limit) * 100 : 0} label={`${p.name}'s memory`}>
										{mem(u.used)}
										{u.limit > 0 && <span className="text-ink-3"> of {mem(u.limit)}</span>}
									</BarCell>
								)
							},
						},
						{
							id: 'deployed',
							h: 'Deployed',
							w: '100px',
							cell: (p) => {
								const d = lastDeploy(p.id)
								return d ? agoShort(d.createdAt) : <span className="text-ink-3">Never</span>
							},
						},
						{
							id: 'open',
							role: 'end',
							h: '',
							hLabel: 'Open',
							w: '30px',
							cell: (p) => <RowArrow href={hrefOf(p)} label={`Open ${p.name}`} />,
						},
					]}
				/>
			)}
		</div>
	)
}
