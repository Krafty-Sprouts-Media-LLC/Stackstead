// AI, Connect (redesign/3-2-0-ai connectPage32): the address every AI client connects to, always
// on the page; the steps for the client chosen, signing in with the browser or with a key; and
// what is connected, with what each may do. It takes the place of the AI clients panel in Your
// account.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useId, useState } from 'react'
import { toast } from 'sonner'
import { type Access, setAccess } from '@/api/ai'
import { projectsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { mcpStateQuery, type NewMcpKey } from '@/api/mcp'
import { FormError } from '@/auth/layout'
import { meQuery } from '@/auth/session'
import { Confirm } from '@/components/confirm'
import { copy } from '@/components/copy'
import { Glyph, type GlyphName } from '@/components/glyph'
import { PanelNote } from '@/components/page-head'
import { Panel } from '@/components/panel'
import { Seg } from '@/components/seg'
import { SidePanel } from '@/components/side-panel'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ago, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AccessFields, accessOk, NEW_ACCESS } from '@/routes/ai/access'
import { type ApiToken, tokensQuery } from '@/routes/settings/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

type Kind = 'claude' | 'chatgpt' | 'claude-code' | 'codex' | 'cursor' | 'vscode' | 'other'

const KINDS: { id: Kind; name: string; icon: GlyphName; where: string }[] = [
	{ id: 'claude', name: 'Claude', icon: 'sparkle', where: 'Web, desktop and phone' },
	{ id: 'chatgpt', name: 'ChatGPT', icon: 'sparkle', where: 'Web and desktop' },
	{ id: 'claude-code', name: 'Claude Code', icon: 'terminal', where: 'In your terminal' },
	{ id: 'codex', name: 'Codex', icon: 'terminal', where: 'App and terminal' },
	{ id: 'cursor', name: 'Cursor', icon: 'pencil', where: 'Editor' },
	{ id: 'vscode', name: 'VS Code', icon: 'braces', where: 'Copilot agent mode' },
	{ id: 'other', name: 'Another client', icon: 'link', where: 'Anything that speaks MCP' },
]

type Guide = {
	steps: string[]
	file?: string
	code?: string
	/** It has only this way in: signing in, or a key. */
	only?: 'signin' | 'key'
}

const json = (v: unknown) => JSON.stringify(v, null, 2)

/** The steps for a client, at address, signing in or with a key. */
export function guideFor(kind: Kind, way: 'signin' | 'key', address: string, key = '<your key>'): Guide {
	const signin = way === 'signin'
	const headers = { Authorization: `Bearer ${key}` }
	switch (kind) {
		case 'claude':
			return {
				only: 'signin',
				steps: [
					'In Claude, open Settings, Connectors, and choose Add custom connector.',
					'Name it Stackstead and paste the address above.',
					'Connect it. Stackstead opens and asks what Claude may do.',
				],
			}
		case 'chatgpt':
			return {
				only: 'signin',
				steps: [
					'In ChatGPT, open Settings and turn on Developer mode.',
					'Create an app (some versions say connector), name it Stackstead and paste the address above.',
					'Sign in. Stackstead opens and asks what ChatGPT may do.',
				],
			}
		case 'claude-code':
			return signin
				? {
						steps: [
							'Run this in your terminal.',
							'Start Claude Code, type /mcp, choose stackstead, then Authenticate.',
						],
						file: 'Terminal',
						code: `claude mcp add --transport http stackstead ${address}`,
					}
				: {
						steps: ['Run this in your terminal.'],
						file: 'Terminal',
						code: `claude mcp add --transport http stackstead ${address} --header "Authorization: Bearer ${key}"`,
					}
		case 'codex':
			return signin
				? {
						steps: [
							'Add this to ~/.codex/config.toml.',
							'Run codex mcp login stackstead in your terminal. It opens Stackstead to sign in.',
						],
						file: 'config.toml',
						code: `[mcp_servers.stackstead]\nurl = "${address}"`,
					}
				: {
						steps: ['Add this to ~/.codex/config.toml, and set STACKSTEAD_KEY to your key where Codex runs.'],
						file: 'config.toml',
						code: `[mcp_servers.stackstead]\nurl = "${address}"\nbearer_token_env_var = "STACKSTEAD_KEY"`,
					}
		case 'cursor':
			return {
				steps: [
					'Add this to ~/.cursor/mcp.json.',
					signin ? 'Open Cursor’s MCP settings and sign in when it asks.' : 'Restart Cursor.',
				],
				file: 'mcp.json',
				code: json({ mcpServers: { stackstead: signin ? { url: address } : { url: address, headers } } }),
			}
		case 'vscode':
			return {
				steps: [
					'Add this to .vscode/mcp.json in your project.',
					signin ? 'Choose Start above it, and sign in when VS Code asks.' : 'Choose Start above it.',
				],
				file: 'mcp.json',
				code: json({
					servers: {
						stackstead: signin ? { type: 'http', url: address } : { type: 'http', url: address, headers },
					},
				}),
			}
		default:
			return {
				steps: signin
					? [
							'Use the address above. The transport is streamable HTTP.',
							'A client that can sign in (OAuth 2.1) opens Stackstead by itself.',
						]
					: [
							'Use the address above. The transport is streamable HTTP.',
							'Send your key in the Authorization header.',
						],
				...(signin ? {} : { file: 'Header', code: `Authorization: Bearer ${key}` }),
			}
	}
}

