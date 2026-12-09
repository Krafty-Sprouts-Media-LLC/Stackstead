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
import { lookedAt, mcpCallsQuery, mcpStateQuery, type NewMcpKey } from '@/api/mcp'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Confirm, useLast } from '@/components/confirm'
import { copy } from '@/components/copy'
import type { DotTone } from '@/components/dot'
import { PanelList, PanelListItem } from '@/components/panel-list'
import { Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { StateWord } from '@/components/state'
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
import { type ApiToken, tokensQuery } from '@/routes/settings/queries'
import { useCurrentWorkspace } from '@/workspace'

/** The AI clients side panel. */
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
		// Off, existing keys and calls stay visible, and a key can still be revoked.
		body = <McpLists address={state.data.address} admin={state.data.canSwitch} enabled={on} />
	}

	return (
		<>
			<div className="grid min-w-0 gap-5">
				{s && (
					<div className="flex flex-wrap items-center justify-between gap-2 border-b border-line pb-3">
						<StateWord tone={on ? 'ok' : 'off'}>
							{on ? 'On in this workspace' : s.installationEnabled ? 'Off' : 'Off for this installation'}
						</StateWord>
						{s.canSwitch && s.installationEnabled ? (
							on ? (
								<Button size="sm" variant="outline" onClick={() => setTurningOff(true)}>
									Turn off for the workspace
								</Button>
							) : (
								<Button size="sm" disabled={sw.isPending} onClick={() => sw.mutate(true)}>
									{sw.isPending && <Spinner data-icon="inline-start" />}
									Turn on for the workspace
								</Button>
							)
						) : (
							!on && (
								<p className="text-note text-ink-3">
									{s.installationEnabled
										? 'Ask an owner to turn on AI clients.'
										: 'Ask an instance admin to turn on AI clients.'}
								</p>
							)
						)}
					</div>
				)}
				{body}
			</div>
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

/** The keys and calls, plus the form when a member chooses to make a key. */
function McpLists({ address, admin, enabled }: { address: string; admin: boolean; enabled: boolean }) {
	const w = useCurrentWorkspace()
	const me = useMe()
	const qc = useQueryClient()
	const tokens = useQuery(tokensQuery(w.id))
	const projects = useQuery(projectsQuery(w.id))
	const calls = useQuery(mcpCallsQuery(w.id))
	const [making, setMaking] = useState(false)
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
			<Section
				title={admin ? 'Keys in this workspace' : 'Your keys'}
				hint="Each key can only read what its owner can see. Secret values are never sent."
				action={
					enabled && (
						<Button size="sm" variant="outline" aria-expanded={making} onClick={() => setMaking(!making)}>
							{making ? 'Cancel' : 'Make a key'}
						</Button>
					)
				}
			>
				{enabled && making && (
					<MakeKey
						onMade={async (key) => {
							setMaking(false)
							setShown(key)
							await qc.invalidateQueries({ queryKey: ['tokens', w.id] })
						}}
					/>
				)}
				{tokens.isPending ? (
					<div role="status" aria-label="Loading keys">
						<Skeleton className="h-8 w-full" />
					</div>
				) : tokens.isError ? (
					<FormError>{tokens.error.message}</FormError>
				) : keys.length ? (
					<PanelList label="MCP keys">
						{keys.map((key) => (
							<PanelListItem
								key={key.id}
								label={key.name}
								facts={
									<>
										<span>{sees(key)}</span> · <span>{key.logs ? 'Can read logs' : 'No log access'}</span>
										{' · '}
										<span>
											Made {when(key.createdAt)}
											{admin && key.userId !== myId ? ' by another member' : ''}
											{' · '}
											{key.lastUsedAt ? `Used ${ago(key.lastUsedAt)}` : 'Never used'}
											{' · '}
											{key.expiresAt ? `Ends ${when(key.expiresAt)}` : 'Ends when revoked'}
										</span>
									</>
								}
								actions={
									<Button
										size="sm"
										variant="outline"
										aria-label={`Revoke ${key.name}`}
										onClick={() => setRevoking(key)}
									>
										Revoke
									</Button>
								}
							/>
						))}
					</PanelList>
				) : (
					<p className="text-note text-ink-3">No keys yet.</p>
				)}
			</Section>

			<Section title={admin ? 'Recent calls' : 'Your calls'}>
				<p className="mb-2.5 text-note text-ink-3">
					{admin ? "Everyone's calls. What each key looked at." : 'What your keys looked at.'}
				</p>
				{calls.isPending ? (
					<div role="status" aria-label="Loading calls">
						<Skeleton className="h-8 w-full" />
					</div>
				) : calls.isError ? (
					<FormError>{calls.error.message}</FormError>
				) : calls.data.length ? (
					<PanelList label="MCP calls">
						{calls.data.map((call) => {
							const [tone, word] = RESULT[call.result] ?? RESULT.failed
							return (
								<PanelListItem
									key={call.id}
									label={lookedAt(call)}
									state={
										<StateWord tone={tone} className="shrink-0">
											{word}
										</StateWord>
									}
									facts={[call.key || 'A deleted key', admin && call.person, ago(call.at)]
										.filter(Boolean)
										.join(' · ')}
									detail={
										call.reason &&
										(word === 'Refused' || word === 'Failed') && (
											<p className="text-note break-words text-ink-3">{call.reason}</p>
										)
									}
								/>
							)
						})}
					</PanelList>
				) : (
					<p className="text-note text-ink-3">No calls yet.</p>
				)}
			</Section>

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

const RESULT: Record<string, [DotTone, string]> = {
	answered: ['ok', 'Answered'],
	running: ['run', 'Running'],
	refused: ['off', 'Refused'],
	failed: ['err', 'Failed'],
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
		onSuccess: onMade,
	})
	const ok = !!name.trim() && name.trim().length <= 60 && (sees === 'all' || picked.length > 0)
	return (
		<form
			aria-label="Make a key"
			className="mb-3 grid gap-3.5 border-b border-line pb-3 text-ui"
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
				<span aria-hidden="true" className="font-medium">
					Sees
				</span>
				<div>
					<Seg
						label="Sees"
						value={sees}
						onChange={setSees}
						options={[
							['all', 'All my projects'],
							['chosen', 'Chosen projects'],
						]}
					/>
				</div>
				{sees === 'chosen' && (
					<div className="grid max-h-40 gap-1.5 overflow-y-auto">
						{(projects.data ?? []).map((p) => (
							<label key={p.id} htmlFor={`mcp-p-${p.id}`} className="flex cursor-pointer items-center gap-2">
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
				<p className="text-note text-ink-3">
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
					className="h-8 rounded-lg border border-line bg-surface px-2 text-ui"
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
					<div className="grid min-w-0 gap-3 text-ui">
						<div className="flex min-w-0 items-start gap-2 rounded-lg border border-line bg-sunken p-2.5">
							<code className="min-w-0 flex-1 font-mono text-note break-all">{shown.claudeCode}</code>
							<Button size="sm" variant="outline" onClick={() => copy(shown.claudeCode)}>
								<CopyIcon data-icon="inline-start" />
								Copy
							</Button>
						</div>
						<p className="break-words text-ink-3">
							Other clients: the address {shown.address || last?.address || address}, with this key as a
							bearer token.
						</p>
						<div className="flex min-w-0 items-center gap-2 rounded-lg border border-line bg-sunken p-2.5">
							<code className="min-w-0 flex-1 font-mono text-note break-all">{shown.token}</code>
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
