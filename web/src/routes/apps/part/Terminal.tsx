// An app's Terminal, v10 (redesign/v10 interiors.js tabTerminal7 over v7's tools7.js): the app's parts
// on its server as buttons in a row with their state and what opens in each (a shell, psql or
// redis-cli; a stopped part cannot be chosen), the terminal under them, with Copy 1, Copy 2 for a part
// that runs several copies, then quick commands for that kind of part (one press types one at the
// prompt, it does not run) and what is kept. The part chosen is kept in the address as ?part=. Parts
// off the server (R2) are not listed: there is nothing to open a shell in.
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useRef, useState } from 'react'
import { appMapQuery, type MapPart } from '@/api/app-map'
import { type Environment, type Project, serviceQuery } from '@/api/apps'
import { insideTablesQuery } from '@/api/inside'
import { Dot } from '@/components/dot'
import { Empty } from '@/components/empty'
import { Glyph, type GlyphName } from '@/components/glyph'
import { PlaceButton, Places, QuickCommands, type Try } from '@/components/places'
import { Seg } from '@/components/seg'
import { TerminalBox } from '@/components/terminal/Terminal'
import type { Opened } from '@/components/terminal/useTerminal'
import { partState } from '@/routes/apps/parts-map'
import { useCurrentWorkspace } from '@/workspace'

/** What opens in a part: its database's client, or a shell. */
export function opens(p: Pick<MapPart, 'role' | 'engine'>) {
	if (p.role === 'database' && p.engine === 'mariadb') return 'mariadb'
	if (p.role === 'database' && p.engine === 'mysql') return 'mysql'
	if (p.role === 'database' && p.engine === 'clickhouse') return 'clickhouse-client'
	return p.role === 'database' ? 'psql' : p.role === 'cache' ? 'redis-cli' : 'shell'
}

/** The drawing's icon for what a part does (redesign/v7 partIcon). */
export function partGlyph(p: Pick<MapPart, 'role' | 'outside'>): GlyphName {
	const by: Record<MapPart['role'], GlyphName> = {
		web: 'globe',
		worker: 'cog',
		database: 'database',
		cache: 'zap',
		search: 'search',
		files: p.outside ? 'cloud' : 'files',
		job: 'clock',
		proxy: 'proxy',
	}
	return by[p.role] ?? 'box'
}

/** A part a shell can open in: it has run, and it is not stopped. */
const canOpen = (p: MapPart) => p.status !== 'stopped' && p.status !== 'paused' && p.status !== 'new'

/**
 * The commands to try for a part (redesign/v7 T7_TRY): a database's tables,
 * databases and the rows of one of its tables; a cache's memory, keys and
 * whether it answers; otherwise what runs, memory, disk, variables, and the
 * part's own health check when it answers one over HTTP.
 */
export function triesFor(p: MapPart, table: string | undefined, health: string | undefined): Try[] {
	if (p.role === 'database' && p.engine === 'clickhouse')
		return [
			{ command: 'show tables;', what: 'Its tables' },
			{ command: 'show databases;', what: 'Its databases' },
			...(table ? [{ command: `select count() from ${table};`, what: `Rows in ${table}` }] : []),
		]
	if (p.role === 'database' && (p.engine === 'mariadb' || p.engine === 'mysql'))
		return [
			{ command: 'show tables;', what: 'Its tables' },
			{ command: 'show databases;', what: 'Its databases' },
			...(table ? [{ command: `select count(*) from ${table};`, what: `Rows in ${table}` }] : []),
		]
	if (p.role === 'database')
		return [
			{ command: '\\dt', what: 'Its tables' },
			{ command: '\\l', what: 'Its databases' },
			...(table ? [{ command: `select count(*) from ${table};`, what: `Rows in ${table}` }] : []),
		]
	if (p.role === 'cache')
		return [
			{ command: 'info memory', what: 'Memory it uses' },
			{ command: 'keys *', what: 'Its keys' },
			{ command: 'ping', what: 'Is it answering' },
		]
	return [
		{ command: 'ps', what: 'What is running' },
		{ command: 'free -m', what: 'Memory, against its limit' },
		{ command: 'df -h', what: 'Disk on the server' },
		{ command: 'env', what: 'Its variables, secrets hidden' },
		...(p.role === 'web' && health ? [{ command: `curl ${health}`, what: 'Its health check' }] : []),
	]
}

