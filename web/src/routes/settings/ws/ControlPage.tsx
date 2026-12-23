// The control server's page (the owner's ruling, 2026-11-23): the server Stackstead itself runs on, with
// the tabs Overview, Logs (its own log, #880), Activity and Settings (no Terminal until one exists), like
// any server. Overview, as v10 draws it (redesign/v10 core/views/servers7.js ctl7Overview, .ctl11): an
// update on offer or running, how its own machine is doing (#827, ControlCharts.tsx), then the servers it
// looks after beside what it is: its version, address, own backup and machine. Instance admins.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import type { ServiceCoverage } from '@/api/backups'
import { api } from '@/api/client'
import { controlMachineQuery } from '@/api/control'
import { overviewQuery } from '@/api/overview'
import type { MetricsRange } from '@/api/types'
import { controlInfoQuery, updatesQuery } from '@/api/updates'
import { AskButton } from '@/assistant/Dock'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { Confirm } from '@/components/confirm'
import { Dot } from '@/components/dot'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Panel, StateBadge } from '@/components/panel'
import { Tabs } from '@/components/tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { WARNING_BUTTON, Warning } from '@/components/warning'
import { ago, gb, mem, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { diskForecast, serverState } from '@/routes/servers/head'
import { type Check, MachineHead } from '@/routes/servers/machine-head'
import { OwnLogs } from '@/routes/servers/OwnLogs'
import { version } from '@/routes/servers/parts'
import { serversQuery } from '@/routes/servers/queries'
import { controlQuery } from '@/routes/settings/ControlSettings'
import { ControlActivity } from '@/routes/settings/ws/ControlActivity'
import { ControlCharts } from '@/routes/settings/ws/ControlCharts'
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
				meta={<span>Control server, runs Stackstead{u ? ` ${version(u.running)}` : ''}</span>}
				checks={checks}
				actions={
					<>
						<AskButton
							label="Ask"
							question="Is the control server healthy?"
							subject={{
								label: 'The control server',
								context: { kind: 'explain' },
								chips: ['Is the control server healthy?', 'Is an update ready?'],
							}}
						/>
						{u?.sourceSet && u.offer && !updating && (
							<Button onClick={update.start} disabled={update.applying}>
								<Glyph name="refresh" />
								Update to {version(u.offer.version)}
							</Button>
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
				{tab === 'overview' && (
					<Overview
						onUpdate={update.start}
						applying={update.applying}
						error={update.error}
						range={range ?? '24h'}
					/>
				)}
				{tab === 'logs' && <OwnLogs of={{ kind: 'control' }} who="control server" file="control-server" />}
				{tab === 'activity' && <ControlActivity />}
			</div>
			{update.confirm}
		</div>
	)
}

/** One thing the control server is. */
interface Fact {
	id: string
	icon: GlyphName
	label: string
	value: ReactNode
	note?: ReactNode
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

function Overview({
	onUpdate,
	applying,
	error,
	range,
}: {
	onUpdate: () => void
	applying: boolean
	error?: string
	range: MetricsRange
}) {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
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
	const u = updates.data
	const offer = u?.sourceSet ? u.offer : undefined
	const progress = u?.progress
	const running = !!progress?.step && !progress.error
	const settings = (sec: string) => `/${w.id}/control/settings?sec=${sec}`
	const last = backup.data?.coverage.lastOk
	const states = updateSteps(progress?.step ?? '')
	const tls = control.data?.tls
	// What it reports: the version, the address and how HTTPS goes, the last copy of itself and where it went.
	const facts: Fact[] = [
		{
			id: 'stackstead',
			icon: 'rocket',
			label: 'Stackstead',
			value: u ? version(u.running) : '—',
			note: offer
				? `${version(offer.version)} is ready`
				: u
					? u.sourceSet
						? 'Up to date'
						: 'Update source needed'
					: undefined,
		},
		{
			id: 'address',
			icon: 'globe',
			label: 'Address',
			value: <span className="font-mono">{control.data?.publicUrl ?? '—'}</span>,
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
			icon: 'shield',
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
		...(mc?.cpuCount
			? ([
					{
						id: 'machine',
						icon: 'cpu',
						label: 'Machine',
						// The drawing's provider, plan and region are not known to the
						// control server, so they are left out (what is not built is not drawn).
						value: `${mc.cpuCount} vCPU, ${gb(mc.memTotalBytes)}`,
					},
				] satisfies Fact[])
			: []),
		{
			id: 'only',
			icon: 'box',
			label: 'Runs only Stackstead',
			value: 'No apps',
			note: 'A busy app can never slow the dashboard',
		},
	]
	return (
		<div className="@container grid min-w-0 grid-cols-1 gap-5 max-page:gap-3.75">
			{!u ? (
				<p className="text-ink-2">{updates.isError ? 'Its version could not be read.' : 'Looking…'}</p>
			) : running ? (
				<section className="rounded-card bg-brand-soft px-5 py-4">
					<div className="flex flex-wrap items-center gap-x-3.5 gap-y-3">
						<Glyph name="refresh" className="shrink-0 text-brand" />
						<div className="min-w-0 flex-1 basis-95">
							<p className="font-semibold">
								Updating Stackstead to {version(progress?.version ?? '')}{' '}
								<span className="ml-1.5 text-brand tabular-nums">
									{Math.round((states.filter((x) => x === 'ok').length / STEPS.length) * 100)}%
								</span>
							</p>
							<p className="mt-0.5 max-w-190 text-more text-ink-2">
								About a minute. Your apps keep running; this page reconnects by itself.
							</p>
						</div>
					</div>
					<ol
						aria-label="The update's steps"
						className="relative m-0 mt-3 ml-8.5 list-none p-0 before:absolute before:top-3.5 before:bottom-3.5 before:left-2.5 before:w-px before:bg-line"
					>
						{STEPS.map(([label], i) => (
							<li
								key={label(progress?.version ?? '')}
								data-state={states[i]}
								className={cn(
									'relative flex h-8 items-center gap-3 text-ui',
									states[i] === 'run' && 'font-semibold',
									states[i] === 'wait' && 'text-ink-3',
								)}
							>
								<span
									className={cn(
										'relative grid size-5.25 place-items-center rounded-full bg-surface ring-1 ring-line ring-inset',
										states[i] === 'ok' && 'bg-ok-soft ring-0',
										states[i] === 'run' && 'bg-brand-soft ring-0',
									)}
								>
									{states[i] === 'ok' ? (
										<Glyph name="check" className="size-3 text-ok-ink" />
									) : states[i] === 'run' ? (
										<Glyph name="refresh" className="size-3 animate-spin text-brand" />
									) : (
										<Glyph name="clock" className="size-3 text-ink-3" />
									)}
								</span>
								{label(version(progress?.version ?? ''))}
							</li>
						))}
					</ol>
				</section>
			) : progress?.error ? (
				<Warning
					tone="err"
					title={`The update to ${version(progress.version)} did not finish`}
					cause={progress.error}
				>
					<Go href={settings('updates')} className={WARNING_BUTTON}>
						See why
					</Go>
				</Warning>
			) : !u.sourceSet ? (
				<Warning
					tone="warn"
					title="This installation cannot update yet"
					cause="Add the release bucket and its read-only keys in Updates."
				>
					<Go href={settings('updates')} className={WARNING_BUTTON}>
						Set the update source
					</Go>
				</Warning>
			) : offer ? (
				<section className="rounded-card bg-brand-soft px-5 py-4">
					<div className="flex flex-wrap items-center gap-x-3.5 gap-y-3">
						<Glyph name="refresh" className="shrink-0 text-brand" />
						<div className="min-w-0 flex-1 basis-95">
							<p className="font-semibold">Stackstead {version(offer.version)} is ready</p>
							<p className="mt-0.5 max-w-190 text-more text-ink-2">
								You run {version(u.running)}. About a minute; your apps keep running.
							</p>
						</div>
						<Button
							size="sm"
							variant="ghost"
							className="text-brand"
							onClick={() =>
								assistant?.shortcut(
									{
										label: 'Stackstead update',
										context: { kind: 'explain' },
										chips: ['What changes in this version?', 'Is anything stopping me from updating?'],
									},
									'Should I update Stackstead now?',
								)
							}
						>
							<Glyph name="sparkle" size="sm" />
							What changes?
						</Button>
						<Button size="sm" onClick={onUpdate} disabled={applying}>
							Update now
						</Button>
					</div>
					{error && <p className="mt-2 text-note text-err-ink">{error}</p>}
				</section>
			) : (
				<p className="flex flex-wrap items-baseline gap-x-2.5 gap-y-1 text-base">
					<Dot tone="ok" className="self-center" />
					<b className="font-semibold">Stackstead is up to date.</b>
					<span className="text-ink-2">
						{version(u.running)}
						{u.checkedAt ? `, checked ${ago(u.checkedAt)}. ` : '. '}
						<Go href={settings('updates')} className="text-brand">
							How updates arrive
						</Go>
					</span>
				</p>
			)}

			<ControlCharts machine={mc} range={range} />

			<div className="grid min-w-0 grid-cols-control items-start gap-5 @max-sec:grid-cols-1 max-page:gap-3.75">
				<Panel
					title="Servers it looks after"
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
				<Panel title="What it is" v7="what" className="overflow-hidden">
					<dl aria-label="What the control server is" className="m-0">
						{facts.map((f) => (
							<div
								key={f.id}
								data-v7="what-row"
								className="flex items-start gap-3.5 border-t border-line px-5.5 py-3.25 text-ui @max-dash-m/page:px-4"
							>
								<Glyph name={f.icon} className="mt-0.5 shrink-0 text-brand" />
								<div className="min-w-0">
									<dt className="text-fine text-ink-3">{f.label}</dt>
									<dd className="m-0 font-name wrap-anywhere">{f.value}</dd>
									{f.note && <dd className="m-0 text-fine text-ink-3">{f.note}</dd>}
								</div>
							</div>
						))}
					</dl>
				</Panel>
			</div>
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
