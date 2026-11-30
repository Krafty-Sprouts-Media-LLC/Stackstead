// The blocks of an app's Overview, as v6 draws them (redesign/v6 apps.js
// tabOverview, app.css .side-col .blk): the side column's Address, Code,
// Server, Backups, Variables and Stackstead way, one under the other with a
// line between; the quiet "Sizes and copies" link; Deploys in the main
// column; and Visitors, which says the server keeps no counts yet.
import { useMutation, useQuery } from '@tanstack/react-query'
import { ArrowRightIcon, GitBranchIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { toast } from 'sonner'
import { serviceQuery, workspaceDeploymentsQuery } from '@/api/apps'
import { coverageQuery, post } from '@/api/backups'
import { InfoHint } from '@/components/hint'
import { Go } from '@/components/link'
import { MORE, Section } from '@/components/section'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion, versionLabel } from '@/lib/version'
import { secs } from '@/routes/deployments/model'
import { StepIcon } from '@/routes/deployments/StepIcon'
import { serversQuery } from '@/routes/servers/queries'
import { serviceVarsQuery } from '@/routes/services/queries'
import { RollbackTag } from '@/routes/services/rollback'

const MB = 1024 ** 2
const size = (b: number) =>
	b >= 1024 * MB ? `${+(b / (1024 * MB)).toFixed(1)} GB` : `${Math.round(b / MB)} MB`

/** v6 .link.small: a brand link under a block. */
const LINK = 'mt-0.5 inline-block text-note font-medium text-brand hover:underline hover:underline-offset-3'

/** One block of the side column (v6 .blk): its label, its value and note, and a link. */
export function SideBlock({ label, children }: { label: ReactNode; children: ReactNode }) {
	return (
		<div className="py-3.5 first:pt-0 last:pb-0">
			<p className="mb-0.75 text-note text-ink-3">{label}</p>
			{children}
		</div>
	)
}
const Val = ({ children }: { children: ReactNode }) => <p className="font-medium break-words">{children}</p>
const Note = ({ children }: { children: ReactNode }) => (
	<p className="mt-0.5 text-note text-ink-3">{children}</p>
)

/** Where the code comes from: the repository of the app's main part, and whether a push deploys it. */
export function CodeBlock({ ws, mainId, branch }: { ws: string; mainId?: string; branch?: string }) {
	const s = useQuery({ ...serviceQuery(ws, mainId ?? ''), enabled: !!mainId })
	const git = s.data?.source?.active === 'git' ? s.data.source.git : undefined
	if (!git?.fullName) {
		return (
			<SideBlock label="Image">
				<Val>
					<span className="font-mono">
						{s.data ? `${s.data.image} · ${versionLabel(s.data.tag ?? '')}` : '…'}
					</span>
				</Val>
				<Note>Deployed from its image; no branch to push to.</Note>
			</SideBlock>
		)
	}
	return (
		<SideBlock label="Code">
			<p className="flex items-center gap-1.5 font-medium">
				<GitBranchIcon className="size-3.5 shrink-0" aria-hidden="true" />
				<span className="min-w-0 break-words">{git.fullName}</span>
			</p>
			<Note>
				{branch ? (
					<>
						Deploys on every push to <code className="rounded-sm bg-fill-2 px-1 font-mono">{branch}</code>
					</>
				) : (
					'Deploys only when you press Deploy'
				)}
			</Note>
		</SideBlock>
	)
}

/** The server, and how much of its memory the app sets aside. */
export function ServerBlock({
	ws,
	server,
	serverId,
	appName,
	held,
}: {
	ws: string
	server: string
	serverId: string
	appName: string
	held: number
}) {
	const servers = useQuery(serversQuery(ws))
	const total = servers.data?.find((x) => x.id === serverId)?.memTotalBytes
	return (
		<SideBlock label="Server">
			<Go href={`/${ws}/servers/${server}`} className="font-medium hover:underline hover:underline-offset-3">
				{server}
			</Go>
			<Note>
				{held
					? `${appName} sets aside ${size(held)}${total ? ` of its ${size(total)}` : ''}`
					: 'No memory figures yet'}
			</Note>
		</SideBlock>
	)
}

