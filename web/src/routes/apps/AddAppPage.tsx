// Add an app, v6 (redesign/v6/views/add-app.js; first drawn in redesign/v5/add-app.html, docs/superpowers/specs/2026-11-21-
// add-an-app-design.md), in two steps. Step 1, Add an app: where its code is,
// then Reading it. Step 2, Add <name>: what it is, Left out the Stackstead way,
// where it runs, its address, its data, what it needs and Decided for you,
// with a Summary beside them holding its name and Deploy. Every field starts
// filled; the person changes only what they want different. The first deploy
// follows on the same page (AddAppDeploy.tsx).
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import {
	CheckIcon,
	ChevronRightIcon,
	GitBranchIcon,
	LockIcon,
	RocketIcon,
	SearchIcon,
	TriangleAlertIcon,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { type Repository, repositoriesQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Pick } from '@/components/confirm'
import { Empty } from '@/components/empty'
import { Go } from '@/components/link'
import { matchRepos } from '@/components/RepoPicker'
import { Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import { Deploying, useFirstDeploy } from '@/routes/apps/AddAppDeploy'
import { isException, LeftOutCard, PartRow, ProfiledCard, plain } from '@/routes/apps/AddAppParts'
import {
	needMb,
	type Part,
	type Proposal,
	proposalQuery,
	type ServerFit,
	size,
	type Var,
} from '@/routes/apps/add-app-queries'
import { joinCommand, splitCommand } from '@/routes/apps/part/settings/Behaviour'
import { serversQuery } from '@/routes/servers/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** What making the app returns (app.create). */
type Made = {
	projectId: string
	groupId: string
	databaseIds: string[]
	services: Record<string, string>
}

/** A link styled as a small outline button. */
const LINK_BUTTON =
	'inline-flex h-8 items-center rounded-lg border border-line-strong bg-surface px-3 text-ui font-medium hover:bg-sunken'

/** A text button, underlined like the drawing's .ulink. */
const ULINK =
	'text-note text-ink-2 underline decoration-line-strong underline-offset-3 hover:text-ink hover:decoration-current'

/** The page. server is the server to prefer, when the person came from one. */
export function AddAppPage({ server }: { server?: string }) {
	const w = useCurrentWorkspace()
	const repos = useQuery(repositoriesQuery(w.id))
	const servers = useQuery(serversQuery(w.id))
	const [repo, setRepo] = useState<Repository | null>(null)
	if (!atLeast(w.role, 'admin'))
		return (
			<Page>
				<Empty
					title="Only owners and admins add apps"
					text={`Adding an app makes a project and the databases Stackstead runs. Ask an owner or admin of ${w.name}.`}
				/>
			</Page>
		)
	if (repos.isPending || servers.isPending)
		return (
			<Page>
				<Spinner />
			</Page>
		)
	if ((servers.data?.length ?? 0) === 0)
		return (
			<Page>
				<Empty
					title="Add a server first"
					text="An app needs somewhere to run. One command, and a server joins in about a minute."
					action={
						<Go href={`/${w.id}/new/server`} className={LINK_BUTTON}>
							Add a server
						</Go>
					}
				/>
			</Page>
		)
	if ((repos.data?.length ?? 0) === 0)
		return (
			<Page>
				<Empty
					title="Connect GitHub first"
					text="Stackstead reads your app from its repository. Connect GitHub in a new tab, share the repositories you want, then come back: this list fills in by itself."
					action={
						<a href={`/${w.id}/settings/github`} target="_blank" rel="noreferrer" className={LINK_BUTTON}>
							Connect GitHub
						</a>
					}
				/>
			</Page>
		)
	return (
		<Code
			repos={repos.data ?? []}
			repo={repo}
			onPick={setRepo}
			render={(code) =>
				repo ? (
					<Proposed
						key={`${repo.installationId}:${repo.repoId}`}
						repo={repo}
						prefer={server}
						code={code}
						onAnother={() => setRepo(null)}
					/>
				) : (
					<Page>{code}</Page>
				)
			}
		/>
	)
}

/**
 * Step 1, "Where its code is": the four ways in as a switch, then the list of
 * repositories to search, or the one chosen. The Coming soon ways are greyed;
 * Dokploy leads to the move.
 */
function Code({
	repos,
	repo,
	onPick,
	render,
}: {
	repos: Repository[]
	repo: Repository | null
	onPick: (r: Repository | null) => void
	render: (code: React.ReactNode) => React.ReactNode
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const [q, setQ] = useState('')
	const shown = matchRepos(repos, q).slice(0, 50)
	const soon = <Tag>Coming soon</Tag>
	return render(
		<Section title="Where its code is">
			<Seg
				small
				label="Where its code is"
				value="github"
				options={[
					[
						'github',
						<>
							<GitBranchIcon className="size-3.5" aria-hidden="true" />
							GitHub
						</>,
					],
					['image', <>An image {soon}</>],
					['compose', <>A Compose file {soon}</>],
					['dokploy', 'From Dokploy'],
				]}
				disabled={['image', 'compose']}
				onChange={(v) => v === 'dokploy' && navigate({ href: `/${w.id}/imports` })}
			/>
			{repo ? (
				<p className="mt-3 flex items-center gap-2.5 rounded-xl bg-fill px-3.5 py-2.5 text-ui">
					<GitBranchIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
					<span className="min-w-0 flex-1">
						<b className="font-semibold">{repo.fullName.split('/').pop()}</b>{' '}
						<span className="font-mono text-note text-ink-3">
							{repo.fullName}, {repo.defaultBranch}
						</span>
					</span>
					<button type="button" className={ULINK} onClick={() => onPick(null)}>
						Choose another
					</button>
				</p>
			) : (
				<>
					<div className="relative mt-3.5 max-w-105">
						<SearchIcon
							className="pointer-events-none absolute top-1/2 left-3 size-3.5 -translate-y-1/2 text-ink-3"
							aria-hidden="true"
						/>
						<Input
							id="repo-search"
							aria-label="Repository"
							className="h-9 pl-8"
							placeholder="Type to find a repository (try hap)"
							value={q}
							autoComplete="off"
							onChange={(e) => setQ(e.target.value)}
						/>
					</div>
					<ul className="mt-3 divide-y divide-line" aria-label="Repositories">
						{shown.map((r) => {
							const [owner, name] = r.fullName.split('/')
							return (
								<li key={`${r.installationId}:${r.repoId}`}>
									<button
										type="button"
										onClick={() => onPick(r)}
										className="flex w-full items-center gap-3 rounded-lg px-1 py-3 text-left hover:bg-fill"
									>
										<GitBranchIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
										<span className="min-w-0 flex-1">
											<b className="font-semibold">{name}</b>{' '}
											<span className="font-mono text-note text-ink-3">
												{owner}/{name}
											</span>
										</span>
										{r.private && <Tag>Private</Tag>}
										<span className="text-note text-ink-3">{r.defaultBranch}</span>
										<ChevronRightIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
									</button>
								</li>
							)
						})}
					</ul>
					{shown.length === 0 && <p className="mt-3 text-ui text-ink-3">No repository called “{q}”.</p>}
				</>
			)}
		</Section>,
	)
}

function Page({
	title = 'Add an app',
	lead = 'Say where its code is. Stackstead reads it and fills in the rest; you change only what you want different.',
	aside,
	children,
}: {
	title?: string
	lead?: string
	/** Step 2's Summary, beside the sections. */
	aside?: React.ReactNode
	children: React.ReactNode
}) {
	return (
		<div className={cn('mx-auto pt-3 pb-24', aside ? 'max-w-270' : 'max-w-200')}>
			<header>
				<h1 className="text-title font-semibold tracking-tight max-md:text-title-s">{title}</h1>
				<p className="mt-1.5 text-ink-2 max-md:text-ui">{lead}</p>
			</header>
			<div className="mt-7 flex flex-col gap-10 lg:flex-row lg:items-start lg:gap-12">
				<div className="grid min-w-0 flex-1 grid-cols-1 gap-8">{children}</div>
				{aside && (
					<aside aria-label="Summary" className="lg:sticky lg:top-4 lg:w-70 lg:shrink-0">
						{aside}
					</aside>
				)}
			</div>
		</div>
	)
}

/** Everything after the repository: read it, then let each default change. */
function Proposed({
	repo,
	prefer,
	code,
	onAnother,
}: {
	repo: Repository
	prefer?: string
	code: React.ReactNode
	onAnother: () => void
}) {
	const w = useCurrentWorkspace()
	// A Compose file the person picked to read instead (#1127).
	const [composeFile, setComposeFile] = useState('')
	// The file last read fine: a pick that cannot be read keeps it (#804).
	const [readFile, setReadFile] = useState('')
	const q = useQuery(proposalQuery(w.id, repo.installationId, repo.repoId, composeFile))
	const last = useQuery({
		...proposalQuery(w.id, repo.installationId, repo.repoId, readFile),
		enabled: false,
	})
	useEffect(() => {
		if (q.data) setReadFile(composeFile)
	}, [q.data, composeFile])
	// While a picked file is read, or when it cannot be, the file read
	// before stays on the page with all the person changed (#1127 review).
	const pending = composeFile !== readFile && !q.data
	const data = q.data ?? (pending ? last.data : undefined)
	// A proposal already read stays, even if a later read fails (#804).
	if (!data)
		return (
			<Page lead="Reading the repository.">
				{code}
				{q.isError ? (
					<FormError>{(q.error as Error).message}</FormError>
				) : (
					<p className="flex items-center gap-2 text-ink-2">
						<Spinner /> Reading {repo.fullName}…
					</p>
				)}
			</Page>
		)
	// Picking again the file that could not be read reads it again.
	const pick = (f: string) => (f === composeFile && q.isError ? void q.refetch() : setComposeFile(f))
	return (
		<Choose
			proposal={data.proposal}
			servers={data.servers}
			takenNames={data.takenNames}
			onComposeFile={pick}
			reading={pending && q.isFetching ? composeFile : undefined}
			readError={pending && q.isError ? (q.error as Error).message : undefined}
			prefer={prefer}
			code={code}
			onAnother={onAnother}
		/>
	)
}

/** The server cards show what is free after the app, as the drawing says it. */
function fitText(s: ServerFit & { fits: boolean }, need: number, name: string) {
	return s.fits ? (
		<>
			<span className="text-ok-ink">Fits.</span> {size(s.freeMb - need)} left after
		</>
	) : (
		<span className="text-warn-ink">
			Does not fit: {name} needs about {size(need)}.
		</span>
	)
}

/**
 * The server an app starts on: the preferred one if it fits, else the first
 * that fits. An app built from Git skips servers with builds off while any
 * other server fits (#1032).
 */
export function pickFirstFit<T extends { id: string; fits: boolean; buildsOff?: boolean }>(
	fits: T[],
	builds: boolean,
	prefer?: string,
): T | undefined {
	const ok = (s: T) => s.fits && !(builds && s.buildsOff)
	return (
		fits.find((s) => ok(s) && (prefer ? s.id === prefer : true)) ?? fits.find(ok) ?? fits.find((s) => s.fits)
	)
}

function Choose({
	proposal,
	servers,
	takenNames = [],
	onComposeFile,
	reading,
	readError,
	prefer,
	code,
	onAnother,
}: {
	proposal: Proposal
	servers: ServerFit[]
	/** Names other apps' parts have, whose address this app's part cannot have (#1005). */
	takenNames?: string[]
	/** Reads the repository again with another of its Compose files (#1127). */
	onComposeFile?: (file: string) => void
	/** The Compose file being read instead, while it is. */
	reading?: string
	/** Why the Compose file last picked could not be read. */
	readError?: string
	prefer?: string
	code: React.ReactNode
	onAnother: () => void
}) {
	const w = useCurrentWorkspace()
	const [parts, setParts] = useState<Part[]>(proposal.parts)
	const [name, setName] = useState(proposal.name)
	const [values, setValues] = useState<Record<string, string>>({})
	const [domain, setDomain] = useState('')
	// The release step, as proposed; the person can change or clear it (#1195).
	const [release, setRelease] = useState(joinCommand(proposal.releaseStep ?? []))
	// Another Compose file read: its parts and release step are the new
	// file's; the name, the server and the values typed stay (#1127 review).
	const [readFrom, setReadFrom] = useState(proposal)
	if (readFrom !== proposal) {
		setReadFrom(proposal)
		setParts(proposal.parts)
		setRelease(joinCommand(proposal.releaseStep ?? []))
	}
	// Its address: Stackstead's own, the person's, or none (kept private).
	const [address, setAddress] = useState<'stackstead' | 'own' | 'none'>('stackstead')
	const ownDomain = address === 'own'
	const [showAll, setShowAll] = useState(false)
	// Variables every part sets the same are shared unless the person keeps them apart (#1088).
	const [unshared, setUnshared] = useState<Set<string>>(new Set())
	const need = needMb(parts)
	const fits = servers.map((s) => ({ ...s, fits: need <= s.freeMb }))
	// An app built from Git needs a server that builds (#1014), so it comes first (#1032).
	const builds = parts.some((p) => p.kind === 'build')
	const firstFit = pickFirstFit(fits, builds, prefer)
	const [server, setServer] = useState(firstFit?.id ?? '')
	useEffect(() => {
		if (!fits.find((s) => s.id === server)?.fits) setServer(firstFit?.id ?? '')
	}, [fits, server, firstFit])
	// A part built from the repository cannot be built where builds are off (#1014).
	const noBuilds = parts.some((p) => p.kind === 'build')
		? fits.find((s) => s.id === server && s.buildsOff)
		: undefined
	const needs = proposal.variables.filter((v) => v.state === 'need')
	// Only a variable the file calls required stops the deploy while it is
	// empty (#895). Any other can be left empty from this page, and the app
	// starts without it (#803).
	// A profiled part's required variable is required once it is kept (#1278).
	const required = (v: Var) =>
		!!v.required ||
		(v.requiredFor ?? []).some((n) => parts.some((p) => p.name === n && p.kind !== 'left-out'))
	const blocks = (v: Var) => required(v) && !values[v.name]?.trim()
	const missing = needs.find(blocks)
	const left = needs.filter(blocks).length
	const emptied = needs.filter((v) => !required(v) && !values[v.name]?.trim())
	const change = (n: string, c: Partial<Part>) =>
		setParts((ps) => ps.map((p) => (p.name === n ? { ...p, ...c } : p)))
	// With no address nothing is public: the parts are made private.
	const sent = address === 'none' ? parts.map((p) => ({ ...p, public: false })) : parts
	// A part left out, or made a database, is not on the web, whatever it was found as (#1014).
	const onWeb = (p: Part) => p.public && p.kind !== 'left-out' && p.kind !== 'database'
	const web = sent.find(onWeb)
	// Offered while the app parts are the ones that set it, as read: the
	// server shares it only then (#1088 review).
	const appParts = parts.filter((p) => p.kind === 'build' || p.kind === 'image').map((p) => p.name)
	const shareable = (proposal.shared ?? []).filter(
		(v) => v.parts.length === appParts.length && v.parts.every((n) => appParts.includes(n)),
	)
	// Whether the app still has a web part, as the person has edited the parts, to offer an address.
	const hasWeb = parts.some(onWeb)
	// A part on the web must say its port before anything is made.
	const noPort = sent.find((p) => onWeb(p) && p.kind === 'build' && !p.port)
	const [deploymentId, setDeploymentId] = useState<string | null>(null)
	// What is already done, so a step that fails (the domain, say) is tried
	// again on its own, without making the app twice.
	const [made, setMade] = useState<Made | null>(null)
	const [fromDokploy, setFromDokploy] = useState(false)
	const navigate = useNavigate()
	const [domainDone, setDomainDone] = useState(false)
	const go = useMutation({
		mutationFn: async () => {
			let m = made
			if (!m) {
				m = await api<Made>(`/api/v1/workspaces/${w.id}/apps`, {
					method: 'POST',
					body: {
						repo: proposal.repo,
						name,
						serverId: server,
						parts: sent,
						values,
						empty: emptied.map((v) => v.name),
						share: shareable.filter((v) => !unshared.has(v.name)).map((v) => v.name),
						releaseStep: splitCommand(release),
					},
				})
				setMade(m)
			}
			const webId = web && m.services[web.name]
			if (ownDomain && domain.trim() && webId && !domainDone) {
				await api(`/api/v1/workspaces/${w.id}/services/${webId}/domains`, {
					method: 'POST',
					body: { host: domain.trim() },
				})
				setDomainDone(true)
			}
			// With its data coming from Dokploy nothing starts yet: pairing
			// shapes its databases after Dokploy's (user, database, version)
			// before their first start, the copy starts them, and the web and
			// worker parts start at the switch, so no job runs twice.
			if (fromDokploy) {
				navigate({ href: `/${w.id}/imports?into=${m.projectId}` })
				return
			}
			// Databases first, each once; then the app's parts as one group.
			for (const id of m.databaseIds) {
				await api(`/api/v1/workspaces/${w.id}/services/${id}/deploy`, { method: 'POST' })
			}
			const d = await api<{ deploymentId: string }>(`/api/v1/workspaces/${w.id}/groups/${m.groupId}/deploy`, {
				method: 'POST',
			})
			setDeploymentId(d.deploymentId)
		},
	})
	const projectId = made?.projectId ?? null
	const hasData = parts.some((p) => p.kind === 'database')
	// Left out, and kept anyway (an exception): both have a card under "Left out".
	// A service only in a Compose profile has its own list, to keep (#1278).
	const out = parts.filter((p) => !p.keepAs && (p.kind === 'left-out' || isException(p)))
	const profiled = parts.filter((p) => p.keepAs)
	const kept = parts.filter((p) => p.kind !== 'left-out')
	const dbs = parts.filter((p) => p.kind === 'database').length
	const stillOut = parts.filter((p) => !p.keepAs && p.kind === 'left-out')
	// Keeping a profiled part keeps what it needs; letting one go lets go
	// the kept profiled parts that need it (#1278).
	const keepProfiled = (name: string, keep: boolean) =>
		setParts((ps) => {
			const on = new Set<string>()
			const walk = (n: string) => {
				if (on.has(n) || !ps.some((p) => p.name === n && p.keepAs)) return
				on.add(n)
				const next = keep
					? (ps.find((p) => p.name === n)?.needs ?? [])
					: ps.filter((p) => p.keepAs && p.needs?.includes(n)).map((p) => p.name)
				for (const d of next) walk(d)
			}
			walk(name)
			return ps.map((p) => {
				if (!on.has(p.name) || !p.keepAs) return p
				if (keep) return p.kind === 'left-out' ? { ...p, kind: p.keepAs, what: p.keepWhat ?? p.what } : p
				const was = proposal.parts.find((o) => o.name === p.name)
				return { ...p, kind: 'left-out' as const, what: was?.what ?? p.what }
			})
		})
	const todo = stillOut.length ? (proposal.todo ?? []) : []
	const chosen = fits.find((s) => s.id === server)
	// Its Stackstead address on the chosen server, as it will be (#1005);
	// a name another app has gets another, so none is said then.
	const host =
		// A part on the web with no port gets no address (create makes it private).
		web?.port && chosen?.addressDomain && !takenNames.includes(web.name)
			? `${web.name}.${chosen.addressDomain}`
			: ''
	const liveAt = !web ? '' : ownDomain ? domain.trim() : host
	const progress = useFirstDeploy(deploymentId ?? '')
	if (deploymentId)
		return (
			<Page
				title={
					progress.done ? `${name} is live` : progress.failed ? `${name} did not deploy` : `Deploying ${name}`
				}
				lead={
					progress.done
						? `On ${chosen?.name ?? 'its server'}.`
						: `On ${chosen?.name ?? 'its server'}. You can leave this page; it carries on.`
				}
			>
				<Deploying
					id={deploymentId}
					name={name}
					projectId={projectId}
					progress={progress}
					todo={todo}
					address={liveAt}
					onAnother={onAnother}
					onStopped={() => {
						// Nothing of it is left: deploying again makes it anew.
						setDeploymentId(null)
						setMade(null)
						setDomainDone(false)
					}}
				/>
			</Page>
		)
	const suggested = (n: string) => proposal.parts.find((p) => p.name === n)
	const room = (p: Part) => (chosen ? chosen.freeMb - (need - p.memoryMb) : null)
	// What the button does while something is missing: take the person to it.
	const focus = (id: string) => document.getElementById(id)?.focus()
	const deploy = (
		<Button
			// A long variable name wraps inside the button, never past it (#803).
			className="h-auto min-h-9 w-full py-2 text-center break-words whitespace-normal"
			variant={missing || noPort || !server ? 'outline' : 'default'}
			disabled={!server || go.isPending}
			onClick={() => {
				if (noPort) return focus(`port-${noPort.name}`)
				if (missing) return focus(`var-${missing.name}`)
				go.mutate()
			}}
		>
			{go.isPending ? (
				<Spinner />
			) : !server ? (
				'No server has room'
			) : noPort ? (
				`Say which port ${noPort.name} answers on`
			) : missing ? (
				// One name, or how many, so the button and the Summary say the same (#803).
				left === 1 ? (
					`${missing.name} still needs a value`
				) : (
					`${left} variables still need a value`
				)
			) : (
				<>
					<RocketIcon className="size-4" aria-hidden="true" />
					Deploy {name}
				</>
			)}
		</Button>
	)
	const summary = (
		<div>
			<h2 className="text-h2 font-semibold tracking-h2">Summary</h2>
			<dl className="mt-2 divide-y divide-line border-y border-line text-ui">
				{(
					[
						[
							'Parts',
							// v6: "2, 1 run by Stackstead, nginx left out".
							`${kept.length}${dbs ? `, ${dbs} run by Stackstead` : ''}${stillOut.length ? `, ${stillOut.map((p) => p.name).join(', ')} left out` : ''}`,
						],
						['Server', chosen ? chosen.name : 'None fits'],
						['Memory', size(need)],
						['Release step', release.trim() || 'None'],
						[
							'Address',
							web
								? ownDomain
									? domain.trim() || 'Your domain'
									: host || 'Its Stackstead address'
								: 'None, kept private',
						],
						[
							'Variables',
							missing
								? `${left} still ${left === 1 ? 'needs' : 'need'} you`
								: emptied.length
									? `All set, ${emptied.length} left empty`
									: 'All set',
						],
						...(todo.length
							? [
									['To do', `${todo.length} ${todo.length === 1 ? 'item' : 'items'} for ${name}`] as [
										string,
										string,
									],
								]
							: []),
						...(out.length - stillOut.length
							? [['Exceptions', String(out.length - stillOut.length)] as [string, string]]
							: []),
					] as [string, string][]
				).map(([k, v]) => (
					<div key={k} className="flex min-h-10 items-center justify-between gap-4 py-2">
						<dt className="text-ink-3">{k}</dt>
						<dd className="text-right">{v}</dd>
					</div>
				))}
			</dl>
			<label htmlFor="app-name" className="mt-4 grid gap-1 text-ui">
				Its name
				<Input id="app-name" className="h-8" value={name} onChange={(e) => setName(e.target.value)} />
			</label>
			<div className="mt-4">{deploy}</div>
			{go.isError ? (
				<div className="mt-2">
					<FormError>
						{(go.error as Error).message}
						{made && ` ${name} is made; choose Deploy again to carry on, or change the domain first.`}
					</FormError>
				</div>
			) : (
				// Said once, and true: never "ready" while a value is still missing (#803).
				<p className="mt-2 text-center text-note text-ink-3">
					{!server
						? 'Add a server, or make its parts smaller.'
						: noPort
							? `Say which port ${noPort.name} answers on, and it is ready.`
							: missing
								? `Give ${left === 1 ? 'it' : 'them'} a value and it is ready to deploy.`
								: 'Everything else is ready.'}
				</p>
			)}
		</div>
	)
	return (
		<Page
			title={`Add ${name}`}
			lead="What Stackstead found, and what it would do the Stackstead way. Everything is chosen; change a line only if it is wrong."
			aside={summary}
		>
			{code}
			<Section title="Read just now">
				<ul className="grid gap-1.5 text-ui">
					{proposal.found.map((f) => (
						<li key={f} className="flex items-start gap-2.5">
							<CheckIcon className="mt-0.5 size-4 shrink-0 text-ok" aria-hidden="true" />
							<span>{plain(f)}</span>
						</li>
					))}
					{(proposal.warnings ?? []).map((w) => (
						<li key={w} className="flex items-start gap-2.5 text-warn-ink">
							<TriangleAlertIcon className="mt-0.5 size-4 shrink-0 text-warn" aria-hidden="true" />
							<span className="whitespace-pre-line">{w}</span>
						</li>
					))}
				</ul>
				{onComposeFile && (proposal.composeFiles?.length ?? 0) > 0 && (
					<p className="mt-3 flex flex-wrap items-center gap-2 text-ui">
						<span className="text-ink-2">The Compose file it reads</span>
						<Pick
							label="Compose file it reads"
							value={proposal.composeFile ?? ''}
							options={(proposal.composeFiles ?? []).map((f) => [f, f])}
							onChange={onComposeFile}
							disabled={!!reading}
							className="font-mono"
						/>
						{reading && (
							<span className="flex items-center gap-2 text-ink-2">
								<Spinner /> Reading {reading}…
							</span>
						)}
					</p>
				)}
				{readError && <FormError>{readError}</FormError>}
			</Section>

			<Section title="What it is" count={`${kept.length} ${kept.length === 1 ? 'part' : 'parts'}`}>
				<ul className="divide-y divide-line">
					{kept.map((p) => (
						<PartRow
							key={p.name}
							part={p}
							suggested={suggested(p.name)?.memoryMb}
							askPort={!suggested(p.name)?.port}
							room={room(p)}
							onChange={(c) =>
								p.keepAs && c.kind === 'left-out' ? keepProfiled(p.name, false) : change(p.name, c)
							}
						/>
					))}
				</ul>
			</Section>

			{out.length > 0 && (
				<Section
					title="Left out, the Stackstead way"
					hint="A part whose only job Stackstead already does, once, for every app, is left out. Each thing it did is shown with where it goes now. Keeping it is allowed; it is then an exception, marked on the app and counted on Home."
				>
					{out.map((p) => (
						<LeftOutCard
							key={p.name}
							part={p}
							onKeep={(keep) =>
								change(p.name, {
									kind: keep ? (p.dockerfile ? 'build' : 'image') : 'left-out',
									what: keep ? p.what : p.what.startsWith('Left out') ? p.what : `Left out. ${p.what}`,
								})
							}
						/>
					))}
				</Section>
			)}

			{profiled.length > 0 && (
				<Section
					title="Only in a profile"
					hint="docker compose up does not start these. Keep one to make it part of the app."
				>
					{profiled.map((p) => (
						<ProfiledCard key={p.name} part={p} onKeep={(keep) => keepProfiled(p.name, keep)} />
					))}
				</Section>
			)}

			<Section title="Where it runs" note={`It needs about ${size(need)}`}>
				<div className="grid gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
					{fits.map((s) => (
						<button
							key={s.id}
							type="button"
							disabled={!s.fits}
							aria-pressed={server === s.id}
							onClick={() => setServer(s.id)}
							className={cn(
								'rounded-xl px-3.5 py-3 text-left ring-1 ring-line-strong hover:bg-fill disabled:cursor-not-allowed disabled:opacity-75 disabled:hover:bg-transparent',
								server === s.id && 'bg-brand-soft ring-2 ring-brand hover:bg-brand-soft',
							)}
						>
							<b className="font-semibold">{s.name}</b>
							<span className="block text-note text-ink-3">
								{s.spec}, {size(s.freeMb)} free
							</span>
							<span className="mt-1 block text-note">{fitText(s, need, proposal.name)}</span>
						</button>
					))}
				</div>
				{noBuilds && (
					<p className="mt-2 flex items-start gap-2 text-ui text-warn-ink">
						<TriangleAlertIcon className="mt-0.5 size-4 shrink-0 text-warn" aria-hidden="true" />
						<span>
							{noBuilds.name} does not build images: builds are turned off there, so {proposal.name} would
							fail at its build. Choose another server, or turn builds on in {noBuilds.name}'s Settings.
							Nothing is lost either way.
						</span>
					</p>
				)}
				{!firstFit && (
					<p className="mt-2 text-ui text-err-ink">
						{proposal.name} needs about {size(need)}. No server has that much free. Make parts smaller above,
						or add a bigger server.
					</p>
				)}
			</Section>

			{hasWeb && (
				<Section title="Its address">
					<Seg
						small
						label="Its address"
						value={address}
						options={[
							['stackstead', 'A Stackstead address'],
							['own', 'My own domain'],
							['none', 'None, keep it private'],
						]}
						onChange={(v) => setAddress(v as 'stackstead' | 'own' | 'none')}
					/>
					{ownDomain ? (
						<div className="mt-3 grid max-w-115 gap-1.5">
							<Input
								aria-label="Your own domain"
								value={domain}
								onChange={(e) => setDomain(e.target.value)}
								placeholder={`${proposal.name.toLowerCase()}.example.com`}
							/>
							<p className="text-note text-ink-3">
								Point an A record for it at the server's address where the domain is managed. HTTPS is issued
								once it points here; until then {proposal.name} answers on its Stackstead address.
							</p>
						</div>
					) : address === 'none' ? (
						<p className="mt-3 text-note text-ink-3">
							No address: {proposal.name} is reached only by its own parts. You can give it one later.
						</p>
					) : (
						<p className="mt-3 flex items-center gap-2 text-ui">
							<LockIcon className="size-4 text-ok-ink" aria-hidden="true" />
							{host ? (
								<>
									<span className="font-mono">https://{host}</span>
									<span className="text-note text-ink-3">ready the moment it is live, with HTTPS</span>
								</>
							) : (
								<span className="text-ink-2">
									Its Stackstead address, ready the moment it is live, with HTTPS
								</span>
							)}
						</p>
					)}
				</Section>
			)}

			{hasData && (
				<Section title="Its data">
					<Seg
						small
						label="Its data"
						value={fromDokploy ? 'dokploy' : 'empty'}
						options={[
							['empty', 'Start empty'],
							['dokploy', 'Bring it from Dokploy'],
						]}
						onChange={(v) => setFromDokploy(v === 'dokploy')}
					/>
					{fromDokploy && (
						<p className="mt-3 text-note text-ink-3">
							Nothing starts yet. Next, you connect Dokploy and pair its databases with these parts; the data
							is copied while the app keeps running on Dokploy, checked, and the app starts here at the
							switch.
						</p>
					)}
				</Section>
			)}

			<Section
				title="Release step"
				hint="Runs once on each deploy, after its databases start and before its parts do, while the old version keeps serving, so a change must keep that version working: add first, remove later."
			>
				<Input
					aria-label="Release step command"
					className="h-8 max-w-115 font-mono text-note"
					placeholder="for example: npm run migrate"
					value={release}
					onChange={(e) => setRelease(e.target.value)}
				/>
				<p className="mt-1.5 text-note text-ink-3">
					{proposal.releaseWhy && <>{plain(proposal.releaseWhy)} </>}
					{proposal.releaseIn &&
						parts.some((x) => x.name === proposal.releaseIn && x.kind === 'build') &&
						parts.filter((x) => x.kind === 'build').length > 1 && (
							<>{plain(`It runs in the image of \`${proposal.releaseIn}\`.`)} </>
						)}
					{release.trim() && releaseElsewhere(proposal.releaseIn, parts) && (
						<span className="text-warn-ink">{plain(releaseElsewhere(proposal.releaseIn, parts))} </span>
					)}
					Leave it empty for none; change it later in Settings, Deploy behaviour.
				</p>
			</Section>

			<Section title="What it needs" count={`${proposal.variables.length} variables in .env.example`}>
				<p className="flex flex-wrap gap-x-4 gap-y-1 text-note">{tally(proposal)}</p>
				<div className="mt-3.5 grid gap-1">
					{needs.map((v) => (
						<div key={v.name} className="grid items-center gap-x-3.5 gap-y-1 py-2 sm:grid-cols-5">
							<label htmlFor={`var-${v.name}`} className="min-w-0 sm:col-span-2">
								<span className="font-mono font-medium break-all">{v.name}</span>
								{required(v) ? (
									<Tag className="ml-2 bg-warn-soft text-warn-ink">Needed</Tag>
								) : (
									<Tag className="ml-2">Optional</Tag>
								)}
								{required(v) && (
									<span className="block text-note text-ink-3">
										{v.reason ?? `${name} cannot start without it.`}
									</span>
								)}
								{v.note && <span className="block text-note text-ink-3">{v.note}</span>}
							</label>
							<div className="sm:col-span-3">
								<Input
									id={`var-${v.name}`}
									type="password"
									className={cn(
										'min-w-0 font-mono',
										required(v) && !values[v.name]?.trim() && 'ring-1 ring-warn/55',
									)}
									autoComplete="off"
									placeholder={required(v) ? 'Paste it here' : 'Leave it empty, or paste it'}
									value={values[v.name] ?? ''}
									onChange={(e) => setValues((x) => ({ ...x, [v.name]: e.target.value }))}
								/>
							</div>
						</div>
					))}
					{needs.length === 0 && (
						<p className="text-ui text-ink-2">Nothing: Stackstead fills in everything.</p>
					)}
				</div>
				{showAll && (
					<ul className="mt-2 grid gap-1">
						{proposal.variables
							.filter((v) => v.state !== 'need')
							.map((v) => (
								<li key={v.name} className="flex flex-wrap items-center gap-x-3 gap-y-0.5 py-1 text-ui">
									<span className="font-mono text-note">{v.name}</span>
									<span className="text-note">
										<Tag className={v.state === 'out' ? 'bg-warn-soft text-warn-ink' : undefined}>
											{WORD[v.state]}
										</Tag>{' '}
										<span className="text-ink-3">{v.note}</span>
									</span>
								</li>
							))}
					</ul>
				)}
				{shareable.length > 0 && (
					<ul className="mt-3.5 divide-y divide-line" aria-label="Set the same by every part">
						{shareable.map((v) => (
							<li key={v.name} className="flex items-center justify-between gap-4 py-2">
								<span className="min-w-0 flex-1">
									<span className="font-mono font-medium break-all">{v.name}</span>
									<span className="block text-note text-ink-3">
										{v.parts.join(' and ')} set it the same. Shared, it is one value they all read.
									</span>
								</span>
								<Switch
									aria-label={`Share ${v.name}`}
									checked={!unshared.has(v.name)}
									onCheckedChange={(on) =>
										setUnshared((s) => {
											const next = new Set(s)
											if (on) next.delete(v.name)
											else next.add(v.name)
											return next
										})
									}
								/>
							</li>
						))}
					</ul>
				)}
				<p className="mt-2.5">
					<button type="button" className={ULINK} onClick={() => setShowAll((x) => !x)}>
						{showAll ? 'Show only what needs you' : `Show all ${proposal.variables.length}`}
					</button>
				</p>
			</Section>

			<Section title="Decided for you">
				<ul className="divide-y divide-line text-ui">
					<Decided
						title={
							<>
								Deploys again on every push to{' '}
								<code className="rounded-sm bg-fill px-1 font-mono text-note">
									{proposal.repo.defaultBranch}
								</code>
							</>
						}
						note="Change it later in the app's Settings, Code & build."
						on
					/>
					<Decided
						title="Goes live only once it answers"
						note="The version before keeps serving until the new one does."
						on
					/>
					<Decided
						title={hasData ? 'Its data is backed up every night' : 'No backup'}
						note={
							hasData
								? "Its databases, by the workspace's backup policy. Change it later in Backups."
								: `${name} keeps no data on the server.`
						}
						on={hasData}
					/>
				</ul>
			</Section>
		</Page>
	)
}

/** Who fills a variable, in the words the drawing uses. */
const WORD: Record<string, string> = {
	need: 'need you',
	set: 'set by Stackstead',
	default: 'keeps its default',
	empty: 'left empty',
	out: 'left out',
}

/** One line of "Decided for you": what is decided, and its switch, which cannot be changed here yet. */
function Decided({ title, note, on }: { title: React.ReactNode; note: string; on: boolean }) {
	// Decided, not chosen here: the setting says On or Off in words, and the note where it changes (#803).
	return (
		<li className="flex min-h-13 items-center justify-between gap-4 py-2">
			<span className="min-w-0 flex-1">
				{title}
				<span className="block text-note text-ink-3">{note}</span>
			</span>
			<Tag className={on ? 'bg-ok-soft text-ok' : undefined}>{on ? 'On' : 'Off'}</Tag>
		</li>
	)
}

/** How many variables a state has; those needing a value are split into the ones the app requires and the optional ones (#803). */
function countOf(p: Proposal, k: string): number {
	if (k === 'need') return p.variables.filter((v) => v.state === 'need' && v.required).length
	if (k === 'optional') return p.variables.filter((v) => v.state === 'need' && !v.required).length
	return p.variables.filter((v) => v.state === k).length
}

/** How many variables each state has, as the drawing's line under "What it needs". */
function tally(p: Proposal) {
	const word: Record<string, string> = {
		need: 'need you',
		optional: 'optional',
		set: 'set by Stackstead',
		default: 'keep their defaults',
		empty: 'left empty',
		out: 'left out',
	}
	return Object.keys(word)
		.map((k) => [k, countOf(p, k)] as const)
		.filter(([, n]) => n > 0)
		.map(([k, n]) => (
			<span key={k}>
				<b className={cn('font-semibold', k === 'need' && 'text-warn-ink')}>{n}</b> {word[k]}
			</span>
		))
}

/** Says the release step runs in another part's image when the part that
 * proposed it is left out (#1276 review); '' when it runs where proposed. */
function releaseElsewhere(releaseIn: string | undefined, parts: Part[]): string {
	if (!releaseIn || parts.some((x) => x.name === releaseIn && x.kind === 'build')) return ''
	const first = parts.find((x) => x.kind === 'build')
	return first
		? `\`${releaseIn}\` is left out, so it runs in the image of \`${first.name}\`, the first part built from the repository: check that image can run it.`
		: `\`${releaseIn}\` is left out, and no part is built from the repository to run it in.`
}
