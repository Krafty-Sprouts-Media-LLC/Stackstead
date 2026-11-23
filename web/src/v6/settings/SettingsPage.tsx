// Settings, v6 (redesign/v6 settings.js, settingsPane): one section at a time,
// with every section the person may open listed beside it, in groups:
// Workspace, Integrations, Platform (instance admins) and You. On a phone the
// list becomes a row that scrolls sideways above the section.
import type { ReactNode } from 'react'
import { useMe } from '@/auth/session'
import { visibleSections } from '@/shell/things'
import { useCurrentWorkspace } from '@/workspace'
import { Go } from '../link'
import { AssistantSettings, PlatformAssistant } from './AssistantSettings'
import { ControlSettings } from './ControlSettings'
import { ControlUpdates } from './ControlUpdates'
import { GitHubSettings } from './GitHub'
import { SettingsHead } from './head'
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

const HEAD: Record<
	Exclude<SettingsSection, 'ai' | 'ai-assistant'>,
	{ title: string; sentence: (ws: string) => string }
> = {
	members: {
		title: 'Members & roles',
		sentence: (ws) => `Who is in ${ws}, what each may do, and who is invited.`,
	},
	tokens: {
		title: 'API tokens',
		sentence: () =>
			'Keys for scripts and CI. Each acts with the rights it was given and shows when it was last used.',
	},
	notifications: {
		title: 'Notifications',
		sentence: () =>
			'Where Stackstead tells you about problems, by email and Telegram. Each channel is used once a test message arrives.',
	},
	git: {
		title: 'Git',
		sentence: () => 'The GitHub account Stackstead builds from, and the repositories it may read.',
	},
	connections: {
		title: 'All connections',
		sentence: () => 'What Stackstead is connected to outside it, and whether each still works.',
	},
	control: {
		title: 'Control server',
		sentence: () => 'The server Stackstead itself runs on: its address, its version and its own settings.',
	},
	installation: {
		title: 'This installation',
		sentence: () =>
			"Everyone who can sign in here, every workspace on this installation, and Stackstead's own backup.",
	},
	account: { title: 'Your account', sentence: () => 'How you sign in.' },
}

/** The sections beside the page. */
function SectionList({ ws, section }: { ws: string; section: SettingsSection }) {
	const w = useCurrentWorkspace()
	const me = useMe()
	const groups = visibleSections('settings', { role: w.role, instanceAdmin: me.data?.user.instanceAdmin })
	return (
		<nav
			aria-label="Settings"
			className="flex shrink-0 gap-1 overflow-x-auto max-lg:-mx-1 max-lg:border-b max-lg:border-line max-lg:pb-2 lg:sticky lg:top-3 lg:grid lg:w-52 lg:content-start lg:gap-0.5 lg:self-start"
		>
			{groups.map((g) => (
				<div key={g.label ?? 'main'} className="contents lg:block lg:not-first:pt-4">
					{g.label && <p className="hidden px-2.5 pb-1 text-note text-ink-3 lg:block">{g.label}</p>}
					{g.items.map((s) => (
						<Go
							key={s.id}
							href={`/w/${ws}/settings/${s.id}`}
							aria-current={s.id === section ? 'page' : undefined}
							className="flex h-8 shrink-0 items-center rounded-lg px-2.5 text-ui whitespace-nowrap text-ink-2 hover:bg-fill-2 hover:text-ink current:bg-fill-2 current:font-medium current:text-ink"
						>
							{s.label}
						</Go>
					))}
				</div>
			))}
		</nav>
	)
}

/** One settings section. */
export function SettingsPage({ section = 'members' }: { section?: SettingsSection }) {
	const w = useCurrentWorkspace()
	const me = useMe()
	let body: ReactNode
	if (section === 'ai') body = <McpConnections />
	else if (section === 'ai-assistant') body = <AssistantSettings />
	else {
		const head = HEAD[section]
		body = (
			<>
				<SettingsHead
					title={head.title}
					sentence={
						section === 'account' && me.data
							? `${head.sentence(w.name)} Signed in as ${me.data.user.email}.`
							: head.sentence(w.name)
					}
				/>
				<div className="grid grid-cols-1 gap-10">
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
	return (
		<div className="mx-auto flex max-w-270 flex-col gap-6 py-3 lg:flex-row lg:gap-10">
			<SectionList ws={w.id} section={section} />
			<div className="min-w-0 flex-1 lg:max-w-200">{body}</div>
		</div>
	)
}
