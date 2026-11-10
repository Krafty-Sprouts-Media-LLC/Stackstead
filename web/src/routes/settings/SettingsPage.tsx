// Settings, grouped by what they affect (Workspace, Platform, You), from the
// approved design. Only sections that exist are listed; Platform sections are
// for instance admins.
import { Link } from '@tanstack/react-router'
import { useMe } from '@/auth/session'
import { PageHeader, Tag } from '@/components/kit'
import { cn } from '@/lib/utils'
import { useCurrentWorkspace } from '@/workspace'
import { ControlSettings } from './ControlSettings'
import { GitHubSettings } from './GitHub'
import { IntegrationsSettings } from './IntegrationsSettings'
import { MembersSettings } from './MembersSettings'
import { PeopleSettings } from './PeopleSettings'
import { TokensSettings } from './TokensSettings'
import { TwoStepSettings } from './TwoStepSettings'
import { WorkspacesSettings } from './WorkspacesSettings'

/** A settings section key. */
export type SettingsTab =
	| 'members'
	| 'integrations'
	| 'github'
	| 'tokens'
	| 'control'
	| 'people'
	| 'two-step'
	| 'workspaces'

type Item = { key: SettingsTab; label: string; instance?: boolean }

function groups(instanceAdmin: boolean): [string, Item[]][] {
	const g: [string, Item[]][] = [
		[
			'Workspace',
			[
				{ key: 'members', label: 'Members & roles' },
				{ key: 'integrations', label: 'Integrations' },
				{ key: 'github', label: 'GitHub' },
				{ key: 'tokens', label: 'API tokens' },
			],
		],
	]
	if (instanceAdmin)
		g.push([
			'Platform',
			[
				{ key: 'control', label: 'Control server', instance: true },
				{ key: 'people', label: 'People', instance: true },
				{ key: 'workspaces', label: 'Workspaces', instance: true },
			],
		])
	g.push(['You', [{ key: 'two-step', label: 'Two-step sign-in' }]])
	return g
}

/** The settings page, showing section tab. */
export function SettingsPage({ tab }: { tab?: SettingsTab }) {
	const w = useCurrentWorkspace()
	const me = useMe()
	const admin = Boolean(me.data?.user.instanceAdmin)
	const G = groups(admin)
	const items = G.flatMap(([, i]) => i)
	const current = items.find((i) => i.key === tab) ?? (items.find((i) => i.key === 'members') as Item)
	return (
		<>
			<PageHeader
				title="Settings"
				desc="Grouped by what they affect. Settings for a single server live on that server's page."
			/>
			<div className="grid gap-6 lg:grid-cols-[220px_1fr]">
				<nav aria-label="Settings sections" className="space-y-4">
					{G.map(([g, list]) => (
						<div key={g}>
							<p className="mb-1 px-2 text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
								{g}
							</p>
							<div className="flex flex-wrap gap-1 lg:block">
								{list.map((i) => (
									<Link
										key={i.key}
										to="/w/$ws/settings"
										params={{ ws: w.id }}
										search={{ tab: i.key }}
										aria-current={i.key === current.key ? 'page' : undefined}
										className={cn(
											'flex items-center justify-between gap-2 rounded-md px-2 py-1.5 text-[13px]',
											i.key === current.key
												? 'bg-muted font-medium'
												: 'text-muted-foreground hover:bg-muted/60 hover:text-foreground',
										)}
									>
										{i.label}
										{i.instance && <Tag>Instance</Tag>}
									</Link>
								))}
							</div>
						</div>
					))}
				</nav>
				<div className="min-w-0">
					<h2 className="mb-3 text-lg font-semibold">{current.label}</h2>
					{current.key === 'members' && <MembersSettings />}
					{current.key === 'integrations' && <IntegrationsSettings />}
					{current.key === 'github' && <GitHubSettings />}
					{current.key === 'tokens' && <TokensSettings />}
					{current.key === 'control' && <ControlSettings />}
					{current.key === 'people' && <PeopleSettings />}
					{current.key === 'workspaces' && <WorkspacesSettings />}
					{current.key === 'two-step' && <TwoStepSettings />}
				</div>
			</div>
		</>
	)
}
