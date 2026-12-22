// The control server's page (redesign/v6 views/servers.js, ctlOverview; the
// owner's ruling, 2026-11-23): the server Stackstead itself runs on, with the
// tabs Overview, Logs (its own log, #880) and Settings (no Terminal until one exists), like any server. Overview: Stackstead
// (its version, an update on offer, its address, its own backup), how its own
// machine is doing (#827, ControlCharts.tsx) and the servers it talks to. Settings: its updates, address, what it keeps, its own
// backup, everyone on the installation and every workspace. Instance admins.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
	CheckIcon,
	ChevronRightIcon,
	ClockIcon,
	PlusIcon,
	RefreshCwIcon,
	ServerIcon,
	SparklesIcon,
} from 'lucide-react'
import { useState } from 'react'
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
import { Dot, type DotTone } from '@/components/dot'
import { type Fact, FactsStrip } from '@/components/facts-strip'
import { LinedTable } from '@/components/lined-table'
import { Go } from '@/components/link'
import { StacksteadTile } from '@/components/mark'
import { ProblemStrip } from '@/components/problem-strip'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Tabs } from '@/components/tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago, gb, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { diskForecast, serverState } from '@/routes/servers/head'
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
	const checks: [string, DotTone, string][] = []
	if (u) {
		checks.push(['Helper', 'ok', `Stackstead ${version(u.running)}`])
		if (!u.sourceSet) checks.push(['Updates', 'warn', 'Source needed'])
		else if (u.checkError) checks.push(['Updates', 'warn', u.checkError])
		else if (u.last?.outcome === 'updated') checks.push(['Updates', 'ok', `Installed ${when(u.last.at)}`])
		else if (u.checkedAt) checks.push(['Updates', 'ok', `Checked ${ago(u.checkedAt)}`])
	}
	return (
		<div>
			<header className="flex flex-wrap items-start justify-between gap-4.5">
				<div className="flex min-w-0 items-center gap-3.5">
					<StacksteadTile className="size-11.5 rounded-tile" iconClassName="size-4.5" />
					<div className="min-w-0">
						<h1 className="flex min-w-0 flex-wrap items-center gap-3 text-title font-semibold tracking-tight max-md:text-title-s">
							{info.data?.name ?? 'The control server'}{' '}
							<StateWord tone={updating ? 'run' : 'ok'} className="text-more">
								{updating ? 'Updating' : 'Healthy'}
							</StateWord>
						</h1>
						<p className="mt-1.25 flex flex-wrap gap-x-4 gap-y-1 text-ui text-ink-3">
							<span>Control server, runs Stackstead{u ? ` ${version(u.running)}` : ''}</span>
						</p>
						{checks.length > 0 && (
							<p className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-note">
								{checks.map(([n, tone, v]) => (
									<span key={n} className="inline-flex items-center gap-1.5">
										<Dot tone={tone} />
										<b className="font-medium">{n}</b>
										<span className="text-ink-3">{v}</span>
									</span>
								))}
							</p>
						)}
					</div>
				</div>
				<div className="flex flex-wrap gap-2">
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
							<RefreshCwIcon data-icon="inline-start" />
							Update to {version(u.offer.version)}
						</Button>
					)}
				</div>
			</header>
			<Tabs
				label="Control server sections"
				tabs={[
					['Overview', base, tab === 'overview'],
					['Logs', `${base}/logs`, tab === 'logs'],
					// The installation's own Activity (#1331), between Logs and Settings as drawn.
					['Activity', `${base}/activity`, tab === 'activity'],
					['Settings', `${base}/settings`, tab === 'settings'],
				]}
			/>
			<div className="mt-7">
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
				{tab === 'settings' && <ControlSettingsPane section={sec ?? 'updates'} />}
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
			? [
					{
						id: 'machine',
						label: 'Machine',
						// The drawing's provider, plan and region are not known to the
						// control server, so they are left out (what is not built is not drawn).
						value: `${mc.cpuCount} vCPU, ${gb(mc.memTotalBytes)}`,
					},
				]
			: []),
		{
			id: 'only',
			label: 'Runs only Stackstead',
			value: 'No apps',
			note: 'A busy app can never slow the dashboard',
		},
	]
	return (
		<div className="@container grid gap-8.5">
			{!u ? (
				<p className="text-ink-2">{updates.isError ? 'Its version could not be read.' : 'Looking…'}</p>
			) : running ? (
				<section className="rounded-card bg-brand-soft px-5 py-4">
					<div className="flex flex-wrap items-center gap-x-3.5 gap-y-3">
						<RefreshCwIcon className="size-4.5 shrink-0 text-brand" aria-hidden="true" />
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
										<CheckIcon className="size-3 text-ok-ink" aria-hidden="true" />
									) : states[i] === 'run' ? (
										<RefreshCwIcon className="size-3 animate-spin text-brand" aria-hidden="true" />
									) : (
										<ClockIcon className="size-3 text-ink-3" aria-hidden="true" />
									)}
								</span>
								{label(version(progress?.version ?? ''))}
							</li>
						))}
					</ol>
				</section>
			) : progress?.error ? (
				<ProblemStrip
					tone="err"
					title={`The update to ${version(progress.version)} did not finish`}
					cause={progress.error}
				>
					<Go href={settings('updates')} className={buttonVariants({ size: 'sm' })}>
						See why
					</Go>
				</ProblemStrip>
			) : !u.sourceSet ? (
				<ProblemStrip
					tone="warn"
					title="This installation cannot update yet."
					cause="Add the release bucket and its read-only keys in Updates."
				>
					<Go href={settings('updates')} className={buttonVariants({ size: 'sm' })}>
						Set the update source
					</Go>
				</ProblemStrip>
			) : offer ? (
				<section className="rounded-card bg-brand-soft px-5 py-4">
					<div className="flex flex-wrap items-center gap-x-3.5 gap-y-3">
						<RefreshCwIcon className="size-4.5 shrink-0 text-brand" aria-hidden="true" />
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
							<SparklesIcon data-icon="inline-start" />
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

			<Section
				title="Servers it looks after"
				count={servers.data?.length}
				action={
					<Go href={`/${w.id}/new/server`} className={buttonVariants({ variant: 'ghost', size: 'sm' })}>
						<PlusIcon className="size-3.5" aria-hidden="true" />
						Add a server
					</Go>
				}
			>
				{servers.isError && <p className="text-ink-2">The servers could not be read.</p>}
				{servers.data && (
					<LinedTable
						label="Servers it looks after"
						rows={servers.data}
						rowKey={(s) => s.id}
						empty="No server has joined this workspace yet."
						cols={[
							{
								id: 'server',
								role: 'name',
								h: 'Server',
								w: 'minmax(160px, 1.2fr)',
								cell: (s) => (
									<Go
										href={`/${w.id}/servers/${s.name}`}
										className="group flex min-w-0 items-center gap-2.5 text-ink"
									>
										<ServerIcon className="size-4 text-ink-3" aria-hidden="true" />
										<b className="font-semibold group-hover:text-brand">{s.name}</b>
									</Go>
								),
							},
							{
								id: 'state',
								h: 'State',
								w: 'minmax(150px, 1fr)',
								cell: (s) => {
									const st = serverState(s, 'row', diskForecast(alerts.data, s.id))
									return <StateWord tone={st.tone}>{st.word}</StateWord>
								},
							},
							{
								id: 'helper',
								h: 'Helper',
								w: '130px',
								cell: (s) => (s.agentVersion ? version(s.agentVersion) : 'No helper yet'),
							},
							{
								id: 'answers',
								h: 'Answers in',
								w: '110px',
								cell: (s) => (
									<span className="tabular-nums">{s.answersInMs != null ? `${s.answersInMs} ms` : '—'}</span>
								),
							},
							{
								id: 'apps',
								h: 'Apps',
								w: '90px',
								cell: (s) => (
									<span className="tabular-nums">
										{ov.data?.servers.find((x) => x.id === s.id)?.apps.length ?? '—'}
									</span>
								),
							},
							{
								id: 'open',
								role: 'end',
								h: '',
								hLabel: 'Open',
								w: '40px',
								className: 'flex justify-end',
								cell: (s) => (
									<Go href={`/${w.id}/servers/${s.name}`} aria-label={`Open ${s.name}`}>
										<ChevronRightIcon className="size-4 text-ink-3" aria-hidden="true" />
									</Go>
								),
							},
						]}
					/>
				)}
			</Section>

			<section>
				<h2 className="mb-3 flex items-center gap-1.75 text-h2 font-semibold tracking-h2">What it is</h2>
				<FactsStrip label="What the control server is" items={facts} />
			</section>
		</div>
	)
}
