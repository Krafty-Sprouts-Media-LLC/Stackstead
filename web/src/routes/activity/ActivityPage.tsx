// Activity, v10 (redesign/v10 events.js VIEWS.activity, opened with ?now=1): who did what, a day at
// a time, newest first, found by words, by who did it or by date, each line with the way to what it
// is about. People, the assistant, MCP clients, GitHub and Stackstead itself are listed the same way,
// so nothing happens behind anyone's back. The control server gives a page of lines at a time, so
// the filters look through what has been read, and Show older reads on.
import { infiniteQueryOptions, useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { PlugZapIcon, SparklesIcon } from 'lucide-react'
import { type ReactNode, useEffect, useState } from 'react'
import { projectsQuery } from '@/api/apps'
import { api } from '@/api/client'
import type { ActivityItem, ActorKind } from '@/api/types'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { FindBox } from '@/components/find-box'
import { Glyph, type GlyphName } from '@/components/glyph'
import { StacksteadTile } from '@/components/mark'
import { PageHead, PanelBar, PanelNote } from '@/components/page-head'
import { Jump, Panel, SymbolTile } from '@/components/panel'
import { Button } from '@/components/ui/button'
import { clock, dayHead, dayKey, whenExact, zoneName } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import { serversQuery } from '@/routes/servers/queries'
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

/**
 * Which app a line is about (#2514), as "Blog · scheduler", or "Blog (staging) · scheduler" on a copy
 * that is not production; nothing when the summary names the app itself.
 */
export function aboutApp({ app, summary }: Pick<ActivityItem, 'app' | 'summary'>): string {
	if (!app || (!app.copy && wordAt(summary, app.name) >= 0)) return ''
	const name = app.copy ? `${app.name} (${app.copy})` : app.name
	return app.part && app.part !== app.name ? `${name} · ${app.part}` : name
}

/** What stands for who did it, when it is not about an app or a server (redesign/v10 VIEWS.activity). */
const GLYPH: Record<ActorKind, GlyphName> = {
	person: 'users',
	assistant: 'sparkle',
	mcp: 'link',
	github: 'github',
	system: 'layers',
}

/** Where a line's thing lives now: its mark, and the page that shows it. */
type Place = { app?: string; server?: boolean; href?: string }

/** Finds each line's app or server by the id it names; a thing that is gone has no page. */
function usePlaces(ws: string): (a: ActivityItem) => Place {
	const projects = useQuery(projectsQuery(ws))
	const servers = useQuery(serversQuery(ws))
	const apps = new Map<string, { name: string; href: string }>()
	for (const p of projects.data ?? []) {
		const at = { name: p.name, href: `/${ws}/apps/${p.slug ?? p.id}` }
		apps.set(p.id, at)
		for (const e of p.environments) {
			apps.set(e.id, at)
			for (const s of e.services) apps.set(s.id, at)
		}
	}
	const byServer = new Map((servers.data ?? []).map((s) => [s.id, s.name]))
	return (a) => {
		if (a.targetKind === 'deployment') return { href: `/${ws}/deployments/${a.targetId}` }
		const app = apps.get(a.targetId)
		if (app)
			return { app: app.name, href: a.action.startsWith('deploy') ? `${app.href}/deployments` : app.href }
		const server = byServer.get(a.targetId)
		if (server) return { server: true, href: `/${ws}/servers/${server}` }
		if (['domain', 'uptime-check', 'check', 'checkin'].includes(a.targetKind))
			return { href: `/${ws}/addresses` }
		if (a.targetKind.startsWith('backup-')) return { href: `/${ws}/backups` }
		return {}
	}
}

/** The Activity page. */
export function ActivityPage() {
	const w = useCurrentWorkspace()
	const me = useMe()
	const q = useInfiniteQuery(activityQuery(w.id))
	const placeOf = usePlaces(w.id)
	const [find, setFind] = useState('')
	const [who, setWho] = useState('')
	const [day, setDay] = useState('')
	const rows = q.data?.pages.flat() ?? []
	const mine = me.data?.user.email
	const nameOf = (a: ActivityItem) =>
		a.actorKind === 'person' && a.actorLabel === mine ? 'You' : a.actorLabel
	// Everyone (and everything) that did something on the pages read so far.
	const people = [...new Set(rows.map((a) => a.actorLabel))]
	const query = find.trim().toLowerCase()
	const shown = rows.filter(
		(a) =>
			(!who || a.actorLabel === who) &&
			(!day || dayKey(a.at) === day) &&
			(!query ||
				[nameOf(a), a.actorLabel, a.summary, a.thing, a.tag, a.app?.name, a.app?.copy]
					.join(' ')
					.toLowerCase()
					.includes(query)),
	)
	const narrowed = !!(query || who || day)
	const oldest = rows.at(-1)
	// A day older than the pages read so far: read on until it is reached.
	const { hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } = q
	const behind = !!day && !!oldest && dayKey(oldest.at) >= day && hasNextPage && !isFetchNextPageError
	useEffect(() => {
		if (behind && !isFetchingNextPage) void fetchNextPage()
	}, [behind, isFetchingNextPage, fetchNextPage])
	const days: { head: string; items: ActivityItem[] }[] = []
	for (const a of shown) {
		const head = dayHead(a.at)
		if (days.at(-1)?.head === head) days.at(-1)?.items.push(a)
		else days.push({ head, items: [a] })
	}
	return (
		<div className="@container/page tracking-body">
			<PageHead title="Activity" />
			<Panel label="Activity" match="journal" className="overflow-hidden">
				<PanelBar match="journal-head">
					<div className="flex min-w-0 flex-wrap items-center gap-2 @max-perf-s:w-full">
						<FindBox
							label="Search activity"
							value={find}
							onChange={setFind}
							className="w-49 @max-perf-s:w-full"
						/>
						<select
							aria-label="Filter by person or system"
							value={who}
							onChange={(e) => setWho(e.target.value)}
							className={cn(FIELD, 'max-w-50 truncate @max-perf-s:flex-1')}
						>
							<option value="">Everyone</option>
							{people.map((p) => (
								<option key={p} value={p}>
									{p === mine ? 'You' : p}
								</option>
							))}
						</select>
						<span className="flex items-center gap-1.5 @max-perf-s:flex-1">
							<input
								type="date"
								aria-label="Activity date"
								value={day}
								max={dayKey(new Date().toISOString())}
								onChange={(e) => setDay(e.target.value)}
								className={cn(FIELD, '@max-perf-s:w-full')}
							/>
							{day && (
								<Button size="icon-sm" variant="ghost" aria-label="Clear the date" onClick={() => setDay('')}>
									<Glyph name="x" size="sm" />
								</Button>
							)}
						</span>
					</div>
					<span className="text-note text-ink-3">Times in your time zone ({zoneName()})</span>
				</PanelBar>
				{q.isPending ? (
					<PanelNote status>Looking at what happened…</PanelNote>
				) : q.isError && rows.length === 0 ? (
					<PanelNote>
						<div className="grid justify-items-center gap-3">
							<FormError>{q.error.message}</FormError>
							<Button size="sm" variant="outline" onClick={() => q.refetch()}>
								Try again
							</Button>
						</div>
					</PanelNote>
				) : rows.length === 0 ? (
					<PanelNote>Nothing has happened in this workspace yet.</PanelNote>
				) : shown.length === 0 ? (
					<PanelNote status>
						{behind
							? 'Looking further back…'
							: hasNextPage
								? `Nothing in the newest ${rows.length} matches. Show older to look further back.`
								: 'No matching activity. Try another date or clear your filters.'}
					</PanelNote>
				) : (
					days.map((d) => (
						<section key={d.head} aria-label={d.head}>
							<h2
								data-match="journal-day"
								className="border-t border-line bg-fill px-5.5 py-2.5 text-fine font-name text-ink-2 @max-dash-m/page:px-4"
							>
								{d.head}
							</h2>
							<ul className="m-0 list-none p-0">
								{d.items.map((a) => (
									<Line key={a.id} a={a} name={nameOf(a)} at={placeOf(a)} />
								))}
							</ul>
						</section>
					))
				)}
				{hasNextPage && (
					<footer className="flex flex-wrap items-center justify-between gap-2 border-t border-line px-5.5 py-3 text-note text-ink-3 @max-dash-m/page:px-4">
						<span>{narrowed && `Searched the newest ${rows.length}.`}</span>
						<Button variant="outline" size="sm" disabled={isFetchingNextPage} onClick={() => fetchNextPage()}>
							Show older
						</Button>
					</footer>
				)}
			</Panel>
		</div>
	)
}

/** A field in the bar: as tall as the find box beside it. */
const FIELD =
	'h-9 min-w-0 rounded-lg bg-surface px-2.75 text-more text-ink shadow-edge transition-edge outline-none focus:shadow-focus'

/** One line: when, what it is about, who did what, and the way to it (redesign/v10 .journal8 article). */
function Line({ a, name, at }: { a: ActivityItem; name: string; at: Place }) {
	const about = aboutApp(a)
	const app = at.app ?? a.app?.name
	return (
		<li
			data-match="journal-row"
			className="grid grid-cols-journal items-center gap-3 border-t border-line px-5.5 py-4.25 text-ui wrap-anywhere @max-dash-m/page:px-4 @max-perf-s:grid-cols-journal-s @max-perf-s:gap-x-2.5 @max-perf-s:gap-y-1.5"
		>
			<time
				dateTime={a.at}
				title={whenExact(a.at)}
				className="text-fine text-ink-3 tabular-nums @max-perf-s:col-start-2 @max-perf-s:row-start-2"
			>
				{clock(a.at)}
			</time>
			<span className="grid justify-items-start @max-perf-s:col-start-1 @max-perf-s:row-start-1">
				{app ? (
					<AppTile name={app} mark />
				) : (
					<SymbolTile name={at.server ? 'server' : GLYPH[a.actorKind]} className="@max-perf-s:size-7.5" />
				)}
			</span>
			<div className="min-w-0 text-ink-2 @max-perf-s:col-span-2 @max-perf-s:col-start-2 @max-perf-s:row-start-1">
				<b className="font-name text-ink">{name}</b> <Said summary={a.summary} thing={a.thing} />
				{about && <p className="mt-0.5 text-note text-ink-3">{about}</p>}
				{a.tag && <p className="mt-0.5 text-note text-ink-2">{a.tag}</p>}
			</div>
			{at.href ? (
				<Jump href={at.href} className="@max-perf-s:col-start-3 @max-perf-s:row-start-2">
					Inspect
				</Jump>
			) : (
				<span className="@max-perf-s:hidden" />
			)}
		</li>
	)
}
