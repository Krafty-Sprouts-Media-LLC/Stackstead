// v6's app header (redesign/v6 VIEWS.app): the app's tile, name and state, its
// address, server and last deploy, and its tabs. Overview is v6; the tabs not
// rebuilt yet open today's pages of the app's main part (its first part with
// an address, else its first app part) or of the project, and turn v6 one
// release at a time.
import type { ReactNode } from 'react'
import type { Role } from '@/api/types'
import { cn } from '@/lib/utils'
import { atLeast } from '@/workspace'
import { appHue, hueStyle } from '../lane'
import { Go } from '../link'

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
				'v6-hue-tile grid shrink-0 place-items-center font-semibold tracking-tight',
				large ? 'size-11.5 rounded-xl text-base' : 'size-8.5 rounded-lg text-ui',
			)}
			style={hueStyle(appHue(name))}
			aria-hidden="true"
		>
			{initials}
		</span>
	)
}

/** The app's tabs. */
export function AppTabs({
	ws,
	app,
	main,
	current,
	memberRole,
}: {
	ws: string
	app: string
	main?: string
	/** The tab shown: the Overview, or one of the app's own sections. */
	current: 'overview' | 'variables' | 'backups' | 'settings'
	memberRole: Role
}) {
	const dev = atLeast(memberRole, 'developer')
	const part = main ? `/w/${ws}/services/${main}` : undefined
	const project = `/w/${ws}/projects/${app}`
	const tabs: [string, string | undefined, boolean][] = [
		['Overview', project, true],
		['Deployments', part && `${part}/deployments`, true],
		['Metrics', part && `${part}/metrics`, true],
		['Logs', part && `${part}/logs`, dev],
		['Variables', `${project}/variables`, dev],
		['Domains', part && `${part}/domains`, dev],
		['Backups', `${project}/backups`, true],
		['Settings', `${project}/settings`, dev],
	]
	return (
		<nav
			aria-label="App sections"
			className="mt-5 flex gap-1 overflow-x-auto overflow-y-hidden border-b border-line"
		>
			{tabs
				.filter(([, href, may]) => href && may)
				.map(([name, href]) => (
					<Go
						key={name}
						href={href as string}
						aria-current={name.toLowerCase() === current ? 'page' : undefined}
						className="-mb-px shrink-0 border-b-2 border-transparent px-2.5 py-2.5 text-ui font-medium whitespace-nowrap text-ink-3 hover:text-ink current:border-ink current:text-ink"
					>
						{name}
					</Go>
				))}
		</nav>
	)
}

/** The header of an app's page. */
export function AppHeader({
	name,
	state,
	meta,
	actions,
}: {
	name: string
	state: ReactNode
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
						{state}
					</div>
					<div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-ui text-ink-2">{meta}</div>
				</div>
			</div>
			{actions && <div className="flex gap-2">{actions}</div>}
		</header>
	)
}
