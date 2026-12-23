// Back from GitHub, v10 (redesign/v10 core/views/github.js, welcome.css .end11): where GitHub sends
// people back to (/github?step=...) after the app was made, an account was
// added or asked for, or it did not finish. Each ending says what happened in
// the control server's own words, what it means, and leads on; what comes next is under it. Words are
// never taken from the address (anyone can make a link): a failure's reason
// is fetched by its reference, and only the person it happened to can read it.
// Not yet known here (#874): where the person started, what GitHub granted as
// read back from GitHub, and which account was just added.
import { useMutation, useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { repositoriesQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { FactRows } from '@/components/fact-rows'
import { Glyph, type GlyphName } from '@/components/glyph'
import { BrandMark } from '@/components/mark'
import { Panel, Titled } from '@/components/panel'
import { Button, buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import type { GitHubStatus } from '@/routes/settings/GitHub'

/** What GitHub's return says. */
export type GitHubReturn = { step?: string; ws?: string; ref?: string }

/** What the app asks GitHub for (internal/github Permissions), in words. */
const ASKS: [string, string][] = [
	['It may read', 'Code, and commit statuses'],
	['It may write', 'Checks and deployments, to show a deploy on GitHub'],
	['Nothing else', 'No issues, no settings, no repositories you do not share'],
]

/** Why connecting can stop, besides the reason the server gave. */
const STOPS: [string, string][] = [
	['You pressed Cancel on GitHub', 'Nothing was made; try again when ready'],
	['The app’s name was taken', 'Names are unique on GitHub; replacing it makes another'],
	['GitHub could not reach this server', `It needs HTTPS at ${window.location.host}`],
]

const TONE = {
	ok: ['bg-ok-soft text-ok-ink', 'okc'],
	bad: ['bg-err-soft text-err-ink', 'alert'],
	wait: ['bg-brand-soft text-brand', 'clock'],
} as const satisfies Record<string, [string, GlyphName]>

const TILE = 'grid size-14 place-items-center rounded-card border border-line-strong bg-surface shadow-panel'
const DASH = 'w-6.5 border-t-2 border-dashed border-current opacity-45'

/** The ending: Stackstead and GitHub with what became of the line between them, what it means, and what to do. */
function Ending({
	tone,
	title,
	children,
	actions,
}: {
	tone: keyof typeof TONE
	title: string
	children: ReactNode
	actions: ReactNode
}) {
	const [colour, icon] = TONE[tone]
	const ink = colour.split(' ')[1]
	return (
		<Panel v7="ending" label={title} className="px-5.5 py-8.5 text-center max-page:px-4">
			<div role={tone === 'bad' ? 'alert' : 'status'}>
				<div aria-hidden className={cn('mb-5 flex items-center justify-center', ink)}>
					<span data-v7="end-tile" className={TILE}>
						<BrandMark className="size-7.25" />
					</span>
					<span className={DASH} />
					<span
						data-v7="end-tone"
						className={cn('grid size-8 shrink-0 place-items-center rounded-half', colour)}
					>
						<Glyph name={icon} />
					</span>
					<span className={DASH} />
					<span className={cn(TILE, 'text-ink')}>
						<Glyph name="github" className="size-7.25" />
					</span>
				</div>
				<h2 data-v7="end-title" className="text-end font-switch tracking-end">
					{title}
				</h2>
				<p data-v7="end-text" className="mx-auto mt-1.5 max-w-130 text-ink-2">
					{children}
				</p>
			</div>
			<div className="mt-5.5 flex flex-wrap justify-center gap-2.5">{actions}</div>
		</Panel>
	)
}

/** One panel under the ending. */
function Block({
	icon,
	title,
	count,
	children,
}: {
	icon: GlyphName
	title: string
	count?: number
	children: ReactNode
}) {
	return (
		<Panel title={<Titled icon={icon}>{title}</Titled>} count={count} label={title} v7="end-block">
			<div className="px-5.5 pb-5.5 text-ink-2 max-page:px-4">{children}</div>
		</Panel>
	)
}

/** The page GitHub returns to. */
export function GitHubLanding({ step, ws, ref }: GitHubReturn) {
	const me = useMe()
	// The address is anyone's to write: only one of this person's own workspaces is used.
	const mine = me.data?.workspaces ?? []
	// The server sends the workspace's real id; the dashboard's id for it is its short name (#1826).
	const target = mine.find((w) => (w.uuid ?? w.id) === ws)?.id ?? mine[0]?.id
	const wsPath = `/api/v1/workspaces/${encodeURIComponent(target ?? '')}`
	const failed = !['created', 'installed', 'requested'].includes(step ?? '')
	const reason = useQuery({
		queryKey: ['github', 'failure', ref],
		queryFn: () => api<{ message: string }>(`/api/v1/github/failures/${encodeURIComponent(ref ?? '')}`),
		enabled: failed && Boolean(ref),
		retry: false,
	})
	const status = useQuery({
		queryKey: ['github', target],
		queryFn: () => api<GitHubStatus>(`${wsPath}/github`),
		enabled: Boolean(target),
		// Waiting for an organisation's owner: the account shows by itself once one approves.
		refetchInterval: step === 'requested' ? 60_000 : false,
	})
	const repos = useQuery({
		...repositoriesQuery(target ?? ''),
		enabled: Boolean(target) && step === 'installed',
	})
	const install = useMutation({
		mutationFn: () => api<{ url: string }>(`${wsPath}/github/install`, { method: 'POST', body: {} }),
		onSuccess: (r) => window.location.assign(r.url),
	})
	const slug = status.data?.app?.slug

	const settings = (label: string, primary = false) =>
		target && (
			<Link
				to="/$ws/settings/$section"
				params={{ ws: target, section: 'github' }}
				className={buttonVariants({ variant: primary ? 'default' : 'outline' })}
			>
				{label}
			</Link>
		)
	const addApp = (primary: boolean) =>
		target && (
			<Link
				to="/$ws/new/app"
				params={{ ws: target }}
				className={buttonVariants({ variant: primary ? 'default' : 'outline' })}
			>
				Add an app
			</Link>
		)
	const addAccount = (label: string, primary: boolean) =>
		target && (
			<Button
				variant={primary ? 'default' : 'outline'}
				disabled={install.isPending}
				onClick={() => install.mutate()}
			>
				<Glyph name="github" />
				{label}
			</Button>
		)

	let lead: string
	let body: ReactNode
	if (step === 'created') {
		lead = 'From connecting GitHub to this control server.'
		body = (
			<>
				<Ending
					tone="ok"
					title="GitHub is connected"
					actions={
						<>
							{addAccount('Add an account on GitHub', true)}
							{settings('Later')}
						</>
					}
				>
					{slug ? (
						<>
							The GitHub app <span className="font-mono text-mono text-ink">{slug}</span> was made for this
							control server.
						</>
					) : (
						'The GitHub app was made for this control server.'
					)}
				</Ending>
				<Block icon="users" title="Next: whose code">
					<p>
						Add your account and the organisations whose code your apps build. On GitHub you choose which
						repositories it may read.
					</p>
				</Block>
				<Block icon="shield" title="What it asks GitHub for">
					<FactRows rows={ASKS} strong />
				</Block>
			</>
		)
	} else if (step === 'installed') {
		const list = repos.data ?? []
		lead = 'From adding an account on GitHub.'
		body = (
			<>
				<Ending
					tone="ok"
					title="The account was added"
					actions={
						<>
							{addApp(true)}
							{settings('Settings, GitHub')}
						</>
					}
				>
					{repos.data && (
						<>
							GitHub shares {list.length} {list.length === 1 ? 'repository' : 'repositories'} with this
							workspace.{' '}
						</>
					)}
					Pushes to {repos.data ? 'them' : 'its repositories'} can now deploy by themselves.
				</Ending>
				<Block icon="github" title="The repositories it shares" count={repos.data && list.length}>
					{repos.isError && (
						<div className="mb-3 flex flex-wrap items-center gap-3">
							<FormError>{repos.error.message}</FormError>
							<Button variant="outline" size="sm" onClick={() => repos.refetch()}>
								Try again
							</Button>
						</div>
					)}
					{list.length > 0 && (
						<ul>
							{list.map((r) => (
								<li
									key={r.repoId}
									data-v7="end-repo"
									className="flex items-center gap-3 border-b border-line py-3.25"
								>
									<Glyph name="box" className="shrink-0 text-ink-3" />
									<div className="min-w-0">
										<p className="font-mono text-ui font-medium text-ink">{r.fullName}</p>
										<p className="mt-0.75 text-note text-ink-3">
											{r.defaultBranch}
											{r.private ? ', private' : ', public'}
										</p>
									</div>
								</li>
							))}
						</ul>
					)}
					<p className="mt-3.5 text-more text-ink-3">
						Missing one? Add it to the app’s access on GitHub; it shows here within a minute.
					</p>
				</Block>
			</>
		)
	} else if (step === 'requested') {
		lead = 'From adding an organisation on GitHub.'
		body = (
			<>
				<Ending
					tone="wait"
					title="Waiting for an owner of the organisation"
					actions={
						<>
							{settings('Settings, GitHub', true)}
							{addAccount('Add my own account', false)}
						</>
					}
				>
					GitHub asked the organisation’s owners to approve the app. Once one does, it shows in Settings,
					GitHub by itself; you can leave this page.
				</Ending>
				<Block icon="users" title="While you wait">
					<p>
						Ask an owner to open GitHub, Settings, GitHub Apps, Pending requests, and approve{' '}
						{slug ? <span className="font-mono text-mono text-ink">{slug}</span> : 'the app'}. Your own
						account’s repositories can be added now.
					</p>
				</Block>
			</>
		)
	} else {
		lead = 'From connecting GitHub.'
		body = (
			<>
				<Ending
					tone="bad"
					title="Connecting GitHub did not finish"
					actions={
						<>
							{settings('Try again from Settings, GitHub', true)}
							{addApp(false)}
						</>
					}
				>
					{reason.data?.message ?? 'Nothing was saved, and nothing changed on GitHub.'}
				</Ending>
				<Block icon="info" title="Other reasons it stops">
					<FactRows rows={STOPS} strong />
				</Block>
			</>
		)
	}

	return (
		<div className="mx-auto max-w-190 tracking-body">
			<header className="mb-6.5">
				<h1 data-v7="land-title" className="text-page font-title8 tracking-title8 max-page:text-page-s">
					Back from GitHub
				</h1>
				<p className="mt-1.5 text-ink-2">{lead}</p>
			</header>
			<div className="grid gap-4">
				{body}
				<FormError>{install.error?.message}</FormError>
			</div>
		</div>
	)
}
