// Find anything (the v6 drawing app.js palette, ruling 2026-11-26): Ctrl K or the
// sidebar's button. With nothing typed: Go to (the pages) and Do (Add an app,
// Add a server, the colours, Ask the assistant). Typing (2 letters, after a
// short pause): Apps, Parts and Servers that match, then Go to, Do, and Ask the
// assistant when few match. A whole commit, address or server name opens its
// thing at once. Tab on a part shows what you can do with it: its tabs and
// Deploy, never Delete. Nothing found says "Nothing called that.". A Logs group
// from 3 characters runs a workspace log search only when chosen.
import { queryOptions, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { SearchIcon } from 'lucide-react'
import { type KeyboardEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { projectsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { type MissingServer, searchWorkspaceLogs, type WorkspaceLogHit } from '@/api/observe'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { Dot } from '@/components/dot'
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog'
import { ago } from '@/lib/format'
import { Icon } from '@/lib/icons'
import { useTheme } from '@/lib/theme'
import { cn } from '@/lib/utils'
import { partHref } from '@/routes/apps/PartChoice'
import { dot } from '@/routes/apps/part/tone'
import { serviceTone } from '@/routes/projects/queries'
import { useWorkspace } from '@/workspace'

/** One thing the workspace search found. */
interface Found {
	id: string
	label: string
	hint: string
	state?: string
	to: string
}

/** What GET /workspaces/{ws}/search answers. */
interface SearchAnswer {
	query: string
	exact?: { kind: string; id: string; to: string }
	groups: { kind: string; total: number; items: Found[] }[]
	looked: Record<string, number>
}

const searchQuery = (ws: string, q: string) =>
	queryOptions({
		queryKey: ['search', ws, q],
		queryFn: () => api<SearchAnswer>(`/api/v1/workspaces/${ws}/search?q=${encodeURIComponent(q)}`),
		staleTime: 10_000,
	})

/** What an ID, or a name met on a server, is (#2493): before everything else. */
const BY_ID = 'By its ID'

/** Found kinds, as v6 names them: an app, a part (a database is a part too), a server. */
const GROUP: Record<string, [label: string, icon: string]> = {
	ids: [BY_ID, 'box'],
	projects: ['Apps', 'apps'],
	services: ['Parts', 'box'],
	databases: ['Parts', 'database'],
	servers: ['Servers', 'server'],
	addresses: ['Addresses', 'globe'],
	deployments: ['Deployments', 'git-branch'],
	people: ['People', 'users'],
	variables: ['Variables', 'braces'],
}
const GROUP_ORDER = ['Apps', 'Parts', 'Servers']

/** The pages in Go to, in the sidebar's order (v6 app.js palette). */
const PAGES: [label: string, to: string, icon: string][] = [
	['Overview', '', 'house'],
	['Apps', '/apps', 'box'],
	['Deployments', '/deployments', 'rocket'],
	['Servers', '/servers', 'server'],
	['Backups', '/backups', 'shield-check'],
	['Alerts', '/alerts', 'bell'],
	['Addresses', '/addresses', 'globe'],
	['Activity', '/activity', 'list-checks'],
	['Settings', '/settings', 'settings'],
]

/** A row the keyboard can move to. */
interface Option {
	key: string
	group: string
	icon: string
	label: string
	hint?: string
	state?: string
	href: string
	/** A service: Tab shows what you can do with it. */
	service?: { id: string; name: string }
	/** Run instead of opening href (Search logs in every app). */
	run?: () => void
	/** Show an Open control that navigates to href. */
	open?: boolean
}

/** "⌘K" on a Mac, "Ctrl K" elsewhere. */
export const shortcutLabel = () =>
	typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘K' : 'Ctrl K'

/** The search box, open when open is true. */
export function SearchDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent
				showCloseButton={false}
				className="top-1/6 translate-y-0 gap-0 overflow-hidden p-0 sm:max-w-xl"
			>
				<DialogTitle className="sr-only">Find anything</DialogTitle>
				{open && <Box close={() => onOpenChange(false)} />}
			</DialogContent>
		</Dialog>
	)
}

function Box({ close }: { close: () => void }) {
	const ws = useWorkspace()
	const id = ws?.id ?? ''
	const navigate = useNavigate()
	const qc = useQueryClient()
	const [q, setQ] = useState('')
	const [typed, setTyped] = useState('')
	const [active, setActive] = useState(0)
	const [chosen, setChosen] = useState<{ id: string; name: string } | null>(null)
	const [logHits, setLogHits] = useState<WorkspaceLogHit[] | null>(null)
	const [logMissing, setLogMissing] = useState<MissingServer[]>([])
	const [logBusy, setLogBusy] = useState(false)
	const [logError, setLogError] = useState('')
	// The arrows or the pointer chose the row: Enter is that row, not the words typed (#2323).
	const [moved, setMoved] = useState(false)
	const logAbort = useRef<AbortController | null>(null)
	const canReadLogs = !!ws && ['developer', 'admin', 'owner'].includes(ws.role)

	useEffect(() => {
		const t = setTimeout(() => setTyped(q.trim()), 200)
		return () => clearTimeout(t)
	}, [q])

	// biome-ignore lint/correctness/useExhaustiveDependencies: clear hits whenever the typed query changes.
	useEffect(() => {
		setLogHits(null)
		setLogMissing([])
		setLogBusy(false)
		setLogError('')
		logAbort.current?.abort()
		logAbort.current = null
	}, [typed])

	useEffect(
		() => () => {
			logAbort.current?.abort()
		},
		[],
	)

	const searching = typed.length >= 2
	const found = useQuery({ ...searchQuery(id, typed), enabled: !!id && searching })
	const projects = useQuery({ ...projectsQuery(id), enabled: !!id })

	const go = (o: Pick<Option, 'href' | 'label' | 'hint'>) => {
		close()
		navigate({ href: o.href })
	}
	const assistant = useOptionalAssistant()
	const { resolvedTheme, setTheme } = useTheme()

	const runWorkspaceLogs = useCallback(() => {
		logAbort.current?.abort()
		const ac = new AbortController()
		logAbort.current = ac
		setLogBusy(true)
		setLogError('')
		setLogHits(null)
		setLogMissing([])
		void searchWorkspaceLogs(id, typed, ac.signal)
			.then((r) => {
				if (ac.signal.aborted) return
				setLogHits(r.hits)
				setLogMissing(r.missing ?? [])
			})
			.catch((e) => {
				if (ac.signal.aborted) return
				setLogError(`The logs could not be searched. ${e instanceof Error ? e.message : 'Try again.'}`)
				setLogHits([])
				setLogMissing([])
			})
			.finally(() => {
				if (!ac.signal.aborted) setLogBusy(false)
			})
	}, [id, typed])

	const groups: { label: string; more?: number; options: Option[]; note?: string }[] = useMemo(() => {
		if (chosen) {
			// A part's places are its app's tabs, with the part chosen.
			const dev = !!ws && ['developer', 'admin', 'owner'].includes(ws.role)
			const tabs: [string, string, boolean][] = [
				['deployments', 'Deployments', true],
				['metrics', 'Metrics', true],
				['logs', 'Logs', dev],
				['variables', 'Variables', dev],
				['domains', 'Addresses', dev],
				['backups', 'Backups', true],
				['settings', 'Settings', dev],
			]
			const options: Option[] = tabs
				.filter(([, , may]) => may)
				.map(([tab, label]) => ({
					key: `go-${tab}`,
					group: 'act',
					icon: 'arrow-right',
					label,
					hint: chosen.name,
					href: partHref(projects.data, id, chosen.id, tab) ?? `/${id}/apps`,
				}))
			if (dev)
				options.push({
					key: 'deploy',
					group: 'act',
					icon: 'rocket',
					label: 'Deploy…',
					hint: 'Opens its deployments, with the Deploy button',
					href: partHref(projects.data, id, chosen.id, 'deployments') ?? `/${id}/apps`,
				})
			return [{ label: `What to do with ${chosen.name}`, options }]
		}
		const low = typed.toLowerCase()
		const goTo: Option[] = PAGES.filter(
			([label, to]) =>
				!searching ||
				label.toLowerCase().includes(low) ||
				// Overview was called Home before v10: its old name still finds it.
				(to === '' && 'home'.startsWith(low)),
		).map(([label, to, icon]) => ({
			key: `page-${to || 'home'}`,
			group: 'goto',
			icon,
			label,
			href: `/${id}${to}`,
		}))
		const doAll: Option[] = [
			{
				key: 'do-app',
				group: 'do',
				icon: 'plus',
				label: 'Add an app',
				hint: 'From a GitHub repository',
				href: `/${id}/new/app`,
			},
			{
				key: 'do-server',
				group: 'do',
				icon: 'server',
				label: 'Add a server',
				hint: 'One command',
				href: `/${id}/new/server`,
			},
			{
				key: 'do-theme',
				group: 'do',
				icon: resolvedTheme === 'dark' ? 'sun' : 'moon',
				label: resolvedTheme === 'dark' ? 'Use light colours' : 'Use dark colours',
				href: '',
				run: () => setTheme(resolvedTheme === 'dark' ? 'light' : 'dark'),
			},
			{
				key: 'do-ask',
				group: 'do',
				icon: 'sparkle',
				label: 'Ask the assistant',
				hint: 'Ctrl J',
				href: '',
				run: () => assistant?.setOpen(true),
			},
		]
		const doOpts = searching ? doAll.filter((o) => o.label.toLowerCase().includes(low)) : doAll
		if (!searching)
			return [
				{ label: 'Go to', options: goTo },
				{ label: 'Do', options: doOpts },
			].filter((g) => g.options.length > 0)

		// Found things by v6's words; the same kind from two lists (services, databases) is one Parts group.
		const merged = new Map<string, { label: string; more: number; options: Option[] }>()
		for (const g of found.data?.groups ?? []) {
			if (g.items.length === 0) continue
			const label = GROUP[g.kind]?.[0] ?? g.kind
			// The palette shows v6's three kinds only; the rest are found by their own pages.
			if (label !== BY_ID && !GROUP_ORDER.includes(label)) continue
			const options: Option[] = g.items.map((it) => ({
				key: `${g.kind}-${it.id}`,
				group: g.kind,
				icon: GROUP[g.kind]?.[1] ?? 'box',
				label: it.label,
				hint: it.hint,
				state: it.state,
				href: it.to,
				service: g.kind === 'services' || g.kind === 'databases' ? { id: it.id, name: it.label } : undefined,
			}))
			const cur = merged.get(label)
			if (cur) {
				cur.options.push(...options)
				cur.more += g.total - g.items.length
			} else merged.set(label, { label, more: g.total - g.items.length, options })
		}
		const byId = merged.get(BY_ID)
		merged.delete(BY_ID)
		const foundGroups = [...merged.values()].sort(
			(x, y) => ((GROUP_ORDER.indexOf(x.label) + 9) % 10) - ((GROUP_ORDER.indexOf(y.label) + 9) % 10),
		)
		const logGroup: { label: string; options: Option[]; note?: string }[] = []
		if (typed.length >= 3 && canReadLogs) {
			const logOpts: Option[] = [
				{
					key: 'logs-run',
					group: 'logs',
					icon: 'scroll',
					label: `Search logs in every app for "${typed}"`,
					hint: logBusy ? 'Searching…' : 'Last 24 hours',
					href: '',
					run: runWorkspaceLogs,
				},
			]
			for (const h of logHits ?? []) {
				const from = h.newestAt
				const logs =
					partHref(projects.data, id, h.part, 'logs') ??
					`/${id}/apps/${encodeURIComponent(h.appSlug)}/logs?part=${encodeURIComponent(h.partName)}`
				const href = `${logs}&q=${encodeURIComponent(typed)}&from=${encodeURIComponent(from)}`
				logOpts.push({
					key: `log-${h.part}`,
					group: 'logs',
					icon: 'scroll',
					label: `${h.app}, ${h.partName}: ${h.matches} line${h.matches === 1 ? '' : 's'}`,
					hint: `newest ${ago(h.newestAt)}`,
					href,
					open: true,
				})
			}
			// Searched and found nothing is said too: a search that failed is never read as that (#2324).
			const note =
				logError ||
				(logMissing.length > 0
					? logMissing
							.map((m) => `${m.name || 'A server'} is not connected; its apps were not searched`)
							.join(' ')
					: logHits?.length === 0
						? 'No line in the last 24 hours has it.'
						: undefined)
			logGroup.push({ label: 'Logs', options: logOpts, note })
		}
		const goToHits = goTo.length > 0 ? [{ label: 'Go to', options: goTo }] : []
		const doHits = doOpts.length > 0 ? [{ label: 'Do', options: doOpts }] : []
		const countSoFar = [...foundGroups, ...logGroup, ...goToHits, ...doHits].reduce(
			(n, g) => n + g.options.length,
			0,
		)
		// Ask the assistant with what was typed, when little else matches (v6 app.js palette).
		const askHits =
			countSoFar < 3
				? [
						{
							label: 'Ask',
							options: [
								{
									key: 'ask',
									group: 'ask',
									icon: 'sparkle',
									label: `Ask the assistant: "${typed}"`,
									href: '',
									run: () => {
										assistant?.setOpen(true)
										void assistant?.ask(typed)
									},
								},
							],
						},
					]
				: []
		return [...(byId ? [byId] : []), ...logGroup, ...foundGroups, ...goToHits, ...doHits, ...askHits]
	}, [
		assistant,
		resolvedTheme,
		setTheme,
		chosen,
		searching,
		found.data,
		projects.data,
		id,
		ws,
		typed,
		canReadLogs,
		logHits,
		logMissing,
		logBusy,
		logError,
		runWorkspaceLogs,
	])

	const flat = groups.flatMap((g) => g.options)
	const current = flat[Math.min(active, flat.length - 1)]

	const pick = (o: Option) => {
		if (o.run) {
			o.run()
			return
		}
		if (o.href) go(o)
	}

	const onKey = async (e: KeyboardEvent<HTMLInputElement>) => {
		if (e.key === 'ArrowDown') {
			e.preventDefault()
			setMoved(true)
			setActive((a) => Math.min(a + 1, flat.length - 1))
		} else if (e.key === 'ArrowUp') {
			e.preventDefault()
			setMoved(true)
			setActive((a) => Math.max(a - 1, 0))
		} else if (e.key === 'Tab' && !chosen && current?.service) {
			e.preventDefault()
			setChosen(current.service)
			setActive(0)
		} else if (e.key === 'Escape' && chosen) {
			e.preventDefault()
			e.stopPropagation()
			setChosen(null)
		} else if (e.key === 'Enter') {
			e.preventDefault()
			const text = q.trim()
			if (!chosen && text.length >= 2 && !(moved && current?.run)) {
				const answer = await qc.fetchQuery(searchQuery(id, text)).catch(() => undefined)
				if (answer?.exact) return go({ href: answer.exact.to, label: text })
				// Typed faster than the pause: what is on screen belongs to older
				// words, so open the first thing these words found, or nothing.
				if (text !== typed) {
					const first = answer?.groups.find((g) => g.items.length > 0)?.items[0]
					if (first) go({ href: first.to, label: first.label, hint: first.hint })
					return
				}
			}
			if (current) pick(current)
		}
	}

	// Nothing found: only the Ask row (and Logs' search, which is always offered) is left.
	// A search that failed says so; it does not say "Nothing called that.".
	const nothing = searching && found.isSuccess && groups.every((g) => g.label === 'Ask' || g.label === 'Logs')
	return (
		<div>
			<div className="flex h-12.5 items-center gap-2.5 border-b px-4">
				<SearchIcon className="size-4.5 shrink-0 text-ink-3" />
				<input
					role="combobox"
					aria-expanded="true"
					aria-controls="find-list"
					aria-label="Find anything"
					// biome-ignore lint/a11y/noAutofocus: the box opens to be typed in.
					autoFocus
					value={q}
					onChange={(e) => {
						setQ(e.target.value)
						setMoved(false)
						setActive(0)
						setChosen(null)
					}}
					onKeyDown={onKey}
					placeholder={
						chosen
							? `What to do with ${chosen.name}…`
							: 'An app, a part, a server, a setting, or something to do'
					}
					className="h-full min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-ink-3"
				/>
				<kbd className="rounded border bg-sunken px-1.5 text-tag text-ink-3">Esc</kbd>
			</div>
			<div id="find-list" role="listbox" aria-label="Results" className="max-h-150 overflow-y-auto p-1.5">
				{searching && found.isError && (
					<p className="px-3 py-6 text-center text-ink-2">Could not search. {found.error.message}</p>
				)}
				{nothing && <p className="px-3 pt-3 pb-1 font-medium text-ink">Nothing called that.</p>}
				{groups.map((g) => (
					// biome-ignore lint/a11y/useSemanticElements: a group of options inside a listbox is ARIA's pattern; a fieldset is for forms.
					<div key={g.label} role="group" aria-label={g.label}>
						<div className="flex items-baseline gap-2 px-2.5 pt-2.5 pb-1 text-note font-semibold text-ink-3">
							{g.label}
						</div>
						{g.options.map((o) => {
							const here = current?.key === o.key
							return (
								<div
									key={o.key}
									role="option"
									aria-selected={here}
									tabIndex={-1}
									onMouseMove={() => {
										setMoved(true)
										setActive(flat.indexOf(o))
									}}
									onClick={() => pick(o)}
									onKeyDown={() => undefined}
									className={cn(
										'flex min-h-9 cursor-pointer items-center gap-2.5 rounded-lg px-2.5 py-1 text-ui',
										here && 'bg-sunken',
									)}
								>
									<Icon name={o.icon} className="size-4 shrink-0 text-ink-3" />
									<b className="max-w-3/5 shrink-0 truncate font-medium" title={o.label}>
										{o.label}
									</b>
									{o.hint && (
										<span className="min-w-0 flex-1 truncate text-left text-note text-ink-3">{o.hint}</span>
									)}
									{o.state && <Dot tone={dot(serviceTone(o.state)[0])} className="ml-auto" />}
									{o.open && o.href && (
										<button
											type="button"
											className="ml-auto shrink-0 text-note font-medium text-ink-2 hover:text-ink"
											onClick={(e) => {
												e.stopPropagation()
												go(o)
											}}
										>
											Open
										</button>
									)}
									{here && o.service && !chosen && (
										<kbd className="ml-1 rounded border bg-surface px-1.5 text-tag text-ink-3">Tab</kbd>
									)}
								</div>
							)
						})}
						{g.note && (
							<p className="px-2.5 pb-1 text-note text-warn-ink" role="status">
								{g.note}
							</p>
						)}
						{g.more != null && g.more > 0 && (
							<p className="px-2.5 pb-1 text-note text-ink-3">{`${g.more} more`}</p>
						)}
					</div>
				))}
			</div>
			<div className="flex items-center gap-3.5 border-t bg-surface px-4 py-2 text-note text-ink-3">
				<span>↑ ↓ move</span>
				<span>Enter open</span>
				<span>{chosen ? 'Esc back to the results' : 'Tab what you can do with a service'}</span>
			</div>
		</div>
	)
}
