// The workspace's Settings (redesign/v10 #/settings): General, People, GitHub, Where alerts go, Mail,
// Assistant, Backups and Your account, one group a page (settings-pane.tsx).
import {
	BellIcon,
	GitBranchIcon,
	MailIcon,
	SettingsIcon,
	ShieldCheckIcon,
	SparklesIcon,
	UserIcon,
	UsersIcon,
} from 'lucide-react'
import type { SettingsSection } from '@/routes/settings/engine'
import { SettingsPane } from '@/routes/settings/settings-pane'
import { useAccount } from '@/routes/settings/ws/Account'
import { useAlertsGo } from '@/routes/settings/ws/AlertsGo'
import { useAssistantLines } from '@/routes/settings/ws/Assistant'
import { useBackupLines } from '@/routes/settings/ws/BackupLines'
import { useGeneral } from '@/routes/settings/ws/General'
import { useGitHubLines } from '@/routes/settings/ws/GitHubLines'
import { useMailLines } from '@/routes/settings/ws/MailLines'
import { People } from '@/routes/settings/ws/People'
import { useCurrentWorkspace } from '@/workspace'

/** The sections, as their addresses name them. */
export const WORKSPACE_SECTIONS = [
	'general',
	'people',
	'github',
	'alerts',
	'mail',
	'assistant',
	'backups',
	'account',
] as const
export type WorkspaceSection = (typeof WORKSPACE_SECTIONS)[number]

/** The workspace's Settings at one section. */
export function WorkspaceSettings({ section }: { section: WorkspaceSection }) {
	const w = useCurrentWorkspace()
	const general = useGeneral()
	const alerts = useAlertsGo()
	const mail = useMailLines()
	const assistant = useAssistantLines()
	const backups = useBackupLines()
	const github = useGitHubLines()
	const account = useAccount()
	// `tip` is what a search says of a group.
	const sections: SettingsSection[] = [
		{
			id: 'general',
			name: 'General',
			icon: SettingsIcon,
			glyph: 'sliders',
			lines: general.lines,
			tip: 'Its name, the address new apps get, and how times are shown.',
		},
		{
			id: 'people',
			name: 'People',
			icon: UsersIcon,
			glyph: 'users',
			custom: <People />,
			tip: 'Who can open this workspace, and what each may do.',
		},
		{
			id: 'github',
			name: 'GitHub',
			icon: GitBranchIcon,
			glyph: 'github',
			lines: github.lines,
			tip: 'The repositories Stackstead can build from.',
		},
		{
			id: 'alerts',
			name: 'Where alerts go',
			icon: BellIcon,
			glyph: 'bell',
			lines: alerts.lines,
			tip: 'Where alerts go, and when they may wake someone.',
		},
		{
			id: 'mail',
			name: 'Mail',
			icon: MailIcon,
			glyph: 'mail',
			lines: mail.lines,
			tip: 'The mail service alerts and invitations go through.',
		},
		{
			id: 'assistant',
			name: 'Assistant',
			icon: SparklesIcon,
			glyph: 'sparkle',
			lines: assistant.lines,
			details: assistant.details,
			tip: 'Which model answers, and what it may do by itself.',
		},
		{
			id: 'backups',
			name: 'Backups',
			icon: ShieldCheckIcon,
			glyph: 'shield',
			lines: backups.lines,
			tip: 'Where every app’s backups are kept, when, and for how long.',
		},
		{
			id: 'account',
			name: 'Your account',
			icon: UserIcon,
			glyph: 'users',
			lines: account.lines,
			tip: 'Yours only: colours, your email, signing in.',
		},
	]
	return (
		<div>
			<SettingsPane
				of={{
					title: 'Workspace settings',
					name: w.name,
					heading: 'Settings',
					back: { name: 'Overview', href: `/${w.id}` },
				}}
				sections={sections}
				current={section}
				hrefFor={(id) => `/${w.id}/settings/${id}`}
			/>
			{general.dialogs}
			{alerts.dialogs}
			{mail.dialogs}
			{assistant.dialogs}
			{backups.dialogs}
			{github.dialogs}
			{account.dialogs}
		</div>
	)
}
