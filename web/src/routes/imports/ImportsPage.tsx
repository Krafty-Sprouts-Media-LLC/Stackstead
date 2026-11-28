// Moving in from Dokploy, v6 (redesign/v3/import-dokploy-2.html), step 1: the
// owner's moves, and connecting to a Dokploy with an API key that is only
// read, then choosing its project and the Stackstead server it moves to.
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { ChevronRightIcon } from 'lucide-react'
import { useState } from 'react'
import { projectsQuery } from '@/api/apps'
import { choose, connect, type DokployProject, movesQuery } from '@/api/imports'
import { FormError } from '@/auth/layout'
import type { DotTone } from '@/components/dot'
import { Field } from '@/components/form'
import { Go } from '@/components/link'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { when } from '@/lib/format'
import { AppTile } from '@/routes/apps/app-header'
import { serversQuery } from '@/routes/servers/queries'
import { useWorkspace } from '@/workspace'

const STATE: Record<string, [DotTone, string]> = {
	connected: ['run', 'Moving'],
	planned: ['run', 'Moving'],
	copying: ['run', 'Moving'],
	finished: ['ok', 'Done'],
	cancelled: ['off', 'Cancelled'],
}
/** Where a move is, in its line's words (v6 moves.js). */
const WHERE: Record<string, string> = {
	connected: 'Connect: confirm the Dokploy server',
	planned: 'The report: read it, then copy',
	copying: 'Copying, then switching one service at a time',
	cancelled: 'Cancelled; its keys are forgotten',
}

function Header({ title, desc }: { title: string; desc: string }) {
	return (
		<header className="min-w-0">
			<h1 className="text-title font-semibold tracking-tight break-words">{title}</h1>
			<p className="mt-1.5 text-ink-2">{desc}</p>
		</header>
	)
}

export function ImportsPage({ into }: { into?: string }) {
	const w = useWorkspace()
	const ws = w?.id ?? ''
	const moves = useQuery({ ...movesQuery(ws), enabled: !!ws })
	if (w && w.role !== 'owner')
		return (
			<div className="mx-auto max-w-270 py-3">
				<Header title="Moving in from Dokploy" desc="Only owners move projects in." />
			</div>
		)
	return (
		<div className="mx-auto grid max-w-270 gap-10 py-3">
			<Header
				title={into ? 'Bring its data from Dokploy' : 'Moving in from Dokploy'}
				desc={
					into
						? "The app is made and its databases are waiting. Connect Dokploy, choose the project the app runs in there, and pair its databases with the app's parts. The data is copied while the app keeps running on Dokploy."
						: 'Your apps come over with their data, run on temporary addresses first, and switch one at a time. Dokploy keeps running until you let it go.'
				}
			/>
			{!into && !!moves.data?.length && (
				<section aria-label="Your moves">
					<h2 className="text-h2 font-semibold tracking-h2">Your moves</h2>
					<ul className="mt-1.5 divide-y divide-line">
						{moves.data.map((m) => {
							const s = STATE[m.state] ?? ['off', m.state]
							return (
								<li key={m.id}>
									<Go
										href={`/${ws}/imports/${m.id}`}
										className="-mx-3 flex min-h-13 items-center gap-3.5 rounded-xl px-3 py-2.5 transition-colors hover:bg-fill"
									>
										<AppTile name={m.projectName || 'Dokploy'} small />
										<span className="min-w-0 flex-1">
											<span className="block">
												<b className="font-medium">{m.projectName || m.dokployUrl}</b>{' '}
												<span className="text-note break-all text-ink-3">from {m.dokployUrl}</span>
											</span>
											<span className="block text-note text-ink-3">
												{m.state === 'finished'
													? `Moved${m.finishedAt ? ` ${when(m.finishedAt)}` : ''}. Dokploy let go.`
													: (WHERE[m.state] ?? m.state)}
											</span>
										</span>
										<StateWord tone={s[0]}>{s[1]}</StateWord>
										<ChevronRightIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
									</Go>
								</li>
							)
						})}
					</ul>
				</section>
			)}
			<Connect ws={ws} into={into} />
		</div>
	)
}

