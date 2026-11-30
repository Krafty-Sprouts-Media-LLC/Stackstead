// The control server's page (redesign/v6 views/servers.js, ctlOverview; the
// owner's ruling, 2026-11-23): the server Stackstead itself runs on, with the
// tabs Overview, Terminal and Settings, like any server. Overview: Stackstead
// (its version, an update on offer, its address, its own backup) and the
// servers it talks to. Settings: its updates, address, what it keeps, its own
// backup, everyone on the installation and every workspace. Instance admins.
import { useQuery } from '@tanstack/react-query'
import { ArrowRightIcon, CircleCheckIcon, RefreshCwIcon, ServerIcon, SparklesIcon } from 'lucide-react'
import { useState } from 'react'
import type { ServiceCoverage } from '@/api/backups'
import { api } from '@/api/client'
import { updatesQuery } from '@/api/updates'
import { AskButton } from '@/assistant/Dock'
import { Empty } from '@/components/empty'
import { Go } from '@/components/link'
import { Markdown } from '@/components/markdown'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Tabs } from '@/components/tabs'
import { Tag } from '@/components/tag'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago } from '@/lib/format'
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
	const base = `/${w.id}/control`
	const running = updates.data?.running
	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-start justify-between gap-4">
				<div className="flex min-w-0 items-start gap-3.5">
					<span
						className="grid size-11.5 shrink-0 place-items-center rounded-xl bg-ink text-bg"
						aria-hidden="true"
					>
						<ServerIcon className="size-5" />
					</span>
					<div className="min-w-0">
						<div className="flex flex-wrap items-center gap-2.5">
							<h1 className="text-title font-semibold tracking-tight">The control server</h1>
							<StateWord tone="ok" className="text-ui">
								Healthy
							</StateWord>
						</div>
						<p className="mt-1 flex flex-wrap gap-x-4 gap-y-1 text-note text-ink-3">
							<span>Control server</span>
							<span>Runs Stackstead{running ? ` ${version(running)}` : ''}</span>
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

function Overview() {
	const w = useCurrentWorkspace()
	const [notes, setNotes] = useState(false)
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
	return (
		<div className="grid grid-cols-1 gap-x-12 gap-y-10 lg:grid-cols-3">
			<div className="grid min-w-0 content-start gap-10 lg:col-span-2">
				<Section title="Stackstead">
					{!u ? (
						<p className="text-ink-2">{updates.isError ? 'Its version could not be read.' : 'Looking…'}</p>
					) : running ? (
						<div className="flex flex-wrap items-center gap-3 rounded-2xl bg-sunken px-5 py-4">
							<RefreshCwIcon className="size-4.5 animate-spin text-brand" aria-hidden="true" />
							<p className="min-w-60 flex-1">
								<b className="font-semibold">Updating to {version(progress?.version ?? '')}</b>
								<span className="block text-ink-2 first-letter:uppercase">
									{progress?.step}. Apps keep running while it updates. About a minute.
								</span>
							</p>
							<Go href={settings('updates')} className={buttonVariants({ size: 'sm', variant: 'outline' })}>
								Watch it
							</Go>
						</div>
					) : progress?.error ? (
						<div className="flex flex-wrap items-center gap-3 rounded-2xl bg-sunken px-5 py-4">
							<p className="min-w-60 flex-1">
								<b className="font-semibold">The update to {version(progress.version)} did not finish</b>
								<span className="block text-ink-2">{progress.error}</span>
							</p>
							<Go href={settings('updates')} className={buttonVariants({ size: 'sm' })}>
								See why
							</Go>
						</div>
					) : offer ? (
						<>
							<div className="flex flex-wrap items-center gap-3 rounded-2xl bg-sunken px-5 py-4">
								<RefreshCwIcon className="size-4.5 text-brand" aria-hidden="true" />
								<p className="min-w-60 flex-1">
									<b className="font-semibold">{version(offer.version)} is ready</b>
									<span className="block text-ink-2">
										You run {version(u.running)}. Apps keep running while it updates.
									</span>
								</p>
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
										<div className="max-h-72 overflow-auto rounded-xl p-3 ring-1 ring-line">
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
						</>
					) : (
						<p className="inline-flex items-center gap-2">
							<CircleCheckIcon className="size-4.5 text-ok" aria-hidden="true" />
							Up to date, {version(u.running)}
						</p>
					)}
					<dl className="mt-4 divide-y divide-line">
						<div className="flex flex-wrap justify-between gap-x-6 gap-y-0.5 py-2.5">
							<dt>Address</dt>
							<dd className="font-mono text-ink-2">{control.data?.publicUrl ?? '—'}</dd>
						</div>
						<div className="flex flex-wrap justify-between gap-x-6 gap-y-0.5 py-2.5">
							<dt>Its own backup</dt>
							<dd className="text-ink-2">
								{last ? `Last good copy ${ago(last)}` : backup.data ? 'Not backed up yet' : '—'}{' '}
								<Go href={settings('backup')} className="text-brand hover:underline">
									Change
								</Go>
							</dd>
						</div>
						<div className="flex flex-wrap justify-between gap-x-6 gap-y-0.5 py-2.5 text-ink-3 opacity-70">
							<dt>Its database</dt>
							<dd>
								Its size <Tag>Coming soon</Tag>
							</dd>
						</div>
					</dl>
				</Section>

				<Section title="Servers it talks to" count={servers.data?.length}>
					{servers.data?.length === 0 ? (
						<p className="text-ink-2">No server has joined this workspace yet.</p>
					) : (
						<ul className="divide-y divide-line">
							{(servers.data ?? []).map((s) => {
								const [tone, word] = CONN[s.status]
								return (
									<li key={s.id}>
										<Go
											href={`/${w.id}/servers/${s.name}`}
											className="flex items-center gap-3 py-3 hover:bg-sunken"
										>
											<b className="min-w-0 flex-1 font-medium">{s.name}</b>
											<StateWord tone={tone} className="text-note">
												{word}
											</StateWord>
											<span className="text-note text-ink-3 max-sm:hidden">
												{s.agentVersion ? `Helper ${version(s.agentVersion)}` : 'No helper yet'}
												{s.lastSeenAt ? `, ${ago(s.lastSeenAt)}` : ''}
											</span>
											<ArrowRightIcon className="size-4 text-ink-3" aria-hidden="true" />
										</Go>
									</li>
								)
							})}
						</ul>
					)}
				</Section>
			</div>
			<aside className="grid content-start gap-5 text-ui">
				<div>
					<p className="text-note text-ink-3">Runs only Stackstead</p>
					<p className="mt-1 text-ink-2">No apps run here, so a busy app can never slow the dashboard.</p>
				</div>
				<div className="text-ink-3 opacity-70">
					<p className="text-note">This machine</p>
					<p className="mt-1">
						Its CPU, memory, disk and network, and its provider. <Tag>Coming soon</Tag>
					</p>
				</div>
			</aside>
		</div>
	)
}