/** The app's backups: when the last good copy was made, what is in it, and Back up now. */
export function BackupsBlock({
	ws,
	projectId,
	env,
	appName,
}: {
	ws: string
	projectId: string
	env?: string
	appName: string
}) {
	const cov = useQuery(coverageQuery(ws))
	const mine = (cov.data ?? []).filter((c) => c.projectId === projectId && (!env || c.env === env))
	const last = mine
		.map((c) => c.lastOk)
		.filter((t): t is string => !!t)
		.sort()
		.at(-1)
	const now = useMutation({
		mutationFn: () =>
			Promise.all(mine.map((c) => post(`/api/v1/workspaces/${ws}/services/${c.serviceId}/backup/run`))),
		onSuccess: () => toast.success(`Backing up ${appName}: it starts within a minute.`),
		onError: (e: Error) => toast.error(e.message),
	})
	return (
		<SideBlock label="Backups">
			{mine.length === 0 ? (
				<>
					<Val>Nothing to back up</Val>
					<Note>{appName} keeps no data on the server</Note>
				</>
			) : (
				<>
					<Val>{last ? `Last good copy ${when(last)}` : 'No backup yet'}</Val>
					<Note>
						{mine.map((c) => c.name).join(', ')}
						{mine[0]?.policy ? `, ${mine[0].policy}` : ''}
					</Note>
					<button type="button" className={LINK} disabled={now.isPending} onClick={() => now.mutate()}>
						Back up now
					</button>
				</>
			)}
		</SideBlock>
	)
}

/** The variables the app's main part gets: how many, how many empty, how many Stackstead sets. */
export function VariablesBlock({ ws, app, mainId }: { ws: string; app: string; mainId?: string }) {
	const vars = useQuery({ ...serviceVarsQuery(ws, mainId ?? ''), enabled: !!mainId })
	const all = vars.data ?? []
	const empty = all.filter((v) => !v.secret && v.value === '').length
	const auto = all.filter((v) => v.source === 'automatic').length
	return (
		<SideBlock label="Variables">
			<Val>{vars.data ? `${all.length}, ${empty ? `${empty} empty` : 'all set'}` : '…'}</Val>
			{vars.data && <Note>{auto} set by Stackstead</Note>}
			<Go href={`/${ws}/apps/${app}/variables`} className={LINK}>
				Open
			</Go>
		</SideBlock>
	)
}

/**
 * The Stackstead way card on Overview (redesign/v6 way2.js): To do left and
 * exceptions, a ring of what is done, the next To do (or the first exception
 * kept on purpose when nothing is left), and what the card is for. Open goes
 * to the page.
 */
export function WayBlock({
	href,
	appName,
	done,
	of,
	left,
	exceptions,
	next,
	keep,
}: {
	href: string
	appName: string
	done: number
	of: number
	left: number
	exceptions: number
	/** The first To do not done yet, shown as "Next". */
	next?: string
	/** The first exception, shown as "Kept on purpose" when nothing is left to do. */
	keep?: string
}) {
	const r = 15
	const c = 2 * Math.PI * r
	return (
		<SideBlock
			label={
				<span className="inline-flex items-center gap-1.5">
					The Stackstead way
					<InfoHint
						text={`How ${appName} fits what Stackstead expects of an app, and what Stackstead does for it. Something to finish once, not to watch.`}
					/>
				</span>
			}
		>
			<div className="flex items-center gap-2.5">
				<svg viewBox="0 0 36 36" className="size-8.5 shrink-0 -rotate-90" aria-hidden="true">
					<circle cx="18" cy="18" r={r} fill="none" strokeWidth="4" className="stroke-line" />
					<circle
						cx="18"
						cy="18"
						r={r}
						fill="none"
						strokeWidth="4"
						strokeLinecap="round"
						className="stroke-ok"
						strokeDasharray={`${of ? (done / of) * c : c} ${c}`}
					/>
				</svg>
				<Val>
					{left ? `${left} To do left` : 'Follows it'}
					{exceptions > 0 && `, ${exceptions} ${exceptions === 1 ? 'exception' : 'exceptions'}`}
				</Val>
			</div>
			{left > 0 && next ? <Note>Next: {next}</Note> : keep ? <Note>Kept on purpose: {keep}</Note> : null}
			<Go href={href} className={LINK}>
				Open
			</Go>
		</SideBlock>
	)
}