/** Step 1: connect, then choose the project and the server. */
function Connect({ ws, into }: { ws: string; into?: string }) {
	const navigate = useNavigate()
	// Into an app, the move carries the app's own name.
	const projects = useQuery({ ...projectsQuery(ws), enabled: !!ws && !!into })
	const app = projects.data?.find((p) => p.id === into)
	const servers = useQuery({ ...serversQuery(ws), enabled: !!ws })
	const [url, setUrl] = useState('')
	const [key, setKey] = useState('')
	const [found, setFound] = useState<{ id: string; version: string; projects: DokployProject[] } | null>(null)
	const [project, setProject] = useState('')
	const [server, setServer] = useState('')
	const [name, setName] = useState('')
	const [error, setError] = useState('')
	const connecting = useMutation({
		mutationFn: () => connect(ws, url, key),
		onSuccess: (r) => {
			setFound(r)
			setError('')
			setKey('')
		},
		onError: (e: Error) => setError(e.message),
	})
	const choosing = useMutation({
		mutationFn: () => choose(ws, found?.id ?? '', project, server, (into && app?.name) || name, into),
		onSuccess: () => navigate({ href: `/${ws}/imports/${found?.id}` }),
		onError: (e: Error) => setError(e.message),
	})
	if (!found)
		return (
			<Section
				title={into ? 'Connect to your Dokploy' : 'Start a move'}
				note="Nothing in Dokploy is changed. Your sites keep running there until you switch each one."
			>
				<form
					className="grid max-w-xl gap-4"
					onSubmit={(e) => {
						e.preventDefault()
						connecting.mutate()
					}}
				>
					<Field
						label="Dokploy's address"
						value={url}
						onChange={setUrl}
						placeholder="https://dokploy.example.com"
						required
					/>
					<Field
						label="API key"
						type="password"
						value={key}
						onChange={setKey}
						required
						hint="From Dokploy, Settings, Profile, API. Stackstead only reads with it; it is kept encrypted and deleted when the move ends. The key can also change Dokploy, so you may make one just for this move."
					/>
					<FormError>{error}</FormError>
					<div>
						<Button type="submit" disabled={connecting.isPending}>
							Connect, reading only
						</Button>
					</div>
				</form>
				{!into && (
					<p className="mt-3 text-note text-ink-3">
						Coolify and CapRover come later. A Compose file is added from{' '}
						<Go href={`/${ws}/new/app`} className="font-medium text-brand hover:underline">
							Add an app
						</Go>
						.
					</p>
				)}
			</Section>
		)
	const picked = found.projects.find((p) => p.id === project)
	return (
		<Section
			title={`Connected to Dokploy ${found.version}`}
			hint="Choose the project to move, and the Stackstead server it moves to."
		>
			<div className="grid max-w-xl gap-4">
				<fieldset className="grid min-w-0 gap-1.5">
					<legend className="mb-1.5 text-ui font-medium">Project</legend>
					{found.projects.map((p) => (
						<label key={p.id} className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
							<input
								type="radio"
								name="project"
								value={p.id}
								checked={project === p.id}
								className="accent-brand"
								onChange={() => {
									setProject(p.id)
									setName(p.name.toLowerCase())
								}}
							/>
							{p.name}
							<span className="text-ink-3">
								on {p.servers.map((s) => s.name).join(', ') || 'no server yet'}
							</span>
						</label>
					))}
				</fieldset>
				{!into && (
					<label className="grid gap-1.5">
						<span className="text-ui font-medium">Moves to</span>
						<select
							className="h-8 rounded-lg border border-line bg-surface px-2 text-ui"
							value={server}
							onChange={(e) => setServer(e.target.value)}
						>
							<option value="">Choose a server</option>
							{(servers.data ?? []).map((s) => (
								<option key={s.id} value={s.id}>
									{s.name}
								</option>
							))}
						</select>
						<span className="text-note text-ink-3">
							A Stackstead server, never the Dokploy server itself.
						</span>
					</label>
				)}
				{!into && <Field label="Name here" value={name} onChange={setName} />}
				<FormError>{error}</FormError>
				<div>
					<Button
						disabled={!picked || (!server && !into) || choosing.isPending}
						onClick={() => choosing.mutate()}
					>
						Show the SSH line
					</Button>
				</div>
			</div>
		</Section>
	)
}
