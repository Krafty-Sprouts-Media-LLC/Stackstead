// The column of the app or server on screen, v10 (redesign/v10 navigation.js resource82,
// navigation.css .local82): back to all of them; its name, which switches to another one at the
// same section; its sections, as its page lists them in its tabs (frame-sections.tsx), the setup
// ones under Configuration; then, for a server, the apps on it, and for an app the server it
// runs on, with its parts and its database above. One deployment has its app and the app's other recent ones. The control server has its own
// sections and nothing to switch to.
// Tokens only: src/test/drift.test.ts holds this file to it.
import { useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { type KeyboardEvent, type ReactNode, useMemo, useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { appMapQuery } from '@/api/app-map'
import { type Project, projectsQuery, workspaceDeploymentsQuery } from '@/api/apps'
import { controlInfoQuery } from '@/api/updates'
import { useMe } from '@/auth/session'
import { Dot, type DotTone } from '@/components/dot'
import { FindBox } from '@/components/find-box'
import { type FrameSection, useShownSections, useShownSettings } from '@/components/frame-sections'
import { Glyph } from '@/components/glyph'
import { SettingsMenu } from '@/components/settings-menu'
import { SidePanel } from '@/components/side-panel'
import { agoTiny } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion } from '@/lib/version'
import { AppTile } from '@/routes/apps/app-header'
import { hubOf } from '@/routes/apps/orbit-shape'
import { canLookInside } from '@/routes/apps/part-inspector'
import { fmt, PartIcon, partState, type ShownPart } from '@/routes/apps/parts-map'
import { shownParts } from '@/routes/apps/trouble'
import { pipelineQuery, replacedIds } from '@/routes/deployments/model'
import { serversQuery } from '@/routes/servers/queries'
import { atLeast } from '@/workspace'
import { useSideApps } from './side-lists'
import { HrefLink } from './thing-nav'

/** What the column is about, from the address: an app, a server, one deployment or the control server. */
export type Local =
	| { kind: 'app' | 'server'; id: string; section?: string }
	| { kind: 'deployment'; id: string }
	| { kind: 'control' }
	| { kind: 'workspace' }

/** The column the address asks for, if any. Lists, Add an app and Add a server have none. */
export function localAt(path: string): Local | undefined {
	const [, , area, id, section] = path.split('/')
	if (area === 'apps' && id && id !== 'new') return { kind: 'app', id: decodeURIComponent(id), section }
	if (area === 'servers' && id) return { kind: 'server', id: decodeURIComponent(id), section }
	if (area === 'deployments' && id) return { kind: 'deployment', id: decodeURIComponent(id) }
	if (area === 'control') return { kind: 'control' }
	if (area === 'settings') return { kind: 'workspace' }
	return undefined
}

// redesign/v10 .back82, .switch82, .item82, .local82 h3, .host82.
const EDGE =
	'flex h-16 shrink-0 items-center gap-2.5 border-b border-line px-5 text-more font-back text-ink-2 transition-colors hover:bg-fill hover:text-ink short:h-14.5 shorter:h-13.5 max-page:h-13.75 max-side:pr-12.5'
const ITEM =
	'group mb-0.5 flex min-h-9.5 max-side:min-h-10 w-full items-center gap-2.75 rounded-8 px-2.75 py-1.5 text-left text-ui font-item text-ink-2 transition-colors hover:bg-fill hover:text-ink short:min-h-8.5 shorter:min-h-8 current:relative current:bg-brand-soft current:font-item-on current:text-brand current:before:absolute current:before:left-0 current:before:h-4.25 current:before:w-0.75 current:before:rounded-5 current:before:bg-brand'
const ITEM_NOTE =
	'ml-auto shrink-0 text-tag whitespace-nowrap text-ink-3 tabular-nums group-current:text-brand'
const ITEM_ICON = 'size-4 shrink-0 text-ink-3 group-current:text-brand'
const HEAD =
	'mx-1.5 mt-4.25 mb-1 flex min-h-9 items-center gap-1.75 border-t border-line px-1.25 pt-2.25 pb-1.25 text-cap-s font-semibold tracking-side-cap text-ink-3 uppercase short:mt-2.5'

function Item({ s, count }: { s: FrameSection; count?: number }) {
	return (
		<HrefLink href={s.href} current={s.current} data-v7={s.current ? 'item-on' : 'item'} className={ITEM}>
			<Glyph name={s.icon} className={ITEM_ICON} />
			<span className="min-w-0 flex-1 truncate">{s.name}</span>
			{s.dot && (
				<>
					<Dot tone={s.dot} className="size-1.5" />
					{s.note && <span className="sr-only">{s.note}</span>}
				</>
			)}
			{count != null && count > 0 && <small className={ITEM_NOTE}>{count}</small>}
		</HrefLink>
	)
}

/** A server's mark: its icon on a quiet tile (redesign/v10 serverMark82). */
function ServerMark({ big = false }: { big?: boolean }) {
	return (
		<span
			aria-hidden
			className={cn(
				'grid shrink-0 place-items-center rounded-lg bg-brand-soft text-brand',
				big ? 'size-6.5' : 'size-4.5 rounded-5',
			)}
		>
			<Glyph name="server" className={big ? 'size-4' : 'size-3'} />
		</span>
	)
}

/** Switches to another app or server at the same section (redesign/v10 ACT.switch82). */
function Switcher({
	kind,
	name,
	line,
	options,
}: {
	kind: 'app' | 'server'
	name: string
	/** Which copy is shown, or the server's address. */
	line?: string
	options: { key: string; name: string; line?: string; href: string; here: boolean }[]
}) {
	const [open, setOpen] = useState(false)
	const [q, setQ] = useState('')
	const navigate = useNavigate()
	const shown = options.filter((o) => o.name.toLowerCase().includes(q.trim().toLowerCase()))
	const go = (href: string) => {
		setOpen(false)
		navigate({ href })
	}
	const onKey = (e: KeyboardEvent) => {
		if (e.key === 'Enter' && shown[0]) go(shown[0].href)
	}
	return (
		<>
			<button
				type="button"
				onClick={() => {
					setQ('')
					setOpen(true)
				}}
				aria-haspopup="dialog"
				aria-label={`Switch ${kind}, currently ${name}`}
				data-v7="switch"
				className="mx-2.75 mt-3.5 mb-3.25 flex min-w-0 items-center gap-2.5 rounded-9 border border-line p-2.5 text-switch tracking-switch text-ink shadow-panel transition-colors hover:bg-fill short:my-2.5 short:py-2"
			>
				{kind === 'app' ? <AppTile name={name} small /> : <ServerMark big />}
				<span className="grid min-w-0 flex-1 gap-0.5 text-left">
					<b className="truncate text-sline leading-normal font-item-on">{name}</b>
					{line && <small className="truncate text-fine text-ink-3">{line}</small>}
				</span>
				<Glyph name="expand" className="size-3.75 shrink-0 text-ink-3" />
			</button>
			<SidePanel
				open={open}
				onOpenChange={setOpen}
				icon={kind === 'app' ? 'box' : 'server'}
				context={name}
				title={`Switch ${kind}`}
			>
				{/* Enter opens the first one found. */}
				{/* biome-ignore lint/a11y/noStaticElementInteractions: the key is the find box's own, caught as it bubbles. */}
				<div onKeyDown={onKey}>
					<FindBox label={`Find ${kind}`} value={q} onChange={setQ} className="w-full" tall />
				</div>
				<nav aria-label={`${kind === 'app' ? 'Apps' : 'Servers'}`} className="mt-4">
					{shown.map((o) => (
						<HrefLink
							key={o.key}
							href={o.href}
							current={o.here}
							onPick={() => setOpen(false)}
							className="mb-1 flex min-h-13.25 items-center gap-3.25 rounded-11 border border-transparent px-3 py-2 font-name text-ink hover:bg-fill current:border-brand-edge current:bg-brand-soft"
						>
							{kind === 'app' ? <AppTile name={o.name} pick /> : <ServerMark big />}
							<span className="min-w-0 flex-1 wrap-anywhere">
								{o.name}
								{o.line && <small className="mt-0.75 block text-note font-normal text-ink-3">{o.line}</small>}
							</span>
							{o.here && <Glyph name="check" className="size-4 text-brand" />}
						</HrefLink>
					))}
					{shown.length === 0 && <p className="py-4 text-ink-3">No match. Try a shorter name.</p>}
				</nav>
			</SidePanel>
		</>
	)
}

/** Out of this page: every app or server, or from Settings back to the thing they are for (redesign/v10 .back82). */
function Back({ href, children }: { href: string; children: string }) {
	const { menu } = useShownSettings()
	return (
		<HrefLink href={menu?.back.href ?? href} data-v7="back" className={EDGE}>
			<Glyph name="left" className="size-4 shrink-0" />
			<span className="min-w-0 truncate">{menu?.back.name ?? children}</span>
		</HrefLink>
	)
}

/** The sections, the setup ones under Configuration on an app (redesign/v10 resource82). `after` follows the first ones; `counts` stand beside a section, by its id. */
function Sections({
	app,
	after,
	counts,
}: {
	app: boolean
	after?: ReactNode
	counts?: Record<string, number | undefined>
}) {
	const shown = useShownSections()
	const { menu, pick } = useShownSettings()
	const items = shown?.items ?? []
	const plain = app ? items.filter((s) => !s.setup) : items
	const setup = app ? items.filter((s) => s.setup) : []
	if (menu) return <SettingsMenu menu={menu} onPick={pick} />
	return (
		<>
			{plain.map((s) => (
				<Item key={s.id} s={s} />
			))}
			{after}
			{setup.length > 0 && (
				<h3 data-v7="local-h" className={HEAD}>
					Configuration
				</h3>
			)}
			{setup.map((s) => (
				<Item key={s.id} s={s} count={counts?.[s.id]} />
			))}
		</>
	)
}

/** The section an address names, kept when switching (Overview has none). */
const keepSection = (section?: string) => (section ? `/${section}` : '')

/**
 * The app's parts at the foot of its menu (redesign/v10-refresh navigation.js partList82): each with
 * its state and the memory it uses. Pressing one shows it on the Overview. Manage parts is for those
 * who may change them.
 */
function PartList({
	home,
	q,
	parts,
	manage,
	overview,
	picked,
}: {
	/** The app's own address. */
	home: string
	/** The copy shown, as "env=staging&", when it is not the first. */
	q: string
	parts: ShownPart[]
	manage: boolean
	/** The Overview is on screen: the part it shows is lit. */
	overview: boolean
	picked?: string
}) {
	const here = overview
		? (parts.find((p) => p.id === picked || p.name === picked) ?? hubOf(parts))?.id
		: undefined
	return (
		<>
			<h3 data-v7="parts-h" className={HEAD}>
				Parts <span className="text-mini tracking-normal">{parts.length}</span>
				{manage && (
					<HrefLink
						href={`${home}/settings?${q}sec=parts`}
						aria-label="Manage parts"
						data-tip="Manage parts"
						className="-mr-1 ml-auto p-1 hover:text-brand"
					>
						<Glyph name="sliders" size="sm" />
					</HrefLink>
				)}
			</h3>
			{parts.map((p) => {
				const st = partState(p)
				const word = p.outside ? 'External' : (p.why ?? st.word)
				// Memory while it runs and was measured; else its state in a word.
				const note = p.outside ? 'External' : st.tone === 'ok' && p.memBytes ? fmt(p.memBytes) : st.word
				return (
					<HrefLink
						key={p.id}
						href={`${home}?${q}part=${encodeURIComponent(p.id)}`}
						aria-label={`${p.name}, ${word}`}
						data-tip={`${p.name} · ${word}`}
						data-v7="part-item"
						className={cn(
							ITEM,
							'min-h-8.5 gap-2.25 text-more short:min-h-7.75 shorter:min-h-7.25',
							p.id === here && 'bg-fill font-item-on text-ink',
						)}
					>
						<Dot tone={p.outside ? 'off' : st.tone} className="mx-0.75 size-1.75" />
						<PartIcon role={p.role} className="size-3.75 shrink-0" />
						<span className="min-w-0 flex-1 truncate">{p.name}</span>
						<small className={cn(ITEM_NOTE, !p.outside && st.tone === 'err' && 'text-err-ink')}>{note}</small>
					</HrefLink>
				)
			})}
		</>
	)
}

function AppColumn({ ws, id, section }: { ws: string; id: string; section?: string }) {
	const projects = useQuery({ ...projectsQuery(ws), enabled: !!ws })
	const settings = !!useShownSettings().menu
	const list = projects.data ?? []
	const app = list.find((p) => p.slug === id || p.id === id)
	const env = app?.environments.find((e) => e.production) ?? app?.environments[0]
	const name = app?.name ?? (projects.data ? 'Not found' : '')
	const search = useRouterState({ select: (r) => r.location.search as { env?: string; part?: string } })
	const asked = search.env
	const copy = app?.environments.find((e) => e.name === asked) ?? env
	const shownEnv = copy?.name
	const role = useMe().data?.workspaces.find((x) => x.id === ws || x.uuid === ws || x.slug === ws)?.role
	const dev = !!role && atLeast(role, 'developer')
	const map = useQuery({ ...appMapQuery(ws, app?.id ?? '', copy?.id), enabled: !!ws && !!app && !settings })
	const alerts = useQuery({ ...alertsQuery(ws), enabled: !!ws })
	const deps = useQuery({ ...workspaceDeploymentsQuery(ws, 'limit=50'), enabled: !!ws })
	const parts = shownParts(
		map.data?.parts ?? [],
		alerts.data ?? [],
		deps.data ?? [],
		map.data?.environment?.serverId,
	)
	const home = `/${ws}/apps/${app?.slug ?? app?.id ?? id}`
	const q = asked && copy && copy.id !== env?.id ? `env=${encodeURIComponent(copy.name)}&` : ''
	const db = parts.find((p) => canLookInside(p, dev, role === 'owner'))
	return (
		<>
			<Back href={`/${ws}/apps`}>All apps</Back>
			<Switcher
				kind="app"
				name={name}
				line={shownEnv}
				options={list.map((p: Project) => {
					const slug = p.slug ?? p.id
					const main = p.environments.find((e) => e.production) ?? p.environments[0]
					return {
						key: p.id,
						name: p.name,
						line: main?.serverName,
						href: `/${ws}/apps/${slug}${keepSection(section)}`,
						here: p.id === app?.id,
					}
				})}
			/>
			<nav
				aria-label={`${name || 'App'} menu`}
				className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-2.75 pb-5 scroll-thin"
			>
				<Sections
					app
					// The addresses of this copy, its temporary one included, as the map has them.
					counts={{ domains: parts.reduce((n, p) => n + p.domains.length, 0) }}
					after={
						db && (
							<HrefLink
								href={`${home}?${q}part=${encodeURIComponent(db.id)}&look=1`}
								data-v7="item"
								className={ITEM}
							>
								<Glyph name="database" className={ITEM_ICON} />
								<span className="min-w-0 flex-1 truncate">Database</span>
							</HrefLink>
						)
					}
				/>
				{parts.length > 0 && !settings && (
					<PartList home={home} q={q} parts={parts} manage={dev} overview={!section} picked={search.part} />
				)}
			</nav>
			{env?.serverName && !settings && (
				<HrefLink
					href={`/${ws}/servers/${encodeURIComponent(env.serverName)}`}
					aria-label={`Runs on ${env.serverName}`}
					data-v7="host"
					className={cn(
						EDGE,
						'h-13.5 border-t border-b-0 bg-surface max-side:pr-5 short:h-13.5 shorter:h-11',
					)}
				>
					<ServerMark big />
					<span className="min-w-0 flex-1 truncate">{env.serverName}</span>
					<Glyph name="right" className="size-3.75 shrink-0 text-ink-3" />
				</HrefLink>
			)}
		</>
	)
}

function ServerColumn({ ws, id, section }: { ws: string; id: string; section?: string }) {
	const servers = useQuery({ ...serversQuery(ws), enabled: !!ws })
	const { list: apps } = useSideApps(ws)
	const settings = !!useShownSettings().menu
	const list = servers.data ?? []
	const server = list.find((s) => s.name === id || s.id === id)
	const name = server?.name ?? (servers.data ? id : '')
	const here = useMemo(
		() =>
			server
				? apps.filter((a) =>
						a.p.environments.some((e) => e.serverId === server.id || e.serverName === server.name),
					)
				: [],
		[apps, server],
	)
	return (
		<>
			<Back href={`/${ws}/servers`}>All servers</Back>
			<Switcher
				kind="server"
				name={name}
				line={server?.ip || undefined}
				options={list.map((s) => ({
					key: s.id,
					name: s.name,
					href: `/${ws}/servers/${encodeURIComponent(s.name)}${keepSection(section)}`,
					here: s.id === server?.id,
				}))}
			/>
			<nav
				aria-label={`${name || 'Server'} menu`}
				className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-2.75 pb-5 scroll-thin"
			>
				<Sections app={false} />
				{server && !settings && (
					<>
						<h3 data-v7="local-h" className={HEAD}>
							Hosted apps <span className="text-mini tracking-normal">{here.length}</span>
						</h3>
						{here.map((a) => (
							<HrefLink key={a.p.id} href={`/${ws}/apps/${a.p.slug ?? a.p.id}`} className={ITEM}>
								<AppTile name={a.p.name} tiny />
								<span className="min-w-0 flex-1 truncate">{a.p.name}</span>
								<span role="img" aria-label={a.deploying ? 'Deploying' : a.word}>
									<Dot tone={a.deploying ? 'run' : a.tone} className="size-1.75" />
								</span>
							</HrefLink>
						))}
						{here.length === 0 && <p className="px-2.75 py-2 text-note text-ink-3">No apps on it yet.</p>}
					</>
				)}
			</nav>
		</>
	)
}

/** One deployment: its app, all of the app's deployments, and the recent ones to step between (redesign/v10 deployment82). */
function DeploymentColumn({ ws, id }: { ws: string; id: string }) {
	const dep = useQuery({ ...pipelineQuery(ws, id), enabled: !!ws })
	const projects = useQuery({ ...projectsQuery(ws), enabled: !!ws })
	const recent = useQuery({ ...workspaceDeploymentsQuery(ws, 'limit=50'), enabled: !!ws })
	const app = projects.data?.find((p) => p.id === dep.data?.projectId)
	const home = app && `/${ws}/apps/${app.slug ?? app.id}`
	const env = dep.data?.environmentName
	const q = env && (app?.environments.length ?? 0) > 1 ? `?env=${encodeURIComponent(env)}` : ''
	// The same copy's only: staging's deploys are not production's history.
	const replaced = replacedIds(recent.data ?? [])
	const list = (recent.data ?? [])
		.filter((d) => d.projectId === dep.data?.projectId && d.environmentId === dep.data?.environmentId)
		.slice(0, 15)
	return (
		<>
			<HrefLink href={`/${ws}/deployments`} data-v7="back" className={EDGE}>
				<Glyph name="left" className="size-4 shrink-0" />
				All deployments
			</HrefLink>
			{app && home && (
				<>
					<HrefLink
						href={`${home}${q}`}
						data-v7="switch"
						className="mx-2.75 mt-3.25 mb-1.75 flex min-w-0 items-center gap-2.5 rounded-9 p-2.25 text-switch tracking-switch text-ink transition-colors hover:bg-fill short:mt-2 short:mb-1.5"
					>
						<AppTile name={app.name} small />
						<b className="min-w-0 flex-1 truncate text-left font-switch">{app.name}</b>
						<Glyph name="right" className="size-3.75 shrink-0 text-ink-3" />
					</HrefLink>
					<nav
						aria-label={`${app.name} deployments`}
						className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-2.75 pb-5 scroll-thin"
					>
						<HrefLink href={`${home}/deployments${q}`} data-v7="item" className={ITEM}>
							<Glyph name="rocket" className={ITEM_ICON} />
							<span className="min-w-0 flex-1 truncate">Deployment history</span>
						</HrefLink>
						{list.length > 0 && (
							<h3 data-v7="local-h" className={HEAD}>
								Recent releases
							</h3>
						)}
						{list.map((d) => {
							const [tone, word] = replaced.has(d.id)
								? (['off', 'Replaced'] as const)
								: (DEPLOYED[d.status] ?? (['off', d.status] as const))
							return (
								<HrefLink
									key={d.id}
									href={`/${ws}/deployments/${d.id}`}
									current={d.id === id}
									data-v7="release-item"
									className={ITEM}
								>
									<Dot tone={tone} className="size-1.75" />
									<span className="sr-only">{word}</span>
									<span
										className="min-w-0 flex-1 truncate font-mono text-fine"
										title={d.commitMessage || undefined}
									>
										{deployVersion(d)}
									</span>
									<small className="shrink-0 text-tag font-normal whitespace-nowrap">
										{agoTiny(d.createdAt)}
									</small>
								</HrefLink>
							)
						})}
					</nav>
				</>
			)}
		</>
	)
}

/** How a deployment ended, as a dot and, for a screen reader, a word. */
const DEPLOYED: Record<string, [DotTone, string]> = {
	queued: ['run', 'Queued'],
	running: ['run', 'Deploying'],
	waiting: ['warn', 'Waiting for a choice'],
	succeeded: ['ok', 'Live'],
	failed: ['err', 'Failed'],
	cancelled: ['off', 'Cancelled'],
}

function ControlColumn({ ws }: { ws: string }) {
	const info = useQuery(controlInfoQuery)
	const name = info.data?.name ?? 'Control server'
	return (
		<>
			<Back href={`/${ws}/servers`}>All servers</Back>
			<div className="mx-2.75 mt-3.25 mb-1.75 flex min-w-0 items-center gap-2.5 p-2.25 text-switch font-switch tracking-switch text-ink short:mt-2">
				<ServerMark big />
				<b className="min-w-0 flex-1 truncate font-switch">{name}</b>
			</div>
			<nav
				aria-label="Control server menu"
				className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-2.75 pb-5 scroll-thin"
			>
				<Sections app={false} />
			</nav>
		</>
	)
}

/** The workspace's settings, which have nothing to switch to (the workspace is switched in the top bar). */
function WorkspaceColumn({ ws }: { ws: string }) {
	return (
		<>
			<Back href={`/${ws}`}>Overview</Back>
			<div className="mx-2.75 mt-3.25 mb-1.75 flex min-w-0 items-center gap-2.5 p-2.25 text-switch font-switch tracking-switch text-ink short:mt-2">
				<Glyph name="gear" className="size-4.5 shrink-0" />
				<b className="min-w-0 flex-1 truncate font-switch">Workspace</b>
			</div>
			<nav
				aria-label="Workspace menu"
				className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-2.75 pb-5 scroll-thin"
			>
				<Sections app={false} />
			</nav>
		</>
	)
}

/** The column beside the folded menu, for the app, server or control server on screen. */
export function LocalNav({ ws, local }: { ws: string; local: Local }) {
	const path = useRouterState({ select: (s) => s.location.pathname })
	return (
		<div
			// Stepping between an app's deployments keeps the column, and where it was scrolled.
			key={
				local.kind === 'deployment' || local.kind === 'workspace'
					? local.kind
					: path.split('/').slice(0, 4).join('/')
			}
			data-v7="local"
			className="ml-15.5 flex h-full w-55.5 flex-col border-r border-line bg-surface tracking-body text-ink-2 max-side:w-auto max-side:flex-1"
		>
			{local.kind === 'app' && <AppColumn ws={ws} id={local.id} section={local.section} />}
			{local.kind === 'server' && <ServerColumn ws={ws} id={local.id} section={local.section} />}
			{local.kind === 'deployment' && <DeploymentColumn ws={ws} id={local.id} />}
			{local.kind === 'control' && <ControlColumn ws={ws} />}
			{local.kind === 'workspace' && <WorkspaceColumn ws={ws} />}
		</div>
	)
}
