// Settings, AI clients (Phase 7, redesign/v3/ai-clients-2.html): whether
// Claude Code, Cursor and other MCP clients may look at this workspace, the
// MCP keys, the calls they made, and making a key. A key acts as its person
// and only looks; it is shown once, with the line that adds it to Claude
// Code. Every workspace starts with MCP off; owners and admins turn it on.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CopyIcon, PlusIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { projectsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { lookedAt, type McpCall, mcpCallsQuery, mcpStateQuery, type NewMcpKey } from '@/api/mcp'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Confirm, useLast } from '@/components/confirm'
import { PageTitle, Panel, SimpleTable, StatusPill, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { ago, when } from '@/lib/format'
import { useCurrentWorkspace } from '@/workspace'
import { Choices } from '../databases/NewDatabaseDialog'
import { copy } from '../servers/AddServerDialog'
import { type ApiToken, tokensQuery } from './queries'

/** The AI clients page. */
export function McpConnections() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const state = useQuery(mcpStateQuery(w.id))
	const [turningOff, setTurningOff] = useState(false)
	const sw = useMutation({
		mutationFn: (enabled: boolean) =>
			api(`/api/v1/workspaces/${w.id}/mcp`, { method: 'PUT', body: { enabled } }),
		onSuccess: () => qc.invalidateQueries({ queryKey: ['mcp', w.id] }),
	})
	const s = state.data
	const on = !!s?.enabled && !!s.installationEnabled

	let body: ReactNode
	if (state.isPending)
		body = (
			<div className="space-y-2" role="status" aria-label="Loading">
				<Skeleton className="h-24 w-full" />
			</div>
		)
	else if (state.isError) body = <FormError>{state.error.message}</FormError>
	else {
		// Off, the keys and the calls stay: a key can still be revoked and
		// refused calls read. Only making a key waits for MCP to be on.
		const off = !state.data.installationEnabled ? (
			<Panel>
				<p className="text-[13px]">MCP is off for this Stackstead installation.</p>
				<p className="mt-1 text-[12px] text-muted-foreground">
					An instance admin turns it on under Settings, This installation.
				</p>
			</Panel>
		) : !state.data.enabled ? (
			<Panel>
				<p className="text-[13px]">
					{state.data.canSwitch
						? 'MCP is off in this workspace. Turn it on to let members connect Claude Code, Cursor and other AI clients.'
						: 'MCP is off in this workspace; ask an owner.'}
				</p>
				<p className="mt-1 text-[12px] text-muted-foreground">Every workspace starts off.</p>
			</Panel>
		) : null
		body = <McpOn address={state.data.address} admin={state.data.canSwitch} off={off} />
	}

	return (
		<>
			<PageTitle
				kind="plug-zap"
				title="AI clients"
				state={
					s
						? on
							? { tone: 'ok', label: 'On in this workspace' }
							: { tone: 'idle', label: 'Off' }
						: undefined
				}
				sentence={`Claude Code and Cursor can look at ${w.name} for the people who connected them, and only look: nothing they ask changes anything. Secret values are never sent. Log text is cleaned of your known secrets, which cannot catch everything an app prints.`}
				actions={
					s?.canSwitch && s.installationEnabled ? (
						s.enabled ? (
							<Button size="sm" variant="outline" onClick={() => setTurningOff(true)}>
								Turn off for the workspace
							</Button>
						) : (
							<Button size="sm" disabled={sw.isPending} onClick={() => sw.mutate(true)}>
								{sw.isPending && <Spinner data-icon="inline-start" />}
								Turn on for the workspace
							</Button>
						)
					) : undefined
				}
			/>
			<div className="min-w-0 space-y-5">{body}</div>
			<Confirm
				open={turningOff}
				onOpenChange={setTurningOff}
				title="Turn off AI clients here?"
				desc="Every key in this workspace stops answering at its next call. The keys are kept, and work again when MCP is turned back on."
				action="Turn off"
				onConfirm={() => sw.mutateAsync(false)}
			/>
		</>
	)
}

