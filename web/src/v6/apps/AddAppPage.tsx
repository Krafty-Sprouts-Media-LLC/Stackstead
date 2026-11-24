// Add an app, v6 (redesign/v6/views/add-app.js; first drawn in redesign/v5/add-app.html, docs/superpowers/specs/2026-11-21-
// add-an-app-design.md), in two steps. Step 1, Add an app: where its code is,
// then Reading it. Step 2, Add <name>: what it is, Left out the Stackstead way,
// where it runs, its address, its data, what it needs and Decided for you,
// with a Summary beside them holding its name and Deploy. Every field starts
// filled; the person changes only what they want different.
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { CheckIcon, GitBranchIcon, RocketIcon, ServerIcon } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { type Repository, repositoriesQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { RepoPicker } from '@/components/RepoPicker'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import { serversQuery } from '@/routes/servers/queries'
import { deploymentQuery } from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { Empty } from '../empty'
import { Go } from '../link'
import { Section } from '../section'
import { Tag } from '../tag'
import { needMb, type Part, type Proposal, proposalQuery, type ServerFit, size } from './add-app-queries'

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

const KIND: Record<Part['kind'], string> = {
	build: 'Built from the repository',
	image: 'An image',
	database: 'Run by Stackstead',
	'left-out': 'Left out',
}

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
						<Go href={`/w/${w.id}/new/server`} className={LINK_BUTTON}>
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
						<a href={`/w/${w.id}/settings/github`} target="_blank" rel="noreferrer" className={LINK_BUTTON}>
							Connect GitHub
						</a>
					}
				/>
			</Page>
		)
	const code = (
		<Section
			title="Where its code is"
			action={
				repo && (
					<Button size="sm" variant="outline" onClick={() => setRepo(null)}>
						Choose another
					</Button>
				)
			}
		>
			{repo ? (
				<p className="flex items-center gap-2 text-sm">
					<GitBranchIcon className="size-4 text-ink-3" aria-hidden="true" />
					<b className="font-medium">{repo.fullName}</b>
					<span className="text-ink-3">on {repo.defaultBranch}</span>
				</p>
			) : (
				<div className="grid gap-4">
					<p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-ui text-ink-3">
						<b className="font-medium text-ink">GitHub</b>
						<span className="inline-flex items-center gap-1.5 opacity-70">
							An image <Tag>Coming soon</Tag>
						</span>
						<span className="inline-flex items-center gap-1.5 opacity-70">
							A Compose file <Tag>Coming soon</Tag>
						</span>
						<Go href={`/w/${w.id}/imports`} className="text-brand hover:underline">
							From Dokploy
						</Go>
					</p>
					<RepoPicker repos={repos.data ?? []} onChange={setRepo} />
				</div>
			)}
		</Section>
	)
	if (!repo) return <Page>{code}</Page>
	return <Proposed key={`${repo.installationId}:${repo.repoId}`} repo={repo} prefer={server} code={code} />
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
		<div className={cn('mx-auto py-3', aside ? 'max-w-270' : 'max-w-200')}>
			<header>
				<h1 className="text-title font-semibold tracking-tight">{title}</h1>
				<p className="mt-1.5 max-w-170 text-ink-2">{lead}</p>
			</header>
			<div className="mt-8 flex flex-col gap-10 lg:flex-row lg:items-start">
				<div className="grid min-w-0 flex-1 grid-cols-1 gap-10">{children}</div>
				{aside && (
					<aside aria-label="Summary" className="lg:sticky lg:top-4 lg:w-80 lg:shrink-0">
						{aside}
					</aside>
				)}
			</div>
		</div>
	)
}

/** Everything after the repository: read it, then let each default change. */
function Proposed({ repo, prefer, code }: { repo: Repository; prefer?: string; code: React.ReactNode }) {
	const w = useCurrentWorkspace()
	const q = useQuery(proposalQuery(w.id, repo.installationId, repo.repoId))
	if (q.isPending || q.isError)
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
	return <Choose proposal={q.data.proposal} servers={q.data.servers} prefer={prefer} code={code} />
}

