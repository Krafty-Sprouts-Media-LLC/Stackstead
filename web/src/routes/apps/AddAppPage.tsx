// Add an app (redesign/v5/add-app.html, docs/superpowers/specs/2026-11-21-
// add-an-app-design.md): where its code is, what Stackstead found, its
// parts, where it runs, its address, what it needs, then one Deploy. Every
// field starts filled; the person changes only what they want different.
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useEffect, useMemo, useState } from 'react'
import { type Repository, repositoriesQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { EmptyState, PageHeader, Panel, Tag } from '@/components/kit'
import { RepoPicker } from '@/components/RepoPicker'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { serversQuery } from '@/routes/servers/queries'
import { deploymentQuery } from '@/routes/services/queries'
import { HrefLink } from '@/shell/thing-nav'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { needMb, type Part, type Proposal, proposalQuery, type ServerFit, size } from './queries'

/** What making the app returns (app.create). */
type Made = {
	projectId: string
	groupId: string
	databaseIds: string[]
	services: Record<string, string>
}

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
				<EmptyState
					icon="lock"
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
				<EmptyState
					icon="server"
					title="Add a server first"
					text="An app needs somewhere to run. One command, and a server joins in about a minute."
					action={
						<HrefLink
							href={`/w/${w.id}/servers?add=1`}
							className="rounded-lg border bg-surface px-3 py-1.5 text-[13px] font-medium"
						>
							Add a server
						</HrefLink>
					}
				/>
			</Page>
		)
	if ((repos.data?.length ?? 0) === 0)
		return (
			<Page>
				<EmptyState
					icon="git-branch"
					title="Connect GitHub first"
					text="Stackstead reads your app from its repository. Connect GitHub in a new tab, share the repositories you want, then come back: this list fills in by itself."
					action={
						<a
							href={`/w/${w.id}/settings/github`}
							target="_blank"
							rel="noreferrer"
							className="rounded-lg border bg-surface px-3 py-1.5 text-[13px] font-medium"
						>
							Connect GitHub
						</a>
					}
				/>
			</Page>
		)
	return (
		<Page>
			<Panel
				title="Where its code is"
				actions={
					repo && (
						<Button size="sm" variant="outline" onClick={() => setRepo(null)}>
							Change
						</Button>
					)
				}
			>
				{repo ? (
					<p className="flex items-center gap-2 text-[14px]">
						<Icon name="git-branch" className="size-4 text-ink-3" />
						<b className="font-medium">{repo.fullName}</b>
						<span className="text-ink-3">on {repo.defaultBranch}</span>
					</p>
				) : (
					<RepoPicker repos={repos.data ?? []} onChange={setRepo} />
				)}
			</Panel>
			{repo && <Proposed key={`${repo.installationId}:${repo.repoId}`} repo={repo} prefer={server} />}
		</Page>
	)
}

function Page({ children }: { children: React.ReactNode }) {
	return (
		<div className="mx-auto grid max-w-3xl gap-5">
			<PageHeader
				title="Add an app"
				desc="Say where its code is. Stackstead reads it and fills in the rest; you change only what you want different."
			/>
			{children}
		</div>
	)
}

/** Everything after the repository: read it, then let each default change. */
function Proposed({ repo, prefer }: { repo: Repository; prefer?: string }) {
	const w = useCurrentWorkspace()
	const q = useQuery(proposalQuery(w.id, repo.installationId, repo.repoId))
	if (q.isPending)
		return (
			<Panel>
				<p className="flex items-center gap-2 text-ink-2">
					<Spinner /> Reading {repo.fullName}…
				</p>
			</Panel>
		)
	if (q.isError) return <FormError>{(q.error as Error).message}</FormError>
	return <Choose proposal={q.data.proposal} servers={q.data.servers} prefer={prefer} />
}