/** The keys, the calls, and the form (or why it is off). */
function McpOn({ address, admin, off }: { address: string; admin: boolean; off: ReactNode }) {
	const w = useCurrentWorkspace()
	const me = useMe()
	const qc = useQueryClient()
	const tokens = useQuery(tokensQuery(w.id))
	const projects = useQuery(projectsQuery(w.id))
	const calls = useQuery(mcpCallsQuery(w.id))
	const [shown, setShown] = useState<NewMcpKey | null>(null)
	const [revoking, setRevoking] = useState<ApiToken | null>(null)
	const lastRevoking = useLast(revoking)
	const myId = me.data?.user.id
	const keys = (tokens.data ?? []).filter((t) => t.scope === 'mcp')
	const names = new Map((projects.data ?? []).map((p) => [p.id, p.name]))
	const sees = (t: ApiToken) =>
		t.allProjects
			? t.userId === myId
				? 'All my projects'
				: 'All their projects'
			: (t.projectIds ?? []).map((id) => names.get(id) ?? 'a removed project').join(', ') || 'No projects'

	return (
		<>
			<Panel
				title={admin ? 'Keys in this workspace' : 'Your keys'}
				note="Each acts as its person, never more"
				pad={false}
			>
				{tokens.isPending ? (
					<div className="p-4" role="status" aria-label="Loading keys">
						<Skeleton className="h-8 w-full" />
					</div>
				) : (
					<div className="overflow-x-auto">
						<SimpleTable
							rows={keys}
							rowKey={(t) => t.id}
							empty="No keys yet. Make one below."
							cols={[
								{
									id: 'key',
									h: 'Key',
									cell: (t) => (
										<span className="grid">
											<span className="font-medium">{t.name}</span>
											<span className="text-[12px] text-muted-foreground">
												Made {when(t.createdAt)}
												{admin && t.userId !== myId ? ', another member' : ''}
											</span>
										</span>
									),
								},
								{ id: 'sees', h: 'Sees', cell: sees },
								{
									id: 'logs',
									h: 'Logs',
									cell: (t) => (t.logs ? 'Yes' : <span className="text-muted-foreground">No</span>),
								},
								{
									id: 'used',
									h: 'Last used',
									cell: (t) => (
										<span className="whitespace-nowrap">{t.lastUsedAt ? ago(t.lastUsedAt) : 'Never'}</span>
									),
								},
								{
									id: 'ends',
									h: 'Ends',
									cell: (t) =>
										t.expiresAt ? (
											<span className="whitespace-nowrap">{when(t.expiresAt)}</span>
										) : (
											<span className="text-muted-foreground">When revoked</span>
										),
								},
								{
									id: 'actions',
									h: <span className="sr-only">Actions</span>,
									className: 'text-right',
									cell: (t) => (
										<Button
											size="sm"
											variant="outline"
											aria-label={`Revoke ${t.name}`}
											onClick={() => setRevoking(t)}
										>
											Revoke
										</Button>
									),
								},
							]}
						/>
					</div>
				)}
			</Panel>

			<div className="grid items-start gap-5 lg:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)]">
				<Panel
					title={admin ? 'Recent calls' : 'Your calls'}
					note={
						admin
							? "Everyone's, as you are an owner or admin. What was looked at, never what came back"
							: 'What was looked at, never what came back'
					}
					pad={false}
				>
					{calls.isPending ? (
						<div className="p-4" role="status" aria-label="Loading calls">
							<Skeleton className="h-8 w-full" />
						</div>
					) : calls.isError ? (
						<div className="p-4">
							<FormError>{calls.error.message}</FormError>
						</div>
					) : (
						<div className="overflow-x-auto">
							<SimpleTable
								rows={calls.data}
								rowKey={(c) => c.id}
								empty="No calls yet."
								cols={[
									{
										id: 'at',
										h: 'When',
										cell: (c) => <span className="whitespace-nowrap">{ago(c.at)}</span>,
									},
									{
										id: 'key',
										h: 'Key',
										cell: (c) =>
											admin ? `${c.key || 'A deleted key'}, ${c.person}` : c.key || 'A deleted key',
									},
									{ id: 'what', h: 'Looked at', cell: (c) => lookedAt(c) },
									{ id: 'result', h: 'Result', cell: (c) => <Result c={c} /> },
								]}
							/>
						</div>
					)}
				</Panel>
				{off ?? (
					<MakeKey
						onMade={async (k) => {
							setShown(k)
							await qc.invalidateQueries({ queryKey: ['tokens', w.id] })
						}}
					/>
				)}
			</div>

			<ShownOnce shown={shown} address={address} onClose={() => setShown(null)} />
			<Confirm
				open={!!revoking}
				onOpenChange={(o) => !o && setRevoking(null)}
				title={`Revoke "${lastRevoking?.name}"?`}
				desc="The AI client using it is refused from its next call. This cannot be undone; make a new key instead."
				action="Revoke key"
				onConfirm={async () => {
					const t = lastRevoking
					if (!t) return
					await api(`/api/v1/workspaces/${w.id}/tokens/${t.id}`, { method: 'DELETE' })
					await qc.invalidateQueries({ queryKey: ['tokens', w.id] })
					toast(`Revoked "${t.name}".`)
				}}
			/>
		</>
	)
}

