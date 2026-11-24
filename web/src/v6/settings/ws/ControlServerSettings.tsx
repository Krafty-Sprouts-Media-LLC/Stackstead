// The control server's own Settings (redesign/v6 settings.js, control; the
// owner's ruling, 2026-11-23): its updates, its address, what it keeps, its
// own backup, and, for instance admins, everyone on the installation and
// every workspace. Reached from the control server's line at the foot of the
// sidebar; instance admins only.
import {
	BoxIcon,
	KeyRoundIcon,
	LayoutGridIcon,
	PlugZapIcon,
	RefreshCwIcon,
	ShieldCheckIcon,
	UsersIcon,
} from 'lucide-react'
import { useCurrentWorkspace } from '@/workspace'
import { PlatformAssistant } from '../AssistantSettings'
import { ControlSettings } from '../ControlSettings'
import { ControlUpdates } from '../ControlUpdates'
import { type Line, SettingsPane, type SettingsSection } from '../engine'
import { PeopleSettings } from '../PeopleSettings'
import { PlatformBackup } from '../PlatformBackup'
import { PlatformMcp } from '../PlatformMcp'
import { WorkspacesSettings } from '../WorkspacesSettings'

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

/** The control server's Settings at one section. */
export function ControlServerSettings({ section }: { section: ControlSection }) {
	const w = useCurrentWorkspace()
	const sections: SettingsSection[] = [
		{ id: 'updates', name: 'Updates', icon: RefreshCwIcon, custom: <ControlUpdates />, bare: true },
		{
			id: 'address',
			name: 'Address & signing in',
			icon: KeyRoundIcon,
			custom: <ControlSettings />,
			bare: true,
		},
		{ id: 'kept', name: 'What is kept', icon: BoxIcon, lines: KEPT },
		{ id: 'backup', name: 'Its own backup', icon: ShieldCheckIcon, custom: <PlatformBackup />, bare: true },
		{
			id: 'people',
			name: 'People on this installation',
			icon: UsersIcon,
			custom: <PeopleSettings />,
			bare: true,
		},
		{
			id: 'workspaces',
			name: 'Workspaces',
			icon: LayoutGridIcon,
			custom: <WorkspacesSettings />,
			bare: true,
		},
		{
			id: 'ai',
			name: 'AI for the installation',
			icon: PlugZapIcon,
			custom: (
				<div className="grid gap-10">
					<PlatformMcp />
					<PlatformAssistant />
				</div>
			),
			bare: true,
		},
	]
	return (
		<div className="mx-auto max-w-270 py-3">
			<header>
				<h1 className="text-title font-semibold tracking-tight">The control server</h1>
				<p className="mt-1.5 max-w-170 text-ink-2">
					The server Stackstead itself runs on: its version, its address, what it keeps, its own backup, and
					everyone on this installation.
				</p>
			</header>
			<div className="mt-6">
				<SettingsPane
					sections={sections}
					current={section}
					hrefFor={(id) => `/w/${w.id}/settings/control${id === 'updates' ? '' : `/${id}`}`}
				/>
			</div>
		</div>
	)
}
