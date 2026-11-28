// The control server's page, as v6 draws it (redesign/v6 views/servers.js,
// VIEWS.server and ctlOverview; the owner's ruling, 2026-11-23): the server
// Stackstead itself runs on, under Servers, with the tabs Overview, Terminal
// and Settings, like any server. Overview: Stackstead (its version and an
// update on offer; its database, its own backup and its address) and the
// servers it talks to; beside it, that it runs only Stackstead. The machine's
// own figures (CPU, memory, disk, network, provider) are not measured yet.
// Instance admins.
import { useQuery } from '@tanstack/react-query'
import {
	ChevronRightIcon,
	CircleCheckIcon,
	RefreshCwIcon,
	ServerIcon,
	SparklesIcon,
	TerminalIcon,
} from 'lucide-react'
import type { ServiceCoverage } from '@/api/backups'
import { api } from '@/api/client'
import { controlInfoQuery, updatesQuery } from '@/api/updates'
import { AskButton } from '@/assistant/Dock'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { Dot } from '@/components/dot'
import { Empty } from '@/components/empty'
import { Go } from '@/components/link'
import { Section } from '@/components/section'
import { Tabs } from '@/components/tabs'
import { Tag } from '@/components/tag'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { cn } from '@/lib/utils'
import { SideBlock } from '@/routes/apps/overview-blocks'
import { CONN, version } from '@/routes/servers/parts'
import { serversQuery } from '@/routes/servers/queries'
import { controlQuery } from '@/routes/settings/ControlSettings'
import { type ControlSection, ControlSettingsPane } from '@/routes/settings/ws/ControlServerSettings'
import { useCurrentWorkspace } from '@/workspace'

/** The control server's tabs. */
export type ControlTab = 'overview' | 'terminal' | 'settings'

/** v6 .kv: a quiet name and its value, on one line. */
function Kv({ name, children, off }: { name: string; children: React.ReactNode; off?: boolean }) {
	return (
		<div className={cn('flex items-baseline justify-between gap-4 py-2.25', off && 'opacity-70')}>
			<dt className="shrink-0 text-ink-3">{name}</dt>
			<dd className="min-w-0 text-right font-medium break-words">{children}</dd>
		</div>
	)
}

