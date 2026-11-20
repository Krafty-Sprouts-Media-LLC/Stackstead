// Settings, one section per address (redesign/v3 members.html, tokens.html,
// git.html, connections.html, server-control.html, the merged "This
// installation", account.html). The sections are in the sidebar
// (shell/things.ts): Workspace, Integrations, Platform (instance admins) and
// You. Only sections that exist are listed.
import { useMe } from '@/auth/session'
import { PageTitle } from '@/components/kit'
import { useCurrentWorkspace } from '@/workspace'
import { AssistantSettings, PlatformAssistant } from './AssistantSettings'
import { ControlSettings } from './ControlSettings'
import { ControlUpdates } from './ControlUpdates'
import { GitHubSettings } from './GitHub'
import { IntegrationsSettings } from './IntegrationsSettings'
import { McpConnections } from './McpConnections'
import { MembersSettings } from './MembersSettings'
import { NotificationsSettings } from './NotificationsSettings'
import { PeopleSettings } from './PeopleSettings'
import { PlatformBackup } from './PlatformBackup'
import { PlatformMcp } from './PlatformMcp'
import { TokensSettings } from './TokensSettings'
import { TwoStepSettings } from './TwoStepSettings'
import { WorkspacesSettings } from './WorkspacesSettings'

/** Settings' old tab names, which old addresses still carry (the router redirects them). */
export type SettingsTab =
	| 'members'
	| 'integrations'
	| 'github'
	| 'tokens'
	| 'control'
	| 'people'
	| 'two-step'
	| 'workspaces'

/** A settings section, as its address names it. */
export type SettingsSection =
	| 'members'
	| 'tokens'
	| 'ai'
	| 'ai-assistant'
	| 'notifications'
	| 'git'
	| 'connections'
	| 'control'
	| 'installation'
	| 'account'

const HEAD: Record<SettingsSection, { kind: string; title: string; sentence: (ws: string) => string }> = {
	members: {
		kind: 'users',
		title: 'Members & roles',
		sentence: (ws) => `Who is in ${ws}, what each may do, and who is invited.`,
	},
	tokens: {
		kind: 'key-round',
		title: 'API tokens',
		sentence: () =>
			'Keys for scripts and CI. Each acts with the rights it was given and shows when it was last used.',
	},
	ai: {
		kind: 'plug-zap',
		title: 'AI clients',
		sentence: () => '',
	},
	notifications: {
		kind: 'bell',
		title: 'Notifications',
		sentence: () =>
			'Where Stackstead tells you about problems, by email and Telegram. Each channel is used once a test message arrives.',
	},
	git: {
		kind: 'git-branch',
		title: 'Git',
		sentence: () => 'The GitHub account Stackstead builds from, and the repositories it may read.',
	},
	connections: {
		kind: 'plug-zap',
		title: 'All connections',
		sentence: () => 'What Stackstead is connected to outside it, and whether each still works.',
	},
	control: {
		kind: 'server',
		title: 'Control server',
		sentence: () => 'The server Stackstead itself runs on: its address, its version and its own settings.',
	},
	installation: {
		kind: 'layout-grid',
		title: 'This installation',
		sentence: () =>
			"Everyone who can sign in here, every workspace on this installation, and Stackstead's own backup.",
	},
	'ai-assistant': {
		kind: 'sparkles',
		title: 'AI assistant',
		sentence: () => 'Ask about what you can see, from any page.',
	},
	account: {
		kind: 'user',
		title: 'Your account',
		sentence: () => 'How you sign in.',
	},
}

/** One settings section. */
export function SettingsPage({ section = 'members' }: { section?: SettingsSection }) {
	const w = useCurrentWorkspace()
	const me = useMe()
	const head = HEAD[section]
	// AI clients has its own title: its state and the workspace switch.
	if (section === 'ai') return <McpConnections />
	if (section === 'ai-assistant') return <AssistantSettings />
	return (
		<>
			<PageTitle
				kind={head.kind}
				title={head.title}
				sentence={
					section === 'account' && me.data
						? `${head.sentence(w.name)} Signed in as ${me.data.user.email}.`
						: head.sentence(w.name)
				}
			/>
			<div className="min-w-0 space-y-5">
				{section === 'members' && <MembersSettings />}
				{section === 'tokens' && <TokensSettings />}
				{section === 'notifications' && <NotificationsSettings ws={w.id} />}
				{section === 'git' && <GitHubSettings />}
				{section === 'connections' && <IntegrationsSettings />}
				{section === 'control' && (
					<>
						<ControlSettings />
						<ControlUpdates />
					</>
				)}
				{section === 'installation' && (
					<>
						<PeopleSettings />
						<WorkspacesSettings />
						<PlatformBackup />
						<PlatformMcp />
						<PlatformAssistant />
					</>
				)}
				{section === 'account' && <TwoStepSettings />}
			</div>
		</>
	)
}
