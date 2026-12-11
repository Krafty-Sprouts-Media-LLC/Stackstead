// Activity, V7 (redesign/v7 views/lists7.js VIEWS.activity): who did what, as
// lined-up rows, newest first, with a switch by person. People, the assistant, MCP clients, GitHub and
// Stackstead itself are listed the same way, so nothing happens behind anyone's
// back. V7 adds a switch by person; Show older pages back.
import { infiniteQueryOptions, useInfiniteQuery } from '@tanstack/react-query'
import { PlugZapIcon, SparklesIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { api } from '@/api/client'
import type { ActivityItem, ActorKind } from '@/api/types'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Glyph } from '@/components/glyph'
import { LinedTable } from '@/components/lined-table'
import { ListHead } from '@/components/list-head'
import { StacksteadTile } from '@/components/mark'
import { Seg } from '@/components/seg'
import { Button } from '@/components/ui/button'
import { when, whenExact, zoneName } from '@/lib/format'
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
	github: <Glyph name="github" size="sm" className="inline" aria-hidden="true" />,
	system: <StacksteadTile className="size-5.5 rounded-chip" />,
}

/** Who did it: a person's initials, or the mark of the assistant, a client, GitHub or Stackstead. */
export function Who({ a }: { a: ActivityItem }) {
	// GitHub's mark sits in the cell as the drawing's does (inline, not centred in a box).
	if (a.actorKind === 'github') return <span>{ICON.github}</span>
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
			className="grid size-5.5 shrink-0 place-items-center rounded-full bg-fill-2 text-avatar font-semibold text-ink"
			aria-hidden="true"
		>
			{initials}
		</span>
	)
}

/** "Renamed the app" after a name reads "renamed the app"; a name or acronym keeps its capital. */
const lower = (s: string) => (/^[A-Z][a-z]/.test(s) ? s[0].toLowerCase() + s.slice(1) : s)

/**
 * The summary with the thing acted on in bold ("started a deploy of <b>Teme</b>"): the first whole-word
 * occurrence of its name. Without a name, or when the summary does not say it, the summary is plain.
 */
export function Said({ summary, thing }: { summary: string; thing?: string }) {
	const at = thing ? wordAt(summary, thing) : -1
	if (!thing || at < 0) return <>{lower(summary)}</>
	const head = summary.slice(0, at)
	return (
		<>
			{at === 0 ? '' : lower(head)}
			<b className="font-medium text-ink">{thing}</b>
			{summary.slice(at + thing.length)}
		</>
	)
}

/** Where name stands in text as a whole word (not inside another word), or -1. */
function wordAt(text: string, name: string): number {
	const word = /[\p{L}\p{N}_-]/u
	for (let i = text.indexOf(name); i >= 0; i = text.indexOf(name, i + 1)) {
		const before = i === 0 ? '' : text[i - 1]
		const after = text[i + name.length] ?? ''
		if (!word.test(before) && !word.test(after)) return i
	}
	return -1
}

/** The Activity page. */
export function ActivityPage() {
	const w = useCurrentWorkspace()
	const me = useMe()
	const q = useInfiniteQuery(activityQuery(w.id))
	const [who, setWho] = useState('all')
	const rows = q.data?.pages.flat() ?? []
	const mine = me.data?.user.email
	const nameOf = (a: ActivityItem) =>
		a.actorKind === 'person' && a.actorLabel === mine ? 'You' : a.actorLabel
	// The people (and others) who did something on the pages read so far, at most five, as the drawing's Seg.
	const people = [...new Set(rows.map((a) => a.actorLabel))].slice(0, 5)
	const shown = who === 'all' ? rows : rows.filter((a) => a.actorLabel === who)
	return (
		<div>
			<ListHead title="Activity" lead={`Who did what. Times in your time zone (${zoneName()}).`} />
			{rows.length > 0 && (
				<div className="mt-5.5 flex flex-wrap items-center gap-2.5">
					<Seg
						small
						label="Who"
						value={who}
						onChange={setWho}
						options={[
							['all', 'Everyone'],
							...people.map((p): [string, string] => [p, p === mine ? 'You' : p]),
						]}
					/>
				</div>
			)}
			<div>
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
					<LinedTable
						label="Activity"
						className="mt-3.5"
						hideHead
						narrowCols="34px minmax(0, 1fr)"
						rows={shown}
						rowKey={(a) => String(a.id)}
						empty="Nothing here from them yet."
						cols={[
							{
								id: 'who',
								h: 'Who',
								w: '34px',
								// On a phone the face stays beside what happened, the time under it (#1779).
								className: '@max-row:col-1 @max-row:row-span-2 @max-row:self-start',
								cell: (a) => <Who a={a} />,
							},
							{
								id: 'what',
								h: 'What',
								w: 'minmax(0, 1fr)',
								className: '@max-row:col-2',
								cell: (a) => (
									<span className="grid min-w-0 gap-0.5 text-ink-2">
										<span>
											<b className="font-medium text-ink">{nameOf(a)}</b>{' '}
											<Said summary={a.summary} thing={a.thing} />
										</span>
										{a.tag && <small className="text-note text-ink-3">{a.tag}</small>}
									</span>
								),
							},
							{
								id: 'when',
								h: 'When',
								w: '150px',
								className:
									'text-right tabular-nums @max-row:col-2 @max-row:text-left @max-row:text-note @max-row:text-ink-3',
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
		</div>
	)
}