/** A command, a file or a key to copy. */
export function Snippet({ title, text }: { title: string; text: string }) {
	return (
		<div className="min-w-0">
			<div className="mb-2 flex items-center justify-between gap-3">
				<b className="text-more font-name">{title}</b>
				<Button
					type="button"
					size="sm"
					variant="outline"
					aria-label={`Copy: ${title}`}
					onClick={() => copy(text)}
				>
					<Glyph name="copy" size="sm" />
					Copy
				</Button>
			</div>
			<pre
				// biome-ignore lint/a11y/noNoninteractiveTabindex: a long line is scrolled with the keyboard
				tabIndex={0}
				className="m-0 rounded-lg bg-sunken p-3.75 font-mono text-note leading-edit whitespace-pre-wrap wrap-anywhere"
			>
				{text}
			</pre>
		</div>
	)
}

/** The Connect tab. */
export function Connect() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const state = useQuery(mcpStateQuery(w.id))
	const [kind, setKind] = useState<Kind>('claude-code')
	const [way, setWay] = useState<'signin' | 'key'>('signin')
	const [making, setMaking] = useState(false)
	const [off, setOff] = useState(false)
	const sw = useMutation({
		mutationFn: (enabled: boolean) =>
			api(`/api/v1/workspaces/${w.id}/mcp`, { method: 'PUT', body: { enabled } }),
		onSuccess: () => qc.invalidateQueries({ queryKey: ['mcp', w.id] }),
		onError: (e) => toast.error(e.message),
	})
	const s = state.data
	if (state.isPending) return <PanelNote status>Looking…</PanelNote>
	if (state.isError || !s) return <FormError>{state.error?.message}</FormError>
	const on = s.enabled && s.installationEnabled
	const chosen = KINDS.find((k) => k.id === kind) ?? KINDS[0]
	const only = guideFor(kind, way, s.address).only
	const by = only ?? way
	const g = guideFor(kind, by, s.address)
	return (
		<div className="grid min-w-0 gap-5">
			<Panel label="Address" match="ai-address">
				<div className="flex flex-wrap items-center gap-x-3.5 gap-y-3 px-5.5 py-4 max-sm:px-4">
					<div className="mr-auto">
						<h2 className="text-h2 font-panel tracking-panel">Address</h2>
						<p className="mt-0.5 text-note text-ink-3">Every AI client connects here.</p>
					</div>
					<code className="rounded-lg bg-fill px-3 py-2.25 font-mono text-more wrap-anywhere select-all">
						{s.address}
					</code>
					<Button variant="outline" onClick={() => copy(s.address)}>
						<Glyph name="copy" size="sm" />
						Copy
					</Button>
				</div>
				<div className="flex flex-wrap items-center justify-between gap-2.5 border-t border-line px-5.5 py-3 text-more max-sm:px-4">
					<span className={on ? 'text-ok-ink' : 'text-ink-2'}>
						{on
							? 'AI clients may connect to this workspace.'
							: s.installationEnabled
								? 'AI clients are off in this workspace.'
								: 'AI clients are off for this whole Stackstead. An instance admin turns them on under Control server, Settings.'}
					</span>
					{s.installationEnabled &&
						(s.canSwitch ? (
							<Button
								size="sm"
								variant={on ? 'ghost' : 'default'}
								disabled={sw.isPending}
								onClick={() => (on ? setOff(true) : sw.mutate(true))}
							>
								{on ? 'Turn off' : 'Turn on'}
							</Button>
						) : (
							!on && <span className="text-ink-3">Ask an owner or admin to turn them on.</span>
						))}
				</div>
			</Panel>
			{on && (
				<Panel title="Connect a client" match="ai-connect">
					<div
						role="radiogroup"
						aria-label="Client"
						className="grid grid-cols-2 gap-2.5 border-t border-line px-5.5 py-4 sm:grid-cols-3 lg:grid-cols-4 max-sm:px-4"
					>
						{KINDS.map((k) => (
							<label
								key={k.id}
								className={cn(
									'flex cursor-pointer items-center gap-2.75 rounded-11 border px-3.25 py-2.75 focus-within:ring-2 focus-within:ring-brand',
									k.id === kind
										? 'border-brand bg-brand-soft text-brand'
										: 'border-line-strong text-ink-2 hover:border-brand',
								)}
							>
								<input
									type="radio"
									name="ai-client"
									className="sr-only"
									checked={k.id === kind}
									onChange={() => setKind(k.id)}
								/>
								<Glyph name={k.icon} className="shrink-0" />
								<span className="min-w-0">
									<b className="block font-name text-ink">{k.name}</b>
									<small className="text-note text-ink-3 max-sm:hidden">{k.where}</small>
								</span>
							</label>
						))}
					</div>
					<div className="grid min-w-0 gap-3.25 border-t border-line px-5.5 py-4.5 max-sm:px-4">
						<div className="flex flex-wrap items-center justify-between gap-2.5">
							<h3 className="text-sec font-panel">{chosen.name}</h3>
							{!only && (
								<Seg
									label="How it signs in"
									small
									value={way}
									onChange={setWay}
									options={[
										['signin', 'Sign in'],
										['key', 'Use a key'],
									]}
								/>
							)}
						</div>
						<ol className="m-0 grid list-decimal gap-1.5 pl-5 leading-edit text-ink-2">
							{g.steps.map((x) => (
								<li key={x}>{x}</li>
							))}
						</ol>
						{g.code && <Snippet title={g.file ?? 'Text'} text={g.code} />}
						{by === 'key' && (
							<div>
								<Button onClick={() => setMaking(true)}>
									<Glyph name="key" size="sm" />
									Make a key
								</Button>
							</div>
						)}
					</div>
				</Panel>
			)}
			<Connected />
			<MakeKey open={making} onOpenChange={setMaking} kind={kind} address={s.address} />
			<Confirm
				open={off}
				onOpenChange={setOff}
				title="Turn off AI clients here?"
				desc="Every client stops at its next call. What is connected is kept, and works again when you turn them back on. The assistant in Stackstead goes on."
				action="Turn off"
				onConfirm={() => sw.mutateAsync(false)}
			/>
		</div>
	)
}

