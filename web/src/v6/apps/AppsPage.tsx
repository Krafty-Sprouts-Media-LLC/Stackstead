// Apps, v6 (redesign/v6/views/apps.js VIEWS.apps): every app the person may
// see, each with its parts, its server and its last deploy. An app is a
// project; its parts are the services and databases of its environments.
// Limited members get only their apps from the API, so the page shows what it
// is given.
import { useQuery } from '@tanstack/react-query'
import { ChevronRightIcon, PlusIcon, SearchIcon } from 'lucide-react'
import { useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { type Project, projectsQuery, workspaceDeploymentsQuery } from '@/api/apps'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { AppTile } from '../app/app-header'
import { Dot, type DotTone } from '../dot'
import { Go } from '../link'
import { Seg } from '../seg'
import { mainEnv, partTrouble, type Trouble } from './trouble'

const ago = (iso: string) => {
	const s = (Date.now() - Date.parse(iso)) / 1000
	return s < 3600
		? `${Math.max(1, Math.round(s / 60))} min ago`
		: s < 86400
			? `${Math.round(s / 3600)} h ago`
			: `${Math.round(s / 86400)} d ago`
}

/** A part's dot from its status. */
export function statusTone(status: string): DotTone {
	if (status === 'running') return 'ok'
	if (status === 'new' || status === 'stopped') return 'off'
	if (status === 'deploying' || status === 'starting' || status === 'restarting') return 'run'
	if (status === 'failed' || status === 'crashed' || status === 'unhealthy') return 'err'
	return 'warn'
}

/** A part's tone: its trouble when it has any, else its status. */
export function partTone(id: string, status: string, trouble: Map<string, Trouble>): DotTone {
	return trouble.get(id)?.tone ?? statusTone(status)
}

/** An app's state in a word: the worst of its parts (id and status) in one environment. */
export function appState(
	parts: { id: string; status: string }[],
	trouble: Map<string, Trouble>,
): { tone: DotTone; word: string } {
	if (parts.length === 0) return { tone: 'off', word: 'Nothing in it yet' }
	const tone = (s: { id: string; status: string }) => partTone(s.id, s.status, trouble)
	const bad = parts.filter((s) => tone(s) === 'err' || tone(s) === 'warn').length
	if (bad)
		return {
			tone: parts.some((s) => tone(s) === 'err') ? 'err' : 'warn',
			word: bad === 1 ? 'One part needs you' : `${bad} parts need you`,
		}
	if (parts.some((s) => tone(s) === 'run')) return { tone: 'run', word: 'Deploying' }
	if (parts.every((s) => s.status === 'new')) return { tone: 'off', word: 'Not deployed yet' }
	return { tone: 'ok', word: 'Running' }
}

const STATE_TEXT: Record<DotTone, string> = {
	ok: 'text-ok-ink',
	warn: 'text-warn-ink',
	err: 'text-err-ink',
	run: 'text-brand',
	off: 'text-ink-3',
}

/** The Apps list. */
export function AppsPage() {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const deps = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const alerts = useQuery(alertsQuery(w.id))
	const trouble = partTrouble(alerts.data ?? [], deps.data ?? [])
	const stateOf = (p: Project) => appState(mainEnv(p)?.services ?? [], trouble)
	const [filter, setFilter] = useState<'all' | 'needs'>('all')
	const [q, setQ] = useState('')
	const list = projects.data ?? []
	const parts = list.reduce((t, p) => t + p.environments.reduce((u, e) => u + e.services.length, 0), 0)
	const needs = list.filter((p) => ['err', 'warn'].includes(stateOf(p).tone))
	const query = q.trim().toLowerCase()
	const shown = (filter === 'needs' ? needs : list).filter(
		(p) =>
			!query ||
			[p.name, ...p.environments.flatMap((e) => [e.serverName, ...e.services.map((s) => s.name)])]
				.join(' ')
				.toLowerCase()
				.includes(query),
	)
	const admin = atLeast(w.role, 'admin')
	const lastDeploy = (id: string) => (deps.data ?? []).find((d) => d.projectId === id)
	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-end justify-between gap-4">
				<div>
					<h1 className="text-title font-semibold tracking-tight">Apps</h1>
					<p className="mt-1.5 text-ink-2">
						{projects.isError
							? `The apps could not be read. ${projects.error.message}`
							: projects.isPending
								? 'Looking at the apps…'
								: `${list.length} ${list.length === 1 ? 'app' : 'apps'}, ${parts} ${parts === 1 ? 'part' : 'parts'}. Each app is everything it needs to run.`}
					</p>
				</div>
				{admin && (
					<Go href={`/w/${w.id}/new/app`} className={buttonVariants({ size: 'sm' })}>
						<PlusIcon aria-hidden="true" />
						Add an app
					</Go>
				)}
			</header>
			{list.length > 0 && (
				<div className="mt-5.5 flex flex-wrap items-center gap-x-4.5 gap-y-3">
					<label className="flex h-8.5 w-full max-w-70 items-center gap-2 rounded-lg bg-bg px-2.5 text-ink-3 ring-1 ring-line ring-inset focus-within:ring-brand">
						<SearchIcon className="size-4 shrink-0" aria-hidden="true" />
						<input
							type="search"
							aria-label="Find an app or a part"
							placeholder="Find an app or a part"
							value={q}
							onChange={(e) => setQ(e.target.value)}
							className="w-full bg-transparent text-ui text-ink outline-none placeholder:text-ink-3"
						/>
					</label>
					<Seg
						label="Show"
						value={filter}
						onChange={setFilter}
						options={[
							['all', 'All'],
							['needs', `Needs you ${needs.length}`],
						]}
					/>
				</div>
			)}
			{projects.isSuccess && list.length === 0 && (
				<div className="mt-10 rounded-2xl px-6 py-10 text-center ring-1 ring-line">
					<p className="font-semibold">No apps yet</p>
					<p className="mx-auto mt-1 max-w-110 text-ink-2">
						An app is everything one product needs to run: its code, its databases, its addresses. Stackstead
						reads its repository and proposes the rest.
					</p>
					{admin && (
						<Go href={`/w/${w.id}/new/app`} className={cn(buttonVariants({ size: 'sm' }), 'mt-4')}>
							Add an app
						</Go>
					)}
				</div>
			)}
			<div className="mt-3.5 divide-y divide-line">
				{shown.map((p) => {
					const st = stateOf(p)
					const servers = [...new Set(p.environments.map((e) => e.serverName).filter(Boolean))]
					const d = lastDeploy(p.id)
					const svcs = mainEnv(p)?.services ?? []
					return (
						<Go
							key={p.id}
							href={`/w/${w.id}/projects/${p.id}`}
							className="flex items-center gap-3.5 py-3 hover:bg-sunken/50"
						>
							<AppTile name={p.name} />
							<span className="min-w-0 flex-1">
								<span className="flex flex-wrap items-center gap-2.5">
									<b className="font-semibold">{p.name}</b>
									<span
										className={cn(
											'inline-flex items-center gap-1.5 text-ui font-medium',
											STATE_TEXT[st.tone],
										)}
									>
										<Dot tone={st.tone} />
										{st.word}
									</span>
									{p.environments.length > 1 && (
										<span className="rounded-md bg-sunken px-1.5 text-tag text-ink-2">
											{p.environments.length} environments
										</span>
									)}
								</span>
								<span className="mt-0.75 flex flex-wrap gap-x-3 gap-y-1 text-note text-ink-3">
									{svcs.map((s) => (
										<span key={s.id} className="inline-flex items-center gap-1.25">
											<Dot tone={partTone(s.id, s.status, trouble)} />
											{s.name}
										</span>
									))}
								</span>
							</span>
							<span className="hidden w-28 text-note text-ink-3 sm:block">{servers.join(', ')}</span>
							<span className="hidden w-22 text-right text-note text-ink-3 sm:block">
								{d ? ago(d.createdAt) : ''}
							</span>
							<ChevronRightIcon className="size-4 text-ink-3" aria-hidden="true" />
						</Go>
					)
				})}
				{list.length > 0 && shown.length === 0 && <p className="py-6 text-ink-2">No app matches.</p>}
			</div>
		</div>
	)
}
