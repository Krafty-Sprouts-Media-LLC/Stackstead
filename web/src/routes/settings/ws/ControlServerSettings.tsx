// The control server's Settings tab (the v6 drawing settings.js, control; the
// owner's ruling, 2026-11-23): its updates, its address, what it keeps, its
// own backup, everyone on the installation and every workspace. On the
// control server's page (ControlPage.tsx); instance admins only.
import {
	BoxIcon,
	KeyRoundIcon,
	LayoutGridIcon,
	PlugZapIcon,
	RefreshCwIcon,
	ShieldCheckIcon,
	UsersIcon,
} from 'lucide-react'
import { PlatformAssistant } from '@/routes/settings/AssistantSettings'
import { ControlSettings } from '@/routes/settings/ControlSettings'
import { ControlUpdates } from '@/routes/settings/ControlUpdates'
import { type Line, SettingLine, type SettingsSection } from '@/routes/settings/engine'
import { PeopleSettings } from '@/routes/settings/PeopleSettings'
import { PlatformBackup } from '@/routes/settings/PlatformBackup'
import { PlatformMcp } from '@/routes/settings/PlatformMcp'
import { SettingsAside } from '@/routes/settings/settings-aside'
import { SettingsPane } from '@/routes/settings/settings-pane'
import { WorkspacesSettings } from '@/routes/settings/WorkspacesSettings'

/** The control server's sections, as their addresses name them. */
export const CONTROL_SECTIONS = [
	'updates',
	'address',
	'kept',
	'backup',
	'people',
	'workspaces',
	'ai',
] as const
export type ControlSection = (typeof CONTROL_SECTIONS)[number]

const KEPT: Line[] = [
	{
		k: 'kept-activity',
		label: 'Activity',
		type: 'pick',
		value: 90,
		opts: [
			[30, '30 days'],
			[90, '90 days'],
			[365, '1 year'],
		],
		tip: 'Who did what, and when.',
		soon: 'choosing how long Activity is kept.',
	},
	{
		k: 'kept-metrics',
		label: 'Metrics',
		type: 'pick',
		value: 30,
		opts: [
			[7, '7 days'],
			[30, '30 days'],
			[90, '90 days'],
		],
		tip: 'CPU, memory, requests and the rest, for the charts. Kept 30 days today.',
		soon: 'choosing how long metrics are kept.',
	},
]

/** The line above the dashboard address: who must confirm a sign-in with a code. Not on the server yet. */
const SIGN_IN: Line[] = [
	{
		k: 'sign-in-two-step',
		label: 'Two-step sign-in',
		type: 'pick',
		value: 'everyone',
		def: 'everyone',
		opts: [
			['everyone', 'Everyone'],
			['owners', 'Owners'],
			['nobody', 'Nobody'],
		],
		soon: 'asking owners or everyone for a code at sign-in. Each person can still turn on two-step sign-in for their own account.',
		tip: 'Who must enter a code from their authenticator app when they sign in to this installation.',
	},
]

function SignIn() {
	return (
		<>
			{SIGN_IN.filter((l) => !l.soon).map((l) => (
				<SettingLine key={l.k} l={l} />
			))}
			<ControlSettings />
		</>
	)
}

/** The lines above Stackstead's own backup: the hourly switch and its time, not yet on the server. */
const OWN_BACKUP: Line[] = [
	{
		k: 'own-on',
		label: 'Back up Stackstead itself',
		type: 'switch',
		value: true,
		def: true,
		soon: 'turning the hourly backup off and on from here. It runs every hour today.',
		tip: 'Its database and its data folder, every hour, to the storage below.',
	},
	{
		k: 'own-at',
		label: 'At',
		type: 'pick',
		value: 'hourly',
		def: 'hourly',
		opts: [['hourly', 'Every hour']],
		soon: 'choosing a time of day for the backup. It runs every hour today.',
		tip: 'Backups stay as they are until the server can run them at a chosen time.',
	},
]

function OwnBackup() {
	return (
		<>
			{OWN_BACKUP.filter((l) => !l.soon).map((l) => (
				<SettingLine key={l.k} l={l} />
			))}
			<PlatformBackup />
		</>
	)
}

/** The control server's Settings tab, at one section. */
export function ControlSettingsPane({
	section,
	name,
	base,
	runs,
}: {
	section: ControlSection
	/** The control server's name. */
	name: string
	/** Its page's address, /<ws>/control. */
	base: string
	/** The version it runs, once it is read. */
	runs?: string
}) {
	const sections: SettingsSection[] = [
		{
			id: 'updates',
			name: 'Updates',
			icon: RefreshCwIcon,
			glyph: 'refresh',
			custom: <ControlUpdates />,
			page: true,
		},
		{
			id: 'address',
			name: 'Address & signing in',
			icon: KeyRoundIcon,
			glyph: 'key',
			custom: <SignIn />,
			bare: true,
			alias: ['Dashboard address and HTTPS'],
		},
		{ id: 'kept', name: 'What is kept', icon: BoxIcon, glyph: 'box', lines: KEPT },
		{
			id: 'backup',
			name: 'Its own backup',
			icon: ShieldCheckIcon,
			glyph: 'shield',
			custom: <OwnBackup />,
			bare: true,
			alias: ["Stackstead's own backup"],
		},
		{
			id: 'people',
			name: 'People on this installation',
			icon: UsersIcon,
			glyph: 'users',
			custom: <PeopleSettings />,
			tip: 'Every account on this installation. You see how many workspaces each person is in, never which ones.',
			bare: true,
		},
		{
			id: 'workspaces',
			name: 'Workspaces',
			icon: LayoutGridIcon,
			glyph: 'layers',
			custom: <WorkspacesSettings />,
			tip: 'Each has its own servers, apps, members and settings.',
			bare: true,
		},
		{
			id: 'ai',
			name: 'AI for the installation',
			icon: PlugZapIcon,
			glyph: 'sparkle',
			custom: (
				<>
					<PlatformMcp />
					<PlatformAssistant />
				</>
			),
			bare: true,
		},
	]
	return (
		<SettingsPane
			of={{
				title: 'Control server settings',
				name,
				heading: 'Server settings',
				back: { name: `Back to ${name}`, href: base },
			}}
			sections={sections}
			current={section}
			hrefFor={(id) => `${base}/settings?sec=${id}`}
			aside={
				<SettingsAside
					title={name}
					icon="server"
					links={[
						{ name: 'Server overview', value: 'Control server', href: base, icon: 'dashboard' },
						...(runs
							? [
									{
										name: 'Runs',
										value: `Stackstead ${runs}`,
										href: `${base}/settings?sec=updates`,
										icon: 'refresh' as const,
									},
								]
							: []),
						{ name: 'What happened', value: 'Activity', href: `${base}/activity`, icon: 'pulse' },
					]}
				/>
			}
		/>
	)
}