function Choose({
	proposal,
	servers,
	prefer,
}: {
	proposal: Proposal
	servers: ServerFit[]
	prefer?: string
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
	if (deploymentId) return <Deploying id={deploymentId} name={name} projectId={projectId} />
	return (
		<>
			<Panel title="What Stackstead found">
				<ul className="grid gap-1.5 text-[13.5px]">
					{proposal.found.map((f) => (
						<li key={f} className="flex items-start gap-2">
							<Icon name="check" className="mt-0.5 size-4 shrink-0 text-ok" />
							<span>{plain(f)}</span>
						</li>
					))}
				</ul>
			</Panel>

			<Panel
				title="What it is"
				note={`${parts.filter((p) => p.kind !== 'left-out').length} parts`}
				pad={false}
			>
				<ul className="divide-y">
					{parts.map((p) => (
						<li key={p.name} className={cn('grid gap-2 px-5 py-3.5', p.kind === 'left-out' && 'opacity-70')}>
							<div className="flex flex-wrap items-baseline gap-x-2.5">
								<b className="font-semibold">{p.name}</b>
								<Tag>{KIND[p.kind]}</Tag>
								{p.public && <Tag>Has an address</Tag>}
								<span className="ml-auto text-[12.5px] text-ink-3">
									{p.kind !== 'left-out' && size(p.memoryMb)}
								</span>
							</div>
							<p className="text-[13px] text-ink-2">{plain(p.what)}</p>
							{p.did && p.did.length > 0 && (
								<ul className="grid gap-0.5 text-[12.5px] text-ink-3" aria-label={`What ${p.name} did`}>
									{p.did.map((d) => (
										<li key={d}>{d}</li>
									))}
								</ul>
							)}
							<div className="flex flex-wrap items-center gap-4 text-[13px]">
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
											className="h-8 rounded-md border bg-surface px-2"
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
					))}
				</ul>
			</Panel>

			{proposal.todo && proposal.todo.length > 0 && (
				<Panel
					title="Its To do"
					note="To run the Stackstead way"
					hint={`Only ${name} can change these; Stackstead never changes its code. They are kept on ${name}'s page, to tick off as you reshape it.`}
				>
					<ul className="grid list-disc gap-1 pl-5 text-[13.5px]">
						{proposal.todo.map((t) => (
							<li key={t}>{t}</li>
						))}
					</ul>
				</Panel>
			)}

			<Panel title="Where it runs" note={`It needs about ${size(need)}`} pad={false}>
				<ul className="divide-y">
					{fits.map((s) => (
						<li key={s.id}>
							<button
								type="button"
								disabled={!s.fits}
								aria-pressed={server === s.id}
								onClick={() => setServer(s.id)}
								className={cn(
									'flex w-full items-center gap-3 px-5 py-3 text-left disabled:cursor-not-allowed',
									server === s.id && 'bg-sunken',
								)}
							>
								<Icon name="server" className="size-4 text-ink-3" />
								<span className="min-w-0 flex-1">
									<b className="font-medium">{s.name}</b>
									<span className="text-[13px] text-ink-3">
										{' '}
										· {s.spec}, {size(s.freeMb)} free
									</span>
								</span>
								<span className={cn('text-[12.5px]', s.fits ? 'text-ok-ink' : 'text-ink-3')}>
									{s.fits ? 'Fits.' : `Does not fit: ${proposal.name} needs about ${size(need)}.`}
								</span>
							</button>
						</li>
					))}
				</ul>
				{!firstFit && (
					<p className="border-t px-5 py-3 text-[13px] text-err-ink">
						{proposal.name} needs about {size(need)}. No server has that much free. Make parts smaller above,
						or add a bigger server.
					</p>
				)}
			</Panel>

			{web && (
				<Panel title="Its address">
					<div className="grid gap-2 text-[13.5px]">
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
								<p className="text-[12.5px] text-ink-3">
									Point an A record for it at the server's address where the domain is managed. HTTPS is
									issued once it points here; until then {proposal.name} answers on its Stackstead address.
								</p>
							</div>
						)}
					</div>
				</Panel>
			)}

			{hasData && (
				<Panel title="Its data">
					<div className="grid gap-2 text-[13.5px]">
						<label className="flex items-center gap-2">
							<input type="radio" checked={!fromDokploy} onChange={() => setFromDokploy(false)} />
							Start empty
						</label>
						<label className="flex items-center gap-2">
							<input type="radio" checked={fromDokploy} onChange={() => setFromDokploy(true)} />
							Bring it from Dokploy
						</label>
						{fromDokploy && (
							<p className="pl-6 text-[12.5px] text-ink-3">
								Nothing starts yet. Next, you connect Dokploy and pair its databases with these parts; the
								data is copied while the app keeps running on Dokploy, checked, and the app starts here at the
								switch.
							</p>
						)}
					</div>
				</Panel>
			)}

			<Panel title="What it needs" note={tally(proposal)}>
				<div className="grid gap-3">
					{needs.map((v) => (
						<label key={v.name} htmlFor={`var-${v.name}`} className="grid gap-1 text-[13px]">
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
						<p className="text-[13px] text-ink-2">Nothing: Stackstead fills in everything.</p>
					)}
					<details className="text-[13px]">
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
			</Panel>

			<Panel>
				<div className="flex flex-wrap items-center gap-3">
					<label htmlFor="app-name" className="flex items-center gap-2 text-[13px]">
						Its name
						<Input
							id="app-name"
							className="h-8 w-48"
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
					</label>
					<Button
						className="ml-auto"
						disabled={!!missing || !!noPort || !server || go.isPending}
						onClick={() => go.mutate()}
					>
						{go.isPending ? (
							<Spinner />
						) : noPort ? (
							`Say which port ${noPort.name} answers on`
						) : missing ? (
							`${missing.name} still needs a value`
						) : (
							<>
								<Icon name="rocket" className="size-4" />
								Deploy {name}
							</>
						)}
					</Button>
				</div>
				{go.isError && (
					<FormError>
						{(go.error as Error).message}
						{made && ` ${name} is made; choose Deploy again to carry on, or change the domain first.`}
					</FormError>
				)}
			</Panel>
		</>
	)
}

/** A found line's `code` as code. */
function plain(s: string) {
	return s.split('`').map((x, i) =>
		i % 2 ? (
			<code key={x} className="rounded bg-sunken px-1 text-[12.5px]">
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
		<Panel title={done ? `${name} is running` : failed ? `${name} did not deploy` : `Deploying ${name}`}>
			<div className="grid gap-3">
				{!done && !failed && (
					<p className="flex items-center gap-2 text-ink-2">
						<Spinner /> Building and starting it. The first build takes a few minutes.
					</p>
				)}
				{failed && <p className="text-err-ink">{d?.reason}</p>}
				<pre className="max-h-64 overflow-auto whitespace-pre-wrap break-words rounded-lg bg-sunken p-3 text-[12px] leading-5">
					{lines.join('\n')}
				</pre>
				<div className="flex flex-wrap gap-2">
					{projectId && (
						<HrefLink
							href={`/w/${w.id}/projects/${projectId}`}
							className="rounded-lg border bg-surface px-3 py-1.5 text-[13px] font-medium"
						>
							Open {name}
						</HrefLink>
					)}
					<HrefLink
						href={`/w/${w.id}/deployments/${id}`}
						className="rounded-lg px-3 py-1.5 text-[13px] text-ink-2 underline"
					>
						The whole deploy, step by step
					</HrefLink>
				</div>
			</div>
		</Panel>
	)
}
