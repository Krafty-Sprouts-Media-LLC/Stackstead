// A server's Settings on the v6 settings engine (the v6 drawing settings.js,
// SETTINGS.server): Disk & clean-up, Proxy & certificates, Security,
// Builds (moved here from their own tab) and Danger zone. Security holds
// the owners' switch for terminals on the server (Phase 9). Each line saves by
// itself. Lines Stackstead does not manage on a server yet are marked Coming
// soon; what the proxy always does is said as it is.

import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import {
	BrushCleaningIcon,
	HammerIcon,
	LockIcon,
	PencilIcon,
	ShieldIcon,
	TriangleAlertIcon,
} from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { projectsQuery } from '@/api/apps'
import { api } from '@/api/client'
import type { Server } from '@/api/types'
import { useMe } from '@/auth/session'
import { Confirm } from '@/components/confirm'
import { ServerSymbol } from '@/components/icon-mark'
import { gb } from '@/lib/format'
import { LoadLine } from '@/routes/servers/fleet'
import type { Line, SettingsSection } from '@/routes/settings/engine'
import { useIconLine } from '@/routes/settings/IconEditor'
import { SettingsAside } from '@/routes/settings/settings-aside'
import { SettingsPane } from '@/routes/settings/settings-pane'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** One server's build limits (internal/servers BuildLimits). */
export type BuildLimits = { cpu: number; memoryBytes: number; cacheBytes: number; slots: number }

/** What GET .../servers/{id} says about builds. */
export type ServerBuilds = {
	limits: BuildLimits
	defaults: BuildLimits
	cacheUsedBytes: number
	running: { service: string; deploymentId: string; startedAt: string }[]
	/** Builds are turned off on this server (#780). */
	off?: boolean
	/** It has under 2 GB of memory, so turning builds off is suggested. */
	suggestOff?: boolean
}

const GiB = 1024 ** 3
const NAME = /^[a-z0-9][a-z0-9-]{0,30}$/
const size = (n: number) => gb(n).replace('.0 ', ' ')