/** Makes a key: a name, what it may do and when it ends; then the key, once. */
function MakeKey({
	open,
	onOpenChange,
	kind,
	address,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	kind: Kind
	address: string
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const id = useId()
	const canAsk = atLeast(w.role, 'developer')
	const [name, setName] = useState('')
	const [access, setAcc] = useState<Access>(NEW_ACCESS)
	const [ends, setEnds] = useState('90')
	const make = useMutation({
		mutationFn: () =>
			api<NewMcpKey>(`/api/v1/workspaces/${w.id}/tokens`, {
				method: 'POST',
				body: {
					name: name.trim(),
					scope: 'mcp',
					...access,
					mayAsk: canAsk && access.mayAsk,
					expiresInDays: Number(ends),
				},
			}),
		onSuccess: () => qc.invalidateQueries({ queryKey: tokensQuery(w.id).queryKey }),
	})
	const close = (o: boolean) => {
		onOpenChange(o)
		// The key lives only here, and is dropped when the panel closes.
		if (!o) {
			make.reset()
			setName('')
		}
	}
	const made = make.data
	const g = made && guideFor(kind, 'key', address, made.token)
	const submit = (e: FormEvent) => {
		e.preventDefault()
		if (name.trim() && accessOk(access)) make.mutate()
	}
	return (
		<SidePanel
			open={open}
			onOpenChange={close}
			icon="key"
			context={KINDS.find((k) => k.id === kind)?.name}
			title={made ? 'Your key' : 'Make a key'}
		>
			{made ? (
				<div className="grid min-w-0 gap-4 text-ui">
					<p className="rounded-lg bg-warn-soft px-3.25 py-2.75 text-more text-warn-ink">
						The key is shown once. The address and the steps stay on the page.
					</p>
					<Snippet title="Key" text={made.token} />
					<Snippet title="Address" text={address} />
					{g?.code?.includes(made.token) && <Snippet title={g.file ?? 'Text'} text={g.code} />}
					<div>
						<Button onClick={() => close(false)}>Done</Button>
					</div>
				</div>
			) : (
				<form aria-label="Make a key" className="grid gap-4 text-ui" onSubmit={submit}>
					<label htmlFor={`${id}-name`} className="grid gap-1.5 font-medium">
						Name
						<Input
							id={`${id}-name`}
							value={name}
							maxLength={60}
							onChange={(e) => setName(e.target.value)}
							placeholder="My laptop"
							autoComplete="off"
						/>
					</label>
					<AccessFields ws={w.id} value={access} onChange={setAcc} canAsk={canAsk} />
					<label htmlFor={`${id}-ends`} className="grid gap-1.5 font-medium">
						Ends
						<select
							id={`${id}-ends`}
							value={ends}
							onChange={(e) => setEnds(e.target.value)}
							className="h-9 rounded-lg border border-line-strong bg-surface px-2 font-normal"
						>
							<option value="90">In 90 days</option>
							<option value="30">In 30 days</option>
							<option value="365">In a year</option>
							<option value="0">When I disconnect it</option>
						</select>
					</label>
					<FormError>{make.error?.message}</FormError>
					<div>
						<Button type="submit" disabled={!name.trim() || !accessOk(access) || make.isPending}>
							Make the key
						</Button>
					</div>
				</form>
			)}
		</SidePanel>
	)
}

/** What is connected: each client, what it may do and sees, with Change and Disconnect. */
function Connected() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const me = useQuery(meQuery)
	const tokens = useQuery(tokensQuery(w.id))
	const projects = useQuery(projectsQuery(w.id))
	const [changing, setChanging] = useState<ApiToken | null>(null)
	const [cutting, setCutting] = useState<ApiToken | null>(null)
	const names = new Map((projects.data ?? []).map((p) => [p.id, p.name]))
	const list = (tokens.data ?? []).filter((t) => t.scope === 'mcp')
	const mine = (t: ApiToken) => t.userId === me.data?.user.id
	const sees = (t: ApiToken) =>
		t.allProjects
			? mine(t)
				? 'All my apps'
				: 'All their apps'
			: (t.projectIds ?? []).map((id) => names.get(id) ?? 'a removed app').join(', ') || 'No apps'
	return (
		<Panel title="Connected" count={tokens.data ? list.length : undefined} match="ai-connected">
			{tokens.isPending ? (
				<PanelNote status>Looking…</PanelNote>
			) : tokens.isError ? (
				<PanelNote>{tokens.error.message}</PanelNote>
			) : list.length === 0 ? (
				<PanelNote>No AI client is connected yet.</PanelNote>
			) : (
				<ul className="m-0 list-none p-0">
					{list.map((t) => (
						<li
							key={t.id}
							className="grid items-center gap-x-3.5 gap-y-2 border-t border-line px-5.5 py-3.25 max-sm:px-4 sm:grid-cols-ai-client"
						>
							<div className="min-w-0">
								<b className="block font-name wrap-anywhere">{t.name}</b>
								<small className="text-note text-ink-3 wrap-anywhere">
									{t.signIn
										? 'Signed in'
										: t.expiresAt
											? `Key, ends ${when(t.expiresAt)}`
											: 'Key, no end date'}
									{!mine(t) && t.ownerEmail && ` · ${t.ownerEmail}`}
								</small>
							</div>
							<div className="min-w-0 text-more">
								<span className={t.mayAsk ? 'text-brand' : undefined}>
									{t.mayAsk ? 'Asks before every change' : 'Looks only'}
								</span>
								<small className="block text-note text-ink-3 wrap-anywhere">
									{sees(t)} · {t.logs ? 'with logs' : 'no logs'} ·{' '}
									{t.lastUsedAt ? `used ${ago(t.lastUsedAt)}` : 'never used'}
								</small>
							</div>
							<div className="flex gap-1.5">
								{mine(t) && (
									<Button
										size="sm"
										variant="outline"
										aria-label={`Change ${t.name}`}
										onClick={() => setChanging(t)}
									>
										Change
									</Button>
								)}
								<Button
									size="sm"
									variant="ghost"
									aria-label={`Disconnect ${t.name}`}
									onClick={() => setCutting(t)}
								>
									Disconnect
								</Button>
							</div>
						</li>
					))}
				</ul>
			)}
			{changing && <ChangeAccess key={changing.id} t={changing} onClose={() => setChanging(null)} />}
			<Confirm
				open={!!cutting}
				onOpenChange={(o) => !o && setCutting(null)}
				title={`Disconnect ${cutting?.name ?? 'it'}?`}
				desc="It stops working at once. Changes it already made stay."
				action="Disconnect"
				onConfirm={async () => {
					await api(`/api/v1/workspaces/${w.id}/tokens/${cutting?.id}`, { method: 'DELETE' })
					await qc.invalidateQueries({ queryKey: tokensQuery(w.id).queryKey })
				}}
			/>
		</Panel>
	)
}

