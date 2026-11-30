// Apps, v6 (redesign/v6/views/apps.js VIEWS.apps): every app the person may
// see, each with its parts, its server and its last deploy. An app is a
// project; its parts are the services and databases of its environments.
// Limited members get only their apps from the API, so the page shows what it
// is given.
import { useQueries, useQuery } from '@tanstack/react-query'
import {
	ChevronRightIcon,
	ClockIcon,
	CogIcon,
	DatabaseIcon,
	FlagIcon,
	GlobeIcon,
	PlusIcon,
	SearchIcon,
	ServerIcon,
	ZapIcon,
} from 'lucide-react'
import { useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { type Project, projectsQuery, type ServiceSummary, workspaceDeploymentsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { overviewQuery } from '@/api/overview'
import { Dot, type DotTone } from '@/components/dot'
import { Go } from '@/components/link'
import { Seg } from '@/components/seg'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import { mainEnv, partTrouble, type Trouble, unreachableServers } from '@/routes/apps/trouble'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const ago = (iso: string) => {
	const s = (Date.now() - Date.parse(iso)) / 1000
	return s < 3600
		? `${Math.max(1, Math.round(s / 60))} min ago`
		: s < 86400
			? `${Math.round(s / 3600)} h ago`
			: `${Math.round(s / 86400)} d ago`
}

/** A part's dot from its status. */
export function statusTone(status: string): DotTone {
	if (status === 'running') return 'ok'
	if (status === 'new' || status === 'stopped') return 'off'
	if (status === 'deploying' || status === 'starting' || status === 'restarting') return 'run'
	if (status === 'failed' || status === 'crashed' || status === 'unhealthy') return 'err'
	return 'warn'
}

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
): { tone: DotTone; word: string } {
	if (parts.length === 0) return { tone: 'off', word: 'Nothing in it yet' }
	// Nothing has ever run, so nothing can be "Running" with parts that need you.
	// A first deploy that went wrong is trouble, not "not yet": its parts stay new until one succeeds.
	// Only a failed deploy says so: an open alert alone (an advisory, say) does not (#1032).
	if (parts.every((s) => s.status === 'new')) {
		return parts.some((s) => trouble.get(s.id)?.deployFailed)
			? { tone: 'err', word: 'First deploy failed' }
			: { tone: 'off', word: 'Not deployed yet' }
	}
	const tone = (s: { id: string; status: string }) => partTone(s.id, s.status, trouble)
	const bad = parts.filter((s) => tone(s) === 'err' || tone(s) === 'warn').length
	if (bad)
		return {
			tone: parts.some((s) => tone(s) === 'err') ? 'err' : 'warn',
			word: bad === 1 ? 'Running, 1 part needs you' : `Running, ${bad} parts need you`,
		}
	if (parts.some((s) => tone(s) === 'run')) return { tone: 'run', word: 'Deploying' }
	if (unreachable) return { tone: 'warn', word: 'Running, but visitors cannot reach it' }
	return { tone: 'ok', word: 'Running' }
}

/** A part's icon, as the drawing's partIcon: its job, read from its kind, name and image. */
function PartIcon({ s }: { s: ServiceSummary }) {
	const hint = `${s.name} ${s.image}`.toLowerCase()
	const Icon = /meili|search|typesense|elastic/.test(hint)
		? SearchIcon
		: s.kind === 'database' || /clickhouse/.test(hint)
			? /redis|valkey|memcache/.test(hint)
				? ZapIcon
				: DatabaseIcon
			: /cron|ofelia|job/.test(hint)
				? ClockIcon
				: /worker/.test(hint)
					? CogIcon
					: GlobeIcon
	return <Icon className="size-3.5 shrink-0" aria-hidden="true" />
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

/** A count in a filter, as v6's tag. */
function Count({ n, className }: { n: number; className: string }) {
	return (
		<span
			className={cn(
				'inline-flex h-4.5 items-center rounded-md px-1.5 text-tag font-medium tabular-nums',
				className,
			)}
		>
			{n}
		</span>
	)
}

const GB = 1024 ** 3
const bytes = (b: number) => (b >= GB ? `${+(b / GB).toFixed(1)} GB` : `${Math.round(b / 1024 ** 2)} MB`)

type Note = { kind: 'todo' | 'exception'; text: string; doneAt: string | null }

const STATE_TEXT: Record<DotTone, string> = {
	ok: 'text-ok-ink',
	warn: 'text-warn-ink',
	err: 'text-err-ink',
	run: 'text-brand',
	off: 'text-ink-3',
}

/** The Apps list. */
export function AppsPage() {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const deps = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const alerts = useQuery(alertsQuery(w.id))
	const trouble = partTrouble(alerts.data ?? [], deps.data ?? [])
	const cut = unreachableServers(alerts.data ?? [])
	const stateOf = (p: Project) => {
		const e = mainEnv(p)
		return appState(e?.services ?? [], trouble, !!e && cut.has(e.serverId))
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
	const needs = list.filter((p) => ['err', 'warn'].includes(stateOf(p).tone))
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
	const query = q.trim().toLowerCase()
	// Apps that need you come first, as in the drawing; the rest keep the API's order.
	const first = (p: Project) => (needs.includes(p) ? 0 : 1)
	const shown = (filter === 'needs' ? needs : filter === 'exc' ? exc : list)
		.slice()
		.sort((a, b) => first(a) - first(b))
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
	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-end justify-between gap-4">
				<div>
					<h1 className="text-title font-semibold tracking-tight">Apps</h1>
					<p className="mt-1.5 text-ink-2">
						{projects.isError
							? `The apps could not be read. ${projects.error.message}`
							: projects.isPending
								? 'Looking at the apps…'
								: `${list.length} ${list.length === 1 ? 'app' : 'apps'}, ${parts} ${parts === 1 ? 'part' : 'parts'}. Each app is everything it needs to run.`}
					</p>
				</div>
				{admin && (
					<Go href={`/${w.id}/new/app`} className={buttonVariants()}>
						<PlusIcon aria-hidden="true" />
						Add an app
					</Go>
				)}
			</header>
			{list.length > 0 && (
				<div className="mt-5.5 flex flex-wrap items-center gap-x-4.5 gap-y-3">
					<label className="flex h-8.5 w-full max-w-70 items-center gap-2 rounded-lg bg-bg px-2.5 text-ink-3 ring-1 ring-line ring-inset focus-within:ring-brand">
						<SearchIcon className="size-4 shrink-0" aria-hidden="true" />
						<input
							type="search"
							aria-label="Find an app or a part"
							placeholder="Find an app or a part"
							value={q}
							onChange={(e) => setQ(e.target.value)}
							className="w-full bg-transparent text-ui text-ink outline-none placeholder:text-ink-3"
						/>
					</label>
					<Seg
						label="Show"
						value={filter}
						onChange={setFilter}
						options={[
							['all', 'All'],
							[
								'needs',
								<>
									Needs you <Count n={needs.length} className="bg-err-soft text-err" />
								</>,
							],
							[
								'exc',
								<>
									Exceptions <Count n={exc.length} className="bg-warn-soft text-warn-ink" />
								</>,
							],
						]}
					/>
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
			<div className="mt-3.5 divide-y divide-line">
				{shown.map((p) => {
					const st = stateOf(p)
					const servers = [...new Set(p.environments.map((e) => e.serverName).filter(Boolean))]
					const d = lastDeploy(p.id)
					const svcs = mainEnv(p)?.services ?? []
					const u = use.get(p.id)
					return (
						<Go
							key={p.id}
							href={`/${w.id}/apps/${p.slug ?? p.id}`}
							className="-mx-3 flex min-h-13 items-center gap-3.5 rounded-xl px-3 py-2.5 transition-colors hover:bg-fill"
						>
							<AppTile name={p.name} />
							<span className="min-w-0 flex-1">
								<span className="flex flex-wrap items-center gap-2.5">
									<b className="font-semibold">{p.name}</b>
									<span
										className={cn(
											'inline-flex items-center gap-1.5 text-ui font-medium',
											STATE_TEXT[st.tone],
										)}
									>
										<Dot tone={st.tone} />
										{st.word}
									</span>
									{(exceptionsOf.get(p.id)?.length ?? 0) > 0 && (
										<span
											title={exceptionsOf.get(p.id)?.[0]?.text}
											className="inline-flex items-center gap-1 rounded-md bg-warn-soft px-1.5 text-tag font-medium text-warn-ink"
										>
											<FlagIcon className="size-3" aria-hidden="true" />
											Exception
										</span>
									)}
									{p.environments.length > 1 && (
										<span className="rounded-md bg-sunken px-1.5 text-tag text-ink-2">
											{p.environments.length} environments
										</span>
									)}
								</span>
								<span className="mt-0.75 flex flex-wrap gap-x-3 gap-y-1 text-note text-ink-3">
									{svcs.map((s) => (
										<span key={s.id} className="inline-flex items-center gap-1.25">
											<PartIcon s={s} />
											{partLabel(s)}
										</span>
									))}
								</span>
							</span>
							<span className="hidden w-28 items-center gap-1.5 text-note text-ink-3 sm:flex">
								{servers.length > 0 && <ServerIcon className="size-3.5 shrink-0" aria-hidden="true" />}
								{servers.join(', ')}
							</span>
							<span className="hidden w-32 text-right text-note text-ink-3 tabular-nums sm:block">
								{u && u.used > 0 && (
									<>
										<b className="font-semibold text-ink">{bytes(u.used)}</b>
										{u.limit > 0 && ` of ${bytes(u.limit)}`}
									</>
								)}
							</span>
							<span className="hidden w-22 text-right text-note text-ink-3 sm:block">
								{d ? ago(d.createdAt) : ''}
							</span>
							<ChevronRightIcon className="size-4 text-ink-3" aria-hidden="true" />
						</Go>
					)
				})}
				{list.length > 0 && shown.length === 0 && (
					<p className="py-6 text-ink-2">
						No app matches.
						{admin && (
							<>
								{' '}
								<Go href={`/${w.id}/new/app`} className="text-brand hover:underline">
									Add one
								</Go>
							</>
						)}
					</p>
				)}
			</div>
		</div>
	)
}
