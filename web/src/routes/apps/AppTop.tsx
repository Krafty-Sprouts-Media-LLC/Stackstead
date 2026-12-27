// The top of every page of an app (redesign/v10 .app-head, since #2046 step 4a; v6 views/apps.js
// VIEWS.app before): its mark, name and state; its address, server and live version; Ask, Deploy
// (the brand's button) and More; its tabs; and, with more than one environment, which one is
// shown. One component for every tab, so an app looks the same wherever you land on it.
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { toast } from 'sonner'
import { alertsQuery } from '@/api/alerts'
import { appMapQuery, DATA_ROLES } from '@/api/app-map'
import { copyNamed, type Environment, type Project, workspaceDeploymentsQuery } from '@/api/apps'
import { restartEnvironment } from '@/api/restart'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { Dot, type DotTone } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { partHref } from '@/components/part-pick'
import { Button } from '@/components/ui/button'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { WARNING_BUTTON, Warning } from '@/components/warning'
import { cn } from '@/lib/utils'
import { deployVersion } from '@/lib/version'
import { AddEnvironmentDialog } from '@/routes/apps/AddEnvironment'
import { AppHeader, AppTabs, AppTile } from '@/routes/apps/app-header'
import { appState, frontPart } from '@/routes/apps/app-state'
import { ComposeImportDialog } from '@/routes/apps/ComposeImport'
import { changesWord, neverDeployed, tabMarks, useChanges } from '@/routes/apps/changes'
import { EnvSwitch, isProduction, liveCommits } from '@/routes/apps/env-switch'
import { NewServiceDialog } from '@/routes/apps/NewServiceDialog'
import { DeployDialog } from '@/routes/apps/part/DeployDialog'
import { useStop } from '@/routes/apps/stop-app'
import { partBackups, partsOnServer, partTrouble, unreachableServers } from '@/routes/apps/trouble'
import { type DeployUnit, unitsOf } from '@/routes/services/queries'
import { PinButton } from '@/shell/side-lists'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const ago = (iso: string) => {
	const s = (Date.now() - new Date(iso).getTime()) / 1000
	if (s < 90) return 'just now'
	if (s < 3600) return `${Math.round(s / 60)} min ago`
	if (s < 86400) return `${Math.round(s / 3600)} h ago`
	return `${Math.round(s / 86400)} d ago`
}

