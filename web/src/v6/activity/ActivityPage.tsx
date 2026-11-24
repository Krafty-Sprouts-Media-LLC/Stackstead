// Activity, v6 (redesign/v6 views/more.js VIEWS.activity): who did what, as
// plain lines, newest first. People, the assistant, MCP clients, GitHub and
// Stackstead itself are listed the same way, so nothing happens behind anyone's
// back. No filter (the owner's default, 2026-11-23); Show older pages back.
import { infiniteQueryOptions, useInfiniteQuery } from '@tanstack/react-query'
import { ClockIcon, GitBranchIcon, PlugZapIcon, SparklesIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { api } from '@/api/client'
import type { ActivityItem, ActorKind } from '@/api/types'
import { FormError } from '@/auth/layout'
import { Button } from '@/components/ui/button'
import { when } from '@/lib/format'
import { useCurrentWorkspace } from '@/workspace'

const PAGE = 50

/** Activity pages for one workspace, newest first. */
export const activityQuery = (ws: string, limit = PAGE) =>
	infiniteQueryOptions({
		queryKey: ['activity', ws, 'all', limit],
		queryFn: ({ pageParam }) => {
			const q = new URLSearchParams({ limit: String(limit) })
			if (pageParam) q.set('before', String(pageParam))
			return api<{ items: ActivityItem[] }>(`/api/v1/workspaces/${ws}/activity?${q}`).then((r) => r.items)
		},
		initialPageParam: 0,
		getNextPageParam: (last) => (last.length === limit ? last[last.length - 1].id : undefined),
	})

const ICON: Partial<Record<ActorKind, ReactNode>> = {
	assistant: <SparklesIcon className="size-4 text-brand" aria-hidden="true" />,
	mcp: <PlugZapIcon className="size-4 text-ink-3" aria-hidden="true" />,
	github: <GitBranchIcon className="size-4 text-ink-3" aria-hidden="true" />,
	system: <ClockIcon className="size-4 text-ink-3" aria-hidden="true" />,
}

/** Who did it: a person's initials, or the mark of the assistant, a client, GitHub or Stackstead. */
function Who({ a }: { a: ActivityItem }) {
	const icon = ICON[a.actorKind]
	if (icon) return <span className="grid size-5.5 shrink-0 place-items-center">{icon}</span>
	const initials =
		a.actorLabel
			.split(/[\s@._-]+/)
			.filter(Boolean)
			.slice(0, 2)
			.map((x) => x[0].toUpperCase())
			.join('') || '?'
	return (
		<span
			className="grid size-5.5 shrink-0 place-items-center rounded-full bg-fill-2 text-tag font-semibold text-ink-2"
			aria-hidden="true"
		>
			{initials}
		</span>
	)
}

/** "Renamed the app" after a name reads "renamed the app"; a name or acronym keeps its capital. */
const lower = (s: string) => (/^[A-Z][a-z]/.test(s) ? s[0].toLowerCase() + s.slice(1) : s)

/** The offset of the viewer's time zone: "UTC+1". */
function zone() {
	const m = -new Date().getTimezoneOffset()
	if (m === 0) return 'UTC'
	const h = Math.trunc(Math.abs(m) / 60)
	const r = Math.abs(m) % 60
	return `UTC${m > 0 ? '+' : '−'}${h}${r ? `:${String(r).padStart(2, '0')}` : ''}`
}

/** The Activity page. */
export function ActivityPage() {
	const w = useCurrentWorkspace()
	const q = useInfiniteQuery(activityQuery(w.id))
	const rows = q.data?.pages.flat() ?? []
	return (
		<div className="mx-auto max-w-270 py-3">
			<header>
				<h1 className="text-title font-semibold tracking-tight">Activity</h1>
				<p className="mt-1.5 text-ink-2">Who did what, newest first. Times in your time zone ({zone()}).</p>
			</header>
			<div className="mt-6">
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
				) : rows.length === 0 ? (
					<p className="text-ink-2">Nothing has happened in this workspace yet.</p>
				) : (
					<ul aria-label="Activity" className="divide-y divide-line">
						{rows.map((a) => (
							<li key={a.id} className="flex items-start gap-3 py-3">
								<Who a={a} />
								<div className="min-w-0 flex-1">
									<p>
										<b className="font-medium">{a.actorLabel}</b> {lower(a.summary)}
									</p>
									{a.tag && <p className="text-note text-ink-3">{a.tag}</p>}
								</div>
								<span className="text-note whitespace-nowrap text-ink-3">{when(a.at)}</span>
							</li>
						))}
					</ul>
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