function Choose({
	proposal,
	servers,
	prefer,
	code,
}: {
	proposal: Proposal
	servers: ServerFit[]
	prefer?: string
	code: React.ReactNode
}) {
	const w = useCurrentWorkspace()
	const [parts, setParts] = useState<Part[]>(proposal.parts)
	const [name, setName] = useState(proposal.name)
	const [values, setValues] = useState<Record<string, string>>({})
	const [domain, setDomain] = useState('')
	const [ownDomain, setOwnDomain] = useState(false)
	const need = needMb(parts)
	const fits = servers.map((s) => ({ ...s, fits: need <= s.freeMb }))
	const firstFit = fits.find((s) => s.fits && (prefer ? s.id === prefer : true)) ?? fits.find((s) => s.fits)
	const [server, setServer] = useState(firstFit?.id ?? '')
	useEffect(() => {
		if (!fits.find((s) => s.id === server)?.fits) setServer(firstFit?.id ?? '')
	}, [fits, server, firstFit])
	const needs = proposal.variables.filter((v) => v.state === 'need')
	const missing = needs.find((v) => !values[v.name]?.trim())
	const web = parts.find((p) => p.public)
	const change = (n: string, c: Partial<Part>) =>
		setParts((ps) => ps.map((p) => (p.name === n ? { ...p, ...c } : p)))
	// A part on the web must say its port before anything is made.
	const noPort = parts.find((p) => p.public && p.kind === 'build' && !p.port)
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
					body: { repo: proposal.repo, name, serverId: server, parts, values },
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
				navigate({ href: `/w/${w.id}/imports?into=${m.projectId}` })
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
	const out = parts.filter((p) => p.kind === 'left-out')
	const kept = parts.filter((p) => p.kind !== 'left-out')
	const chosen = fits.find((s) => s.id === server)
	if (deploymentId)
		return (
			<Page title={`Add ${name}`} lead="Its first deploy, as it happens.">
				<Deploying id={deploymentId} name={name} projectId={projectId} />
			</Page>
		)
	const partRow = (p: Part) => (
		<li key={p.name} className={cn('grid gap-2 py-3.5', p.kind === 'left-out' && 'opacity-80')}>
			<div className="flex flex-wrap items-baseline gap-x-2.5">
				<b className="font-semibold">{p.name}</b>
				<Tag>{KIND[p.kind]}</Tag>
				{p.public && <Tag>Has an address</Tag>}
				<span className="ml-auto text-note text-ink-3">{p.kind !== 'left-out' && size(p.memoryMb)}</span>
			</div>
			<p className="text-ui text-ink-2">{plain(p.what)}</p>
			{p.did && p.did.length > 0 && (
				<ul className="grid gap-0.5 text-note text-ink-3" aria-label={`What ${p.name} did`}>
					{p.did.map((d) => (
						<li key={d}>{d}</li>
					))}
				</ul>
			)}
			<div className="flex flex-wrap items-center gap-4 text-ui">
				{p.kind === 'build' && (
					<label htmlFor={`port-${p.name}`} className="flex items-center gap-2">
						Port
						<Input
							id={`port-${p.name}`}
							className="h-8 w-24"
							inputMode="numeric"
							value={p.port || ''}
							placeholder="3000"
							onChange={(e) => change(p.name, { port: Number(e.target.value) || 0 })}
						/>
					</label>
				)}
				{p.kind !== 'left-out' && (
					<label className="flex items-center gap-2">
						Memory
						<select
							className="h-8 rounded-md border border-line bg-surface px-2"
							value={p.memoryMb}
							onChange={(e) => change(p.name, { memoryMb: Number(e.target.value) })}
						>
							{[128, 256, 512, 1024, 2048].map((m) => (
								<option key={m} value={m}>
									{size(m)}
								</option>
							))}
						</select>
					</label>
				)}
				{(p.kind === 'database' || (p.kind === 'image' && p.engine)) && (
					<span className="flex items-center gap-2">
						<Switch
							aria-label={`Run ${p.name} as a plain part`}
							checked={p.kind === 'image'}
							onCheckedChange={(on) => change(p.name, { kind: on ? 'image' : 'database' })}
						/>
						Run it as a plain part: no backups, its password is yours to keep
					</span>
				)}
				{p.kind === 'image' && !p.what.startsWith('Left out') && (
					<span className="flex items-center gap-2">
						<Switch
							aria-label={`Leave ${p.name} out`}
							checked={false}
							onCheckedChange={(on) =>
								on && change(p.name, { kind: 'left-out', what: `Left out. ${p.what}` })
							}
						/>
						Leave it out (for parts used only in development)
					</span>
				)}
				{(p.kind === 'left-out' || p.what.startsWith('Left out')) && (
					<span className="flex items-center gap-2">
						<Switch
							aria-label={`Keep ${p.name}`}
							checked={p.kind !== 'left-out'}
							onCheckedChange={(on) =>
								change(p.name, { kind: on ? (p.dockerfile ? 'build' : 'image') : 'left-out' })
							}
						/>
						Keep it (not the Stackstead way: it shows on the app as an exception)
					</span>
				)}
			</div>
		</li>
	)
	const deploy = (
		<Button
			className="w-full"
			disabled={!!missing || !!noPort || !server || go.isPending}
			onClick={() => go.mutate()}
		>
			{go.isPending ? (
				<Spinner />
			) : noPort ? (
				`Say which port ${noPort.name} answers on`
			) : !server ? (
				'No server has room'
			) : missing ? (
				`${missing.name} still needs a value`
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
			<h2 className="text-sm font-semibold tracking-tight">Summary</h2>
			<dl className="mt-2 divide-y divide-line border-y border-line text-ui">
				{(
					[
						['Parts', `${kept.length}${out.length ? `, ${out.map((p) => p.name).join(', ')} left out` : ''}`],
						['Server', chosen ? chosen.name : 'None fits'],
						['Memory', size(need)],
						[
							'Address',
							web ? (ownDomain ? domain.trim() || 'Your domain' : 'Its Stackstead address') : 'None',
						],
						[
							'Variables',
							needs.length
								? missing
									? `${needs.filter((v) => !values[v.name]?.trim()).length} still need you`
									: 'All set'
								: 'All set',
						],
						...(proposal.todo?.length
							? [['To do', `${proposal.todo.length} for ${name}`] as [string, string]]
							: []),
					] as [string, string][]
				).map(([k, v]) => (
					<div key={k} className="flex justify-between gap-4 py-2">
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
				<p className="mt-2 text-center text-note text-ink-3">
					{!server ? 'Add a server, or make its parts smaller.' : 'Everything else is ready.'}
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
						<li key={f} className="flex items-start gap-2">
							<CheckIcon className="mt-0.5 size-4 shrink-0 text-ok" aria-hidden="true" />
							<span>{plain(f)}</span>
						</li>
					))}
				</ul>
			</Section>

			<Section title="What it is" count={kept.length}>
				<ul className="divide-y divide-line">{kept.map(partRow)}</ul>
			</Section>

			{out.length > 0 && (
				<Section
					title="Left out, the Stackstead way"
					hint="A part whose only job Stackstead already does, once, for every app, is left out. Keeping it is allowed; it is then an exception, marked on the app and counted on Home."
				>
					<ul className="divide-y divide-line">{out.map(partRow)}</ul>
				</Section>
			)}

			{proposal.todo && proposal.todo.length > 0 && (
				<Section
					title="Its To do"
					note="To run the Stackstead way"
					hint={`Only ${name} can change these; Stackstead never changes its code. They are kept on ${name}'s page, to tick off as you reshape it.`}
				>
					<ul className="grid list-disc gap-1 pl-5 text-ui">
						{proposal.todo.map((t) => (
							<li key={t}>{t}</li>
						))}
					</ul>
				</Section>
			)}

			<Section title="Where it runs" note={`It needs about ${size(need)}`}>
				<ul className="divide-y divide-line">
					{fits.map((s) => (
						<li key={s.id}>
							<button
								type="button"
								disabled={!s.fits}
								aria-pressed={server === s.id}
								onClick={() => setServer(s.id)}
								className={cn(
									'flex w-full items-center gap-3 rounded-lg px-3 py-3 text-left hover:bg-sunken/60 disabled:cursor-not-allowed disabled:hover:bg-transparent',
									server === s.id && 'bg-sunken',
								)}
							>
								<ServerIcon className="size-4 text-ink-3" aria-hidden="true" />
								<span className="min-w-0 flex-1">
									<b className="font-medium">{s.name}</b>
									<span className="text-ui text-ink-3">
										{' '}
										· {s.spec}, {size(s.freeMb)} free
									</span>
								</span>
								<span className={cn('text-note', s.fits ? 'text-ok-ink' : 'text-ink-3')}>
									{s.fits ? 'Fits.' : `Does not fit: ${proposal.name} needs about ${size(need)}.`}
								</span>
							</button>
						</li>
					))}
				</ul>
				{!firstFit && (
					<p className="mt-2 text-ui text-err-ink">
						{proposal.name} needs about {size(need)}. No server has that much free. Make parts smaller above,
						or add a bigger server.
					</p>
				)}
			</Section>

			{web && (
				<Section title="Its address">
					<div className="grid gap-2 text-ui">
						<label className="flex items-center gap-2">
							<input type="radio" checked={!ownDomain} onChange={() => setOwnDomain(false)} />
							Its Stackstead address, with HTTPS, as soon as it runs
						</label>
						<label className="flex items-center gap-2">
							<input type="radio" checked={ownDomain} onChange={() => setOwnDomain(true)} />
							Your own domain
						</label>
						{ownDomain && (
							<div className="grid gap-1.5 pl-6">
								<Input
									value={domain}
									onChange={(e) => setDomain(e.target.value)}
									placeholder={`${proposal.name.toLowerCase()}.example.com`}
								/>
								<p className="text-note text-ink-3">
									Point an A record for it at the server's address where the domain is managed. HTTPS is
									issued once it points here; until then {proposal.name} answers on its Stackstead address.
								</p>
							</div>
						)}
					</div>
				</Section>
			)}

			{hasData && (
				<Section title="Its data">
					<div className="grid gap-2 text-ui">
						<label className="flex items-center gap-2">
							<input type="radio" checked={!fromDokploy} onChange={() => setFromDokploy(false)} />
							Start empty
						</label>
						<label className="flex items-center gap-2">
							<input type="radio" checked={fromDokploy} onChange={() => setFromDokploy(true)} />
							Bring it from Dokploy
						</label>
						{fromDokploy && (
							<p className="pl-6 text-note text-ink-3">
								Nothing starts yet. Next, you connect Dokploy and pair its databases with these parts; the
								data is copied while the app keeps running on Dokploy, checked, and the app starts here at the
								switch.
							</p>
						)}
					</div>
				</Section>
			)}

			<Section title="What it needs" note={tally(proposal)}>
				<div className="grid gap-3">
					{needs.map((v) => (
						<label key={v.name} htmlFor={`var-${v.name}`} className="grid gap-1 text-ui">
							<span className="font-mono font-medium">{v.name}</span>
							{v.note && <span className="text-ink-3">{v.note}</span>}
							<Input
								id={`var-${v.name}`}
								type="password"
								autoComplete="off"
								placeholder="Paste it here"
								value={values[v.name] ?? ''}
								onChange={(e) => setValues((x) => ({ ...x, [v.name]: e.target.value }))}
							/>
						</label>
					))}
					{needs.length === 0 && (
						<p className="text-ui text-ink-2">Nothing: Stackstead fills in everything.</p>
					)}
					<details className="text-ui">
						<summary className="cursor-pointer text-ink-2">The rest, and who fills them</summary>
						<ul className="mt-2 grid gap-1">
							{proposal.variables
								.filter((v) => v.state !== 'need')
								.map((v) => (
									<li key={v.name} className="flex gap-2">
										<span className="font-mono">{v.name}</span>
										<span className="text-ink-3">{v.note}</span>
									</li>
								))}
						</ul>
					</details>
				</div>
			</Section>

			<Section title="Decided for you">
				<ul className="divide-y divide-line text-ui">
					<li className="py-2.5">
						Deploys again on every push to its branch
						<span className="block text-note text-ink-3">
							Change it later in the app's Settings, Code & build.
						</span>
					</li>
					<li className="py-2.5">
						Goes live only once it answers
						<span className="block text-note text-ink-3">
							The version before keeps serving until the new one does.
						</span>
					</li>
					<li className="py-2.5">
						{hasData ? 'Its data is backed up every night' : 'Nothing to back up'}
						<span className="block text-note text-ink-3">
							{hasData
								? "Its databases, by the workspace's backup policy, once there is a place to keep them."
								: `${name} keeps no data on the server.`}
						</span>
					</li>
				</ul>
			</Section>
		</Page>
	)
}

/** A found line's `code` as code. */
function plain(s: string) {
	return s.split('`').map((x, i) =>
		i % 2 ? (
			<code key={x} className="rounded-sm bg-sunken px-1 text-note">
				{x}
			</code>
		) : (
			x
		),
	)
}

function tally(p: Proposal): string {
	const n = (s: string) => p.variables.filter((v) => v.state === s).length
	const bits = [`${n('need')} need you`, `${n('set')} set by Stackstead`]
	if (n('default')) bits.push(`${n('default')} keep their defaults`)
	if (n('empty')) bits.push(`${n('empty')} left empty`)
	if (n('out')) bits.push(`${n('out')} left out`)
	return bits.join(', ')
}

/** The first deploy, as it happens. */
function Deploying({ id, name, projectId }: { id: string; name: string; projectId: string | null }) {
	const w = useCurrentWorkspace()
	const q = useQuery({
		...deploymentQuery(w.id, id),
		refetchInterval: (r) =>
			['succeeded', 'failed', 'cancelled'].includes(
				(r.state.data as { status?: string } | undefined)?.status ?? '',
			)
				? false
				: 2000,
	})
	const d = q.data as unknown as { status: string; reason?: string; log: string } | undefined
	const lines = useMemo(() => (d?.log ?? '').trimEnd().split('\n').slice(-10), [d?.log])
	const done = d?.status === 'succeeded'
	const failed = d?.status === 'failed' || d?.status === 'cancelled'
	// The deploy replaces the form, which was scrolled to its end: bring its
	// progress into view.
	useEffect(() => {
		window.scrollTo({ top: 0, behavior: 'smooth' })
	}, [])
	return (
		<Section title={done ? `${name} is running` : failed ? `${name} did not deploy` : `Deploying ${name}`}>
			<div className="grid gap-3">
				{!done && !failed && (
					<p className="flex items-center gap-2 text-ink-2">
						<Spinner /> Building and starting it. The first build takes a few minutes.
					</p>
				)}
				{failed && <p className="text-err-ink">{d?.reason}</p>}
				<pre className="max-h-64 overflow-auto rounded-lg bg-term p-3 font-mono text-note leading-5 break-words whitespace-pre-wrap text-term-ink">
					{lines.join('\n')}
				</pre>
				<div className="flex flex-wrap gap-2">
					{projectId && (
						<Go href={`/w/${w.id}/projects/${projectId}`} className={LINK_BUTTON}>
							Open {name}
						</Go>
					)}
					<Go href={`/w/${w.id}/deployments/${id}`} className="px-3 py-1.5 text-ui text-ink-2 underline">
						The whole deploy, step by step
					</Go>
				</div>
			</div>
		</Section>
	)
}
