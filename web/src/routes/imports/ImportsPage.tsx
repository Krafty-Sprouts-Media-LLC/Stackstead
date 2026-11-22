// Moving in from Dokploy (redesign/v3/import-dokploy-2.html), step 1: the
// owner's moves, and connecting to a Dokploy with an API key that is only
// read, then choosing its project and the Stackstead server it moves to.
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { projectsQuery } from '@/api/apps'
import { choose, connect, type DokployProject, movesQuery } from '@/api/imports'
import { A, PageHeader, Panel, SimpleTable } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { serversQuery } from '@/routes/servers/queries'
import { useWorkspace } from '@/workspace'

const STATE: Record<string, string> = {
	connected: 'Connected',
	planned: 'Read',
	copying: 'Copied, switching',
	finished: 'Moved',
	cancelled: 'Cancelled',
}

export function ImportsPage({ into }: { into?: string }) {
	const w = useWorkspace()
	const ws = w?.id ?? ''
	const moves = useQuery({ ...movesQuery(ws), enabled: !!ws })
	if (w && w.role !== 'owner')
		return <PageHeader title="Moving in from Dokploy" desc="Only owners move projects in." />
	return (
		<div className="mx-auto max-w-5xl">
			<PageHeader
				title={into ? 'Bring its data from Dokploy' : 'Moving in from Dokploy'}
				desc={
					into
						? "The app is made and its databases are waiting. Connect Dokploy, choose the project the app runs in there, and pair its databases with the app's parts. The data is copied while the app keeps running on Dokploy."
						: "Settings are read through Dokploy's API; the data is copied straight to your server over a temporary SSH login. Nothing is installed on the Dokploy server, and each service is switched on its own."
				}
			/>
			<Connect ws={ws} into={into} />
			{!!moves.data?.length && (
				<Panel title="Your moves" pad={false} className="mt-4">
					<SimpleTable
						rows={moves.data}
						rowKey={(m) => m.id}
						cols={[
							{
								id: 'project',
								h: 'Project',
								cell: (m) => (
									<A to="/w/$ws/imports/$id" params={{ ws, id: m.id }}>
										{m.projectName || m.dokployUrl}
									</A>
								),
							},
							{ id: 'from', h: 'From', cell: (m) => `${m.dokployUrl} (${m.version})` },
							{ id: 'state', h: 'State', cell: (m) => STATE[m.state] ?? m.state },
						]}
					/>
				</Panel>
			)}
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
		onSuccess: () => navigate({ href: `/w/${ws}/imports/${found?.id}` }),
		onError: (e: Error) => setError(e.message),
	})
	if (!found)
		return (
			<Panel
				title="Connect to your Dokploy"
				note="Step 1 of 5"
				hint="Nothing in Dokploy is changed. Your sites keep running there until you switch each one."
			>
				<form
					className="grid max-w-xl gap-3"
					onSubmit={(e) => {
						e.preventDefault()
						connecting.mutate()
					}}
				>
					<label htmlFor="dokploy-url" className="grid gap-1 text-[13px]">
						Dokploy's address
						<Input
							id="dokploy-url"
							value={url}
							onChange={(e) => setUrl(e.target.value)}
							placeholder="https://dokploy.example.com"
							required
						/>
					</label>
					<label htmlFor="dokploy-key" className="grid gap-1 text-[13px]">
						API key
						<Input
							id="dokploy-key"
							type="password"
							value={key}
							onChange={(e) => setKey(e.target.value)}
							autoComplete="off"
							required
						/>
						<span className="text-ink-3">
							From Dokploy, Settings, Profile, API. Stackstead only reads with it; it is kept encrypted and
							deleted when the move ends. The key can also change Dokploy, so you may make one just for this
							move.
						</span>
					</label>
					{error && <p className="text-[13px] text-destructive">{error}</p>}
					<div>
						<Button type="submit" disabled={connecting.isPending}>
							Connect
						</Button>
					</div>
				</form>
			</Panel>
		)
	const picked = found.projects.find((p) => p.id === project)
	return (
		<Panel
			title={`Connected to Dokploy ${found.version}`}
			note="Step 1 of 5"
			hint="Choose the project to move, and the Stackstead server it moves to."
		>
			<div className="grid max-w-xl gap-3 text-[13px]">
				<fieldset className="grid gap-1">
					<legend className="mb-1">Project</legend>
					{found.projects.map((p) => (
						<label key={p.id} className="flex items-center gap-2">
							<input
								type="radio"
								name="project"
								value={p.id}
								checked={project === p.id}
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
					<label className="grid gap-1">
						Moves to
						<select
							className="h-9 rounded-md border bg-transparent px-2"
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
						<span className="text-ink-3">A Stackstead server, never the Dokploy server itself.</span>
					</label>
				)}
				{!into && (
					<label htmlFor="move-name" className="grid gap-1">
						Name here
						<Input id="move-name" value={name} onChange={(e) => setName(e.target.value)} />
					</label>
				)}
				{error && <p className="text-destructive">{error}</p>}
				<div>
					<Button
						disabled={!picked || (!server && !into) || choosing.isPending}
						onClick={() => choosing.mutate()}
					>
						Show the SSH line
					</Button>
				</div>
			</div>
		</Panel>
	)
}