const TONE: Record<string, Tone> = { answered: 'ok', running: 'run', refused: 'idle', failed: 'err' }

/** A call's result, with the reason it was refused or failed. */
function Result({ c }: { c: McpCall }) {
	const label =
		c.result === 'answered'
			? 'Answered'
			: c.result === 'running'
				? 'Running'
				: `${c.result === 'refused' ? 'Refused' : 'Failed'}${c.reason ? `: ${c.reason}` : ''}`
	return <StatusPill tone={TONE[c.result] ?? 'idle'}>{label}</StatusPill>
}

const ENDS: [value: string, label: string][] = [
	['90', 'In 90 days'],
	['30', 'In 30 days'],
	['365', 'In a year'],
	['0', 'When revoked'],
]

/** The form that makes a key. */
function MakeKey({ onMade }: { onMade: (k: NewMcpKey) => Promise<void> }) {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const [name, setName] = useState('')
	const [sees, setSees] = useState('all')
	const [picked, setPicked] = useState<string[]>([])
	const [logs, setLogs] = useState(false)
	const [ends, setEnds] = useState('90')
	const make = useMutation({
		mutationFn: () =>
			api<NewMcpKey>(`/api/v1/workspaces/${w.id}/tokens`, {
				method: 'POST',
				body: {
					name: name.trim(),
					scope: 'mcp',
					allProjects: sees === 'all',
					projectIds: sees === 'all' ? [] : picked,
					logs,
					expiresInDays: Number(ends),
				},
			}),
		onSuccess: async (k) => {
			await onMade(k)
			setName('')
			setSees('all')
			setPicked([])
			setLogs(false)
			setEnds('90')
		},
	})
	const ok = !!name.trim() && name.trim().length <= 60 && (sees === 'all' || picked.length > 0)
	return (
		<Panel title="Make a key">
			<form
				aria-label="Make a key"
				className="grid gap-3.5 text-[13px]"
				onSubmit={(e) => {
					e.preventDefault()
					if (ok) make.mutate()
				}}
			>
				<div className="grid gap-1.5">
					<label htmlFor="mcp-name" className="font-medium">
						Name
					</label>
					<Input
						id="mcp-name"
						value={name}
						onChange={(e) => setName(e.target.value)}
						placeholder="Claude Code on my laptop"
						autoComplete="off"
					/>
				</div>
				<div className="grid gap-1.5">
					<span className="font-medium">Sees</span>
					<Choices
						label="Sees"
						value={sees}
						onChange={setSees}
						options={[
							['all', 'All my projects'],
							['chosen', 'Chosen projects'],
						]}
					/>
					{sees === 'chosen' && (
						<div className="grid max-h-40 gap-1.5 overflow-y-auto">
							{(projects.data ?? []).map((p) => (
								<label
									key={p.id}
									htmlFor={`mcp-p-${p.id}`}
									className="flex cursor-pointer items-center gap-2"
								>
									<Checkbox
										id={`mcp-p-${p.id}`}
										aria-label={p.name}
										checked={picked.includes(p.id)}
										onCheckedChange={(v) =>
											setPicked((x) => (v ? [...x, p.id] : x.filter((id) => id !== p.id)))
										}
									/>
									{p.name}
								</label>
							))}
						</div>
					)}
				</div>
				<div className="grid gap-1">
					<label htmlFor="mcp-logs" className="flex cursor-pointer items-center gap-2">
						<Checkbox
							id="mcp-logs"
							aria-label="Logs and deploy output"
							checked={logs}
							onCheckedChange={(v) => setLogs(!!v)}
						/>
						Logs and deploy output
					</label>
					<p className="text-[12px] text-muted-foreground">
						Off unless you tick it. Logs can hold what your apps print, cleaned of your known secrets.
					</p>
				</div>
				<div className="grid gap-1.5">
					<label htmlFor="mcp-ends" className="font-medium">
						Ends
					</label>
					<select
						id="mcp-ends"
						value={ends}
						onChange={(e) => setEnds(e.target.value)}
						className="h-8 rounded-md border bg-transparent px-2 text-[13px]"
					>
						{ENDS.map(([v, l]) => (
							<option key={v} value={v}>
								{l}
							</option>
						))}
					</select>
				</div>
				<FormError>{make.error?.message}</FormError>
				<div>
					<Button type="submit" size="sm" disabled={!ok || make.isPending}>
						{make.isPending ? <Spinner data-icon="inline-start" /> : <PlusIcon data-icon="inline-start" />}
						Make the key
					</Button>
				</div>
			</form>
		</Panel>
	)
}

