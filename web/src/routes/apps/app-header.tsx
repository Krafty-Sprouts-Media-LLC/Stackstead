// v6's app header (redesign/v6 VIEWS.app): the app's tile, name and state, its
// address, server and last deploy, and its tabs, every one at the app's own
// address. Every page of an app draws them through apps/AppTop.

import { FlagIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import type { Role } from '@/api/types'
import { Dot } from '@/components/dot'
import { appHue, hueStyle } from '@/components/lane'
import { Go } from '@/components/link'
import { cn } from '@/lib/utils'
import { atLeast } from '@/workspace'

/** The app's tile: its initials on its hue. */
export function AppTile({ name, large }: { name: string; large?: boolean }) {
	const initials =
		name
			.split(/[\s_-]+/)
			.filter(Boolean)
			.slice(0, 2)
			.map((w) => w[0].toUpperCase())
			.join('') || '?'
	return (
		<span
			className={cn(
				'hue-tile grid shrink-0 place-items-center font-semibold tracking-tight',
				large ? 'size-11.5 rounded-xl text-base' : 'size-8.5 rounded-lg text-ui',
			)}
			style={hueStyle(appHue(name))}
			aria-hidden="true"
		>
			{initials}
		</span>
	)
}

/** The app's tabs (redesign/v6 apps.js APP_TABS), each at the app's own address. */
export function AppTabs({
	ws,
	app,
	current,
	memberRole,
	query = '',
	todo = 0,
	exceptions = 0,
	deploying = false,
}: {
	ws: string
	app: string
	/** The tab shown. */
	current: string
	memberRole: Role
	/** The environment shown, as "?env=staging", so every tab keeps it (empty for production). */
	query?: string
	/** What is left to do on the Stackstead way, counted on its tab. */
	todo?: number
	/** How many exceptions the app keeps; a flag on the Stackstead way tab. */
	exceptions?: number
	/** A deploy of the app is running; a dot on the Deployments tab. */
	deploying?: boolean
}) {
	const dev = atLeast(memberRole, 'developer')
	const project = `/${ws}/apps/${app}`
	const all: [id: string, name: string, may: boolean][] = [
		['overview', 'Overview', true],
		['deployments', 'Deployments', true],
		['environments', 'Environments', true],
		['metrics', 'Metrics', true],
		['logs', 'Logs', dev],
		['terminal', 'Terminal', dev],
		['variables', 'Variables', dev],
		['domains', 'Domains', dev],
		['settings', 'Settings', dev],
		['way', 'Stackstead way', true],
	]
	const tabs = all.filter(([, , may]) => may)
	return (
		<nav
			aria-label="App sections"
			className="mt-5 flex gap-1 overflow-x-auto overflow-y-hidden border-b border-line [scrollbar-width:none]"
		>
			{tabs.map(([id, name]) => (
				<Go
					key={id}
					href={`${id === 'overview' ? project : `${project}/${id}`}${query}`}
					aria-current={id === current ? 'page' : undefined}
					className="-mb-px shrink-0 border-b-2 border-transparent px-2.5 py-2.5 text-ui font-medium whitespace-nowrap text-ink-3 hover:text-ink current:border-ink current:text-ink"
				>
					{name}
					{id === 'deployments' && deploying && <Dot tone="run" className="ml-1.5 align-middle" />}
					{id === 'way' && todo > 0 && (
						<span className="ml-1.5 text-note text-ink-3 tabular-nums">{todo}</span>
					)}
					{id === 'way' && exceptions > 0 && (
						<FlagIcon className="ml-1.5 inline size-3.5 text-warn" aria-label="Keeps an exception" />
					)}
				</Go>
			))}
		</nav>
	)
}

/** The header of an app's page. */
export function AppHeader({
	name,
	switcher,
	state,
	description,
	meta,
	actions,
}: {
	name: string
	/** Which environment is shown, in the title (redesign/v6 envSwitch). */
	switcher?: ReactNode
	state: ReactNode
	/** The app's "what" line, shown under the title when given. */
	description?: string
	meta: ReactNode
	actions?: ReactNode
}) {
	return (
		<header className="flex flex-wrap items-start justify-between gap-4">
			<div className="flex min-w-0 items-start gap-3.5">
				<AppTile name={name} large />
				<div className="min-w-0">
					<div className="flex flex-wrap items-center gap-2.5">
						<h1 className="min-w-0 text-title font-semibold tracking-tight break-words">{name}</h1>
						{switcher}
						{state}
					</div>
					{description && <p className="mt-1 text-ui text-ink-2">{description}</p>}
					<div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-ui text-ink-2">{meta}</div>
				</div>
			</div>
			{actions && <div className="flex gap-2">{actions}</div>}
		</header>
	)
}
