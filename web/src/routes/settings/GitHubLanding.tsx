// Back from GitHub, v6 (redesign/v6/views/github.js): where GitHub sends
// people back to (/github?step=...) after the app was made, an account was
// added or asked for, or it did not finish. Each ending says what happened in
// the control server's own words, what it means, and leads on. Words are
// never taken from the address (anyone can make a link): a failure's reason
// is fetched by its reference, and only the person it happened to can read it.
// Not yet known here (#874): where the person started, what GitHub granted as
// read back from GitHub, and which account was just added.
import { useMutation, useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { CircleAlertIcon, CircleCheckIcon, ClockIcon, FolderGit2Icon, type LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { repositoriesQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Section } from '@/components/section'
import { Button, buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import type { GitHubStatus } from '@/routes/settings/GitHub'

/** What GitHub's return says. */
export type GitHubReturn = { step?: string; ws?: string; ref?: string }

/** What the app asks GitHub for (internal/github Permissions), in words. */
const ASKS: [string, string, boolean?][] = [
	['It may read', 'Code, and commit statuses'],
	['It may write', 'Checks and deployments, to show a deploy on GitHub'],
	['Nothing else', 'No issues, no settings, no repositories you do not share', true],
]

/** Why connecting can stop, besides the reason the server gave. */
const STOPS: [string, string][] = [
	['You pressed Cancel on GitHub', 'Nothing was made; try again when ready'],
	['The app’s name was taken', 'Names are unique on GitHub; replacing it makes another'],
	['GitHub could not reach this server', `It needs HTTPS at ${window.location.host}`],
]

const TONE = {
	ok: ['bg-ok-soft', 'text-ok-ink', CircleCheckIcon],
	bad: ['bg-err-soft', 'text-err-ink', CircleAlertIcon],
	wait: ['bg-brand-soft', 'text-brand', ClockIcon],
} as const satisfies Record<string, [string, string, LucideIcon]>

/** The ending, in a soft box: what happened, then what it means. */
function Ending({ tone, title, children }: { tone: keyof typeof TONE; title: string; children: ReactNode }) {
	const [bg, ink, Icon] = TONE[tone]
	return (
		<div
			role={tone === 'bad' ? 'alert' : 'status'}
			className={cn('flex items-start gap-3 rounded-xl px-3.5 py-3', bg)}
		>
			<Icon className={cn('mt-0.5 size-4.5 shrink-0', ink)} aria-hidden />
			<div className="min-w-0">
				<p className="font-semibold">{title}</p>
				<p className="text-ink-2">{children}</p>
			</div>
		</div>
	)
}

/** Label and value rows, as v6's .kv lines. */
function Rows({ rows }: { rows: [string, string, boolean?][] }) {
	return (
		<dl className="divide-y divide-line">
			{rows.map(([k, v, quiet]) => (
				<div key={k} className="flex flex-wrap justify-between gap-x-6 gap-y-0.5 py-2.5">
					<dt className="text-ink-3">{k}</dt>
					<dd className={cn('sm:text-right', quiet ? 'text-ink-3' : 'font-medium')}>{v}</dd>
				</div>
			))}
		</dl>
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
				className={buttonVariants({ variant: primary ? 'default' : 'ghost' })}
			>
				{label}
			</Link>
		)
	const addApp = (primary: boolean) =>
		target && (
			<Link
				to="/$ws/new/app"
				params={{ ws: target }}
				className={buttonVariants({ variant: primary ? 'default' : 'ghost' })}
			>
				Add an app
			</Link>
		)
	const addAccount = (label: string, primary: boolean) =>
		target && (
			<Button
				variant={primary ? 'default' : 'ghost'}
				disabled={install.isPending}
				onClick={() => install.mutate()}
			>
				{label}
			</Button>
		)

	let lead: string
	let body: ReactNode
	if (step === 'created') {
		lead = 'From connecting GitHub to this control server.'
		body = (
			<>
				<Ending tone="ok" title="GitHub is connected">
					{slug ? (
						<>
							The GitHub app <span className="font-mono text-ink">{slug}</span> was made for this control
							server.
						</>
					) : (
						'The GitHub app was made for this control server.'
					)}
				</Ending>
				<Section title="What it asks GitHub for" hint="Stackstead asks only for these, and nothing more.">
					<Rows rows={ASKS} />
				</Section>
				<Section title="Next: whose code">
					<p className="text-ink-3">
						Add your account and the organisations whose code your apps build. On GitHub you choose which
						repositories it may read.
					</p>
					<div className="mt-3.5 flex flex-wrap gap-2">
						{addAccount('Add an account on GitHub', true)}
						{settings('Later')}
					</div>
				</Section>
			</>
		)
	} else if (step === 'installed') {
		const list = repos.data ?? []
		lead = 'From adding an account on GitHub.'
		body = (
			<>
				<Ending tone="ok" title="The account was added">
					GitHub shares {list.length} {list.length === 1 ? 'repository' : 'repositories'} with this workspace.
					Pushes to them can now deploy by themselves.
				</Ending>
				<Section title="The repositories it shares" count={list.length}>
					{list.length > 0 && (
						<ul className="divide-y divide-line">
							{list.map((r) => (
								<li key={r.repoId} className="flex min-h-11.5 items-center gap-3 py-2">
									<FolderGit2Icon className="size-4 shrink-0 text-ink-3" aria-hidden />
									<div className="min-w-0">
										<p className="font-mono font-medium break-all">{r.fullName}</p>
										<p className="text-note text-ink-3">
											{r.defaultBranch}
											{r.private ? ', private' : ', public'}
										</p>
									</div>
								</li>
							))}
						</ul>
					)}
					<p className="mt-2 text-note text-ink-3">
						Missing one? Add it to the app’s access on GitHub; it shows here within a minute.
					</p>
				</Section>
				<div className="flex flex-wrap gap-2">
					{addApp(true)}
					{settings('Settings, GitHub')}
				</div>
			</>
		)
	} else if (step === 'requested') {
		lead = 'From adding an organisation on GitHub.'
		body = (
			<>
				<Ending tone="wait" title="Waiting for an owner of the organisation">
					GitHub asked the organisation’s owners to approve the app. Once one does, it shows in Settings,
					GitHub by itself; you can leave this page.
				</Ending>
				<Section title="While you wait">
					<p className="text-ink-3">
						Ask an owner to open GitHub, Settings, GitHub Apps, Pending requests, and approve{' '}
						{slug ? <span className="font-mono text-ink-2">{slug}</span> : 'the app'}. Your own account’s
						repositories can be added now.
					</p>
				</Section>
				<div className="flex flex-wrap gap-2">
					{settings('Settings, GitHub', true)}
					{addAccount('Add my own account', false)}
				</div>
			</>
		)
	} else {
		lead = 'From connecting GitHub.'
		body = (
			<>
				<Ending tone="bad" title="Connecting GitHub did not finish">
					{reason.data?.message ?? 'Nothing was saved, and nothing changed on GitHub.'}
				</Ending>
				<Section title="Other reasons it stops">
					<Rows rows={STOPS.map(([k, v]) => [k, v, true])} />
				</Section>
				<div className="flex flex-wrap gap-2">
					{settings('Try again from Settings, GitHub', true)}
					{addApp(false)}
				</div>
			</>
		)
	}

	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="min-w-0">
				<h1 className="text-title font-semibold tracking-tight">Back from GitHub</h1>
				<p className="mt-1.5 text-ink-2">{lead}</p>
			</header>
			<div className="mt-5.5 grid max-w-170 gap-7">
				{body}
				<FormError>{install.error?.message}</FormError>
			</div>
		</div>
	)
}