/** The Settings tab of one server; sec is the section open. */
export function ServerSettings({ s, sec }: { s: Server & { builds?: ServerBuilds }; sec?: string }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const navigate = useNavigate()
	const admin = atLeast(w.role, 'admin')
	const owner = w.role === 'owner'
	const instanceAdmin = !!useMe().data?.user.instanceAdmin
	const [removing, setRemoving] = useState(false)
	const [clearing, setClearing] = useState(false)
	const path = `/api/v1/workspaces/${w.id}/servers/${s.id}`
	const home = `/${w.id}/servers/${encodeURIComponent(s.name)}`
	const projects = useQuery(projectsQuery(w.id))
	const apps = projects.data?.filter((p) =>
		p.environments.some((e) => e.serverId === s.id || e.serverName === s.name),
	).length
	const refresh = () => qc.invalidateQueries({ queryKey: ['servers', w.id] })
	const notAdmin = admin ? undefined : 'Owners and admins change it.'
	const iconLine = useIconLine(
		{ kind: 'server', id: s.id, name: s.name },
		(cls) => <ServerSymbol className={cls} />,
		notAdmin,
	)
	const b = s.builds
	const SOON = 'Stackstead does not manage this on a server yet.'

	/** Saves one build limit, keeping the others. */
	const limit = async (change: Partial<BuildLimits>) => {
		if (!b) return
		await api(`${path}/build-limits`, { method: 'PUT', body: { ...b.limits, ...change } })
		await refresh()
	}
	const cpus = Math.max(1, s.cpuCount || 1)
	const memOpts = [0.5, 1, 2, 3, 4, 6, 8]
		.map((g) => g * GiB)
		.filter((m) => m <= s.memTotalBytes / 2 || m === b?.limits.memoryBytes)
	if (b && !memOpts.includes(b.limits.memoryBytes)) memOpts.push(b.limits.memoryBytes)
	const cacheOpts = [5, 10, 20, 40].map((g) => g * GiB)
	if (b && !cacheOpts.includes(b.limits.cacheBytes)) cacheOpts.push(b.limits.cacheBytes)

	const disk: Line[] = [
		{ k: 'auto', label: 'Clean up by itself', type: 'switch', value: false, soon: SOON },
		{
			k: 'when',
			label: 'When the disk passes',
			type: 'pick',
			value: 80,
			opts: [
				[70, '70%'],
				[80, '80%'],
				[90, '90%'],
			],
			soon: SOON,
		},
		{
			k: 'logs',
			label: 'Keep logs for',
			type: 'pick',
			value: 14,
			opts: [
				[7, '7 days'],
				[14, '14 days'],
				[30, '30 days'],
			],
			soon: SOON,
		},
		{ k: 'now', label: 'Clean up now', type: 'action', cta: 'Clean up', soon: SOON },
	]

	const proxy: Line[] = [
		{
			k: 'h3',
			label: 'HTTP/3',
			type: 'info',
			text: 'On',
			tip: 'Faster first loads on phones. Falls back to HTTP/2 by itself.',
		},
		{
			k: 'zip',
			label: 'Compression',
			type: 'info',
			text: 'zstd and gzip, for every app',
			tip: 'Done once by the proxy, so apps do not bring their own nginx for it.',
		},
		{
			k: 'hdr',
			label: 'Security headers',
			type: 'info',
			text: 'On, unless an app sends its own',
			tip: 'Referrer-Policy, Strict-Transport-Security, X-Content-Type-Options and X-Frame-Options. An app’s own header wins.',
		},
		{
			k: 'certs',
			label: 'Certificates',
			type: 'info',
			text: "Let's Encrypt, renewed by themselves",
			tip: 'Issued when an address is added, renewed before they end.',
		},
	]

	const security: Line[] = [
		{
			k: 'fw',
			label: 'Firewall',
			type: 'switch',
			value: true,
			soon: 'Stackstead does not open or check the firewall yet (issue 456).',
		},
		{
			k: 'upd',
			label: 'Security updates',
			type: 'pick',
			value: 'night',
			opts: [['night', 'Install by themselves']],
			soon: SOON,
		},
		{
			k: 'oc',
			label: 'Memory for Redis saves',
			type: 'info',
			text: 'Set by the helper (vm.overcommit_memory = 1)',
			tip: 'Redis saves in the background, which can fail when memory is short unless this is set. Setup writes /etc/sysctl.d/60-stackstead.conf, and the helper writes it when it starts on a server that lacks it. It never changes a file that is already there.',
		},
		{
			k: 'term',
			label: 'Terminals on this server',
			type: 'switch',
			value: s.terminalsOn !== false,
			readonly: owner ? undefined : 'Only owners switch terminals.',
			apply: 'now',
			tip: "Off closes the server's terminal and every app's terminal on it, for everyone, owners too.",
			save: async (v) => {
				await api(`${path}/terminals`, { method: 'PUT', body: { on: !!v } })
				await refresh()
			},
		},
		// Only on the machine the control server itself runs on (#1448).
		...(s.controlMachine
			? [
					{
						k: 'capps',
						label: 'Apps on this machine',
						type: 'switch',
						value: !!s.controlApps,
						// The action needs both (#1462 item 2): never offered and then refused.
						readonly: !instanceAdmin
							? 'Only an instance admin allows apps here.'
							: !admin
								? 'Only an instance admin who is also an admin of this workspace allows apps here.'
								: undefined,
						apply: 'now',
						tip: 'The control server runs on this machine. An app deployed here is built and run beside it and everything it keeps, so deploys are refused until an instance admin allows them. Off refuses every deploy here, restarts with new variables, limit changes and rollbacks too; apps already here keep running.',
						save: async (v) => {
							await api(`${path}/control-apps`, { method: 'PUT', body: { on: !!v } })
							await refresh()
						},
					} satisfies Line,
				]
			: []),
		{
			k: 'ssh',
			label: 'SSH sign-in',
			type: 'pick',
			value: 'keys',
			opts: [['keys', 'Keys only']],
			soon: SOON,
		},
	]

	// The switch is there even while the server's size is unknown: the action allows it (#1014).
	const buildsSwitch: Line | null = {
		k: 'bon',
		label: 'Builds run here',
		type: 'switch',
		value: !b?.off,
		readonly: notAdmin,
		apply: 'now',
		tip: b?.suggestOff
			? `${s.name} has under 2 GB of memory. An idle builder keeps part of it from your apps, and a real build needs more than it has. Turn this off and build elsewhere, with GitHub Actions or on another server.`
			: 'Off stops the builder and frees its memory. An app that builds from Git on this server must then be built elsewhere, with GitHub Actions or on another server, and deployed as a ready image.',
		save: async (v) => {
			await api(`${path}/build-limits`, { method: 'PUT', body: { off: !v } })
			await refresh()
		},
	}
	// A small server says so where it can be seen, with one click to turn builds off (#1014).
	const smallNotice: Line[] =
		b?.suggestOff && !b.off && buildsSwitch?.save
			? [
					{
						k: 'bsmall',
						label: `${s.name} has under 2 GB of memory`,
						type: 'action',
						cta: 'Turn builds off',
						readonly: notAdmin,
						run: admin ? () => void buildsSwitch.save?.(false) : undefined,
						tip: 'An idle builder keeps part of it from your apps, and a real build needs more than it has. Build elsewhere, with GitHub Actions or on another server.',
					},
				]
			: []
	const builds: Line[] = b?.off
		? [
				buildsSwitch,
				{
					k: 'boffnote',
					label: 'Builds',
					type: 'info',
					text: 'This server does not build',
					tip: 'Apps that build from Git here are told to build elsewhere. Your build limits are kept for when you turn builds on again.',
				},
			]
		: b
			? [
					...smallNotice,
					buildsSwitch,
					{
						k: 'bmem',
						label: 'Memory for a build',
						type: 'pick',
						value: b.limits.memoryBytes,
						def: b.defaults.memoryBytes,
						opts: memOpts.sort((x, y) => x - y).map((m) => [m, size(m)]),
						readonly: notAdmin,
						apply: 'now',
						tip: 'Large builds (Next.js, for one) can need 2 GB. At most half the server is offered, so its apps keep running.',
						save: (v) => limit({ memoryBytes: Number(v) }),
					},
					{
						k: 'bcpu',
						label: 'CPUs for a build',
						type: 'pick',
						value: b.limits.cpu,
						def: b.defaults.cpu,
						opts: [...new Set([...Array.from({ length: cpus }, (_, i) => i + 1), b.limits.cpu])].map((n) => [
							n,
							`${n} CPU${n === 1 ? '' : 's'}`,
						]),
						readonly: notAdmin,
						apply: 'now',
						tip: 'No more than the server has.',
						save: (v) => limit({ cpu: Number(v) }),
					},
					{
						k: 'bslots',
						label: 'Builds at the same time',
						type: 'pick',
						value: b.limits.slots,
						def: b.defaults.slots,
						opts: [...new Set([1, 2, 3, 4, b.limits.slots])]
							.filter((n) => n <= Math.max(cpus, b.limits.slots))
							.map((n) => [n, String(n)]),
						readonly: notAdmin,
						apply: 'now',
						tip: 'More wait their turn.',
						save: (v) => limit({ slots: Number(v) }),
					},
					{
						k: 'bcache',
						label: 'Build cache size',
						type: 'pick',
						value: b.limits.cacheBytes,
						def: b.defaults.cacheBytes,
						opts: cacheOpts.sort((x, y) => x - y).map((m) => [m, size(m)]),
						readonly: notAdmin,
						apply: 'now',
						tip: `Builds reuse what did not change. In use now: ${size(b.cacheUsedBytes)}.`,
						save: (v) => limit({ cacheBytes: Number(v) }),
					},
					{
						k: 'bclear',
						label: 'Clear the build cache',
						type: 'action',
						cta: 'Clear',
						readonly: notAdmin,
						run: admin ? () => setClearing(true) : undefined,
						tip: 'The next builds here start from nothing and take longer. Builds running now finish first.',
					},
					{
						k: 'bnow',
						label: 'Building now',
						type: 'info',
						text: b.running.length ? b.running.map((r) => r.service).join(', ') : 'Nothing',
					},
				]
			: [
					buildsSwitch,
					{
						k: 'bwait',
						label: 'Builds',
						type: 'info',
						text: 'Once its helper reports its size',
						tip: 'This server has not said its size yet, so it does not build.',
					},
				]

	const naming: Line[] = [
		iconLine.line,
		{
			k: 'name',
			label: 'Rename the server',
			type: 'text',
			mono: true,
			value: s.name,
			readonly: notAdmin,
			apply: 'now',
			tip: "Shown in the dashboard. The machine's own hostname is not changed.",
			save: async (v) => {
				const n = String(v).toLowerCase()
				if (!NAME.test(n)) throw new Error('Lowercase letters, numbers and dashes, up to 31.')
				await api(path, { method: 'PATCH', body: { name: n } })
				await Promise.all([refresh(), qc.invalidateQueries({ queryKey: ['icons', w.id] })])
				// The address carries the name (#1920): move to the new one, replacing the dead
				// address so Back does not return to it, on the section that was open.
				if (n !== s.name)
					await navigate({
						to: '/$ws/servers/$id/$section',
						params: { ws: w.id, id: n, section: 'settings' },
						search: { sec },
						replace: true,
					})
			},
		},
	]

	const danger: Line[] = [
		{ k: 'reboot', label: 'Restart the server', type: 'action', cta: 'Restart', soon: SOON },
		{
			k: 'remove',
			label: 'Remove it from Stackstead',
			type: 'action',
			cta: 'Remove',
			danger: true,
			readonly: owner ? undefined : 'Only owners remove servers.',
			run: owner ? () => setRemoving(true) : undefined,
			tip: 'Its helper can no longer connect. The machine itself is not deleted at the provider.',
		},
	]

	const sections: SettingsSection[] = [
		{ id: 'disk', name: 'Disk & clean-up', icon: BrushCleaningIcon, glyph: 'broom', lines: disk },
		{ id: 'proxy', name: 'Proxy & certificates', icon: LockIcon, glyph: 'lock', lines: proxy },
		{ id: 'security', name: 'Security', icon: ShieldIcon, glyph: 'shield', lines: security },
		{ id: 'builds', name: 'Builds', icon: HammerIcon, glyph: 'hammer', lines: builds },
		{ id: 'name', name: 'Name & icon', icon: PencilIcon, glyph: 'pencil', lines: naming },
		{
			id: 'danger',
			name: 'Danger zone',
			icon: TriangleAlertIcon,
			glyph: 'warn',
			lines: danger,
			danger: true,
		},
	]

	return (
		<>
			{iconLine.panel}
			<SettingsPane
				of={{
					title: 'Server settings',
					name: s.name,
					heading: 'Server settings',
					back: { name: `Back to ${s.name}`, href: home },
				}}
				sections={sections}
				current={sec}
				hrefFor={(id) => `${home}/settings?sec=${id}`}
				aside={
					<SettingsAside
						title={s.name}
						icon="server"
						links={[
							{
								name: 'Server overview',
								value: apps === undefined ? s.name : `${apps} ${apps === 1 ? 'app' : 'apps'}`,
								href: home,
								icon: 'dashboard',
							},
						]}
					>
						{s.latest && (
							<div className="border-b border-line px-5.5 pt-1.25 pb-4.5 max-page:px-4">
								<LoadLine of={s.name} name="CPU" pct={s.latest.cpuPct} />
								<LoadLine
									of={s.name}
									name="Memory"
									pct={(100 * s.latest.memUsedBytes) / Math.max(1, s.memTotalBytes)}
								/>
								<LoadLine
									of={s.name}
									name="Disk"
									pct={(100 * s.latest.diskUsedBytes) / Math.max(1, s.diskTotalBytes)}
								/>
							</div>
						)}
					</SettingsAside>
				}
			/>
			<Confirm
				open={clearing}
				onOpenChange={setClearing}
				title="Clear the build cache?"
				desc="The next builds on this server start from nothing and take longer. Builds running now finish first."
				action="Clear the cache"
				onConfirm={async () => {
					await api(`${path}/build-cache`, { method: 'DELETE' })
					await refresh()
					// It runs on the server and waits for builds that run now: what it freed is said in Activity (#2057).
					toast.success('Clearing the build cache. Activity says what it freed.')
				}}
			/>
			<Confirm
				open={removing}
				onOpenChange={setRemoving}
				title={`Remove ${s.name}?`}
				desc="Its helper can no longer connect. The machine itself is not deleted at the provider. To add it back later, run a new install command on it."
				typed={s.name}
				action={`Remove ${s.name}`}
				onConfirm={async () => {
					await api(path, { method: 'DELETE' })
					qc.removeQueries({ queryKey: ['servers', w.id, s.id] })
					await refresh()
					toast.success(`Removed ${s.name}.`)
					navigate({ to: '/$ws/servers', params: { ws: w.id } })
				}}
			/>
		</>
	)
}
