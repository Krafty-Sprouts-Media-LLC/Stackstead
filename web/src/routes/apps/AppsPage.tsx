// Apps, v10 (redesign/v10 views.js VIEWS.apps and inventory8, opened with ?now=1): how many there
// are, then one panel with every app the person may see: narrowed by what needs attention, what is
// pinned or what keeps an exception, found by name, part or server, and laid out as a list, cards
// or a map by server. An app is a project; its parts are the services and databases of its
// environments. Limited members get only their apps from the API, so the page shows what it is given.
import { useQueries, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { projectsQuery, workspaceDeploymentsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { overviewQuery } from '@/api/overview'
import { FindBox } from '@/components/find-box'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { PageHead, PanelBar, PanelNote } from '@/components/page-head'
import { Panel } from '@/components/panel'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { Button, buttonVariants } from '@/components/ui/button'
import {
	type AppRow,
	AppsBody,
	type AppsLayout,
	appUse,
	LayoutSwitch,
	serversOf,
} from '@/routes/apps/app-list'
import { partLabel } from '@/routes/apps/app-state'
import { backupNote, mainEnv, partBackups, partTrouble } from '@/routes/apps/trouble'
import { serversQuery } from '@/routes/servers/queries'
import { usePins } from '@/shell/pins'
import { APPS_SHOWN, PinChooser, useSideApps } from '@/shell/side-lists'
import { atLeast, useCurrentWorkspace } from '@/workspace'

type Note = { kind: 'todo' | 'exception'; text: string; doneAt: string | null }
type Scope = 'all' | 'needs' | 'pinned' | 'exc'

/** The Apps list. */
export function AppsPage() {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const deps = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const alerts = useQuery(alertsQuery(w.id))
	const servers = useQuery(serversQuery(w.id))
	const overview = useQuery(overviewQuery(w.id, '1h'))
	const side = useSideApps(w.id)
	const [saved] = usePins(w.id)
	const trouble = partTrouble(alerts.data ?? [], deps.data ?? [])
	const backups = partBackups(alerts.data ?? [])
	const notes = useQueries({
		queries: (projects.data ?? []).map((p) => ({
			queryKey: ['projects', w.id, p.id, 'notes'],
			queryFn: () =>
				api<{ notes: Note[] }>(`/api/v1/workspaces/${w.id}/projects/${p.id}/notes`).then((r) => r.notes),
		})),
	})
	const [scope, setScope] = useState<Scope>('all')
	const [layout, setLayout] = useState<AppsLayout>('list')
	const [q, setQ] = useState('')
	const [pinning, setPinning] = useState(false)
	const list = projects.data ?? []
	const byId = new Map(side.list.map((a) => [a.p.id, a]))
	const use = appUse(overview.data)
	const rows: AppRow[] = list.flatMap((p, i) => {
		const a = byId.get(p.id)
		if (!a) return []
		const parts = mainEnv(p)?.services ?? []
		return [
			{
				side: a,
				href: `/${w.id}/apps/${p.slug ?? p.id}`,
				servers: serversOf(p),
				rpm: overview.data?.appRequests?.[p.id],
				line: overview.data?.appLines?.[p.id],
				last: (deps.data ?? []).find((d) => d.projectId === p.id),
				parts: parts.length,
				memBytes: use.get(p.id)?.mem ?? 0,
				more: {
					parts: parts.map((s) => ({
						id: s.id,
						label: partLabel(s),
						bad: trouble.get(s.id)?.tone === 'err',
					})),
					note: backupNote(parts, backups),
					// An app's exceptions: the notes it keeps about what is not the Stackstead way.
					exception: (notes[i]?.data ?? []).find((n) => n.kind === 'exception')?.text,
					limitBytes: use.get(p.id)?.limit ?? 0,
				},
			},
		]
	})
	const needsYou = (a: AppRow) => ['err', 'warn'].includes(a.side.tone) || !!a.more?.note
	const needs = rows.filter(needsYou)
	const exc = rows.filter((a) => a.more?.exception != null)
	// The same apps the menu pins: those chosen, or its first five until someone chooses.
	const pins = saved ?? side.list.slice(0, APPS_SHOWN).map((a) => a.p.id)
	const pinned = rows.filter((a) => pins.includes(a.side.p.id))
	const query = q.trim().toLowerCase()
	// Apps that need you come first, then the busiest, until a column is chosen.
	const shown = { all: rows, needs, pinned, exc }[scope]
		.filter(
			(a) =>
				!query ||
				[
					a.side.p.name,
					...a.side.p.environments.flatMap((e) => [e.serverName, ...e.services.map((s) => s.name)]),
				]
					.join(' ')
					.toLowerCase()
					.includes(query),
		)
		.sort((a, b) => Number(!needsYou(a)) - Number(!needsYou(b)) || (b.rpm ?? 0) - (a.rpm ?? 0))
	const admin = atLeast(w.role, 'admin')
	const add = admin && (
		<Go href={`/${w.id}/new/app`} data-match="add" className={buttonVariants()}>
			<Glyph name="plus" />
			Add an app
		</Go>
	)
	const parts = list.reduce((t, p) => t + p.environments.reduce((u, e) => u + e.services.length, 0), 0)
	const minute = overview.data ? Math.round(overview.data.lastMinute.requests) : undefined
	const room = new Map(
		(servers.data ?? []).filter((s) => s.roomBytes != null).map((s) => [s.id, s.roomBytes as number]),
	)
	// The map keeps a server that runs one of the apps shown, and an empty one while nothing narrows the list.
	const narrowed = scope !== 'all' || !!query
	const onMap = (servers.data ?? []).filter(
		(s) => !narrowed || shown.some((a) => a.side.p.environments.some((e) => e.serverId === s.id)),
	)
	const count = (n: number, tone: 'err' | 'warn') =>
		n > 0 && (
			<Tag mini className={tone === 'err' ? 'bg-err-soft text-err-ink' : 'bg-warn-soft text-warn-ink'}>
				{n}
			</Tag>
		)
	return (
		<div className="@container/page tracking-body">
			<PageHead title="Apps" count={projects.isSuccess ? list.length : undefined}>
				<div className="flex items-center gap-2">
					{list.length > 0 && (
						<Button variant="outline" onClick={() => setPinning(true)} data-match="pins-btn">
							<Glyph name="pin" size="sm" />
							<span className="max-sm:sr-only">Manage pins</span>
						</Button>
					)}
					{add}
				</div>
			</PageHead>
			<PinChooser ws={w.id} open={pinning} onOpenChange={setPinning} />
			{projects.isPending ? (
				<Panel label="Apps">
					<p role="status" className="px-3.75 py-6.25 text-center text-ink-3">
						Looking at the apps…
					</p>
				</Panel>
			) : projects.isError ? (
				<Panel label="Apps" className="flex flex-wrap items-center gap-3 px-5.5 py-5 @max-dash-m/page:px-4">
					<p className="text-ink-2">The apps could not be read. {projects.error.message}</p>
					<Button size="sm" variant="outline" onClick={() => projects.refetch()}>
						Try again
					</Button>
				</Panel>
			) : list.length === 0 ? (
				<Panel label="No apps yet" className="px-6 py-10 text-center">
					<p className="font-name">No apps yet</p>
					<p className="mx-auto mt-1 max-w-110 text-ink-2">
						An app is everything one product needs to run: its code, its databases, its addresses. Stackstead
						reads its repository and proposes the rest.
					</p>
					{add && <div className="mt-4">{add}</div>}
				</Panel>
			) : (
				<Panel label="Apps" match="inventory" className="overflow-hidden">
					<PanelBar match="inventory-head">
						<Seg
							label="Show"
							value={scope}
							onChange={setScope}
							small
							options={[
								['all', 'All'],
								['needs', <>Needs attention {count(needs.length, 'err')}</>],
								['pinned', 'Pinned'],
								['exc', <>Exceptions {count(exc.length, 'warn')}</>],
							]}
						/>
						<div className="flex min-w-0 items-center gap-3.75 @max-perf-s:w-full @max-perf-s:gap-2">
							<FindBox
								label="Find an app, a part or a server"
								placeholder="Find an app or server"
								value={q}
								onChange={setQ}
								className="w-49 @max-perf-s:w-auto @max-perf-s:flex-1"
							/>
							<LayoutSwitch value={layout} onChange={setLayout} />
						</div>
					</PanelBar>
					{shown.length === 0 ? (
						<PanelNote>
							No apps match these filters.
							{admin && (
								<>
									{' '}
									<Go href={`/${w.id}/new/app`} className="text-brand hover:underline">
										Add one
									</Go>
								</>
							)}
						</PanelNote>
					) : (
						<AppsBody
							ws={w.id}
							apps={shown}
							layout={layout}
							servers={onMap}
							room={room}
							saturated={(deps.data?.length ?? 0) >= 50}
							canAddApp={admin}
							full
						/>
					)}
					<footer
						data-match="sum"
						className="border-t border-line px-5.5 py-3 text-note text-ink-3 @max-dash-m/page:px-4"
					>
						{parts} {parts === 1 ? 'part' : 'parts'}
						{minute != null &&
							` · ${minute.toLocaleString('en-US')} ${minute === 1 ? 'request' : 'requests'} in the last minute`}
					</footer>
				</Panel>
			)}
		</div>
	)
}