/** The tab for env of app p; part is the name in the address. */
export function TerminalTab({
	p,
	env,
	part,
	href,
}: {
	p: Project
	env: Environment | undefined
	part?: string
	/** The tab's address, without ?part=. */
	href: string
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const map = useQuery(appMapQuery(w.id, p.id, env?.id))
	const parts = (map.data?.parts ?? []).filter((x) => !x.outside)
	const open = parts.filter(canOpen)
	const chosen = open.find((x) => x.name === part || x.id === part) ?? open[0]
	const [copies, setCopies] = useState<Record<string, number>>({})
	const type = useRef<((text: string) => void) | null>(null)
	const svc = useQuery({ ...serviceQuery(w.id, chosen?.id ?? ''), enabled: chosen?.role === 'web' })
	const tables = useQuery({
		...insideTablesQuery(w.id, chosen?.id ?? ''),
		// Only psql can list tables; the server refuses it for MariaDB and MySQL (#1463).
		enabled: chosen?.role === 'database' && opens(chosen) === 'psql',
		retry: false,
	})

	if (!env || map.isError)
		return (
			<Empty title="Nothing is running" text="Nothing is running, so there is nothing to open a shell in." />
		)
	if (map.isPending)
		return (
			<p role="status" className="text-ink-2">
				Looking at its parts…
			</p>
		)
	if (!chosen)
		return (
			<Empty title="Nothing is running" text="Nothing is running, so there is nothing to open a shell in." />
		)

	const go = (name: string) => {
		const u = new URL(href, 'http://x')
		u.searchParams.set('part', name)
		navigate({ href: `${u.pathname}${u.search}` })
	}
	const set = svc.data?.liveSettings ?? svc.data?.settings
	const health =
		set?.health.kind === 'http'
			? `localhost:${set.health.port || set.port || 80}${set.health.path ?? '/'}`
			: undefined
	const tries = triesFor(chosen, tables.data?.tables[0]?.name, health)
	const shell = opens(chosen) === 'shell'
	const of = Math.max(1, chosen.replicas)
	const copy = Math.min(copies[chosen.id] ?? 1, of)
	const query = new URLSearchParams({
		app: p.id,
		env: env.id,
		part: chosen.name,
		...(of > 1 ? { copy: String(copy) } : {}),
	}).toString()
	// The first, quiet line, in the drawing's words; the part's own client then says its version.
	const version = /^\d+(\.\d+)*/.exec(env.services.find((s) => s.id === chosen.id)?.tag ?? '')?.[0]
	const intro = (o: Opened) => {
		if (chosen.role === 'database' && chosen.engine === 'clickhouse')
			return `clickhouse-client${version ? ` (${version})` : ''}. Connected to ${chosen.name} as ${o.as ?? 'stackstead'}. Type help.`
		if (chosen.role === 'database' && (chosen.engine === 'mariadb' || chosen.engine === 'mysql'))
			return `${chosen.engine}${version ? ` (${version})` : ''}. Connected to ${chosen.name} as ${o.as ?? 'root'}. Type help.`
		if (chosen.role === 'database')
			return `psql${version ? ` (${version})` : ''}. Connected to ${chosen.name} as ${o.as ?? 'its user'}. Type help.`
		if (chosen.role === 'cache') return `redis-cli${version ? ` ${version}` : ''}. Type help.`
		const n = o.of ?? of
		return `A shell inside ${chosen.name}${n > 1 ? `, copy ${o.copy ?? copy} of ${n}` : ''}. Type help.`
	}
	return (
		<div data-v7="terminal" className="grid min-w-0 grid-cols-1 gap-4">
			<Places cap="Connect to">
				{parts.map((x) => (
					<PlaceButton
						key={x.id}
						on={x.id === chosen.id}
						disabled={!canOpen(x)}
						mark={<Dot tone={partState(x).tone} />}
						name={x.name}
						end={canOpen(x) ? opens(x) : 'not running'}
						onClick={() => go(x.name)}
					/>
				))}
			</Places>
			<TerminalBox
				key={query}
				short
				ws={w.id}
				query={query}
				intro={intro}
				label={`Terminal in ${chosen.name}`}
				typeRef={type}
				who={
					<span data-v7="t7-who" className="inline-flex min-w-0 flex-wrap items-center gap-2 text-term-who">
						<Glyph name={partGlyph(chosen)} size="sm" />
						<b className="font-semibold">{chosen.name}</b>
						{of > 1 && (
							<Seg
								label="Copy"
								small
								dark
								value={String(copy)}
								options={Array.from({ length: of }, (_, i) => [String(i + 1), `Copy ${i + 1}`])}
								onChange={(v) => setCopies((c) => ({ ...c, [chosen.id]: Number(v) }))}
							/>
						)}
					</span>
				}
			/>
			{tries.length > 0 && <QuickCommands tries={tries} onTry={(c) => type.current?.(c)} />}
			<p className="px-2 text-fine leading-normal text-ink-3">
				It opens inside the running part on {env.serverName}. Everything typed is in Activity. A command that
				deletes data is stopped and asks first.
				{shell && ' Files changed here are gone at the next deploy.'}
			</p>
		</div>
	)
}
