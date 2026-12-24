// An app's Environments (redesign/v10-refresh refresh-tools.js copiesDesk10): its copies in one panel, each
// with its name, its state, and the branch it follows, what it runs, its address, its server and the
// memory its parts use now; Look shows a copy on every other page. The pull request previews are in a
// second panel (previews-list.tsx) with their rules, Allow and Decline. A copy's address and memory come
// from its own parts (its map); until those are read the cells say so. Promoting a whole copy is not
// built yet, so its button says Coming soon. A preview is not listed as a copy.
import { useQueries, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { alertsQuery } from '@/api/alerts'
import { appMapQuery } from '@/api/app-map'
import { type Environment, type Project, workspaceDeploymentsQuery } from '@/api/apps'
import { DataRow } from '@/components/data-row'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Panel } from '@/components/panel'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion } from '@/lib/version'
import { appState, frontPart } from '@/routes/apps/app-state'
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
		<div className="grid gap-5.5">
			<Panel
				match="copies"
				label="Copies"
				title="Copies"
				count={envs.length}
				action={
					admin && (
						<Button variant="outline" size="sm" onClick={onAdd} disabled={!!adding}>
							<Glyph name="copy" size="sm" />
							Add a copy
						</Button>
					)
				}
			>
				<p className="px-5.5 pb-4 text-note text-ink-3 max-page:px-4">{lead}</p>
				{adding && <div className="border-t border-line px-5.5 py-5 max-page:px-4">{adding}</div>}
				{envs.map((e, i) => {
					const own = mine.filter((d) => d.environmentId === e.id)
					const live = own.find((d) => d.status === 'succeeded')
					const going = own.some((d) => ['queued', 'running', 'waiting'].includes(d.status))
					const here = e.id === current?.id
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
					const address = frontPart(parts)?.domains[0]
					const sampled = parts.some((x) => x.sampledAt)
					const used = parts.reduce((t, x) => t + (x.kind === 'outside' ? 0 : x.memBytes), 0)
					return (
						<DataRow
							key={e.id}
							match="copy"
							label={e.name}
							icon={isProduction(e) ? 'layers' : 'branch'}
							tint={isProduction(e)}
							name={
								<>
									<span>{e.name}</span>
									{isProduction(e) && (
										<Glyph
											name="lock"
											size="sm"
											label="Guarded: promoting into it asks once more"
											className="text-ink-3"
										/>
									)}
									{same && <Mark className="bg-ok-soft text-ok-ink">Same as production</Mark>}
									{here && envs.length > 1 && <Mark className="bg-brand-soft text-brand">On this page</Mark>}
								</>
							}
							state={
								<StateWord tone={state.tone} className="whitespace-normal">
									{state.word}
								</StateWord>
							}
							actions={
								<>
									{!isProduction(e) && (
										<Button
											size="sm"
											disabled
											title="Promoting a whole copy is coming soon. One part is promoted from Deployments."
										>
											Promote
											<span className="text-tag font-normal">Coming soon</span>
										</Button>
									)}
									{!here && (
										<Button
											variant="ghost"
											size="sm"
											onClick={() => navigate({ href: `${base}?env=${encodeURIComponent(e.name)}` })}
										>
											Look
										</Button>
									)}
								</>
							}
							cells={[
								{
									label: 'Branch',
									value: e.gitBranch ? (
										<code className="font-mono wrap-anywhere text-ink">{e.gitBranch}</code>
									) : (
										'No branch'
									),
								},
								{
									label: 'Version',
									value: live ? (
										<span>
											<span className="font-mono wrap-anywhere text-ink">
												{live.commit ? live.commit.slice(0, 7) : deployVersion(live)}
											</span>
											, {ago(live.createdAt)}
										</span>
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
									),
								},
								{
									label: 'Address',
									value: em?.isPending ? (
										<span className="text-ink-3">Looking…</span>
									) : address ? (
										<a
											href={`https://${address}`}
											target="_blank"
											rel="noreferrer"
											className="font-medium text-brand wrap-anywhere hover:underline"
										>
											{address}
										</a>
									) : (
										<span className="text-ink-3">{em?.isError ? 'Could not be read' : 'Kept private'}</span>
									),
								},
								{
									label: 'Server and memory',
									value: (
										<span className="tabular-nums">
											{e.serverName ? (
												<Go href={`/${w.id}/servers/${e.serverName}`} className="text-ink hover:text-brand">
													{e.serverName}
												</Go>
											) : (
												'A server that was removed'
											)}
											{sampled && `, ${memWords(used)}`}
											<span className="text-ink-3"> · {count(e.services.length, 'part')}</span>
										</span>
									),
								},
							]}
						/>
					)
				})}
			</Panel>
			<PreviewsSection ws={w.id} p={p} admin={admin} base={base} settings={`${base}/settings?sec=copies`} />
		</div>
	)
}

/** A mark beside a copy's name. */
function Mark({ className, children }: { className: string; children: ReactNode }) {
	return (
		<span className={cn('inline-flex h-4.5 items-center rounded-md px-1.5 text-tag font-medium', className)}>
			{children}
		</span>
	)
}
