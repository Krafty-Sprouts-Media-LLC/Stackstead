// The control server's page (the owner's ruling, 2026-11-23): the server Stackstead itself runs on, with
// the tabs Overview, Logs (its own log, #880), Activity and Settings (no Terminal until one exists), like
// any server. Overview (redesign/v10-refresh refresh.js VIEWS.server, hostFleet10): its version and how its
// updates go, which leads to Updates; how its own machine is doing (#827) beside its disk; the servers it
// looks after; and what it is: its address, own backup and machine. Instance admins.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { type ReactNode, useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import type { ServiceCoverage } from '@/api/backups'
import { api } from '@/api/client'
import { controlMachineQuery, controlMetricsQuery } from '@/api/control'
import { overviewQuery } from '@/api/overview'
import type { MetricsRange } from '@/api/types'
import { controlInfoQuery, updatesQuery } from '@/api/updates'
import { AskButton } from '@/assistant/Dock'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import type { DotTone } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Panel, StateBadge } from '@/components/panel'
import { StateWord } from '@/components/state'
import { Tabs } from '@/components/tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { WARNING_BUTTON, Warning } from '@/components/warning'
import { ago, gb, mem, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { DiskBadge, DiskRing } from '@/routes/servers/disk'
import { diskForecast, serverState } from '@/routes/servers/head'
import { type Check, MachineHead } from '@/routes/servers/machine-head'
import { OwnLogs } from '@/routes/servers/OwnLogs'
import { version } from '@/routes/servers/parts'
import { serversQuery } from '@/routes/servers/queries'
import { type Detail, SystemDetails } from '@/routes/servers/system-details'
import { UsagePanel } from '@/routes/servers/usage-panel'
import { controlQuery } from '@/routes/settings/ControlSettings'
import { ControlActivity } from '@/routes/settings/ws/ControlActivity'
import { type ControlSection, ControlSettingsPane } from '@/routes/settings/ws/ControlServerSettings'
import { useCurrentWorkspace } from '@/workspace'

/** The control server's tabs: it has no Terminal until one exists. */
export type ControlTab = 'overview' | 'logs' | 'activity' | 'settings'

/** Update now: starts the update the page offers, asking first when there is no backup to go back to. */
function useUpdateNow(offered: string | undefined, backupSet: boolean | undefined) {
	const qc = useQueryClient()
	const [asking, setAsking] = useState(false)
	const apply = useMutation({
		mutationFn: (confirmNoBackup: boolean) =>
			api('/api/v1/admin/updates/apply', { method: 'POST', body: { version: offered, confirmNoBackup } }),
		onSuccess: () => qc.invalidateQueries({ queryKey: updatesQuery.queryKey }),
	})
	return {
		applying: apply.isPending,
		error: apply.error?.message,
		start: () => (backupSet ? apply.mutate(false) : setAsking(true)),
		confirm: (
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				title="Update without a backup?"
				desc="There is no backup of Stackstead to go back to. Set it up under This installation first, or update without one. The old version still comes back by itself if the new one does not start."
				action="Update anyway"
				onConfirm={() => apply.mutateAsync(true)}
			/>
		),
	}
}

/** The control server's page, at one tab; sec is the Settings section open, range the Overview's charts' (24h when not given). */
export function ControlPage({
	tab,
	sec,
	range,
}: {
	tab: ControlTab
	sec?: ControlSection
	range?: MetricsRange
}) {
	const w = useCurrentWorkspace()
	const updates = useQuery({
		...updatesQuery,
		// While it updates the steps tick live; the page asks every two seconds until it ends.
		refetchInterval: (q) => (q.state.data?.progress?.step ? 2000 : false),
	})
	const info = useQuery(controlInfoQuery)
	const u = updates.data
	const updating = !!u?.progress?.step && !u.progress.error
	const update = useUpdateNow(u?.offer?.version, u?.backupSet)
	const base = `/${w.id}/control`
	// What it reports about itself: the helper's version, and how updates went; a line it has not reported is left out.
	const checks: Check[] = []
	if (u) {
		checks.push(['Helper', 'ok', `Stackstead ${version(u.running)}`])
		if (!u.sourceSet) checks.push(['Updates', 'warn', 'Source needed'])
		else if (u.checkError) checks.push(['Updates', 'warn', u.checkError])
		else if (u.last?.outcome === 'updated') checks.push(['Updates', 'ok', `Installed ${when(u.last.at)}`])
		else if (u.checkedAt) checks.push(['Updates', 'ok', `Checked ${ago(u.checkedAt)}`])
	}
	// Settings has a heading of its own (redesign/v10 preferences.js).
	if (tab === 'settings')
		return (
			<ControlSettingsPane
				section={sec ?? 'updates'}
				name={info.data?.name ?? 'The control server'}
				base={base}
				runs={u && version(u.running)}
			/>
		)
	return (
		<div className="@container/page tracking-body">
			<MachineHead
				name={info.data?.name ?? 'The control server'}
				state={updating ? { tone: 'run', word: 'Updating' } : { tone: 'ok', word: 'Healthy' }}
				meta={<span>Control server · runs Stackstead{u ? ` ${version(u.running)}` : ''}</span>}
				checks={tab === 'overview' ? [] : checks.filter(([, tone]) => tone !== 'ok')}
				actions={
					<>
						<AskButton
							label="Ask AI"
							question="Is the control server healthy?"
							subject={{
								label: 'The control server',
								context: { kind: 'explain' },
								chips: ['Is the control server healthy?', 'Is an update ready?'],
							}}
						/>
						{u?.sourceSet && u.offer && !updating ? (
							<Button onClick={update.start} disabled={update.applying}>
								<Glyph name="refresh" />
								Update to {version(u.offer.version)}
							</Button>
						) : (
							tab === 'overview' && (
								<Go href={`${base}/settings?sec=updates`} className={buttonVariants({ variant: 'outline' })}>
									<Glyph name="refresh" />
									Updates
								</Go>
							)
						)}
					</>
				}
			/>
			<Tabs
				label="Control server sections"
				tabs={[
					['Overview', base, tab === 'overview'],
					['Logs', `${base}/logs`, tab === 'logs'],
					// The installation's own Activity (#1331), between Logs and Settings as drawn.
					['Activity', `${base}/activity`, tab === 'activity'],
					['Settings', `${base}/settings`, false],
				]}
			/>
			<div className="mt-5.5">
				{tab === 'overview' && <Overview checks={checks} error={update.error} range={range ?? '24h'} />}
				{tab === 'logs' && <OwnLogs of={{ kind: 'control' }} who="control server" file="control-server" />}
				{tab === 'activity' && <ControlActivity />}
			</div>
			{update.confirm}
		</div>
	)
}

/** The update's four steps, in order, and which of the helper's own words puts it at each. */
const STEPS: [label: (v: string) => string, at: string][] = [
	[(v) => `Download ${v}`, 'downloading'],
	[() => 'Back up its own database', 'backing up'],
	[() => 'Restart the control server', 'updating'],
	[() => 'Check every server’s helper', ''],
]

/** Each step as done, running or waiting, from the update's own step (the real status). */
export function updateSteps(step: string, finished = false): ('ok' | 'run' | 'wait')[] {
	const at = STEPS.findIndex(([, s]) => s !== '' && s === step)
	return STEPS.map((_, i) => (finished || (at >= 0 && i < at) ? 'ok' : i === at ? 'run' : 'wait'))
}

function Overview({ checks, error, range }: { checks: Check[]; error?: string; range: MetricsRange }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const updates = useQuery({
		...updatesQuery,
		// While it updates the steps tick live; the page asks every two seconds until it ends.
		refetchInterval: (q) => (q.state.data?.progress?.step ? 2000 : false),
	})
	const control = useQuery(controlQuery)
	const alerts = useQuery(alertsQuery(w.id))
	const backup = useQuery({
		queryKey: ['platform-backup'],
		queryFn: () =>
			api<{ coverage: ServiceCoverage; storage: { name: string } | null }>('/api/v1/instance/backup'),
	})
	const servers = useQuery(serversQuery(w.id))
	const ov = useQuery(overviewQuery(w.id, '1h'))
	// What its own machine is and how busy it is (#827), measured by the control server itself.
	const machine = useQuery(controlMachineQuery)
	const mc = machine.data
	const metrics = useQuery(controlMetricsQuery(range))
	const u = updates.data
	const offer = u?.sourceSet ? u.offer : undefined
	const progress = u?.progress
	const running = !!progress?.step && !progress.error
	const settings = (sec: string) => `/${w.id}/control/settings?sec=${sec}`
	const last = backup.data?.coverage.lastOk
	const states = updateSteps(progress?.step ?? '')
	const tls = control.data?.tls
	const steps = states.filter((x) => x === 'ok').length
	// One line on updates, which leads to them: running, stopped, no source, on offer, or up to date.
	const [tone, word]: [DotTone, string] = !u
		? ['off', updates.isError ? 'Its version could not be read' : 'Looking…']
		: running
			? ['run', `Updating to ${version(progress?.version ?? '')} · step ${steps + 1} of ${STEPS.length}`]
			: progress?.error
				? ['err', `The update to ${version(progress.version)} did not finish`]
				: !u.sourceSet
					? ['warn', 'This installation cannot update yet']
					: offer
						? ['run', `${version(offer.version)} is ready`]
						: ['ok', `Up to date${u.checkedAt ? `, checked ${ago(u.checkedAt)}` : ''}`]
	// What it reports: its checks, the address and how HTTPS goes, the last copy of itself and where it went.
	const details: Detail[] = [
		...checks.map(([label, t, words]) => ({ id: label, label, value: words, tone: t })),
		{
			id: 'address',
			label: 'Address',
			value: <span className="font-mono text-mono">{control.data?.publicUrl ?? '—'}</span>,
			note:
				tls === 'auto'
					? 'HTTPS, renewed by itself'
					: tls === 'internal'
						? 'HTTPS, its own certificate'
						: tls === 'off'
							? 'Not HTTPS'
							: undefined,
		},
		{
			id: 'backup',
			label: 'Its own backup',
			value: last
				? when(last).replace(/^./, (c) => c.toUpperCase())
				: backup.data
					? 'Not backed up yet'
					: '—',
			note: (
				<>
					{backup.data?.storage ? `To ${backup.data.storage.name} · ` : ''}
					<Go href={`/${w.id}/backups`} className="text-brand">
						Backups
					</Go>
				</>
			),
		},
		// Its provider, plan and region are not known to the control server, so they are left out.
		...(mc?.cpuCount
			? [{ id: 'machine', label: 'Machine', value: `${mc.cpuCount} vCPU, ${gb(mc.memTotalBytes)}` }]
			: []),
		{
			id: 'only',
			label: 'Runs',
			value: 'Only Stackstead',
			note: 'A busy app can never slow the dashboard',
		},
	]
	const now = mc?.latest
	return (
		<div className="grid min-w-0 grid-cols-1 gap-4.75 max-page:gap-3.75">
			<Go
				href={settings('updates')}
				data-v7="up-link"
				className="flex flex-wrap items-center gap-x-2.75 gap-y-1 rounded-card border border-line bg-surface px-6 py-4.5 text-brand shadow-panel hover:bg-bg max-page:rounded-13 max-page:px-4"
			>
				<Glyph name="layers" />
				<strong className="mr-auto font-jump text-ink">Stackstead{u ? ` ${version(u.running)}` : ''}</strong>
				<StateWord tone={tone} className="whitespace-normal">
					{word}
				</StateWord>
				<Glyph name="right" size="sm" />
			</Go>
			{progress?.error && !running && (
				<Warning
					tone="err"
					title={`The update to ${version(progress.version)} did not finish`}
					cause={progress.error}
				>
					<Go href={settings('updates')} className={WARNING_BUTTON}>
						See why
					</Go>
				</Warning>
			)}
			{u && !u.sourceSet && (
				<Warning
					tone="warn"
					title="No update source is set"
					cause="Add the release bucket and its read-only keys in Updates."
				>
					<Go href={settings('updates')} className={WARNING_BUTTON}>
						Set the update source
					</Go>
				</Warning>
			)}
			<FormError>{error}</FormError>

			<div className="grid min-w-0 grid-cols-machine gap-4.75 *:min-w-0 @max-host-m/page:grid-cols-1">
				<UsagePanel
					name="Control server"
					machine={{
						cpus: mc?.cpuCount ?? 0,
						memTotal: mc?.memTotalBytes ?? 0,
						diskTotal: mc?.diskTotalBytes ?? 0,
						now: now
							? {
									cpuPct: now.cpuPct,
									memUsed: now.memUsedBytes,
									diskUsed: now.diskUsedBytes,
								}
							: undefined,
					}}
					series={metrics.data}
					range={range}
					onRange={(r) =>
						navigate({
							to: '/$ws/control',
							params: { ws: w.id },
							search: { range: r === '24h' ? undefined : r },
						})
					}
					error={metrics.isError ? metrics.error.message : undefined}
					none="No live data"
				/>
				<Panel
					title="Disk space"
					v7="disk"
					className="flex flex-col"
					action={now && <DiskBadge used={now.diskUsedBytes} total={mc?.diskTotalBytes ?? 0} />}
				>
					{now && mc?.diskTotalBytes ? (
						<DiskRing
							name="Control server"
							groups={[{ name: 'In use', bytes: now.diskUsedBytes, colour: 'text-brand' }]}
							used={now.diskUsedBytes}
							total={mc.diskTotalBytes}
						/>
					) : (
						<p className="px-5.5 pb-5 text-ink-2">
							{machine.isPending ? 'Looking at the disk…' : 'Its disk is not known now.'}
						</p>
					)}
				</Panel>
			</div>

			<Panel
				title="Managed servers"
				count={servers.data?.length}
				v7="looks"
				className="overflow-hidden"
				action={
					<Go
						href={`/${w.id}/new/server`}
						className={cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong')}
					>
						<Glyph name="plus" size="sm" />
						Add a server
					</Go>
				}
			>
				{servers.isPending && <p className="px-5.5 pb-5 text-ink-3 @max-dash-m/page:px-4">Looking…</p>}
				{servers.isError && (
					<p className="px-5.5 pb-5 text-ink-2 @max-dash-m/page:px-4">The servers could not be read.</p>
				)}
				{servers.data?.length === 0 && (
					<p className="border-t border-line px-3.75 py-6.25 text-center text-ink-3">
						No server has joined this workspace yet.
					</p>
				)}
				{servers.data?.map((s) => {
					const st = serverState(s, 'row', diskForecast(alerts.data, s.id))
					const apps = ov.data && (ov.data.servers.find((x) => x.id === s.id)?.apps.length ?? 0)
					return (
						<Go
							key={s.id}
							href={`/${w.id}/servers/${s.name}`}
							aria-label={`${s.name}, ${st.word}`}
							data-v7="looks-row"
							className="group grid grid-cols-looks items-center gap-3.5 border-t border-line px-5.5 py-4 text-more hover:bg-sunken @max-dash-m/page:px-4 @max-tool:grid-cols-looks-s @max-tool:gap-x-3 @max-tool:gap-y-2.5"
						>
							<span
								aria-hidden="true"
								className="grid size-8 place-items-center rounded-9 bg-brand-soft text-brand"
							>
								<Glyph name="server" size="sm" />
							</span>
							<span className="min-w-0">
								<b className="block font-name wrap-anywhere group-hover:text-brand">{s.name}</b>
								<small className="block text-fine text-ink-3">
									{s.cpuCount ? `${s.cpuCount} vCPU, ${mem(s.memTotalBytes)}` : 'Size not known yet'}
									{apps != null && (
										<span className="hidden @max-tool:inline">
											{' '}
											· {apps} {apps === 1 ? 'app' : 'apps'}
										</span>
									)}
								</small>
							</span>
							<span className="min-w-0 @max-tool:justify-self-end">
								<StateBadge tone={st.tone} wrap>
									{st.word}
								</StateBadge>
							</span>
							<Cell label="Helper" className="@max-tool:col-start-2">
								{s.agentVersion ? version(s.agentVersion) : 'None yet'}
							</Cell>
							<Cell label="Answers in" className="@max-tool:col-start-3">
								{s.answersInMs != null ? `${s.answersInMs} ms` : '—'}
							</Cell>
							<Cell label="Apps" className="@max-tool:hidden">
								{apps ?? '—'}
							</Cell>
							<Glyph name="right" size="sm" className="@max-tool:hidden" />
						</Go>
					)
				})}
			</Panel>
			<SystemDetails name="the control server" details={details} settings={`/${w.id}/control/settings`} />
		</div>
	)
}

/** One figure of a server's row: its name over it. */
function Cell({ label, className, children }: { label: string; className?: string; children: ReactNode }) {
	return (
		<span className={cn('min-w-0 tabular-nums wrap-anywhere', className)}>
			<small className="block text-fine text-ink-3">{label}</small>
			{children}
		</span>
	)
}