function ChangeAccess({ t, onClose }: { t: ApiToken; onClose: () => void }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const canAsk = atLeast(w.role, 'developer')
	const [a, setA] = useState<Access>({
		allProjects: !!t.allProjects,
		projectIds: t.projectIds ?? [],
		logs: !!t.logs,
		mayAsk: !!t.mayAsk,
	})
	const save = useMutation({
		mutationFn: () => setAccess(w.id, t.id, { ...a, mayAsk: canAsk && a.mayAsk }),
		onSuccess: async () => {
			await qc.invalidateQueries({ queryKey: tokensQuery(w.id).queryKey })
			toast.success('Saved.')
			onClose()
		},
	})
	return (
		<SidePanel
			open
			onOpenChange={(o) => !o && onClose()}
			icon="link"
			context={t.signIn ? 'Signed in' : 'Key'}
			title={t.name}
		>
			<form
				aria-label={`What ${t.name} may do`}
				className="grid gap-4"
				onSubmit={(e) => {
					e.preventDefault()
					if (accessOk(a)) save.mutate()
				}}
			>
				<AccessFields ws={w.id} value={a} onChange={setA} canAsk={canAsk} />
				<FormError>{save.error?.message}</FormError>
				<div>
					<Button type="submit" disabled={!accessOk(a) || save.isPending}>
						Save
					</Button>
				</div>
			</form>
		</SidePanel>
	)
}
