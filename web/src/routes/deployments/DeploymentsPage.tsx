// Deployments, V7 (redesign/v7 views/lists7.js VIEWS.deployments): a number line,
// then one lined-up table of every deployment, newest first (Show older pages
// back). Each row: its mark, the app, what was deployed, its state, who or what
// started it and when; a row opens the deployment's own page, which holds its
// steps, its log and Cancel. Only the apps the person is in (the API filters).
import { infiniteQueryOptions, useInfiniteQuery } from '@tanstack/react-query'
import { BanIcon, CircleCheckIcon, CircleXIcon, LoaderCircleIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import type { WorkspaceDeployment } from '@/api/apps'
import { api } from '@/api/client'
import { LinedTable } from '@/components/lined-table'
import { Go } from '@/components/link'
import { ListHead } from '@/components/list-head'
import { PageSum } from '@/components/page-sum'
import { Button } from '@/components/ui/button'
import { agoShort, whenExact, zoneName } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion, updateWords } from '@/lib/version'
import { AppTile } from '@/routes/apps/app-header'
import { RollbackTag } from '@/routes/services/rollback'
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
/** The state word of each state, and its ink; "Replaced" is a succeeded one a newer one took over. */
const STATE: Record<Status | 'replaced', { word: string; text: string }> = {
	queued: { word: 'Queued', text: '' },
	running: { word: 'Deploying', text: 'text-brand' },
	waiting: { word: 'Waiting for a choice', text: 'text-warn-ink' },
	succeeded: { word: 'Live', text: 'text-ok-ink' },
	replaced: { word: 'Replaced', text: '' },
	failed: { word: 'Failed', text: 'text-err-ink' },
	cancelled: { word: 'Cancelled', text: '' },
}
/** Who or what started it, in the line's words. */
const HOW: Record<string, string> = {
	git: 'A push',
	ci: 'CI',
	registry: 'A new image',
	watch: 'A new image',
	rollback: 'A rollback',
	promote: 'A promotion',
}
const by = (d: WorkspaceDeployment) =>
	d.trigger === 'dashboard' ? d.startedBy || 'The dashboard' : (HOW[d.trigger] ?? d.trigger)

const isRunning = (d: WorkspaceDeployment) => d.status === 'running' || d.status === 'queued'

/** The mark of a state (redesign/v7 depIcon): a spinner, a cross, a ban, a tick (green when live). */
function Mark({ status }: { status: Status | 'replaced' }) {
	const c = 'size-4.5 shrink-0'
	if (status === 'succeeded') return <CircleCheckIcon className={cn(c, 'text-ok-ink')} aria-hidden="true" />
	if (status === 'failed') return <CircleXIcon className={cn(c, 'text-err-ink')} aria-hidden="true" />
	if (status === 'cancelled') return <BanIcon className={cn(c, 'text-ink-3')} aria-hidden="true" />
	if (status === 'running')
		return <LoaderCircleIcon className={cn(c, 'animate-spin text-brand')} aria-hidden="true" />
	return <CircleCheckIcon className={cn(c, 'text-ink-3')} aria-hidden="true" />
}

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
	// A succeeded deployment is Live until a newer one of the same service succeeds.
	const seen = new Set<string>()
	const replaced = new Set<string>()
	for (const d of deps) {
		if (d.status !== 'succeeded') continue
		if (d.serviceIds.some((s) => seen.has(s))) replaced.add(d.id)
		for (const s of d.serviceIds) seen.add(s)
	}
	const running = deps.filter(isRunning).length
	const today = deps.filter((d) => now - Date.parse(d.createdAt) < 86_400_000).length
	const failed = deps.filter((d) => d.status === 'failed').length
	return (
		<div>
			<ListHead
				title="Deployments"
				lead={`Every app, newest first. Times in your time zone (${zoneName()}).`}
			/>
			<PageSum
				label="The deployments in numbers"
				className="mt-5.5"
				items={[
					{
						label: 'Deploying now',
						value: running,
						tone: running > 0 ? 'text-brand' : undefined,
					},
					{ label: 'Today', value: today },
					{ label: 'Failed', value: failed, tone: failed > 0 ? 'text-err-ink' : undefined },
				]}
			/>
			<div>
				{q.isPending && (
					<p role="status" className="text-ink-2">
						Looking at the deployments…
					</p>
				)}
				{q.isError && (
					<div className="grid justify-items-start gap-3">
						<p className="text-ink-2">The deployments could not be read. {q.error.message}</p>
						<Button size="sm" variant="outline" onClick={() => q.refetch()}>
							Try again
						</Button>
					</div>
				)}
				{q.isSuccess && (
					<LinedTable
						linkRows
						className="mt-5.5"
						label="Deployments"
						rows={deps}
						rowKey={(d) => d.id}
						empty="Nothing has been deployed yet. Add an app, and its first deploy shows here."
						cols={[
							{
								id: 'mark',
								h: '',
								hLabel: 'State',
								w: '22px',
								cell: (d) => <Mark status={replaced.has(d.id) ? 'replaced' : d.status} />,
							},
							{
								id: 'app',
								role: 'name',
								h: 'App',
								w: 'minmax(160px, 1fr)',
								cell: (d) => (
									<Go
										href={`/${w.id}/deployments/${d.id}`}
										className="group flex min-w-0 items-center gap-2.5 text-ink"
									>
										<AppTile name={d.projectName} row />
										<b className="font-semibold group-hover:text-brand">
											{d.environmentProduction ? d.projectName : `${d.projectName} · ${d.environmentName}`}
										</b>
									</Go>
								),
							},
							{
								id: 'version',
								h: 'Version',
								w: 'minmax(200px, 2fr)',
								cell: (d) => {
									// A database's deploy names the part: "PostgreSQL 18", not a bare engine version (#1042 item 7).
									const engine = d.serviceEngines?.[0]
									const version = deployVersion(d)
									const title = d.commitMessage || d.label || (engine ? `${engine} ${version}` : version)
									return (
										<span className="block min-w-0 truncate">
											{d.commit && !updateWords(d) && (
												<span className="font-mono">{d.commit.slice(0, 7)}</span>
											)}{' '}
											{updateWords(d) ?? title} <RollbackTag d={d} />
										</span>
									)
								},
							},
							{
								id: 'state',
								h: 'State',
								w: '120px',
								cell: (d) => {
									const st = STATE[replaced.has(d.id) ? 'replaced' : d.status]
									return (
										<span className={cn('block leading-normal', st.text)}>
											{st.word}
											{d.status === 'running' && (
												<> {took(d.startedAt ?? d.createdAt, new Date(now).toISOString())}</>
											)}
										</span>
									)
								},
							},
							{ id: 'by', h: 'By', w: '110px', cell: (d) => by(d) },
							{
								id: 'when',
								h: 'When',
								w: '110px',
								cell: (d) => (
									<time dateTime={d.createdAt} title={whenExact(d.createdAt)}>
										{agoShort(d.createdAt, now)}
									</time>
								),
							},
						]}
					/>
				)}
				{q.hasNextPage && (
					<Button
						variant="ghost"
						size="sm"
						className="mt-3 -ml-2"
						disabled={q.isFetchingNextPage}
						onClick={() => q.fetchNextPage()}
					>
						Show older
					</Button>
				)}
			</div>
		</div>
	)
}
