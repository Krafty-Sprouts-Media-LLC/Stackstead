// The side blocks of an app's Overview, v6 (redesign/v6 apps.js tabOverview):
// the latest deploys, the code and image, variables, backups and the sizes
// link. Visitors is not here: the server keeps no visitor counts yet, so the
// block says so instead of drawing numbers.
import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { type Project, type WorkspaceDeployment, workspaceDeploymentsQuery } from '@/api/apps'
import { Go } from '@/components/link'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'

const OUTLINE = cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong')

const ago = (iso?: string | null) => {
	if (!iso) return ''
	const s = (Date.now() - new Date(iso).getTime()) / 1000
	if (s < 90) return 'just now'
	if (s < 3600) return `${Math.round(s / 60)} min ago`
	if (s < 86400) return `${Math.round(s / 3600)} h ago`
	return `${Math.round(s / 86400)} d ago`
}

const WORD: Record<WorkspaceDeployment['status'], string> = {
	queued: 'Queued',
	running: 'Deploying',
	waiting: 'Waiting',
	succeeded: 'Deployed',
	failed: 'Failed',
	cancelled: 'Cancelled',
}

/** A titled side block with its link on the right. */
function Block({
	title,
	link,
	children,
}: {
	title: string
	link?: { href: string; label: string }
	children: ReactNode
}) {
	return (
		<div>
			<div className="flex items-baseline justify-between gap-2">
				<p className="text-note text-ink-3">{title}</p>
				{link && (
					<Go href={link.href} className="text-note text-brand hover:underline">
						{link.label}
					</Go>
				)}
			</div>
			<div className="mt-1">{children}</div>
		</div>
	)
}

/** The app's latest three deploys, in the environment shown. */
export function DeploysBlock({
	ws,
	app,
	projectId,
	envId,
}: {
	ws: string
	app: string
	projectId: string
	envId?: string
}) {
	const deps = useQuery(workspaceDeploymentsQuery(ws, 'limit=50'))
	const mine = (deps.data ?? [])
		.filter((d) => d.projectId === projectId && (!envId || d.environmentId === envId))
		.slice(0, 3)
	return (
		<Block title="Latest deploys" link={{ href: `/${ws}/apps/${app}/deployments`, label: 'All' }}>
			{deps.isPending ? (
				<p className="text-ink-2">Reading the deploys…</p>
			) : mine.length === 0 ? (
				<p className="text-ink-2">No deploys yet.</p>
			) : (
				<ul className="grid gap-1.5">
					{mine.map((d) => (
						<li key={d.id} className="flex items-baseline justify-between gap-2">
							<span className="font-medium">{WORD[d.status]}</span>
							<span className="truncate text-note text-ink-3">
								{d.tag || d.trigger} · {ago(d.finishedAt ?? d.startedAt ?? d.createdAt)}
							</span>
						</li>
					))}
				</ul>
			)}
		</Block>
	)
}

/** Where the code comes from: the environment's branch, which a push deploys. */
export function CodeBlock({
	ws,
	app,
	project,
	branch,
}: {
	ws: string
	app: string
	project: Project
	branch?: string
}) {
	return (
		<Block title="Code and image" link={{ href: `/${ws}/apps/${app}/settings`, label: 'Change' }}>
			<p className="font-medium">{project.name}</p>
			<p className="text-note text-ink-3">
				{branch ? `A push to ${branch} deploys it` : 'Deployed from its image; no branch to push to'}
			</p>
		</Block>
	)
}

/** The app's variables, opened from its own tab. */
export function VariablesBlock({ ws, app }: { ws: string; app: string }) {
	return (
		<Block title="Variables" link={{ href: `/${ws}/apps/${app}/variables`, label: 'Open' }}>
			<p className="text-ink-2">The values the app's parts read, kept per environment.</p>
		</Block>
	)
}

/** Backups for the app's data, opened from the backups page. */
export function BackupsBlock({ ws }: { ws: string }) {
	return (
		<Block title="Backups" link={{ href: `/${ws}/backups`, label: 'Open' }}>
			<p className="text-ink-2">The backups of the app's data.</p>
		</Block>
	)
}

/** Where the sizes and copies of the parts are set. */
export function SizesLink({ ws, app }: { ws: string; app: string }) {
	return (
		<Go href={`/${ws}/apps/${app}/settings`} className={OUTLINE}>
			Sizes and copies
		</Go>
	)
}

/** Visitors: the server does not keep visitor counts yet, so the block says so. */
export function VisitorsBlock() {
	return (
		<div className="rounded-2xl px-5 py-4 ring-1 ring-line">
			<div className="flex items-center justify-between gap-2">
				<p className="font-semibold">Visitors</p>
				<span className="text-tag text-ink-3">Coming soon</span>
			</div>
			<p className="mt-1 text-note text-ink-3">
				Visitor counts and their chart need data the server does not keep yet.
			</p>
		</div>
	)
}
