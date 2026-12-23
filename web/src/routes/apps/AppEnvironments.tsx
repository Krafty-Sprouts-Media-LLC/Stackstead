// An app's Environments, v10 (redesign/v10 operations.js, interiors.js; the drawing's
// #/app/telema/environments): the copies as a table in one panel (its name, state, the branch it
// follows, what it runs, its address, its server and the memory its parts use now), with Look to
// show a copy on every other page, and the pull request previews in a second panel
// (previews-list.tsx) with their rules, Allow and Decline. A copy's address and memory come from
// its own parts (its map); until those are read the cells say so. Promoting a whole copy is not
// built yet, so its button says Coming soon. A preview is not listed as a copy.
import { useQueries, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { CopyIcon, GitBranchIcon, GlobeIcon, LockIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { alertsQuery } from '@/api/alerts'
import { appMapQuery } from '@/api/app-map'
import { type Environment, type Project, workspaceDeploymentsQuery } from '@/api/apps'
import { appHue, hueStyle } from '@/components/lane'
import { Go } from '@/components/link'
import { StateWord } from '@/components/state'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion } from '@/lib/version'
import { appState } from '@/routes/apps/app-state'
import { isProduction } from '@/routes/apps/env-switch'
import { memWords } from '@/routes/apps/overview-how'
import { PreviewsSection } from '@/routes/apps/previews-list'
import { partBackups, partsOnServer, partTrouble, unreachableServers } from '@/routes/apps/trouble'
import { count } from '@/routes/projects/queries'
import { useCurrentWorkspace } from '@/workspace'

/** The Environments tab; `current` is the copy the page shows, `onAdd` opens Add an environment. */
export function AppEnvironments({
	p,
	current,
	base,
	admin,
	onAdd,
	adding,
}: {
	p: Project
	current?: Environment
	/** The app's own address, /<ws>/apps/<app>. */
	base: string
	admin: boolean
	onAdd: () => void
	/** The add-a-copy form, shown in place while it is open. */
	adding?: ReactNode
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const deps = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const alerts = useQuery(alertsQuery(w.id))
	const envs = p.environments.filter((e) => e.pullRequest == null)
	const mine = (deps.data ?? []).filter((d) => d.projectId === p.id)
	const prod = envs.find((e) => isProduction(e))
	const prodLive = prod
		? mine.find((d) => d.environmentId === prod.id && d.status === 'succeeded')
		: undefined
	const lead =
		envs.length === 1
			? `${p.name} runs as one copy, ${envs[0].name}. Add a copy to try changes before visitors see them.`
			: `${envs.length} copies of ${p.name}. Each has its own parts, data, variables and address.`
	const maps = useQueries({ queries: envs.map((e) => appMapQuery(w.id, p.id, e.id)) })
	return (
		<div className="grid gap-5">
			<section
				aria-label="Copies"
				data-v7="copies"
				className="@container min-w-0 rounded-card border border-line bg-surface p-5.5 shadow-panel max-page:rounded-13 max-page:p-4"
			>
				<div className="mb-3.5 flex flex-wrap items-center gap-x-3 gap-y-2">
					<h2 className="text-h2 font-panel tracking-panel @max-strip:mr-auto">
						Copies <span className="font-normal text-ink-3 tabular-nums">{envs.length}</span>
					</h2>
					<p className="min-w-0 flex-1 text-note text-ink-3 @max-strip:order-last @max-strip:flex-none @max-strip:basis-full">
						{lead}
					</p>
					{admin && (
						<Button variant="outline" size="sm" onClick={onAdd} disabled={!!adding}>
							<CopyIcon data-icon="inline-start" />
							Add a copy
						</Button>
					)}
				</div>

				{adding && <div className="pb-5">{adding}</div>}
				<div data-v7="copies-table" className="overflow-hidden rounded-14 border border-line">
					<div
						aria-hidden="true"
						className="grid grid-cols-copies gap-3.5 border-b border-line px-4.5 py-2.5 text-fine font-medium text-ink-3 @max-strip:hidden"
					>
						<span>Copy</span>
						<span>State</span>
						<span>Follows</span>
						<span>Runs</span>
						<span>Address</span>
						<span>Server</span>
						<span className="sr-only">Actions</span>
					</div>
					{envs.map((e, i) => {
						const own = mine.filter((d) => d.environmentId === e.id)
						const live = own.find((d) => d.status === 'succeeded')
						const going = own.some((d) => ['queued', 'running', 'waiting'].includes(d.status))
						const here = e.id === current?.id
						const Icon = isProduction(e) ? GlobeIcon : GitBranchIcon
						// A copy running the same commit as production says so.
						const same = !isProduction(e) && !!live?.commit && live.commit === prodLive?.commit
						const em = maps[i]
						// What its parts do now, as its own page says it: a past deploy does not mean it still runs.
						const parts = partsOnServer(em?.data?.parts ?? [], alerts.data ?? [], e.serverId)
						const state = going
							? { tone: 'run' as const, word: 'Deploying' }
							: em?.data
								? appState(
										parts,
										partTrouble(alerts.data ?? [], deps.data ?? []),
										unreachableServers(alerts.data ?? []).has(e.serverId) && parts.some((x) => x.public),
										partBackups(alerts.data ?? []),
									)
								: { tone: 'off' as const, word: em?.isError ? 'Not known' : 'Looking…' }
						const address = parts.find((x) => x.public)?.domains[0]
						const sampled = parts.some((x) => x.sampledAt)
						const used = parts.reduce((t, x) => t + (x.kind === 'outside' ? 0 : x.memBytes), 0)
						return (
							<div
								key={e.id}
								data-v7="copy"
								className="grid grid-cols-copies items-center gap-3.5 border-b border-line px-4.5 py-3 text-sm leading-5.25 last:border-b-0 @max-strip:grid-cols-dl @max-strip:gap-x-3.5 @max-strip:gap-y-1.5"
							>
								<div className="@max-strip:col-start-1 flex min-w-0 flex-wrap items-center gap-2">
									<span
										className="hue-tile grid size-6.5 shrink-0 place-items-center rounded-lg"
										style={hueStyle(appHue(p.name))}
										aria-hidden="true"
									>
										<Icon className="size-3.5" />
									</span>
									<b className="min-w-0 font-semibold wrap-anywhere">{e.name}</b>
									{isProduction(e) && (
										<span
											title="Promoting into it asks once more."
											className="inline-flex h-4.5 items-center gap-1 rounded-md bg-sunken px-1.5 text-tag font-medium text-ink-2"
										>
											<LockIcon className="size-3" aria-hidden="true" />
											Guarded
										</span>
									)}
									{same && (
										<span className="inline-flex h-4.5 items-center rounded-md bg-ok-soft px-1.5 text-tag font-medium text-ok-ink">
											Same as production
										</span>
									)}
									{here && envs.length > 1 && (
										<span className="inline-flex h-4.5 items-center rounded-md bg-brand-soft px-1.5 text-tag font-medium text-brand">
											On this page
										</span>
									)}
								</div>
								<div className="@max-strip:col-start-1">
									<StateWord tone={state.tone}>{state.word}</StateWord>
								</div>
								<div className="@max-strip:col-start-1 min-w-0 text-ink-2">
									{e.gitBranch ? (
										<code className="rounded-sm bg-fill px-1 font-mono text-tag wrap-anywhere">
											{e.gitBranch}
										</code>
									) : (
										'No branch'
									)}
								</div>
								<div className="@max-strip:col-start-1 min-w-0 text-ink-2">
									{live ? (
										<>
											<span className="font-mono wrap-anywhere">
												{live.commit ? live.commit.slice(0, 7) : deployVersion(live)}
											</span>
											<span className="text-ink-3">, {ago(live.createdAt)}</span>
										</>
									) : (
										<span className="text-ink-3">
											{deps.isPending
												? 'Looking…'
												: deps.isError
													? 'Could not be read'
													: parts.some((x) => x.kind !== 'outside' && x.status !== 'new')
														? 'Not in the latest deploys'
														: 'Nothing runs yet'}
										</span>
									)}
									<span className="block text-fine text-ink-3">{count(e.services.length, 'part')}</span>
								</div>
								<div className="@max-strip:col-start-1 min-w-0">
									{em?.isPending ? (
										<span className="text-ink-3">Looking…</span>
									) : address ? (
										<a
											href={`https://${address}`}
											target="_blank"
											rel="noreferrer"
											className="text-brand wrap-anywhere hover:underline"
										>
											{address}
										</a>
									) : (
										<span className="text-ink-3">{em?.isError ? 'Could not be read' : 'Kept private'}</span>
									)}
								</div>
								<div className="@max-strip:col-start-1 min-w-0 text-ink-2 tabular-nums">
									{e.serverName ? (
										<Go href={`/${w.id}/servers/${e.serverName}`} className="hover:text-ink">
											{e.serverName}
										</Go>
									) : (
										'A server that was removed'
									)}
									{sampled && <span className="text-ink-3">, {memWords(used)}</span>}
								</div>
								<div className="flex items-center justify-end gap-1.5 @max-strip:col-start-2 @max-strip:row-start-1">
									{!isProduction(e) && (
										<Button
											size="sm"
											disabled
											title="Promoting a whole copy is coming soon. A part is promoted from its deploys."
										>
											Promote
											<span className="text-tag font-normal">Coming soon</span>
										</Button>
									)}
									{!here && (
										<button
											type="button"
											className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }))}
											onClick={() => navigate({ href: `${base}?env=${encodeURIComponent(e.name)}` })}
										>
											Look
										</button>
									)}
								</div>
							</div>
						)
					})}
				</div>
			</section>
			<PreviewsSection ws={w.id} p={p} admin={admin} base={base} settings={`${base}/settings?sec=copies`} />
		</div>
	)
}