/** Where the sizes and copies of the parts are set: a quiet link at the right of Its parts. */
export function SizesLink({ ws, app }: { ws: string; app: string }) {
	return (
		<Go href={`/${ws}/apps/${app}/settings`} className={MORE}>
			Sizes and copies
			<ArrowRightIcon className="size-3.5" aria-hidden="true" />
		</Go>
	)
}

const WORD = {
	queued: 'Queued',
	running: 'Deploying',
	waiting: 'Waiting',
	succeeded: 'Live',
	failed: 'Failed',
	cancelled: 'Cancelled',
} as const
const TONE = {
	queued: 'text-ink-3',
	running: 'text-brand',
	waiting: 'text-warn',
	succeeded: 'text-ok',
	failed: 'text-err',
	cancelled: 'text-ink-3',
} as const

/** The app's latest three deploys, in the environment shown, each opening its own page. */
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
		<Section
			title="Deploys"
			className="mt-11"
			action={
				<Go href={`/${ws}/apps/${app}/deployments`} className={MORE}>
					All
					<ArrowRightIcon className="size-3.5" aria-hidden="true" />
				</Go>
			}
		>
			{deps.isPending ? (
				<p className="text-ink-3">Reading the deploys…</p>
			) : mine.length === 0 ? (
				<p className="text-ink-3">No deploys yet.</p>
			) : (
				<ul className="divide-y divide-line">
					{mine.map((d) => (
						<li key={d.id} className="flex items-start gap-3 py-3.5 first:pt-0">
							<StepIcon state={STEP[d.status]} className="mt-0.5" />
							<div className="min-w-0 flex-1">
								<p className="font-semibold break-words">{d.commitMessage || deployVersion(d)}</p>
								<p className="mt-px flex flex-wrap gap-x-2.5 text-more text-ink-3">
									<span className={TONE[d.status]}>{WORD[d.status]}</span>
									<RollbackTag d={d} />
									<span className="font-mono">{deployVersion(d)}</span>
									<span>
										{d.startedBy || d.trigger}, {when(d.createdAt)}
									</span>
									{d.finishedAt && d.startedAt && (
										<span>
											took {secs((new Date(d.finishedAt).getTime() - new Date(d.startedAt).getTime()) / 1000)}
										</span>
									)}
								</p>
							</div>
							<Go href={`/${ws}/deployments/${d.id}`} className={cn(MORE, 'text-ink')}>
								The whole deploy
								<ArrowRightIcon className="size-3.5" aria-hidden="true" />
							</Go>
						</li>
					))}
				</ul>
			)}
		</Section>
	)
}

/** Visitors: the server does not keep visitor counts yet, so the section says so. */
export function VisitorsBlock() {
	return (
		<Section
			title="Visitors"
			className="mt-11"
			badge={<span className="text-tag text-ink-3">Coming soon</span>}
		>
			<p className="text-ink-3">Visitor counts and their chart need data the server does not keep yet.</p>
		</Section>
	)
}

/** A deploy's state as the steps' icon draws it (v6 depIcon). */
const STEP = {
	queued: 'waiting',
	running: 'running',
	waiting: 'waiting',
	succeeded: 'succeeded',
	failed: 'failed',
	cancelled: 'cancelled',
} as const
