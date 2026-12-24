// The workspace's Settings, General (the v6 drawing settings.js, workspace.general):
// its name, the address new apps get, the times shown, and (the owner's
// ruling, 2026-11-23) Cloudflare beside the app address.

import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { api } from '@/api/client'
import { WorkspaceLetters } from '@/components/icon-mark'
import { SidePanel } from '@/components/side-panel'
import { Button } from '@/components/ui/button'
import type { Line } from '@/routes/settings/engine'
import { useIconLine } from '@/routes/settings/IconEditor'
import { ConnectCloudflare, domainsOf, IntegrationsSettings } from '@/routes/settings/IntegrationsSettings'
import { integrationsQuery } from '@/routes/settings/queries'
import { workspaceSettingsQuery } from '@/routes/settings/ws/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** The lines of General, and the Cloudflare dialog they open. */
export function useGeneral(): { lines: Line[]; dialogs: React.ReactNode } {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const admin = atLeast(w.role, 'admin')
	const st = useQuery(workspaceSettingsQuery(w.id))
	const ints = useQuery({ ...integrationsQuery(w.id), enabled: admin })
	const [connecting, setConnecting] = useState(false)
	const [connections, setConnections] = useState(false)
	const registries = (ints.data ?? []).filter((i) => i.kind === 'registry')
	const cf = (ints.data ?? []).filter((i) => i.kind === 'cloudflare')
	const zones = cf.flatMap(domainsOf)
	const refresh = () => qc.invalidateQueries({ queryKey: ['workspace-settings', w.id] })
	const notAdmin = admin ? undefined : 'Owners and admins change it.'
	const logo = useIconLine(
		{ kind: 'workspace', name: w.name },
		(cls) => <WorkspaceLetters name={w.name} className={cls} />,
		notAdmin,
	)

	const lines: Line[] = [
		{
			k: 'name',
			label: 'Workspace name',
			type: 'text',
			value: st.data?.name ?? w.name,
			tip: 'Shown at the top of the sidebar and in alerts.',
			apply: 'now',
			readonly: notAdmin,
			save: async (v) => {
				await api(`/api/v1/workspaces/${w.id}/name`, { method: 'PUT', body: { name: v } })
				await Promise.all([refresh(), qc.invalidateQueries({ queryKey: ['me'] })])
			},
		},
		{
			k: 'domain',
			label: 'Address for new apps',
			type: 'text',
			mono: true,
			value: st.data?.appDomain ?? '',
			empty: 'Temporary addresses (sslip.io)',
			tip: 'A new app gets web.<your domain> with HTTPS the moment it is live. Its own domain can be added any time.',
			apply: 'now',
			readonly:
				notAdmin ??
				(cf.length === 0
					? 'Connect Cloudflare first: its certificate is checked through its DNS.'
					: undefined),
			save: async (v) => {
				await api(`/api/v1/workspaces/${w.id}/app-domain`, { method: 'PUT', body: { domain: v } })
				await refresh()
			},
		},
	]
	if (admin)
		lines.push({
			k: 'cloudflare',
			label: 'Cloudflare',
			type: 'custom',
			tip: 'Lets Stackstead create DNS records for your addresses and fix wrong ones. It never touches records it did not make.',
			render: () => (
				<span className="flex min-w-0 flex-wrap items-center justify-end gap-3">
					<span className={zones.length ? 'min-w-0 truncate' : 'text-ink-3'}>
						{zones.length ? zones.join(', ') : 'Not connected'}
					</span>
					<Button size="sm" variant="outline" onClick={() => setConnecting(true)}>
						{cf.length ? 'Replace token' : 'Connect'}
					</Button>
				</span>
			),
		})
	if (admin)
		lines.push({
			k: 'registries',
			label: 'Registry logins',
			type: 'custom',
			tip: 'For private images. Each login is tested with a test image. Tokens are never shown again after saving. (They move to each app’s Code & build when an app’s Settings are rebuilt.)',
			render: () => (
				<span className="flex min-w-0 items-center gap-3">
					<span className={registries.length ? 'min-w-0 truncate' : 'text-ink-3'}>
						{registries.length ? registries.map((r) => r.meta.server ?? r.name).join(', ') : 'None'}
					</span>
					<Button
						size="sm"
						variant="outline"
						aria-label="Manage: Connections"
						onClick={() => setConnections(true)}
					>
						Manage
					</Button>
				</span>
			),
		})
	lines.splice(1, 0, logo.line)
	lines.push({
		k: 'tz',
		label: 'Times are shown in',
		type: 'pick',
		value: 'local',
		def: 'local',
		opts: [
			['local', `Your time zone: ${Intl.DateTimeFormat().resolvedOptions().timeZone}`],
			['UTC', 'UTC'],
		],
		tip: 'Every time on every page, read from your browser. Logs keep UTC underneath.',
		soon: 'choosing UTC for every page.',
	})

	return {
		lines,
		dialogs: admin && (
			<>
				{logo.panel}
				<ConnectCloudflare w={w} open={connecting} onOpenChange={setConnecting} />
				<SidePanel
					open={connections}
					onOpenChange={setConnections}
					icon="link"
					context="Workspace settings"
					title="Connections"
				>
					<IntegrationsSettings />
				</SidePanel>
			</>
		),
	}
}
