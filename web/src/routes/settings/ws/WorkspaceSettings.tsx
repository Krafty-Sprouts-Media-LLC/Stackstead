// The workspace's Settings, v6 (redesign/v6 more.js VIEWS.settings and
// settings.js, workspace): Settings, its sentence, then the settings engine
// with nine sections: General, People, GitHub, Where alerts go, Mail,
// Assistant, Backups, The Stackstead way, Your account.
import {
	BellIcon,
	CompassIcon,
	GitBranchIcon,
	MailIcon,
	SettingsIcon,
	ShieldCheckIcon,
	SparklesIcon,
	UserIcon,
	UsersIcon,
} from 'lucide-react'
import { ListHead } from '@/components/list-head'
import type { Line, SettingsSection } from '@/routes/settings/engine'
import { SettingsPane7 } from '@/routes/settings/settings-pane7'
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
	'way',
	'account',
] as const
export type WorkspaceSection = (typeof WORKSPACE_SECTIONS)[number]

const WAY: Line[] = [
	{
		k: 'way-propose',
		label: 'Add an app proposes the standard shape',
		type: 'switch',
		value: true,
		tip: 'Anything doing a job Stackstead does (its own nginx, cron or backup containers) is left out by default, with a switch to keep it.',
		soon: 'turning the proposal off; Add an app always proposes it today.',
	},
	{
		k: 'way-count',
		label: 'Count exceptions on Home',
		type: 'switch',
		value: true,
		tip: 'An app that keeps something non-standard is marked, and counted on Home, so it is never the quiet default.',
		soon: 'counting each app’s exceptions.',
	},
	{
		k: 'way-guide',
		label: 'The guide',
		type: 'action',
		cta: 'Read it',
		tip: 'What Stackstead does for every app, and what each app does itself.',
		soon: 'the guide’s own page.',
	},
]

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
	// What each group says under its name (redesign/v7 views/wsettings7.js WS7_SAYS).
	const sections: SettingsSection[] = [
		{
			id: 'general',
			name: 'General',
			icon: SettingsIcon,
			lines: general.lines,
			tip: 'Its name, the address new apps get, and how times are shown.',
		},
		{
			id: 'people',
			name: 'People',
			icon: UsersIcon,
			custom: <People />,
			tip: 'Who can open this workspace, and what each may do.',
		},
		{
			id: 'github',
			name: 'GitHub',
			icon: GitBranchIcon,
			lines: github.lines,
			tip: 'The repositories Stackstead can build from.',
		},
		{
			id: 'alerts',
			name: 'Where alerts go',
			icon: BellIcon,
			lines: alerts.lines,
			tip: 'Where alerts go, and when they may wake someone.',
		},
		{
			id: 'mail',
			name: 'Mail',
			icon: MailIcon,
			lines: mail.lines,
			tip: 'The mail service alerts and invitations go through.',
		},
		{
			id: 'assistant',
			name: 'Assistant',
			icon: SparklesIcon,
			lines: assistant.lines,
			tip: 'Which model answers, and what it may do by itself.',
		},
		{
			id: 'backups',
			name: 'Backups',
			icon: ShieldCheckIcon,
			lines: backups.lines,
			tip: 'Where every app’s backups are kept, when, and for how long.',
		},
		{
			id: 'way',
			name: 'The Stackstead way',
			icon: CompassIcon,
			lines: WAY,
			tip: 'What Stackstead expects of an app, and how exceptions show.',
		},
		{
			id: 'account',
			name: 'Your account',
			icon: UserIcon,
			lines: account.lines,
			tip: 'Yours only: colours, your email, signing in.',
		},
	]
	return (
		<div>
			<ListHead
				title="Settings"
				lead="The workspace, its people, and where alerts go. Each app, server and the control server has its own Settings."
			/>
			<SettingsPane7 sections={sections} current={section} thing={w.name} />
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
