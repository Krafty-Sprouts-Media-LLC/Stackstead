// Activity: every change in the workspace, who or what made it, and when.
// Changes by the assistant and MCP clients will be listed here exactly like a
// person's, so nothing happens behind anyone's back.
import { infiniteQueryOptions, useInfiniteQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { api } from '@/api/client'
import type { ActivityItem, ActorKind } from '@/api/types'
import { FormError } from '@/auth/layout'
import { PageHeader, Panel, SimpleTable, Tag } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { when } from '@/lib/format'
import { Icon } from '@/lib/icons'
import { useCurrentWorkspace } from '@/workspace'

/** The filters Phase 1 can show: people and the scheduler are the only actors yet. */
export const WHO: [key: 'all' | ActorKind, label: string][] = [
	['all', 'Everything'],
	['person', 'People'],
	['system', 'Scheduled'],
]

const ACTOR_ICON: Record<ActorKind, string> = {
	person: 'ph-user',
	assistant: 'ph-sparkle',
	mcp: 'ph-plugs-connected',
	github: 'ph-github-logo',
	system: 'ph-clock',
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

/** Activity rows as a table (also used on Home). */
export function ActivityTable({ rows, empty }: { rows: ActivityItem[]; empty: ReactNode }) {
	return (
		<SimpleTable
			rows={rows}
			rowKey={(a) => String(a.id)}
			empty={empty}
			cols={[
				{
					id: 'when',
					h: 'When',
					className: 'w-36',
					cell: (a) => <span className="whitespace-nowrap">{when(a.at)}</span>,
				},
				{
					id: 'who',
					h: 'Who',
					cell: (a) => (
						<span className="inline-flex items-center gap-1.5 whitespace-nowrap">
							<Icon name={ACTOR_ICON[a.actorKind] ?? 'ph-user'} className="size-3.5 text-muted-foreground" />
							{a.actorLabel}
						</span>
					),
				},
				{ id: 'what', h: 'What', className: 'whitespace-normal', cell: (a) => a.summary },
				{
					id: 'tag',
					h: <span className="sr-only">Tag</span>,
					cell: (a) => (a.tag ? <Tag>{a.tag}</Tag> : null),
				},
			]}
		/>
	)
}

/** The Activity page. who filters by actor kind (?who=). */
export function ActivityPage({ who }: { who: 'all' | ActorKind }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const q = useInfiniteQuery(activityQuery(w.id, who === 'all' ? undefined : who))
	const rows = q.data?.pages.flat() ?? []
	return (
		<>
			<PageHeader
				title="Activity"
				desc="Every change, who or what made it, and when. Changes by the assistant and by MCP clients will be recorded here exactly like a person's, so nothing happens behind your back."
			/>
			<ToggleGroup
				variant="outline"
				size="sm"
				spacing={0}
				value={[who]}
				onValueChange={(v: string[]) =>
					v[0] &&
					navigate({
						to: '/w/$ws/activity',
						params: { ws: w.id },
						search: v[0] === 'all' ? {} : { who: v[0] as ActorKind },
					})
				}
				aria-label="Filter by who made the change"
				className="mb-3 flex-wrap"
			>
				{WHO.map(([k, l]) => (
					<ToggleGroupItem key={k} value={k}>
						{l}
					</ToggleGroupItem>
				))}
			</ToggleGroup>
			<Panel pad={false}>
				{q.isPending ? (
					<div className="space-y-2 p-4" role="status" aria-label="Loading activity">
						{[0, 1, 2, 3].map((i) => (
							<Skeleton key={i} className="h-7 w-full" />
						))}
					</div>
				) : q.isError ? (
					<div className="space-y-3 p-4">
						<FormError>{q.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => q.refetch()}>
							Try again
						</Button>
					</div>
				) : (
					<ActivityTable
						rows={rows}
						empty={
							who === 'all'
								? 'Nothing has happened in this workspace yet.'
								: 'No activity matches this filter.'
						}
					/>
				)}
			</Panel>
			{q.hasNextPage && (
				<div className="mt-3 flex justify-center">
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
		</>
	)
}
