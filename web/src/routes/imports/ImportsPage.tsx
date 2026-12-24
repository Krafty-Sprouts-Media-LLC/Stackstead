// Moves from Dokploy (redesign/v10-refresh migrations.js #/moves): each project's move and where it
// is, how a move works beside them, and Start a move in a side panel: Dokploy's address and an API
// key, then its project and the Stackstead server it moves to. For an app
// made by Add an app (?into=), the page is that form: its data comes from Dokploy.
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { type ReactNode, useState } from 'react'
import { projectsQuery } from '@/api/apps'
import { choose, connect, type DokployProject, type MoveSummary, movesQuery } from '@/api/imports'
import { FormError } from '@/auth/layout'
import { Field } from '@/components/form'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Amount, StateBadge } from '@/components/panel'
import { SidePanel } from '@/components/side-panel'
import { Button } from '@/components/ui/button'
import { when } from '@/lib/format'
import { serversQuery } from '@/routes/servers/queries'
import { useWorkspace } from '@/workspace'
import { Bar, Block, hostOf, MoveGrid, MovePage, Note, PICK, Small, Unit } from './pieces'

/** Where a move is, as its badge says it. */
const STATE: Record<string, ['ok' | 'run' | 'off', string]> = {
	connected: ['run', 'Connect'],
	planned: ['run', 'Review source'],
	copying: ['run', 'Copy and switch'],
	done: ['run', 'Ready to finish'],
	finished: ['ok', 'Finished'],
	cancelled: ['off', 'Cancelled'],
}

const LEAD = 'Review a project, check its data and move one service at a time.'

export function ImportsPage({ into }: { into?: string }) {
	const w = useWorkspace()
	const ws = w?.id ?? ''
	const owner = w?.role === 'owner'
	const moves = useQuery({ ...movesQuery(ws), enabled: !!ws && owner && !into })
	const [starting, setStarting] = useState(false)
	if (w && !owner) return <MovePage title="Dokploy migrations" lead="Only owners move projects in." />
	if (into)
		return (
			<MovePage
				title="Bring its data from Dokploy"
				lead="The app is made and its databases are waiting. Its data is copied while the app keeps running on Dokploy."
			>
				<MoveGrid side={<HowItWorks />}>
					<Block title="Connect to your Dokploy">
						<div className="mt-4">
							<Connect ws={ws} into={into}>
								{(foot) => <Bar>{foot}</Bar>}
							</Connect>
						</div>
					</Block>
				</MoveGrid>
			</MovePage>
		)
	return (
		<MovePage
			title="Dokploy migrations"
			lead={LEAD}
			action={
				<Button onClick={() => setStarting(true)}>
					<Glyph name="plus" size="sm" />
					Start a move
				</Button>
			}
		>
			<MoveGrid side={<HowItWorks />}>
				<Block
					title="Projects"
					flush
					match="moves"
					badge={
						moves.data && (
							<span className="-my-0.5">
								<Amount>{moves.data.length}</Amount>
							</span>
						)
					}
				>
					{moves.data?.length ? (
						<ul>
							{moves.data.map((m) => (
								<Row key={m.id} ws={ws} m={m} />
							))}
						</ul>
					) : (
						<p className="border-t border-line px-pad10 py-6.25 text-center text-ink-3">
							{moves.isError
								? `The moves could not be read. ${moves.error.message}`
								: moves.isPending
									? 'Looking for moves…'
									: 'No project has been moved yet.'}
						</p>
					)}
				</Block>
			</MoveGrid>
			{starting && <StartPanel ws={ws} onClose={() => setStarting(false)} />}
		</MovePage>
	)
}

function Row({ ws, m }: { ws: string; m: MoveSummary }) {
	const [tone, word] = STATE[m.state] ?? ['off', m.state]
	const host = hostOf(m.dokployUrl)
	return (
		<li>
			<Go
				href={`/${ws}/imports/${m.id}`}
				data-match="move"
				className="flex items-center gap-3.25 border-t border-line px-pad10 py-5 hover:bg-bg hover:text-brand max-page:px-4 @max-fold/page:flex-wrap @max-move-xs/page:gap-2.25"
			>
				<span
					aria-hidden
					data-match="move-tile"
					className="grid size-10.5 shrink-0 place-items-center rounded-12 bg-brand-soft text-brand @max-move-xs/page:hidden"
				>
					<Glyph name="dokploy" />
				</span>
				<span className="min-w-27.5 flex-1">
					<b data-match="move-name" className="font-move break-words">
						{m.projectName || host}
					</b>
					<Small className="mt-0.75">
						{m.projectName ? `${host} · ` : ''}
						{m.finishedAt ? `Finished ${when(m.finishedAt)}` : `Started ${when(m.createdAt)}`}
					</Small>
				</span>
				<StateBadge tone={tone}>{word}</StateBadge>
				<Glyph name="right" size="sm" className="shrink-0 text-brand" />
			</Go>
		</li>
	)
}

