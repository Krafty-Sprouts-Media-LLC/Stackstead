// Settings, Integrations (git, registries, DNS, cloud, AI provider, MCP server)
// and API tokens. Each integration is a panel with an id, so the settings nav
// can jump straight to it (#/settings?tab=integrations&s=mcp).
import { ArrowRightIcon, PlusIcon, SlidersHorizontalIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { EmptyState, Hint, Panel, SimpleTable, Status } from '../../components/kit'
import type { Token } from '../../data/types'
import { useApp } from '../../state'
import { McpResult } from './assistant'
import { useControl } from './store'
import { Chip, Code, Confirm, Field, Fields, LocalPick, Pick, Seg, TextField } from './ui'

/* ---------- Connect dialog (paste a token) ---------- */

function ConnectDialog({ what, help, onClose, onDone }: { what: string | null; help: string; onClose: () => void; onDone: (name: string) => void }) {
	const [key, setKey] = useState('')
	return (
		<Dialog open={!!what} onOpenChange={(o) => !o && onClose()}>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>Connect {what}</DialogTitle>
					<DialogDescription>{help}</DialogDescription>
				</DialogHeader>
				<TextField id="connect-key" label="API token" type="password" value={key} onChange={setKey} placeholder="Paste a scoped token" help="Demo only. Not saved or sent anywhere. In Stackstead it is stored encrypted on the control server." />
				<DialogFooter>
					<Button variant="outline" onClick={onClose}>
						Cancel
					</Button>
					<Button
						disabled={key.trim().length < 6}
						onClick={() => {
							if (what) onDone(what)
							setKey('')
							onClose()
						}}
					>
						Connect
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/* ---------- Sections ---------- */

function Git() {
	const [rows, setRows] = useState<[string, string, string, boolean][]>([
		['GitHub', 'Harbour & Pine GitHub App', '7 granted', true],
		['GitLab', 'n/a', 'n/a', false],
		['Gitea / Forgejo', 'n/a', 'n/a', false],
		['Bitbucket', 'n/a', 'n/a', false],
	])
	const [connecting, setConnecting] = useState<string | null>(null)
	return (
		<Panel id="s-git" title="Git providers" hint="Deploy on every push, and preview environments for pull requests." pad={false} actions={<Button size="sm" variant="outline" onClick={() => toast('Creates a GitHub App in your account in 2 clicks.')}>Connect</Button>}>
			<SimpleTable
				rows={rows}
				cols={[
					{ h: 'Provider', cell: (g) => <b>{g[0]}</b> },
					{ h: 'Connected as', cell: (g) => g[1] },
					{ h: 'Repositories', cell: (g) => g[2] },
					{ h: 'Status', cell: (g) => (g[3] ? <Status tone="ok">Connected</Status> : <Status tone="idle">Not connected</Status>) },
					{
						h: <span className="sr-only">Actions</span>,
						className: 'text-right',
						cell: (g) =>
							g[3] ? (
								<Button size="sm" variant="ghost" onClick={() => toast(`${g[0]}: choose which repositories Stackstead may read, in ${g[0]}.`)}>
									Repositories
								</Button>
							) : (
								<Button size="sm" variant="outline" onClick={() => setConnecting(g[0])}>
									Connect
								</Button>
							),
					},
				]}
			/>
			<ConnectDialog
				what={connecting}
				help="Paste a token with read access to the repositories you want to deploy, plus webhook access."
				onClose={() => setConnecting(null)}
				onDone={(n) => {
					setRows((r) => r.map((x) => (x[0] === n ? [x[0], 'Token (read + webhooks)', 'All granted', true] : x)))
					toast.success(`${n} is connected.`)
				}}
			/>
		</Panel>
	)
}

function Registries() {
	return (
		<Panel id="s-registries" title="Container registries" pad={false} actions={<Button size="sm" variant="outline" onClick={() => toast('Add a registry: address, user name and a token with pull access.')}><PlusIcon data-icon="inline-start" />Add registry</Button>}>
			<SimpleTable
				rows={[
					['Built-in registry on build-01', 'Images built by Stackstead (kept 5 per service)'],
					['GitHub Container Registry', 'Pulling ghcr.io images'],
					['Docker Hub (authenticated)', 'Avoiding rate limits'],
				]}
				cols={[
					{ h: 'Registry', cell: (r) => <b>{r[0]}</b> },
					{ h: 'Used for', cell: (r) => r[1] },
					{ h: 'Status', cell: () => <Status tone="ok">Connected</Status> },
				]}
			/>
		</Panel>
	)
}

function Dns() {
	const [cf, setCf] = useState(false)
	const [connecting, setConnecting] = useState<string | null>(null)
	return (
		<Panel id="s-dns" title="DNS providers">
			<Fields>
				<Field label="Cloudflare" help="Lets Stackstead create DNS records and fix wrong ones, after you approve.">
					{cf ? (
						<span className="flex flex-wrap items-center gap-2">
							<Status tone="ok">Connected</Status>
							<span className="text-[12px] text-muted-foreground">scoped token, 2 zones</span>
						</span>
					) : (
						<Button size="sm" variant="outline" onClick={() => setConnecting('Cloudflare')}>
							Connect
						</Button>
					)}
				</Field>
				<Field label="Others">
					<span className="text-muted-foreground">Route 53, Porkbun, Namecheap, OVH, DigitalOcean DNS</span>
				</Field>
			</Fields>
			<ConnectDialog
				what={connecting}
				help="Paste a scoped Cloudflare API token (Zone: DNS edit). Stackstead then creates and fixes records for you, after approval."
				onClose={() => setConnecting(null)}
				onDone={() => {
					setCf(true)
					toast.success('Cloudflare is connected. booking.harbourpine.example can now be fixed for you, after approval.')
				}}
			/>
		</Panel>
	)
}

function Cloud() {
	const [vultr, setVultr] = useState(false)
	const [connecting, setConnecting] = useState<string | null>(null)
	return (
		<Panel id="s-cloud" title="Cloud providers" hint="Servers are created in your own provider account and billed to you by the provider.">
			<Fields>
				<Field label="Hetzner Cloud" help='Used for "Create server" and for seeing server prices.'>
					<span className="flex flex-wrap items-center gap-2">
						<Status tone="ok">Connected</Status>
						<span className="text-[12px] text-muted-foreground">token ends …k2Q, can create servers</span>
					</span>
				</Field>
				<Field label="DigitalOcean">
					<Status tone="ok">Connected</Status>
				</Field>
				<Field label="Vultr">
					{vultr ? (
						<Status tone="ok">Connected</Status>
					) : (
						<Button size="sm" variant="outline" onClick={() => setConnecting('Vultr')}>
							Connect
						</Button>
					)}
				</Field>
			</Fields>
			<ConnectDialog
				what={connecting}
				help="Paste a Vultr API token. Stackstead uses it to create servers in your account and show their prices."
				onClose={() => setConnecting(null)}
				onDone={() => {
					setVultr(true)
					toast.success('Vultr is connected.')
				}}
			/>
		</Panel>
	)
}

function Ai() {
	const [rows, setRows] = useState(true)
	const [cap, setCap] = useState('$20')
	return (
		<>
			<Panel id="s-ai" title="AI provider">
				<Fields>
					<Field label="Provider" help="Bring your own key. Usage is billed by your provider, not by Stackstead.">
						<LocalPick label="AI provider" initial="Anthropic (Claude)" options={['Anthropic (Claude)', 'OpenRouter', 'Any OpenAI-compatible endpoint', 'Local model (Ollama)']} className="w-72 max-w-full" />
					</Field>
					<Field label="API key" help="Stored encrypted on control-01.">
						<Input type="password" placeholder="Paste your key" className="h-8 w-72 max-w-full text-[13px]" aria-label="AI provider API key" autoComplete="off" />
						<p className="mt-1 text-[12px] text-muted-foreground">Demo only. Not saved or sent anywhere.</p>
					</Field>
					<Field label="Model">
						<LocalPick label="Model" initial="claude-opus-5-5 (default, most capable)" options={['claude-opus-5-5 (default, most capable)', 'claude-sonnet-5-5 (faster, lower cost)', 'claude-haiku-5-5 (cheapest)']} className="w-72 max-w-full" />
					</Field>
					<Field label="Monthly spending cap" help="The assistant pauses and tells you if this is reached.">
						<Input value={cap} onChange={(e) => setCap(e.target.value)} onBlur={() => toast(`Spending cap set to ${cap}.`)} className="h-8 w-28 text-[13px]" aria-label="Monthly spending cap" />
						<p className="mt-1 text-[12px] text-muted-foreground">$3.40 used this month.</p>
					</Field>
					<Field label="What the AI may see">
						<div className="space-y-2">
							<label className="flex items-center gap-2">
								<Checkbox checked disabled /> Metrics, logs, settings, deploy history
							</label>
							<label className="flex items-center gap-2">
								<Checkbox checked={false} disabled /> Secret values (never, always hidden as ••••)
							</label>
							<label className="flex items-center gap-2">
								<Checkbox
									checked={rows}
									onCheckedChange={(v) => {
										setRows(!!v)
										toast(v ? 'The assistant may read database rows when you ask for a query.' : 'The assistant no longer reads database rows. It can still write queries for you to run.')
									}}
								/>
								Database rows when you ask for a query
							</label>
						</div>
					</Field>
				</Fields>
			</Panel>
			<Panel>
				<a href="#/assistant?tab=autonomy" className="flex items-center justify-between text-[13px] font-medium hover:underline">
					<span className="inline-flex items-center gap-2">
						<SlidersHorizontalIcon className="size-4" />
						What the assistant may do on its own
					</span>
					<ArrowRightIcon className="size-4" />
				</a>
			</Panel>
		</>
	)
}

const TOOLS = ['list_services', 'get_metrics', 'get_logs', 'get_deployment', 'deploy', 'rollback', 'restart', 'run_command', 'get_backups', 'restore (asks)', 'set_env_var (asks)']

function Mcp() {
	const { ws, go } = useApp()
	const [control] = useControl()
	const [signin, setSignin] = useState('oauth')
	const [access, setAccess] = useState('safe')
	const url = `${control.address}/mcp`
	const cfg = `{\n  "mcpServers": {\n    "stackstead": {\n      "type": "http",\n      "url": "${url}"\n    }\n  }\n}`
	return (
		<>
			<Panel id="s-mcp" title="MCP server">
				<Fields>
					<Field label="Status" help="Lets Claude Code, Claude Desktop, Cursor and other MCP tools work with your services.">
						<span className="flex flex-wrap items-center gap-2">
							<Status tone="ok">On</Status>
							<span className="font-mono text-[12px] break-all text-muted-foreground">{url}</span>
						</span>
					</Field>
					<Field label="Sign-in" help="With browser sign-in, each person approves the client and picks what it may reach.">
						<Seg
							label="MCP sign-in"
							value={signin}
							onChange={(v) => {
								setSignin(v)
								toast(v === 'oauth' ? 'MCP clients sign in through the browser.' : 'MCP clients use an access key from API tokens.')
							}}
							options={[
								['oauth', 'Browser sign-in (OAuth)'],
								['key', 'Access key'],
							]}
						/>
					</Field>
					<Field label="Default access for new clients">
						<Seg
							label="Default access"
							value={access}
							onChange={(v) => {
								setAccess(v)
								toast('Saved. New clients get this access unless the person picks less.')
							}}
							options={[
								['read', 'Look only'],
								['safe', 'Look + safe actions'],
								['all', 'Everything (risky still asks)'],
							]}
						/>
					</Field>
					<Field label="Tools offered">
						<div className="flex flex-wrap gap-1">
							{TOOLS.map((t) => (
								<Chip key={t}>{t}</Chip>
							))}
						</div>
					</Field>
				</Fields>
			</Panel>
			<Panel title="Add to your MCP client">
				<Code text={cfg} />
				<Hint className="mt-2">For Claude Code you can also run: claude mcp add --transport http stackstead {url}</Hint>
			</Panel>
			<Panel
				title="Recent calls"
				pad={false}
				actions={
					<Button size="sm" variant="ghost" onClick={() => go('#/assistant?tab=mcp')}>
						All calls
					</Button>
				}
			>
				<SimpleTable
					rows={ws.mcpCalls.slice(0, 4)}
					empty="No calls yet."
					cols={[
						{ h: 'Time', cell: (c) => <span className="font-mono text-[12px]">{c.t}</span> },
						{ h: 'Client', cell: (c) => c.client },
						{ h: 'Tool', cell: (c) => <span className="font-mono text-[12px]">{c.tool}</span> },
						{ h: 'Result', cell: (c) => <McpResult c={c} /> },
					]}
				/>
			</Panel>
		</>
	)
}

export function IntegrationsSettings() {
	return (
		<div className="space-y-5">
			<Git />
			<Registries />
			<Dns />
			<Cloud />
			<Ai />
			<Mcp />
		</div>
	)
}

/* ---------- API tokens ---------- */

const ALLOWS = ['Read only', 'Deploy', 'Manage everything', 'MCP: read only', 'MCP: read + safe actions']
const EXPIRES: [string, string][] = [
	['30', 'In 30 days'],
	['60', 'In 60 days'],
	['90', 'In 90 days'],
	['365', 'In 1 year'],
]

function NewToken({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	const { ws, update } = useApp()
	const [name, setName] = useState('')
	const [allows, setAllows] = useState('Deploy')
	const [project, setProject] = useState('All projects')
	const [exp, setExp] = useState('90')
	const [secret, setSecret] = useState<string | null>(null)
	const close = () => {
		onOpenChange(false)
		setSecret(null)
		setName('')
	}
	return (
		<Dialog open={open} onOpenChange={(o) => (o ? onOpenChange(true) : close())}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>{secret ? `Token "${name}" created` : 'New API token'}</DialogTitle>
					<DialogDescription>{secret ? 'Copy it now. It is stored hashed, so it cannot be shown again.' : 'For CI, scripts and MCP clients. Give each its own token so you can revoke one without the others.'}</DialogDescription>
				</DialogHeader>
				{secret ? (
					<Code text={secret} />
				) : (
					<div className="grid gap-3">
						<TextField id="tok-name" label="Name" value={name} onChange={setName} placeholder="GitHub Actions deploy" />
						<div className="grid gap-3 sm:grid-cols-2">
							<div className="grid gap-1.5">
								<Label className="text-[13px]">What it may do</Label>
								<Pick label="What it may do" value={allows} onChange={setAllows} options={ALLOWS} className="w-full" />
							</div>
							<div className="grid gap-1.5">
								<Label className="text-[13px]">Projects</Label>
								<Pick label="Projects" value={project} onChange={setProject} options={['All projects', ...ws.projects.map((p) => p.name)]} className="w-full" />
							</div>
						</div>
						<div className="grid gap-1.5">
							<Label className="text-[13px]">Expires</Label>
							<Pick label="Expires" value={exp} onChange={setExp} options={EXPIRES} className="w-40" />
						</div>
					</div>
				)}
				<DialogFooter>
					{secret ? (
						<Button onClick={close}>Done</Button>
					) : (
						<>
							<Button variant="outline" onClick={close}>
								Cancel
							</Button>
							<Button
								disabled={!name.trim()}
								onClick={() => {
									const scope = allows.startsWith('MCP') ? allows : `${allows}${project === 'All projects' ? '' : `: ${project}`}`
									update((w) => {
										w.tokens.unshift({ name: name.trim(), scope, created: 'Just now', last: 'Never', expires: EXPIRES.find((e) => e[0] === exp)?.[1] ?? 'In 90 days' })
										w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `created API token "${name.trim()}" (${scope})`, target: 'tokens' })
									})
									setSecret(`sst_${Array.from({ length: 32 }, (_, i) => 'abcdefghjkmnpqrstuvwxyz23456789'[(i * 7 + name.length * 13) % 31]).join('')}`)
								}}
							>
								Create token
							</Button>
						</>
					)}
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

export function TokensSettings() {
	const { ws, update } = useApp()
	const [adding, setAdding] = useState(false)
	const [revoking, setRevoking] = useState<Token | null>(null)
	return (
		<>
			<Panel
				title="API tokens"
				hint="Each token can do only what you allow. Tokens are stored hashed and shown once, when created."
				pad={false}
				actions={
					<Button size="sm" variant="outline" onClick={() => setAdding(true)}>
						<PlusIcon data-icon="inline-start" />
						New token
					</Button>
				}
			>
				{ws.tokens.length ? (
					<SimpleTable
						rows={ws.tokens}
						cols={[
							{ h: 'Name', cell: (t) => <b>{t.name}</b> },
							{ h: 'Allows', cell: (t) => t.scope },
							{ h: 'Created', cell: (t) => t.created },
							{ h: 'Last used', cell: (t) => t.last },
							{ h: 'Expires', cell: (t) => t.expires },
							{
								h: <span className="sr-only">Actions</span>,
								className: 'text-right',
								cell: (t) => (
									<Button size="sm" variant="ghost" onClick={() => setRevoking(t)}>
										Revoke
									</Button>
								),
							},
						]}
					/>
				) : (
					<EmptyState
						icon="ph-lock-simple"
						title="No tokens yet"
						text="Create a token for CI deploys, scripts or an MCP client. Each gets only the access you pick."
						action={
							<Button size="sm" onClick={() => setAdding(true)}>
								New token
							</Button>
						}
					/>
				)}
			</Panel>
			<NewToken open={adding} onOpenChange={setAdding} />
			<Confirm
				open={!!revoking}
				onOpenChange={(o) => !o && setRevoking(null)}
				title={`Revoke "${revoking?.name}"?`}
				desc="Anything using it stops working straight away: deploys from CI, scripts or the MCP client. This cannot be undone; create a new token instead."
				action="Revoke token"
				typed={revoking?.name}
				onConfirm={() => {
					const n = revoking?.name
					update((w) => {
						w.tokens = w.tokens.filter((t) => t.name !== n)
						w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `revoked API token "${n}"`, target: 'tokens' })
					})
					toast(`Revoked "${n}".`)
				}}
			/>
		</>
	)
}
