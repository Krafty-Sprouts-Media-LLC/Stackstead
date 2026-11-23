// Activity, v6: every change in the workspace, who or what made it, and when.
// Changes by the assistant and MCP clients are listed exactly like a person's,
// so nothing happens behind anyone's back.
import { infiniteQueryOptions, useInfiniteQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { BotIcon, ClockIcon, GitBranchIcon, PlugZapIcon, SparklesIcon, UserIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { api } from '@/api/client'
import type { ActivityItem, ActorKind } from '@/api/types'
import { FormError } from '@/auth/layout'
import { Button } from '@/components/ui/button'
import { when } from '@/lib/format'
import { useCurrentWorkspace } from '@/workspace'
import { Seg } from '../seg'
import { type Col, Table } from '../table'
import { Tag } from '../tag'

/** The filters there is something to show for: people and the scheduler are the only actors yet. */
export const WHO: [key: 'all' | ActorKind, label: string][] = [
	['all', 'Everything'],
	['person', 'People'],
	['system', 'Scheduled'],
]

const ACTOR_ICON: Record<ActorKind, ReactNode> = {
	person: <UserIcon className="size-3.5 text-ink-3" aria-hidden="true" />,
	assistant: <SparklesIcon className="size-3.5 text-ink-3" aria-hidden="true" />,
	mcp: <PlugZapIcon className="size-3.5 text-ink-3" aria-hidden="true" />,
	github: <GitBranchIcon className="size-3.5 text-ink-3" aria-hidden="true" />,
	system: <ClockIcon className="size-3.5 text-ink-3" aria-hidden="true" />,
}

const PAGE = 50

/** Activity pages for one workspace, newest first, optionally one actor kind. */
export const activityQuery = (ws: string, actor?: ActorKind, limit = PAGE) =>
	infiniteQueryOptions({
		queryKey: ['activity', ws, actor ?? 'all', limit],
		queryFn: ({ pageParam }) => {
			const q = new URLSearchParams({ limit: String(limit) })
			if (actor) q.set('actor', actor)
			if (pageParam) q.set('before', String(pageParam))
			return api<{ items: ActivityItem[] }>(`/api/v1/workspaces/${ws}/activity?${q}`).then((r) => r.items)
		},
		initialPageParam: 0,
		getNextPageParam: (last) => (last.length === limit ? last[last.length - 1].id : undefined),
	})

const COLS: Col<ActivityItem>[] = [
	{
		id: 'when',
		h: 'When',
		className: 'w-36',
		cell: (a) => <span className="whitespace-nowrap text-ink-2">{when(a.at)}</span>,
	},
	{
		id: 'who',
		h: 'Who',
		cell: (a) => (
			<span className="inline-flex items-center gap-1.5 whitespace-nowrap">
				{ACTOR_ICON[a.actorKind] ?? <BotIcon className="size-3.5 text-ink-3" aria-hidden="true" />}
				{a.actorLabel}
			</span>
		),
	},
	{ id: 'what', h: 'What', className: 'min-w-60', cell: (a) => a.summary },
	{ id: 'tag', h: <span className="sr-only">Tag</span>, cell: (a) => (a.tag ? <Tag>{a.tag}</Tag> : null) },
]

/** The Activity page. who filters by actor kind (?who=). */
export function ActivityPage({ who }: { who: 'all' | ActorKind }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const q = useInfiniteQuery(activityQuery(w.id, who === 'all' ? undefined : who))
	const rows = q.data?.pages.flat() ?? []
	return (
		<div className="mx-auto max-w-270 py-3">
			<header>
				<h1 className="text-title font-semibold tracking-tight">Activity</h1>
				<p className="mt-1.5 max-w-170 text-ink-2">
					Every change, who or what made it, and when: people, tokens, CI, GitHub and Stackstead itself,
					recorded the same way.
				</p>
			</header>
			<div className="mt-6 mb-4">
				<Seg
					label="Filter by who made the change"
					value={who}
					options={WHO}
					onChange={(v) =>
						navigate({ to: '/w/$ws/activity', params: { ws: w.id }, search: v === 'all' ? {} : { who: v } })
					}
				/>
			</div>
			{q.isPending ? (
				<p role="status" className="text-ink-2">
					Looking at what happened…
				</p>
			) : q.isError ? (
				<div className="grid justify-items-start gap-3">
					<FormError>{q.error.message}</FormError>
					<Button size="sm" variant="outline" onClick={() => q.refetch()}>
						Try again
					</Button>
				</div>
			) : (
				<Table
					label="Activity"
					rows={rows}
					rowKey={(a) => String(a.id)}
					cols={COLS}
					empty={
						who === 'all' ? 'Nothing has happened in this workspace yet.' : 'No activity matches this filter.'
					}
				/>
			)}
			{q.hasNextPage && (
				<div className="mt-4 flex justify-center">
					<Button
						variant="outline"
						size="sm"
						disabled={q.isFetchingNextPage}
						onClick={() => q.fetchNextPage()}
					>
						Show older
					</Button>
				</div>
			)}
		</div>
	)
}
