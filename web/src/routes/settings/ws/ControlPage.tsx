// The control server's page (redesign/v6 views/servers.js, ctlOverview; the
// owner's ruling, 2026-11-23): the server Stackstead itself runs on, with the
// tabs Overview, Terminal and Settings, like any server. Overview: Stackstead
// (its version, an update on offer, its address, its own backup) and the
// servers it talks to. Settings: its updates, address, what it keeps, its own
// backup, everyone on the installation and every workspace. Instance admins.
import { useQuery } from '@tanstack/react-query'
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
import type { ServiceCoverage } from '@/api/backups'
import { api } from '@/api/client'
import { overviewQuery } from '@/api/overview'
import { controlInfoQuery, updatesQuery } from '@/api/updates'
import { AskButton } from '@/assistant/Dock'
import { Dot } from '@/components/dot'
import { Empty } from '@/components/empty'
import { type Fact, FactsStrip } from '@/components/facts-strip'
import { LinedTable } from '@/components/lined-table'
import { Go } from '@/components/link'
import { StacksteadTile } from '@/components/mark'
import { Markdown } from '@/components/markdown'
import { ProblemStrip } from '@/components/problem-strip'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Tabs } from '@/components/tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { cn } from '@/lib/utils'
import { CONN, version } from '@/routes/servers/parts'
import { serversQuery } from '@/routes/servers/queries'
import { controlQuery } from '@/routes/settings/ControlSettings'
import { type ControlSection, ControlSettingsPane } from '@/routes/settings/ws/ControlServerSettings'
import { useCurrentWorkspace } from '@/workspace'

/** The control server's tabs. */
export type ControlTab = 'overview' | 'terminal' | 'settings'

/** The control server's page, at one tab; sec is the Settings section open. */
export function ControlPage({ tab, sec }: { tab: ControlTab; sec?: ControlSection }) {
	const w = useCurrentWorkspace()
	const updates = useQuery(updatesQuery)
	const control = useQuery(controlQuery)
	const info = useQuery(controlInfoQuery)
	const base = `/${w.id}/control`
	const running = updates.data?.running
	return (
		<div>
			<header className="flex flex-wrap items-start justify-between gap-4.5">
				<div className="flex min-w-0 items-center gap-3.5">
					<StacksteadTile className="size-11.5 rounded-tile" iconClassName="size-4.5" />
					<div className="min-w-0">
						<h1 className="flex min-w-0 flex-wrap items-center gap-3 text-title font-semibold tracking-tight max-md:text-title-s">
							{info.data?.name ?? 'The control server'}
							<StateWord tone="ok" className="text-more tracking-normal">
								Healthy
							</StateWord>
						</h1>
						<p className="mt-1.25 flex flex-wrap gap-x-4 gap-y-1 text-ui text-ink-3">
							<span>Control server, runs Stackstead{running ? ` ${version(running)}` : ''}</span>
							{control.data?.publicUrl && <span className="font-mono">{control.data.publicUrl}</span>}
						</p>
					</div>
				</div>
				<AskButton
					label="Ask"
					question="Is the control server healthy?"
					subject={{ label: 'The control server', context: { kind: 'explain' } }}
				/>
			</header>
			<Tabs
				label="Control server sections"
				tabs={[
					['Overview', base, tab === 'overview'],
					['Terminal', `${base}/terminal`, tab === 'terminal'],
					['Settings', `${base}/settings`, tab === 'settings'],
				]}
			/>
			<div className="mt-7">
				{tab === 'overview' && <Overview />}
				{tab === 'terminal' && (
					<Empty
						title="A terminal on the control server: coming soon"
						text="A shell from the browser, as the stackstead user, with everything typed written to Activity."
					/>
				)}
				{tab === 'settings' && <ControlSettingsPane section={sec ?? 'updates'} />}
			</div>
		</div>
	)
}

/** The full changelog, which every release's notes are cut from. */
const CHANGELOG_URL = 'https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/blob/main/CHANGELOG.md'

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

function Overview() {
	const w = useCurrentWorkspace()
	const [notes, setNotes] = useState(false)
	const updates = useQuery({
		...updatesQuery,
		// While it updates the steps tick live; the page asks every two seconds until it ends.
		refetchInterval: (q) => (q.state.data?.progress?.step ? 2000 : false),
	})
	const control = useQuery(controlQuery)
	const backup = useQuery({
		queryKey: ['platform-backup'],
		queryFn: () => api<{ coverage: ServiceCoverage; storage: unknown }>('/api/v1/instance/backup'),
	})
	const servers = useQuery(serversQuery(w.id))
	const ov = useQuery(overviewQuery(w.id, '1h'))
	const u = updates.data
	const offer = u?.offer
	const progress = u?.progress
	const running = !!progress?.step && !progress.error
	const settings = (sec: string) => `/${w.id}/control/settings?sec=${sec}`
	const last = backup.data?.coverage.lastOk
	const states = updateSteps(progress?.step ?? '')
	const facts: Fact[] = [
		{
			id: 'stackstead',
			label: 'Stackstead',
			value: u ? version(u.running) : '—',
			note: offer ? `${version(offer.version)} is ready` : u ? 'Up to date' : undefined,
		},
		{
			id: 'address',
			label: 'Address',
			value: <span className="font-mono">{control.data?.publicUrl ?? '—'}</span>,
			note: 'HTTPS, renewed by itself',
		},
		{
			id: 'backup',
			label: 'Its own backup',
			value: last ? `Last good copy ${ago(last)}` : backup.data ? 'Not backed up yet' : '—',
			note: (
				<Go href={settings('backup')} className="text-brand">
					Change
				</Go>
			),
		},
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
										'relative grid size-5.25 place-items-center rounded-full bg-bg ring-1 ring-line ring-inset',
										states[i] === 'ok' && 'bg-ok-soft ring-0',
										states[i] === 'run' && 'bg-brand-soft ring-0',
									)}
								>
									{states[i] === 'ok' ? (
										<CheckIcon className="size-3 text-ok" aria-hidden="true" />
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
							aria-expanded={notes}
							onClick={() => setNotes((n) => !n)}
						>
							<SparklesIcon data-icon="inline-start" />
							What changes?
						</Button>
						<Go href={settings('updates')} className={buttonVariants({ size: 'sm' })}>
							Update now
						</Go>
					</div>
					{notes && (
						<div className="mt-3 grid gap-2">
							{offer.changelog.trim() ? (
								<div className="max-h-72 overflow-auto rounded-xl bg-bg p-3">
									<Markdown text={offer.changelog} />
								</div>
							) : (
								<p className="text-ink-2">No notes came with {version(offer.version)}.</p>
							)}
							<a
								href={CHANGELOG_URL}
								target="_blank"
								rel="noreferrer noopener"
								className="text-note text-brand hover:underline"
							>
								The full changelog
							</a>
						</div>
					)}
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
									const [tone, word] = CONN[s.status]
									return <StateWord tone={tone}>{word}</StateWord>
								},
							},
							{
								id: 'helper',
								h: 'Helper',
								w: '130px',
								cell: (s) => (s.agentVersion ? version(s.agentVersion) : 'No helper yet'),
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
								h: <span className="sr-only">Open</span>,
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