/** The control server's page, at one tab; sec is the Settings section open. */
export function ControlPage({ tab, sec }: { tab: ControlTab; sec?: ControlSection }) {
	const w = useCurrentWorkspace()
	const updates = useQuery(updatesQuery)
	const control = useQuery(controlQuery)
	const info = useQuery(controlInfoQuery)
	const base = `/${w.id}/control`
	const running = updates.data?.running
	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-start justify-between gap-4.5">
				<div className="flex min-w-0 items-center gap-3.5">
					<span
						className="grid size-11.5 shrink-0 place-items-center rounded-xl bg-ink text-bg"
						aria-hidden="true"
					>
						<ServerIcon className="size-5" />
					</span>
					<div className="min-w-0">
						<h1 className="flex flex-wrap items-center gap-3 text-title font-semibold tracking-tight max-md:text-title-s">
							{info.data?.name || 'The control server'}
							<span className="inline-flex items-center gap-1.5 text-more font-medium tracking-normal whitespace-nowrap text-ok">
								<Dot tone="ok" />
								Healthy
							</span>
						</h1>
						<p className="mt-1.25 flex flex-wrap gap-x-4 gap-y-1 text-ui text-ink-3">
							<span>Control server</span>
							<span>Runs Stackstead{running ? ` ${version(running)}` : ''}</span>
							{control.data?.publicUrl && (
								<span className="font-mono text-note">{control.data.publicUrl}</span>
							)}
						</p>
					</div>
				</div>
				<div className="flex gap-2">
					<AskButton
						label="Ask"
						question="Is the control server healthy?"
						subject={{ label: 'The control server', context: { kind: 'explain' } }}
					/>
					<Go href={`${base}/terminal`} className={buttonVariants({ variant: 'outline' })}>
						<TerminalIcon aria-hidden="true" />
						Terminal
					</Go>
				</div>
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

function Overview() {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
	const updates = useQuery(updatesQuery)
	const control = useQuery(controlQuery)
	const backup = useQuery({
		queryKey: ['platform-backup'],
		queryFn: () => api<{ coverage: ServiceCoverage; storage: unknown }>('/api/v1/instance/backup'),
	})
	const servers = useQuery(serversQuery(w.id))
	const u = updates.data
	const offer = u?.offer
	const progress = u?.progress
	const running = !!progress?.step && !progress.error
	const settings = (sec: string) => `/${w.id}/control/settings?sec=${sec}`
	const last = backup.data?.coverage.lastOk
	// v6 .sugg: a soft brand box with its icon, words and actions.
	const SUGG = 'flex flex-wrap items-center gap-3 rounded-xl bg-brand-soft px-3.5 py-3'
	return (
		<div className="grid gap-10 lg:flex lg:gap-14">
			<div className="min-w-0 lg:flex-1">
				<p className="mb-11 text-note text-ink-3">
					Its CPU, memory, disk and network are not measured yet. <Tag>Coming soon</Tag>
				</p>
				<Section title="Stackstead">
					{!u ? (
						<p className="text-ink-3">{updates.isError ? 'Its version could not be read.' : 'Looking…'}</p>
					) : running ? (
						<div className={SUGG}>
							<RefreshCwIcon className="size-4 animate-spin text-brand" aria-hidden="true" />
							<p className="min-w-55 flex-1">
								<b className="block font-semibold">Updating to {version(progress?.version ?? '')}</b>
								<span className="text-ui text-ink-2 first-letter:uppercase">
									{progress?.step}. Apps keep running while it updates. About a minute.
								</span>
							</p>
							<Go href={settings('updates')} className={buttonVariants({ size: 'sm', variant: 'outline' })}>
								Watch it
							</Go>
						</div>
					) : progress?.error ? (
						<div className={cn(SUGG, 'bg-warn-soft')}>
							<p className="min-w-55 flex-1">
								<b className="block font-semibold">
									The update to {version(progress.version)} did not finish
								</b>
								<span className="text-ui text-ink-2">{progress.error}</span>
							</p>
							<Go href={settings('updates')} className={buttonVariants({ size: 'sm' })}>
								See why
							</Go>
						</div>
					) : offer ? (
						<div className={SUGG}>
							<RefreshCwIcon className="size-4 text-brand" aria-hidden="true" />
							<p className="min-w-55 flex-1">
								<b className="block font-semibold">{version(offer.version)} is ready</b>
								<span className="text-ui text-ink-2">
									You run {version(u.running)}. About a minute; apps keep running.
								</span>
							</p>
							{assistant && (
								<Button
									size="sm"
									variant="ghost"
									className="text-brand"
									onClick={() =>
										assistant.shortcut(
											{ label: 'The control server', context: { kind: 'explain' } },
											`What changes in ${version(offer.version)}?`,
										)
									}
								>
									<SparklesIcon data-icon="inline-start" />
									What changes?
								</Button>
							)}
							<Go
								href={settings('updates')}
								className={cn(buttonVariants({ size: 'sm' }), 'bg-brand text-brand-ink hover:bg-brand-2')}
							>
								Update now
							</Go>
						</div>
					) : (
						<p className="inline-flex items-center gap-2">
							<CircleCheckIcon className="size-4 text-ok" aria-hidden="true" />
							Up to date, {version(u.running)}
						</p>
					)}
					<dl className="mt-4 divide-y divide-line">
						<Kv name="Its database" off>
							<span className="font-normal text-ink-3">
								Its size <Tag>Coming soon</Tag>
							</span>
						</Kv>
						<Kv name="Its own backup">
							{last ? `Last good copy ${ago(last)}` : backup.data ? 'Not backed up yet' : '—'}{' '}
							<Go href={settings('backup')} className="font-medium text-brand hover:underline">
								Change
							</Go>
						</Kv>
						<Kv name="Address">
							<span className="font-mono text-note font-normal">{control.data?.publicUrl ?? '—'}</span>
						</Kv>
					</dl>
				</Section>

				<Section title="Servers it talks to" className="mt-11">
					{servers.data?.length === 0 ? (
						<p className="text-ink-3">No server has joined this workspace yet.</p>
					) : (
						<ul className="divide-y divide-line">
							{(servers.data ?? []).map((s) => {
								const [tone, word] = CONN[s.status]
								return (
									<li key={s.id}>
										<Go
											href={`/${w.id}/servers/${s.name}`}
											className="flex min-h-13 items-center gap-3.5 py-2.5 hover:bg-sunken"
											aria-label={`${s.name}, ${word}`}
										>
											<Dot tone={tone} />
											<b className="min-w-0 flex-1 font-semibold">{s.name}</b>
											<span className="text-note text-ink-3 max-sm:hidden">
												{s.agentVersion ? `helper ${version(s.agentVersion)}` : 'no helper yet'}
												{s.lastSeenAt ? `, ${ago(s.lastSeenAt)}` : ''}
											</span>
											<ChevronRightIcon className="size-4 text-ink-3" aria-hidden="true" />
										</Go>
									</li>
								)
							})}
						</ul>
					)}
				</Section>
			</div>
			<aside className="divide-y divide-line lg:w-75 lg:shrink-0">
				<SideBlock label="Provider">
					<p className="text-ink-3">
						Not known yet <Tag>Coming soon</Tag>
					</p>
				</SideBlock>
				<SideBlock label="Runs only Stackstead">
					<p className="text-note text-ink-3">
						No apps run here, so a busy app can never slow the dashboard.
					</p>
				</SideBlock>
			</aside>
		</div>
	)
}
