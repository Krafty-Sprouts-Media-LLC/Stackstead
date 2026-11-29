// An app's Deployments tab, v6 (redesign/v6 apps.js tabDeploys, depRow): the
// app's own deployments, across its parts, newest first. The line above it says
// what starts one. Each line names the release, how it ended and when; a failed
// one has Explain. Rolling back and the trigger log are per part, so they stay
// in "Each part's own" below (the drawing's Roll back to this waits for a
// rollback of a whole deployment, see docs/notes/v6-match/03-one-app.md).
import { useQueries, useQuery } from '@tanstack/react-query'
import {
	CircleCheckIcon,
	CircleDashedIcon,
	CircleXIcon,
	LoaderCircleIcon,
	RocketIcon,
	SparklesIcon,
} from 'lucide-react'
import {
	type Environment,
	type Project,
	serviceQuery,
	type WorkspaceDeployment,
	workspaceDeploymentsQuery,
} from '@/api/apps'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { Go } from '@/components/link'
import { Button, buttonVariants } from '@/components/ui/button'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { versionLabel } from '@/lib/version'
import { STEP_LABEL } from '@/routes/deployments/model'
import { RollbackTag } from '@/routes/services/rollback'
import { useCurrentWorkspace } from '@/workspace'

const HOW: Record<string, string> = {
	git: 'a push',
	dashboard: 'the dashboard',
	ci: 'CI',
	watch: 'a new image',
	rollback: 'a rollback',
	promote: 'a promotion',
	refresh: 'a new database password',
}

const took = (a?: string | null, b?: string | null) => {
	if (!a || !b) return ''
	const s = Math.max(0, Math.round((Date.parse(b) - Date.parse(a)) / 1000))
	return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, '0')} s`
}

function Mark({ status, live }: { status: string; live: boolean }) {
	if (status === 'failed') return <CircleXIcon className="size-4.5 shrink-0 text-err" aria-hidden="true" />
	if (status === 'running' || status === 'queued')
		return <LoaderCircleIcon className="size-4.5 shrink-0 animate-spin text-brand" aria-hidden="true" />
	if (status === 'succeeded')
		return (
			<CircleCheckIcon
				className={cn('size-4.5 shrink-0', live ? 'text-ok' : 'text-ink-3')}
				aria-hidden="true"
			/>
		)
	return <CircleDashedIcon className="size-4.5 shrink-0 text-ink-3" aria-hidden="true" />
}

/** The app's deployments in the environment shown. */
/** How new versions reach the app, from the triggers its deploys came by. */
function arrivals(list: WorkspaceDeployment[]): string {
	const seen = new Set(list.map((d) => d.trigger))
	const how: string[] = []
	if (seen.has('registry') || seen.has('watch')) how.push("when a part's registry shows a new image")
	if (seen.has('ci')) how.push('from CI, with a deploy token')
	how.push('when you press Deploy')
	return how.join(', or ')
}

export function AppDeployments({
	p,
	env,
	canDeploy,
	onDeploy,
}: {
	p: Project
	env?: Environment
	canDeploy: boolean
	onDeploy: () => void
}) {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
	const q = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const list = (q.data ?? []).filter((d) => d.projectId === p.id && (!env || d.environmentId === env.id))
	const liveId = list.find((d) => d.status === 'succeeded')?.id
	const going = list.some((d) => ['queued', 'running', 'waiting'].includes(d.status))
	const branch = env?.gitBranch
	// Whether any part of the app builds from Git: only then does a push deploy it.
	const sources = useQueries({
		queries: (env?.services ?? []).filter((s) => s.kind === 'app').map((s) => serviceQuery(w.id, s.id)),
	})
	const builds = sources.some((x) => x.data?.source?.active === 'git')
	return (
		<div>
			<div className="flex flex-wrap items-center justify-between gap-3">
				<p className="max-w-155 text-ink-2">
					{builds && branch ? (
						<>
							Every push to <code className="rounded bg-sunken px-1 font-mono text-note">{branch}</code>{' '}
							deploys by itself, once GitHub's checks pass.
						</>
					) : (
						`New versions arrive ${arrivals(list)}.`
					)}{' '}
					Times in {Intl.DateTimeFormat().resolvedOptions().timeZone}.
				</p>
				{canDeploy && (
					<Button disabled={going} onClick={onDeploy}>
						<RocketIcon data-icon="inline-start" />
						{builds && branch ? `Deploy ${branch}` : 'Deploy'}
					</Button>
				)}
			</div>
			<ul className="mt-2">
				{q.isError && (
					<li className="py-3 text-ink-2">The deployments could not be read. {q.error.message}</li>
				)}
				{q.isSuccess && list.length === 0 && <li className="py-3 text-ink-2">No deploys yet.</li>}
				{list.map((d) => {
					const live = d.id === liveId
					const word =
						d.status === 'failed'
							? {
									text: `Failed at ${STEP_LABEL[(d.failedStep ?? '').split(':')[0]] ?? d.failedStep ?? 'a step'}`,
									cls: 'text-err-ink',
								}
							: d.status === 'running' || d.status === 'queued'
								? { text: 'Deploying', cls: 'text-brand' }
								: d.status === 'waiting'
									? { text: 'Waiting for a choice', cls: 'text-warn-ink' }
									: d.status === 'cancelled'
										? { text: 'Cancelled', cls: 'text-ink-3' }
										: live
											? { text: 'Live', cls: 'text-ok-ink' }
											: { text: 'Replaced', cls: 'text-ink-3' }
					const t = took(d.startedAt, d.finishedAt)
					return (
						<li key={d.id} className="flex items-start gap-3 border-line py-3.5 not-first:border-t">
							<Mark status={d.status} live={live} />
							<Go href={`/${w.id}/deployments/${d.id}`} className="min-w-0 flex-1">
								<span className="block truncate font-semibold">
									{d.commitMessage || d.label || `${d.serviceNames[0] ?? ''} ${versionLabel(d.tag)}`.trim()}
								</span>
								<span className="mt-0.5 flex flex-wrap gap-x-3 gap-y-0.5 text-note text-ink-3">
									<span className={cn('font-medium', word.cls)}>{word.text}</span>
									<RollbackTag d={d} />
									{d.commit && <span className="font-mono">{d.commit.slice(0, 7)}</span>}
									<span>
										{d.trigger === 'git'
											? `a push to ${branch ?? 'its branch'}`
											: d.startedBy || (HOW[d.trigger] ?? d.trigger)}
										, {when(d.createdAt)}
									</span>
									{t && <span>took {t}</span>}
								</span>
							</Go>
							{d.status === 'failed' && assistant && (
								<button
									type="button"
									className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'text-brand')}
									onClick={() =>
										assistant.shortcut(
											{ label: 'Explain', context: { kind: 'explain', deploymentId: d.id } },
											'Why did this deploy fail?',
										)
									}
								>
									<SparklesIcon className="size-3.5" aria-hidden="true" />
									Explain
								</button>
							)}
						</li>
					)
				})}
			</ul>
		</div>
	)
}
