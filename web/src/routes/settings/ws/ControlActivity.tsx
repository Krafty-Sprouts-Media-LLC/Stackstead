// The installation's own Activity (#1331), a tab of the control server's page
// for instance admins (redesign/v10 core/views/ctlact7.js): what
// happened to Stackstead itself rather than to a workspace. Its updates, the
// control server's address, who read or downloaded its log, and its own
// settings. The same rows as the workspace's Activity, with a filter by kind.
import { infiniteQueryOptions, useInfiniteQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { api } from '@/api/client'
import type { ActivityItem } from '@/api/types'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { LinedTable } from '@/components/lined-table'
import { Seg } from '@/components/seg'
import { Button } from '@/components/ui/button'
import { when, whenExact, zoneName } from '@/lib/format'
import { Said, Who } from '@/routes/activity/ActivityPage'

const PAGE = 50

/** The drawing's filters: '' is Everything; the others are the server's kinds. */
type Kind = '' | 'updates' | 'address' | 'logs' | 'settings'

/** The installation's Activity, newest first, one kind or every kind. */
export const instanceActivityQuery = (kind: Kind, limit = PAGE) =>
	infiniteQueryOptions({
		queryKey: ['instance-activity', kind, limit],
		queryFn: ({ pageParam }) => {
			const q = new URLSearchParams({ limit: String(limit) })
			if (kind) q.set('kind', kind)
			if (pageParam) q.set('before', String(pageParam))
			return api<{ items: ActivityItem[] }>(`/api/v1/admin/activity?${q}`).then((r) => r.items)
		},
		initialPageParam: 0,
		getNextPageParam: (last) => (last.length === limit ? last[last.length - 1].id : undefined),
	})

/** The Activity tab. */
export function ControlActivity() {
	const [kind, setKind] = useState<Kind>('')
	const me = useMe()
	const q = useInfiniteQuery(instanceActivityQuery(kind))
	const rows = q.data?.pages.flat() ?? []
	const mine = me.data?.user.email
	const nameOf = (a: ActivityItem) =>
		a.actorKind === 'person' && a.actorLabel === mine ? 'You' : a.actorLabel
	return (
		<div>
			<div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2.5">
				<Seg
					small
					label="Kind"
					value={kind}
					onChange={(v) => setKind(v as Kind)}
					options={[
						['', 'Everything'],
						['updates', 'Updates'],
						['address', 'Address'],
						['logs', 'Log reads'],
						['settings', 'Settings'],
					]}
				/>
				<p className="text-note text-ink-3">
					Only instance admins see this. Times in your time zone ({zoneName()}).
				</p>
			</div>
			{q.isPending ? (
				<p role="status" className="mt-3.5 text-ink-2">
					Looking at what happened…
				</p>
			) : q.isError ? (
				<div className="mt-3.5 grid justify-items-start gap-3">
					<FormError>{q.error.message}</FormError>
					<Button size="sm" variant="outline" onClick={() => q.refetch()}>
						Try again
					</Button>
				</div>
			) : (
				<LinedTable
					label="This installation's Activity"
					className="mt-3.5"
					hideHead
					emptyInside
					rows={rows}
					rowKey={(a) => String(a.id)}
					empty={
						kind
							? 'Nothing of this kind has happened to this installation yet.'
							: 'Nothing has happened to this installation yet.'
					}
					cols={[
						{ id: 'who', h: 'Who', w: '34px', cell: (a) => <Who a={a} /> },
						{
							id: 'what',
							h: 'What',
							w: 'minmax(0, 1fr)',
							cell: (a) => (
								<span className="grid min-w-0 gap-0.5 text-ink-2">
									<span>
										<b className="font-medium text-ink">{nameOf(a)}</b> <Said summary={a.summary} />
									</span>
									{a.tag && <small className="text-note text-ink-3">{a.tag}</small>}
								</span>
							),
						},
						{
							id: 'when',
							h: 'When',
							w: '150px',
							className: 'text-right tabular-nums',
							cell: (a) => (
								<time dateTime={a.at} title={whenExact(a.at)}>
									{when(a.at)}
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
	)
}