/** The app's header, tabs and environment, for the tab `tab`; env is the environment's name from the address. */
export function AppTop({
	p,
	env,
	part,
	tab,
	deployOpen,
	onDeployOpen,
	tool,
}: {
	p: Project
	env?: string
	/** The part chosen on this page, which the other pages open with. */
	part?: string
	tab: string
	/**
	 * A page of the app that is a tool of its own (redesign/v10 .toolhead82): its name is the heading,
	 * beside the copy shown, and the app and its Settings are at the right (Deploy, on Deployments).
	 */
	tool?: string
	/** The Deploy dialog's state, when the page below also opens it (the Deployments tab's Deploy button). */
	deployOpen?: boolean
	onDeployOpen?: (open: boolean) => void
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const assistant = useOptionalAssistant()
	const envs = p.environments
	const current = copyNamed(p, env)
	const map = useQuery(appMapQuery(w.id, p.id, current?.id))
	const deps = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const alerts = useQuery(alertsQuery(w.id))
	const { rows: waiting, everything } = useChanges(w.id, current?.id ?? '', !!current)
	const never = neverDeployed(everything ?? [], current)
	// The person's changes no deploy took yet; an app never deployed says so in its own words instead.
	const pending = never ? 0 : (waiting?.length ?? 0)
	const [ownDeploy, setOwnDeploy] = useState(false)
	const deploying = deployOpen ?? ownDeploy
	const setDeploying = onDeployOpen ?? setOwnDeploy
	const restartAll = useMutation({
		mutationFn: () => restartEnvironment(w.id, current?.id ?? ''),
		onSuccess: () => toast.success(`Restarting every part of ${p.name}`),
		onError: (e: Error) => toast.error(e.message),
	})
	const stop = useStop()
	const copy = { of: 'environments' as const, id: current?.id ?? '', name: p.name }
	const [adding, setAdding] = useState(false)
	const [importing, setImporting] = useState(false)
	const [addingEnv, setAddingEnv] = useState(false)

	const dev = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const trouble = partTrouble(alerts.data ?? [], deps.data ?? [])
	// On a silent server none reads running (#1712 review).
	const parts = partsOnServer(map.data?.parts ?? [], alerts.data ?? [], current?.serverId)
	// Its server serves it, but visitors cannot reach that server (#455).
	const cut = !!current && unreachableServers(alerts.data ?? []).has(current.serverId)
	const st = appState(parts, trouble, cut && parts.some((x) => x.public), partBackups(alerts.data ?? []))
	const address = frontPart(parts)?.domains[0]
	// The app's version is its last deploy of an app part: a database taken
	// along, or deployed alone, does not name it (#902).
	// A data part (a database, a cache, search) is not the app, so its version never shows as the app's.
	const dataIds = new Set(parts.filter((x) => DATA_ROLES.includes(x.role)).map((x) => x.id))
	const appPartIds = new Set(
		(current?.services ?? []).filter((s) => s.kind !== 'database' && !dataIds.has(s.id)).map((s) => s.id),
	)
	const last = (deps.data ?? []).find(
		(d) =>
			d.projectId === p.id &&
			(!current || d.environmentId === current.id) &&
			d.status === 'succeeded' &&
			(!current || d.serviceIds.some((id) => appPartIds.has(id))),
	)
	const running = (deps.data ?? []).some(
		(d) =>
			d.projectId === p.id &&
			(!current || d.environmentId === current.id) &&
			['queued', 'running', 'waiting'].includes(d.status),
	)
	const base = `/${w.id}/apps/${p.slug ?? p.id}`
	const live = liveCommits(deps.data ?? [], p.id)
	const q = current && envs.length > 1 ? `?env=${encodeURIComponent(current.name)}` : ''

	// One deploy of every app part of the environment shown; parts in a deploy group go as their group.
	const units: DeployUnit[] = unitsOf((current?.services ?? []).filter((s) => s.kind !== 'database'))

	// Deploy, with the changes waiting for it: in the app's own heading, and on its Deployments page.
	// One stopped whole has Start in its place: a deploy of it would be refused (#2192).
	const own = parts.filter((x) => x.kind !== 'outside' && x.status !== 'new')
	const isStopped = own.length > 0 && own.every((x) => x.status === 'stopped')
	const deployButton = isStopped
		? admin && (
				<Button data-match="btn" disabled={stop.starting} onClick={() => void stop.start(copy)}>
					<Glyph name="play" data-icon="inline-start" />
					Start
				</Button>
			)
		: dev &&
			units.length > 0 && (
				<Button data-match="btn" disabled={running} onClick={() => setDeploying(true)}>
					<Glyph name="rocket" data-icon="inline-start" />
					{running ? 'Deploying' : 'Deploy'}
					{/* The changes waiting for it, so a saved change is never silent (#1092). */}
					{pending > 0 && (
						<>
							<span
								aria-hidden="true"
								className="rounded-full bg-surface px-1.5 text-tag font-semibold text-brand tabular-nums"
							>
								{pending}
							</span>
							<span className="sr-only">, {changesWord(pending)} waiting</span>
						</>
					)}
				</Button>
			)

	return (
		<>
			{tool ? (
				<header
					data-match="tool-head"
					className="mb-6 flex flex-wrap items-center justify-between gap-3.5 max-page:mb-4"
				>
					<div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
						<h1 className="text-page font-title8 tracking-title8 max-page:text-page-s">{tool}</h1>
						{envs.length > 1 && current && (
							<EnvSwitch
								envs={envs}
								current={current}
								appName={p.name}
								onPick={(e) => navigate({ href: `${base}/${tab}?env=${encodeURIComponent(e.name)}` })}
								live={live}
								onAdd={admin ? () => setAddingEnv(true) : undefined}
							/>
						)}
					</div>
					<div className="flex items-center gap-3">
						<Go
							href={`${base}${q}`}
							className="inline-flex min-w-0 items-center gap-2 text-ui font-medium text-ink-2 hover:text-brand @max-tool/page:hidden"
						>
							<AppTile name={p.name} small />
							<span className="truncate">{p.name}</span>
						</Go>
						{tab === 'deployments' ? (
							deployButton
						) : dev ? (
							<Go
								href={partHref(`${base}/settings${q}`, part)}
								className="inline-flex h-8.5 items-center gap-1.75 rounded-9 border border-line-strong bg-surface px-3 text-ui font-medium hover:bg-sunken"
							>
								<Glyph name="gear" size="sm" />
								Settings
							</Go>
						) : null}
					</div>
				</header>
			) : (
				<AppHeader
					name={p.name}
					switcher={
						envs.length > 1 &&
						current && (
							<EnvSwitch
								envs={envs}
								current={current}
								appName={p.name}
								onPick={(e) =>
									navigate({
										href: `${tab === 'overview' ? base : `${base}/${tab}`}?env=${encodeURIComponent(e.name)}`,
									})
								}
								live={live}
								onAdd={admin ? () => setAddingEnv(true) : undefined}
							/>
						)
					}
					state={
						// v6 .state: a dot and a word, in the state's colour, 13 px.
						<span
							className={cn(
								'inline-flex items-center gap-1.5 text-more font-medium tracking-normal whitespace-nowrap',
								map.data ? STATE_INK[st.tone] : 'text-ink-3',
							)}
						>
							{/* Until its parts are read, it says so: never "Nothing in it yet" before it is known. */}
							<Dot tone={map.data ? st.tone : 'off'} />
							{map.data ? st.word : map.isError ? 'Not known' : 'Looking…'}
							{map.data && st.note && <span className="font-medium text-warn-ink">· {st.note}</span>}
						</span>
					}
					meta={
						<>
							{address && (
								<a
									href={`https://${address}`}
									target="_blank"
									rel="noreferrer"
									className="inline-flex items-center gap-1 text-brand hover:underline"
								>
									{address}
									<Glyph name="external" className="size-3.5" aria-hidden="true" />
								</a>
							)}
							{p.description && <span>{p.description}</span>}
							{current?.serverName && (
								<Go
									href={`/${w.id}/servers/${current.serverName}`}
									className="inline-flex items-center gap-1.5 hover:text-ink"
								>
									<Glyph name="server" className="size-3.5 text-ink-3" aria-hidden="true" />
									{current.serverName}
								</Go>
							)}
							{last && (
								<Go href={`/${w.id}/deployments/${last.id}`} className="hover:text-ink">
									Live {deployVersion(last)},{' '}
									{ago((!running && current?.liveSince) || last.finishedAt || last.createdAt)}
								</Go>
							)}
						</>
					}
					actions={
						<>
							{assistant && (
								<Button
									size="default"
									variant="ghost"
									data-match="btn-ai"
									className="text-brand"
									onClick={() => assistant.setOpen(true)}
									aria-label={`Ask the assistant about ${p.name}`}
								>
									<Glyph name="sparkle" data-icon="inline-start" />
									<span className="max-md:hidden">Ask</span>
								</Button>
							)}
							<PinButton ws={w.id} id={p.id} name={p.name} />
							{deployButton}
							<div className="relative">
								<DropdownMenu>
									<DropdownMenuTrigger
										render={<Button size="icon" variant="outline" aria-label="More" data-match="btn-icon" />}
									>
										<Glyph name="more" />
									</DropdownMenuTrigger>
									<DropdownMenuContent align="end" className="w-60">
										{dev && (
											<DropdownMenuItem
												disabled={!current || restartAll.isPending}
												onClick={() => restartAll.mutate()}
											>
												<Glyph name="refresh" />
												Restart every part
											</DropdownMenuItem>
										)}
										{admin && (
											<DropdownMenuItem onClick={() => setAddingEnv(true)}>
												<Glyph name="copy" />
												{envs.length > 1 ? 'Add a copy' : 'Add a copy, like staging'}
											</DropdownMenuItem>
										)}
										{dev && current && (
											<DropdownMenuItem onClick={() => setAdding(true)}>
												<Glyph name="plus" />
												Add a part
											</DropdownMenuItem>
										)}
										{dev && current && (
											<DropdownMenuItem onClick={() => setImporting(true)}>
												<Glyph name="layers" />
												{parts.length ? 'Import a Compose file again' : 'Import a Compose file'}
											</DropdownMenuItem>
										)}
										{dev && (
											<DropdownMenuItem onClick={() => navigate({ href: `${base}/terminal${q}` })}>
												<Glyph name="terminal" />
												Open a terminal
											</DropdownMenuItem>
										)}
										{dev && (
											<DropdownMenuItem onClick={() => navigate({ href: `${base}/logs${q}` })}>
												<Glyph name="logs" />
												Logs
											</DropdownMenuItem>
										)}
										{dev && (
											<>
												<DropdownMenuSeparator />
												<DropdownMenuItem disabled>
													<Glyph name="arrow" />
													<span>
														Move to another server
														<small className="block text-xs text-ink-3">Coming soon</small>
													</span>
												</DropdownMenuItem>
												<DropdownMenuSeparator />
												{admin && current && own.length > 0 && !isStopped && (
													<DropdownMenuItem onClick={() => stop.ask(copy)}>
														<Glyph name="ban" />
														Stop
													</DropdownMenuItem>
												)}
												<DropdownMenuItem
													variant="destructive"
													onClick={() => navigate({ href: `${base}/settings?sec=danger` })}
												>
													<Glyph name="trash" />
													Delete
												</DropdownMenuItem>
											</>
										)}
									</DropdownMenuContent>
								</DropdownMenu>
							</div>
						</>
					}
				/>
			)}
			<AppTabs
				ws={w.id}
				app={p.slug ?? p.id}
				current={tab}
				memberRole={w.role}
				query={q}
				part={part}
				deploying={running}
				marks={never ? undefined : tabMarks(waiting ?? [])}
			/>

			{stop.dialog}
			<CopyNotice
				envs={envs}
				current={current}
				hrefFor={(e) => `${base}${tab === 'overview' ? '' : `/${tab}`}?env=${encodeURIComponent(e.name)}`}
				className="mb-5"
			/>

			{dev && current && (
				<>
					<DeployDialog
						open={deploying}
						onOpenChange={setDeploying}
						units={units}
						staged={everything ?? []}
						onDeployed={() => navigate({ href: `${base}/deployments${q}` })}
					/>
					<NewServiceDialog envId={current.id} open={adding} onOpenChange={setAdding} />
					<ComposeImportDialog
						envId={current.id}
						open={importing}
						onOpenChange={setImporting}
						again={parts.length > 0}
					/>
				</>
			)}
			{admin && (
				<AddEnvironmentDialog ws={w.id} p={p} from={current} open={addingEnv} onOpenChange={setAddingEnv} />
			)}
		</>
	)
}

/** Says that a copy of the app is on screen, not production, with the way back. */
export function CopyNotice({
	envs,
	current,
	hrefFor,
	className,
}: {
	envs: Environment[]
	current?: Environment
	/** The page on screen, for another copy. */
	hrefFor: (e: Environment) => string
	className?: string
}) {
	if (envs.length < 2 || !current || isProduction(current)) return null
	const production = envs.find(isProduction)
	return (
		<div className={className}>
			<Warning
				tone="idea"
				icon="branch"
				title={`You are looking at ${current.name}`}
				cause={
					<>
						{current.gitBranch ? `Follows ${current.gitBranch}` : 'Follows no branch'}
						{current.serverName ? ` on ${current.serverName}` : ''}. Its parts, data and variables are its
						own: nothing you do here touches production.
					</>
				}
			>
				{production && (
					<Go href={hrefFor(production)} className={WARNING_BUTTON}>
						Back to production
					</Go>
				)}
			</Warning>
		</div>
	)
}

/** The state word's colour (the v6 drawing .state.ok, .warn, .bad, .live, .mute). */
const STATE_INK: Record<DotTone, string> = {
	ok: 'text-ok-ink',
	warn: 'text-warn-ink',
	err: 'text-err-ink',
	run: 'text-brand',
	off: 'text-ink-3',
}
