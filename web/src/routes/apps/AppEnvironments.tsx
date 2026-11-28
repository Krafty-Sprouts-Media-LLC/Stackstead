// An app's Environments tab, v6 (redesign/v6 environments.js tabEnvs): every
// copy of the app, each with its state, the branch it follows, its server, what
// it runs and when it was deployed. "Open" shows that copy on every other tab.
// Promoting is still done on a part's Deployments; previews and comparing are
// not built yet, so they are not drawn.
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { CopyIcon, GitBranchIcon, GlobeIcon, LockIcon, ServerIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { type Environment, type Project, workspaceDeploymentsQuery } from '@/api/apps'
import { appHue, hueStyle } from '@/components/lane'
import { Go } from '@/components/link'
import { StateWord } from '@/components/state'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { cn } from '@/lib/utils'
import { isProduction } from '@/routes/apps/env-switch'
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
	const envs = p.environments
	const mine = (deps.data ?? []).filter((d) => d.projectId === p.id)
	const prod = envs.find((e) => isProduction(e))
	const prodLive = prod
		? mine.find((d) => d.environmentId === prod.id && d.status === 'succeeded')
		: undefined
	const lead =
		envs.length === 1
			? `${p.name} runs as one copy, ${envs[0].name}. Add a copy to try changes before visitors see them.`
			: `${envs.length} copies of ${p.name}. Each has its own parts, data, variables and address.`
	return (
		<div>
			<div className="flex flex-wrap items-end justify-between gap-3">
				<p className="max-w-155 text-ink-3">{lead}</p>
				{admin && (
					<Button variant="outline" onClick={onAdd} disabled={!!adding}>
						<CopyIcon data-icon="inline-start" />
						Add a copy
					</Button>
				)}
			</div>
			{adding && <div className="mt-5">{adding}</div>}
			<ul className="mt-2.5 divide-y divide-line">
				{envs.map((e) => {
					const own = mine.filter((d) => d.environmentId === e.id)
					const live = own.find((d) => d.status === 'succeeded')
					const going = own.some((d) => ['queued', 'running', 'waiting'].includes(d.status))
					const here = e.id === current?.id
					const Icon = isProduction(e) ? GlobeIcon : GitBranchIcon
					// A copy running the same commit as production says so; one that differs can be promoted.
					const same = !isProduction(e) && !!live?.commit && live.commit === prodLive?.commit
					const state = going
						? { tone: 'run' as const, word: 'Deploying' }
						: live
							? { tone: 'ok' as const, word: 'Running' }
							: { tone: 'off' as const, word: 'Not deployed yet' }
					return (
						<li key={e.id} className="flex flex-wrap items-start gap-3.5 py-3.5">
							<span
								className="hue-tile grid size-6.5 shrink-0 place-items-center rounded-lg"
								style={hueStyle(appHue(p.name))}
								aria-hidden="true"
							>
								<Icon className="size-3.5" />
							</span>
							<div className="min-w-0 flex-1">
								<div className="flex flex-wrap items-center gap-2">
									<b className="font-semibold">{e.name}</b>
									<StateWord tone={state.tone}>{state.word}</StateWord>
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
								<p className="mt-1 flex flex-wrap items-center gap-x-3.5 gap-y-1 text-note text-ink-3">
									<span className="inline-flex items-center gap-1">
										<GitBranchIcon className="size-3.5" aria-hidden="true" />
										{e.gitBranch ? (
											<>
												Follows{' '}
												<code className="rounded-sm bg-fill px-1 font-mono text-tag">{e.gitBranch}</code>
											</>
										) : (
											'Follows no branch'
										)}
									</span>
									<span className="inline-flex items-center gap-1">
										<ServerIcon className="size-3.5" aria-hidden="true" />
										{e.serverName ? (
											<Go href={`/${w.id}/servers/${e.serverName}`} className="hover:text-ink">
												{e.serverName}
											</Go>
										) : (
											'a server that was removed'
										)}
									</span>
									<span>{count(e.services.length, 'part')}</span>
									{live?.commit && (
										<span>
											Live <span className="font-mono">{live.commit.slice(0, 7)}</span>
										</span>
									)}
									<span>{live ? `Deployed ${ago(live.createdAt)}` : 'Nothing runs yet'}</span>
								</p>
							</div>
							{!isProduction(e) && live && !same && (
								<span className="flex shrink-0 items-center gap-2">
									<Button variant="outline" size="sm" disabled>
										Promote
									</Button>
									<span className="rounded-md bg-sunken px-1.5 text-tag font-medium whitespace-nowrap text-ink-3">
										Coming soon
									</span>
								</span>
							)}
							{!here && (
								<button
									type="button"
									className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }))}
									onClick={() => navigate({ href: `${base}?env=${encodeURIComponent(e.name)}` })}
								>
									Open
								</button>
							)}
						</li>
					)
				})}
			</ul>
			<section aria-label="Previews" className="mt-7 border-t border-line pt-5">
				<div className="flex flex-wrap items-center gap-2.5">
					<h2 className="font-semibold">Previews</h2>
					<span className="rounded-md bg-sunken px-1.5 text-tag font-medium whitespace-nowrap text-ink-3">
						Coming soon
					</span>
				</div>
				<p className="mt-1.5 max-w-155 text-note text-ink-3">
					A preview is a copy for each pull request, at its own address. Stackstead does not run previews yet,
					so no pull request is listed here, and a fork's pull request has nothing to wait for.
				</p>
			</section>
		</div>
	)
}
