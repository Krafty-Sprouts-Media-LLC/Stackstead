// Deployments, v10 (redesign/v10 interiors.js VIEWS.deployments and releaseList82, opened with
// ?now=1): one panel with every deployment, newest first (Show older pages back), narrowed to what
// is deploying, live or failed. Each row: the app, what was deployed and who or what started it, its
// commit, its state and when; a row opens the deployment's own page, which holds its steps, its log
// and Cancel. Only the apps the person is in (the API filters).
import { infiniteQueryOptions, useInfiniteQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import type { WorkspaceDeployment } from '@/api/apps'
import { api } from '@/api/client'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { PageHead, PanelNote } from '@/components/page-head'
import { Panel, StateBadge } from '@/components/panel'
import { Seg } from '@/components/seg'
import { Button } from '@/components/ui/button'
import { agoShort, whenExact, zoneName } from '@/lib/format'
import { deployVersion, updateWords } from '@/lib/version'
import { AppTile } from '@/routes/apps/app-header'
import { replacedIds } from '@/routes/deployments/model'
import { RollbackTag } from '@/routes/services/rollback'
import { NewMenu } from '@/shell/new-menu'
import { useCurrentWorkspace } from '@/workspace'

const PAGE = 50

/** The workspace's deployments, newest first, a page at a time ("before" is the last one's start). */
const listQuery = (ws: string) =>
	infiniteQueryOptions({
		queryKey: ['deployments', ws, 'list'],
		queryFn: ({ pageParam }) => {
			const q = new URLSearchParams({ limit: String(PAGE) })
			if (pageParam) q.set('before', pageParam)
			return api<{ deployments: WorkspaceDeployment[] }>(`/api/v1/workspaces/${ws}/deployments?${q}`).then(
				(r) => r.deployments,
			)
		},
		initialPageParam: '',
		getNextPageParam: (last) => (last.length === PAGE ? last[last.length - 1].createdAt : undefined),
		refetchInterval: 10_000,
	})

type Status = WorkspaceDeployment['status']
/** Each state's badge; "Replaced" is a succeeded one a newer one took over. */
const STATE: Record<Status | 'replaced', { word: string; tone: 'ok' | 'warn' | 'err' | 'run' | 'off' }> = {
	queued: { word: 'Queued', tone: 'off' },
	running: { word: 'Deploying', tone: 'run' },
	waiting: { word: 'Waiting for a choice', tone: 'warn' },
	succeeded: { word: 'Live', tone: 'ok' },
	replaced: { word: 'Replaced', tone: 'off' },
	failed: { word: 'Failed', tone: 'err' },
	cancelled: { word: 'Cancelled', tone: 'off' },
}
/** Who or what started it, in the line's words. */
const HOW: Record<string, string> = {
	git: 'A push',
	ci: 'CI',
	registry: 'A new image',
	watch: 'A new image',
	rollback: 'A rollback',
	promote: 'A promotion',
	restore: 'A restore',
	refresh: 'A password refresh',
	preview: 'A pull request',
}
const by = (d: WorkspaceDeployment) =>
	d.trigger === 'dashboard' ? d.startedBy || 'The dashboard' : (HOW[d.trigger] ?? d.trigger)

const isRunning = (d: WorkspaceDeployment) => d.status === 'running' || d.status === 'queued'

/** What the list can be narrowed to (redesign/v10 releaseList82). */
type Scope = 'all' | 'going' | 'live' | 'failed'

/** How long a deploy has run, as the drawing's elapsed clock: "1 min 05 s". */
const took = (a: string | null | undefined, b: string | null | undefined) => {
	if (!a || !b) return ''
	const s = Math.max(0, Math.round((Date.parse(b) - Date.parse(a)) / 1000))
	return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, '0')} s`
}

/** The workspace's deployments. */
export function DeploymentsPage() {
	const w = useCurrentWorkspace()
	const q = useInfiniteQuery(listQuery(w.id))
	const deps = q.data?.pages.flat() ?? []
	// A running deployment ticks its clock; nothing else needs the second.
	const [now, setNow] = useState(() => Date.now())
	const anyRunning = deps.some((d) => d.status === 'running')
	useEffect(() => {
		if (!anyRunning) return
		const t = setInterval(() => setNow(Date.now()), 1000)
		return () => clearInterval(t)
	}, [anyRunning])
	const [scope, setScope] = useState<Scope>('all')
	const replaced = replacedIds(deps)
	const lists: Record<Scope, WorkspaceDeployment[]> = {
		all: deps,
		going: deps.filter(isRunning),
		live: deps.filter((d) => d.status === 'succeeded' && !replaced.has(d.id)),
		failed: deps.filter((d) => d.status === 'failed'),
	}
	const shown = lists[scope]
	const today = deps.filter((d) => now - Date.parse(d.createdAt) < 86_400_000).length
	// The counts are of the pages read so far: "50+" while there are older ones.
	const count = (k: Scope) => `${lists[k].length}${q.hasNextPage ? '+' : ''}`
	return (
		<div className="@container/page tracking-body">
			<PageHead title="Deployments">
				<div className="relative z-4">
					<NewMenu variant="page" />
				</div>
			</PageHead>
			<Panel
				title="All deployments"
				match="history"
				action={
					q.isSuccess && deps.length > 0 ? (
						<Seg
							label="Show"
							value={scope}
							onChange={setScope}
							small
							options={[
								['all', `All · ${count('all')}`],
								['going', `Deploying · ${count('going')}`],
								['live', `Live · ${count('live')}`],
								['failed', `Failed · ${count('failed')}`],
							]}
						/>
					) : undefined
				}
			>
				{q.isPending && <PanelNote status>Looking at the deployments…</PanelNote>}
				{q.isError && (
					<PanelNote>
						<p className="mb-3 text-ink-2">The deployments could not be read. {q.error.message}</p>
						<Button size="sm" variant="outline" onClick={() => q.refetch()}>
							Try again
						</Button>
					</PanelNote>
				)}
				{q.isSuccess && shown.length === 0 && (
					<PanelNote>
						{deps.length === 0
							? 'Nothing has been deployed yet. Add an app, and its first deploy shows here.'
							: q.hasNextPage
								? `None of the newest ${deps.length} deployments match this filter.`
								: 'No deployments match this filter.'}
					</PanelNote>
				)}
				{shown.length > 0 && (
					<ul aria-label="Deployments" className="m-0 list-none p-0">
						{shown.map((d) => (
							<Row key={d.id} d={d} ws={w.id} state={replaced.has(d.id) ? 'replaced' : d.status} now={now} />
						))}
					</ul>
				)}
				{q.isSuccess && deps.length > 0 && (
					<footer
						data-match="sum"
						className="flex flex-wrap items-center justify-between gap-2 border-t border-line px-5.5 py-3 text-note text-ink-3 @max-dash-m/page:px-4"
					>
						<span>
							{today}
							{q.hasNextPage && today === deps.length && '+'} in the last 24 hours. Times in your time zone (
							{zoneName()}).
						</span>
						{q.hasNextPage && (
							<Button
								variant="outline"
								size="sm"
								disabled={q.isFetchingNextPage}
								onClick={() => q.fetchNextPage()}
							>
								Show older
							</Button>
						)}
					</footer>
				)}
			</Panel>
		</div>
	)
}

/** One deployment: its app, what was deployed and who started it, its commit, its state and when. */
function Row({
	d,
	ws,
	state,
	now,
}: {
	d: WorkspaceDeployment
	ws: string
	state: Status | 'replaced'
	now: number
}) {
	const st = STATE[state]
	// A database's deploy names the part: "PostgreSQL 18", not a bare engine version (#1042 item 7).
	const engine = d.serviceEngines?.[0]
	const version = deployVersion(d)
	const what = updateWords(d) ?? (d.commitMessage || d.label || (engine ? `${engine} ${version}` : version))
	return (
		<li
			data-match="history-row"
			className="group relative grid grid-cols-history items-center gap-3 border-t border-line px-5.5 py-3.75 text-more transition-bg hover:bg-fill @max-dash-m/page:px-4 @max-history:grid-cols-history-s @max-history:gap-x-2.5 @max-history:gap-y-1.5"
		>
			<AppTile name={d.projectName} mark />
			<div className="min-w-0">
				{/* The app's name opens the deployment, and its whole row does too. */}
				<Go
					href={`/${ws}/deployments/${d.id}`}
					data-match="history-title"
					className="text-sline font-name wrap-anywhere text-ink group-hover:text-brand after:absolute after:inset-0"
				>
					{d.environmentProduction ? d.projectName : `${d.projectName} · ${d.environmentName}`}
				</Go>
				<p data-match="history-sub" className="mt-0.75 text-fine wrap-anywhere text-ink-3">
					<span className="line-clamp-2">
						{what} · {by(d)}
					</span>
					<RollbackTag d={d} />
				</p>
			</div>
			{d.commit && !updateWords(d) ? (
				<code
					data-match="history-code"
					className="justify-self-start rounded-6 bg-fill px-1.75 py-1 font-mono text-more leading-5 text-ink-2 @max-history:col-start-2"
				>
					{d.commit.slice(0, 7)}
				</code>
			) : (
				<span className="@max-history:hidden" />
			)}
			<StateBadge
				tone={st.tone}
				className="justify-self-start @max-history:col-start-3 @max-history:row-start-1 @max-history:justify-self-end"
			>
				{st.word}
			</StateBadge>
			<time
				dateTime={d.createdAt}
				title={whenExact(d.createdAt)}
				data-match="history-at"
				className="text-right text-ink-2 tabular-nums @max-history:col-start-3 @max-history:text-fine"
			>
				{d.status === 'running'
					? took(d.startedAt ?? d.createdAt, new Date(now).toISOString())
					: agoShort(d.createdAt, now)}
			</time>
			<Glyph name="right" size="sm" className="text-ink-3 @max-history:hidden" />
		</li>
	)
}