function HowItWorks() {
	return (
		<Block title="How a move works" aside match="how">
			<ul>
				<Unit icon="search" name="Review">
					See what comes over and match databases.
				</Unit>
				<Unit icon="copy" name="Verify">
					Compare row and file counts before switching.
				</Unit>
				<Unit icon="route" name="Switch">
					One service at a time, with its DNS records.
				</Unit>
			</ul>
			<Note icon="lock">
				Your sites keep running on Dokploy until you switch each one. The API key is kept encrypted and
				deleted when the move ends.
			</Note>
		</Block>
	)
}

function StartPanel({ ws, onClose }: { ws: string; onClose: () => void }) {
	return (
		<Connect ws={ws}>
			{(foot, body) => (
				<SidePanel
					open
					onOpenChange={(o) => !o && onClose()}
					icon="dokploy"
					context="From Dokploy"
					title="Start a move"
					footer={
						<>
							<Button variant="outline" onClick={onClose}>
								Close
							</Button>
							<span className="ml-auto">{foot}</span>
						</>
					}
				>
					{body}
				</SidePanel>
			)}
		</Connect>
	)
}

/**
 * Connect, then choose the project and the server. `children` places the button that goes on, and
 * the form too when it takes it (a side panel has its buttons at its foot).
 */
function Connect({
	ws,
	into,
	children,
}: {
	ws: string
	into?: string
	children: (foot: ReactNode, body: ReactNode) => ReactNode
}) {
	const navigate = useNavigate()
	// Into an app, the move carries the app's own name.
	const projects = useQuery({ ...projectsQuery(ws), enabled: !!ws && !!into })
	const app = projects.data?.find((p) => p.id === into)
	const servers = useQuery({ ...serversQuery(ws), enabled: !!ws && !into })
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
	const picked = found?.projects.find((p) => p.id === project)
	const body = !found ? (
		<form
			id="dokploy-connect"
			className="grid gap-4.5"
			onSubmit={(e) => {
				e.preventDefault()
				connecting.mutate()
			}}
		>
			<Field
				label="Dokploy address"
				value={url}
				onChange={setUrl}
				placeholder="https://dokploy.example.com"
				required
			/>
			<Field
				label="API key"
				secret
				value={key}
				onChange={setKey}
				required
				hint="In Dokploy: Settings, Profile, API. It is kept encrypted and deleted when the move ends. It can also change Dokploy, so you may make one just for this move."
			/>
			<FormError>{error}</FormError>
			<Note icon="shield">
				Stackstead reads your projects with the key, and stops a service on Dokploy only when you switch it.
			</Note>
		</form>
	) : (
		<div className="grid gap-4.5">
			<p className="text-ink-2">Connected to Dokploy {found.version}.</p>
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
				{found.projects.length === 0 && <p className="text-ink-3">This Dokploy has no projects.</p>}
			</fieldset>
			{!into && (
				<>
					<Field label="Name here" value={name} onChange={setName} />
					<label className="grid gap-1.5">
						<span className="text-ui font-medium">Destination server</span>
						<select className={PICK} value={server} onChange={(e) => setServer(e.target.value)}>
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
				</>
			)}
			<FormError>{error}</FormError>
		</div>
	)
	const foot = !found ? (
		<Button type="submit" form="dokploy-connect" disabled={connecting.isPending}>
			Connect
			<Glyph name="arrow" size="sm" />
		</Button>
	) : (
		<Button disabled={!picked || (!server && !into) || choosing.isPending} onClick={() => choosing.mutate()}>
			Review project
			<Glyph name="arrow" size="sm" />
		</Button>
	)
	// On a page of its own the form stands above its button.
	return into ? (
		<>
			{body}
			{children(foot, body)}
		</>
	) : (
		children(foot, body)
	)
}