/** A new key, shown once with the line that adds it to Claude Code. */
function ShownOnce({
	shown,
	address,
	onClose,
}: {
	shown: NewMcpKey | null
	address: string
	onClose: () => void
}) {
	const last = useLast(shown)
	return (
		<Dialog open={!!shown} onOpenChange={(o) => !o && onClose()}>
			<DialogContent className="sm:max-w-xl">
				<DialogHeader>
					<DialogTitle>Key made</DialogTitle>
					<DialogDescription>Shown once. Add it to Claude Code with:</DialogDescription>
				</DialogHeader>
				{/* The key lives only in this dialog's state and is dropped on close. */}
				{shown && (
					<div className="grid gap-3 text-[13px]">
						<div className="flex items-start gap-2 rounded-md border bg-muted/40 p-2.5">
							<code className="min-w-0 flex-1 font-mono text-[12px] break-all">{shown.claudeCode}</code>
							<Button size="sm" variant="outline" onClick={() => copy(shown.claudeCode)}>
								<CopyIcon data-icon="inline-start" />
								Copy
							</Button>
						</div>
						<p className="text-muted-foreground">
							Other clients: the address {shown.address || last?.address || address}, with this key as a
							bearer token.
						</p>
						<div className="flex items-center gap-2 rounded-md border bg-muted/40 p-2.5">
							<code className="min-w-0 flex-1 font-mono text-[12px] break-all">{shown.token}</code>
							<Button size="sm" variant="outline" onClick={() => copy(shown.token)}>
								<CopyIcon data-icon="inline-start" />
								Copy key
							</Button>
						</div>
					</div>
				)}
				<DialogFooter>
					<Button onClick={onClose}>Done</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}
