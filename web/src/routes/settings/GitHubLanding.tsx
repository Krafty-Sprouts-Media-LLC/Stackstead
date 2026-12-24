// Back from GitHub, v10 (redesign/v10-refresh refresh-access.js VIEWS.github, refresh.css .gitScreen10): where GitHub sends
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
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { BrandMark } from '@/components/mark'
import { Panel, StateBadge } from '@/components/panel'
import { Button, buttonVariants } from '@/components/ui/button'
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

/** What happened and what it means, under Stackstead's mark joined to GitHub's. A failure's line is broken. */
function Ending({ bad, title, children }: { bad?: boolean; title: string; children: ReactNode }) {
	return (
		<header role={bad ? 'alert' : 'status'}>
			<div aria-hidden data-match="git-link" className="mt-9.5 flex items-center gap-3.5">
				<BrandMark className="size-10.5" />
				{bad ? (
					<Glyph name="alert" className="mx-5 text-err-ink" />
				) : (
					<span className="w-16.5 border-t-2 border-dotted border-line-strong" />
				)}
				<Glyph name="github" size="lg" />
			</div>
			<h1 data-match="git-title" className="mt-4.75 mb-2 text-page font-hello tracking-title8">
				{title}
			</h1>
			<p data-match="git-text" className="mb-6 leading-start text-ink-2">
				{children}
			</p>
		</header>
	)
}

/** The way on, at the right under the panel. */
function Ways({ children }: { children: ReactNode }) {
	return <div className="my-5 flex flex-wrap items-center justify-end gap-2.75">{children}</div>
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

	let body: ReactNode
	if (step === 'created')
		body = (
			<>
				<Ending title="GitHub app created">
					Now add your account and the organisations whose code your apps build. On GitHub you choose which
					repositories it may read.
				</Ending>
				<Panel title="Connection details" match="git-panel">
					<div className="px-5.5 pb-5.5">
						<FactRows rows={slug ? [['GitHub app', slug], ...ASKS] : ASKS} strong />
					</div>
				</Panel>
				<Ways>
					{settings('Later')}
					{addAccount('Add an account', true)}
				</Ways>
			</>
		)
	else if (step === 'installed') {
		const list = repos.data ?? []
		body = (
			<>
				<Ending title="GitHub connected">
					Pushes to the repositories below can now deploy by themselves.
				</Ending>
				<Panel
					title="Repository access"
					count={repos.data && list.length}
					match="git-panel"
					action={addAccount('Change access', false)}
				>
					{repos.isError && (
						<div className="flex flex-wrap items-center gap-3 border-t border-line px-5 py-4">
							<FormError>{repos.error.message}</FormError>
							<Button variant="outline" size="sm" onClick={() => repos.refetch()}>
								Try again
							</Button>
						</div>
					)}
					<ul>
						{list.map((r) => (
							<li
								key={r.repoId}
								data-match="git-repo"
								className="flex items-center gap-2.75 border-t border-line p-4 px-5"
							>
								<Glyph name="github" size="sm" className="shrink-0" />
								<span className="min-w-0 wrap-anywhere">
									<strong className="block font-name">{r.fullName}</strong>
									<span className="text-fine text-ink-2">
										{r.defaultBranch}
										{r.private ? ', private' : ', public'}
									</span>
								</span>
								<StateBadge tone="ok" className="ml-auto shrink-0">
									Connected
								</StateBadge>
							</li>
						))}
					</ul>
					<p className="border-t border-line px-5 py-3.5 text-more text-ink-2">
						Missing one? Add it to the app’s access on GitHub; it shows here within a minute.
					</p>
				</Panel>
				<Ways>
					{settings('GitHub settings')}
					{addApp(true)}
				</Ways>
			</>
		)
	} else if (step === 'requested')
		body = (
			<>
				<Ending title="Approval pending">
					An owner of the organisation needs to approve the request. Once one does, it shows in Settings,
					GitHub by itself; you can leave this page.
				</Ending>
				<Panel title="While you wait" match="git-panel">
					<p className="px-5.5 pb-5.5 leading-start text-ink-2">
						Ask an owner to open GitHub, Settings, GitHub Apps, Pending requests, and approve{' '}
						{slug ? <span className="font-mono text-mono text-ink">{slug}</span> : 'the app'}. Your own
						account’s repositories can be added now.
					</p>
				</Panel>
				<Ways>
					{addAccount('Add my own account', false)}
					{settings('GitHub settings', true)}
				</Ways>
			</>
		)
	else
		body = (
			<>
				<Ending bad title="Connection incomplete">
					{reason.data?.message ?? 'Nothing was saved, and nothing changed on GitHub.'}
				</Ending>
				<Panel title="Other reasons it stops" match="git-panel">
					<div className="px-5.5 pb-5.5">
						<FactRows rows={STOPS} strong />
					</div>
				</Panel>
				<Ways>
					{addApp(false)}
					{settings('Try again from GitHub settings', true)}
				</Ways>
			</>
		)

	return (
		<div className="mx-auto max-w-190 tracking-body">
			{target && (
				<Go
					href={`/${target}/settings/github`}
					className="inline-flex items-center gap-1 font-medium text-brand hover:underline"
				>
					<Glyph name="left" size="sm" />
					Settings
				</Go>
			)}
			{body}
			<FormError>{install.error?.message}</FormError>
		</div>
	)
}
